package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/consent"
)

const (
	policyVersion  = 2
	maxPolicyBytes = 4 << 20
	auditRetention = 90 * 24 * time.Hour
	auditLimit     = 5000 // Capacity guard: evict the oldest writes even within 90 days.
)

var errPolicy = errors.New("Connect policy unavailable")

type auditEvent struct {
	At       int64  `json:"at"`
	Operator string `json:"operator"`
	Action   string `json:"action"`
	Target   string `json:"target"`
	Result   string `json:"result"`
	Ticket   string `json:"ticket"`
}

// Keep the exact original field order for the v1 canonical check. Revision
// controls tool pauses only; session changes have a separate CAS version.
type policyV1 struct {
	Version  int             `json:"version"`
	Revision uint64          `json:"revision"`
	Paused   map[string]bool `json:"paused"`
	Events   []auditEvent    `json:"events"`
}

type policyState struct {
	policyV1
	Security    consent.SecurityPolicy `json:"security"`
	MemberEpoch uint64                 `json:"member_epoch"`
	AdminEpoch  uint64                 `json:"admin_epoch"`
}

// Policy stays enforced even when new management connections are turned off.
// No application grants, free text, request bodies or session credentials here.
type policy struct {
	mu      sync.RWMutex
	file    string
	current os.FileInfo
	state   policyState
	now     func() time.Time
	failed  bool // rename succeeded but durability could not be established
}

func openPolicy(dir string) (*policy, error) {
	p := &policy{now: time.Now, state: policyState{
		policyV1: policyV1{Version: policyVersion, Paused: map[string]bool{}, Events: []auditEvent{}},
		Security: consent.DefaultSecurityPolicy(),
	}}
	if dir == "" {
		return p, nil
	}
	p.file = filepath.Join(dir, "tool-policy.json")
	info, err := os.Lstat(p.file)
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil || !privatePolicyFile(info) || info.Size() > maxPolicyBytes {
		return nil, errPolicy
	}
	f, err := os.Open(p.file)
	if err != nil {
		return nil, errPolicy
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, errPolicy
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxPolicyBytes+1))
	if f.Close() != nil || err != nil || int64(len(raw)) != info.Size() {
		return nil, errPolicy
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var st policyState
	if d.Decode(&st) != nil || d.Decode(new(any)) != io.EOF || len(st.Events) > auditLimit || len(st.Paused) > 256 {
		return nil, errPolicy
	}
	// Only an exact legacy snapshot may inherit defaults. Validate the full
	// original bytes before migrating or removing even a single expired row.
	var original any = st
	if st.Version == 1 {
		// A v1 writer could not record a session policy change. Do not
		// accept a downgrade with the new fields stripped from the file.
		if len(raw) > 256<<10 || len(st.Events) > 200 || slices.ContainsFunc(st.Events, func(e auditEvent) bool { return e.Action == "security" }) {
			return nil, errPolicy
		}
		original = st.policyV1
	}
	canonical, err := json.Marshal(original)
	if err != nil || !bytes.Equal(bytes.TrimSpace(raw), canonical) {
		return nil, errPolicy
	}
	if st.Version == 1 {
		st.Version = policyVersion
		st.Security = consent.DefaultSecurityPolicy()
	}
	if !st.valid() {
		return nil, errPolicy
	}
	p.current = info
	p.state = st
	if err := p.cleanup(); err != nil {
		return nil, err
	}
	return p, nil
}

func affectedSessions(a, b consent.SecurityPolicy) (member, admin bool) {
	refresh := a.AutoRefresh != b.AutoRefresh
	member = refresh || a.MemberMinutes != b.MemberMinutes
	admin = refresh || a.ReadMinutes != b.ReadMinutes || a.ReportMinutes != b.ReportMinutes ||
		a.RequestMinutes != b.RequestMinutes || a.IdleMinutes != b.IdleMinutes || a.MaxAdminApps != b.MaxAdminApps
	return member, admin
}

func (s policyState) valid() bool {
	if s.Version != policyVersion || s.Paused == nil || len(s.Paused) > 256 || s.Events == nil || len(s.Events) > auditLimit {
		return false
	}
	for name, off := range s.Paused {
		if !off || name == "" || len(name) > 128 {
			return false
		}
	}
	// At least one group advances on each revision. A group still at epoch
	// zero must never load different limits for its original grants.
	member, admin := affectedSessions(consent.DefaultSecurityPolicy(), s.Security)
	return s.Security.Valid() && max(s.MemberEpoch, s.AdminEpoch) == s.Security.Revision &&
		(!member || s.MemberEpoch != 0) && (!admin || s.AdminEpoch != 0)
}

func privatePolicyFile(info os.FileInfo) bool {
	return info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0077 == 0)
}

// Only the single running service may replace this file. Stop rather than
// overwrite a restored, deleted or externally modified snapshot.
func (p *policy) unchanged() bool {
	info, err := os.Lstat(p.file)
	if p.current == nil {
		return os.IsNotExist(err)
	}
	return err == nil && privatePolicyFile(info) && os.SameFile(p.current, info) &&
		info.Size() == p.current.Size() && info.ModTime().Equal(p.current.ModTime())
}
func (p *policy) disabled(name string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.failed || p.state.Paused[name]
}
func (p *policy) revision() uint64 { p.mu.RLock(); defer p.mu.RUnlock(); return p.state.Revision }

