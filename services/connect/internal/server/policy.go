package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"
)

const auditLimit = 200

var errPolicy = errors.New("Connect policy unavailable")

type auditEvent struct {
	At       int64  `json:"at"`
	Operator string `json:"operator"`
	Action   string `json:"action"`
	Target   string `json:"target"`
	Result   string `json:"result"`
	Ticket   string `json:"ticket"`
}
type policyState struct {
	Version  int             `json:"version"`
	Revision uint64          `json:"revision"`
	Paused   map[string]bool `json:"paused"`
	Events   []auditEvent    `json:"events"`
}

// Policy stays enforced even when new management connections are turned off.
// No application grants, free text, request bodies or session credentials here.
type policy struct {
	mu      sync.RWMutex
	file    string
	current os.FileInfo
	state   policyState
}

func openPolicy(dir string) (*policy, error) {
	p := &policy{state: policyState{Version: 1, Paused: map[string]bool{}, Events: []auditEvent{}}}
	if dir == "" {
		return p, nil
	}
	p.file = filepath.Join(dir, "tool-policy.json")
	info, err := os.Lstat(p.file)
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 256<<10 || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, errPolicy
	}
	raw, err := os.ReadFile(p.file)
	if err != nil {
		return nil, errPolicy
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var st policyState
	if d.Decode(&st) != nil || d.Decode(new(any)) != io.EOF || st.Version != 1 || st.Paused == nil || len(st.Paused) > 256 || st.Events == nil || len(st.Events) > auditLimit {
		return nil, errPolicy
	}
	for name, off := range st.Paused {
		if !off || name == "" || len(name) > 128 {
			return nil, errPolicy
		}
	}
	canonical, err := json.Marshal(st)
	if err != nil || !bytes.Equal(bytes.TrimSpace(raw), canonical) {
		return nil, errPolicy
	}
	p.current = info
	p.state = st
	return p, nil
}

// Only the single running service may replace this file. Stop rather than
// overwrite a restored, deleted or externally modified snapshot.
func (p *policy) unchanged() bool {
	info, err := os.Lstat(p.file)
	if p.current == nil {
		return os.IsNotExist(err)
	}
	return err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0077 == 0) && os.SameFile(p.current, info) && info.Size() == p.current.Size() && info.ModTime().Equal(p.current.ModTime())
}
func (p *policy) disabled(name string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.state.Paused[name]
}
func (p *policy) revision() uint64 { p.mu.RLock(); defer p.mu.RUnlock(); return p.state.Revision }
func (p *policy) snapshot() policyState {
	p.mu.RLock()
	defer p.mu.RUnlock()
	s := p.state
	s.Paused = maps.Clone(s.Paused)
	s.Events = slices.Clone(s.Events)
	return s
}

// An approved tool change and its audit event share a single atomic snapshot.
// Other stores get a durable intent first; never retry an indeterminate action.
func (p *policy) record(id string, c change, result string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := p.state
	if result == "applied" && (c.Action == "pause" || c.Action == "resume") {
		if next.Revision != c.PolicyRevision || next.Paused[c.Target] != (c.Action == "resume") {
			return errPolicy
		}
		next.Paused = maps.Clone(next.Paused)
		next.Revision++
		if c.Action == "pause" {
			next.Paused[c.Target] = true
		} else {
			delete(next.Paused, c.Target)
		}
	}
	target := c.Target
	if c.Action == "disconnect" {
		target = target[:min(12, len(target))]
	}
	event := auditEvent{time.Now().UTC().Unix(), id, c.Action, target, result, c.ID[:min(12, len(c.ID))]}
	next.Events = append([]auditEvent{event}, next.Events[:min(len(next.Events), auditLimit-1)]...)
	data, err := json.Marshal(next)
	if err != nil || len(data) > 256<<10 || p.file == "" {
		return errPolicy
	}
	f, err := os.CreateTemp(filepath.Dir(p.file), ".policy-*")
	if err != nil {
		return errPolicy
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	written, statErr := f.Stat()
	if f.Close() != nil || err != nil || statErr != nil || !p.unchanged() || os.Rename(f.Name(), p.file) != nil {
		return errPolicy
	}
	p.current = written
	p.state = next
	if runtime.GOOS != "windows" {
		d, err := os.Open(filepath.Dir(p.file))
		if err != nil {
			return errPolicy
		}
		defer d.Close()
		if d.Sync() != nil {
			return errPolicy
		}
	}
	return nil
}