func (p *policy) security() consent.SecurityPolicy {
	s, _ := p.sessionPolicy(false)
	return s
}

// Consent reads both values under one lock, without cloning tools or history.
func (p *policy) sessionPolicy(admin bool) (consent.SecurityPolicy, uint64) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.failed {
		return consent.SecurityPolicy{}, 0 // invalid: consent must stop serving
	}
	if admin {
		return p.state.Security, p.state.AdminEpoch
	}
	return p.state.Security, p.state.MemberEpoch
}

func (p *policy) toolState() policyState { return p.view(false) }
func (p *policy) snapshot() policyState  { return p.view(true) }

func (p *policy) view(withAudit bool) policyState {
	p.mu.RLock()
	defer p.mu.RUnlock()
	s := p.state
	s.Paused = maps.Clone(s.Paused)
	s.Events = nil
	if withAudit {
		s.Events = retainedEvents(p.state.Events, p.now().Add(-auditRetention).Unix(), nil)
	}
	return s
}

// History is newest-write first, not necessarily sorted by wall clock. Build
// a detached slice so failed writes cannot mutate the published snapshot.
func retainedEvents(events []auditEvent, cutoff int64, first *auditEvent) []auditEvent {
	out := make([]auditEvent, 0, min(len(events)+1, auditLimit))
	if first != nil {
		out = append(out, *first)
	}
	for _, e := range events {
		if e.At > cutoff {
			out = append(out, e)
			if len(out) == auditLimit {
				break
			}
		}
	}
	return out
}

func (p *policy) cleanup() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failed || (p.file != "" && !p.unchanged()) {
		return errPolicy
	}
	cutoff := p.now().Add(-auditRetention).Unix()
	next := p.state
	if !slices.ContainsFunc(next.Events, func(e auditEvent) bool { return e.At <= cutoff }) {
		return nil
	}
	next.Events = retainedEvents(next.Events, cutoff, nil)
	return p.commit(next)
}

func (s *policyState) changeSecurity(c change, result string) error {
	if c.External || c.Security == nil {
		return errPolicy
	}
	proposed := *c.Security
	if !proposed.Valid() || proposed == s.Security {
		return errPolicy
	}
	switch result {
	case "denied", "invalidated", "conflict":
		return nil // still audit a terminal decision after a competing approval
	case "pending", "applied":
		if proposed.Revision != s.Security.Revision || proposed.Revision == math.MaxUint64 {
			return errPolicy
		}
	default:
		return errPolicy
	}
	if result == "applied" {
		member, admin := affectedSessions(s.Security, proposed)
		proposed.Revision++
		if member {
			s.MemberEpoch = proposed.Revision
		}
		if admin {
			s.AdminEpoch = proposed.Revision
		}
		s.Security = proposed
	}
	return nil
}

// An approved tool or security change and its audit event share a single
// atomic snapshot. Other stores get a durable intent first; never retry an
// indeterminate action.
func (p *policy) record(id string, c change, result string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := p.state
	target := c.Target
	switch c.Action {
	case "security":
		if err := next.changeSecurity(c, result); err != nil {
			return err
		}
		target = "session_policy"
	case "pause", "resume":
		if result == "applied" {
			if next.Revision != c.PolicyRevision || next.Revision == math.MaxUint64 || next.Paused[target] != (c.Action == "resume") {
				return errPolicy
			}
			next.Paused = maps.Clone(next.Paused)
			next.Revision++
			if c.Action == "pause" {
				next.Paused[target] = true
			} else {
				delete(next.Paused, target)
			}
		}
	case "disconnect":
		target = target[:min(12, len(target))]
	}
	now := p.now()
	event := auditEvent{now.Unix(), id, c.Action, target, result, c.ID[:min(12, len(c.ID))]}
	next.Events = retainedEvents(next.Events, now.Add(-auditRetention).Unix(), &event)
	return p.commit(next)
}

// Caller holds mu. Nothing reachable through p.state is changed before commit.
func (p *policy) commit(next policyState) error {
	if p.failed || p.file == "" || !next.valid() || !p.unchanged() {
		return errPolicy
	}
	data, err := json.Marshal(next)
	if err != nil || len(data) > maxPolicyBytes {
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
	if f.Close() != nil || err != nil || statErr != nil {
		return errPolicy
	}
	// Both names must still refer to the files we have verified.
	info, err := os.Lstat(f.Name())
	if err != nil || !privatePolicyFile(info) || !os.SameFile(written, info) || info.Size() != int64(len(data)) ||
		!p.unchanged() || os.Rename(f.Name(), p.file) != nil {
		return errPolicy
	}
	if runtime.GOOS != "windows" {
		d, err := os.Open(filepath.Dir(p.file))
		if err == nil {
			err = d.Sync()
			d.Close()
		}
		if err != nil {
			// The rename is visible but its durability is uncertain. Neither
			// version is safe to serve until the store has been reopened.
			p.failed = true
			return errPolicy
		}
	}
	p.current = info
	p.state = next
	return nil
}
