package consent

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const (
	stateName = "state.json"
	maxState  = 16 << 20
	maxGrants = 4096
)

var errStorage = errors.New("consent storage unavailable or invalid")

type database struct {
	Version  int               `json:"version"`
	Resource string            `json:"resource"`
	Clients  map[string]client `json:"clients"` // dynamic registrations only
	Grants   map[string]grant  `json:"grants"`
}

// One live grant per (subject, client). A grant starts as an outstanding code;
// token issuance replaces its deadline and sets TokenHash in the same commit.
// Keep the spent code digest until expiry to detect reuse (OAuth 2.1 §4.1).
type grant struct {
	Subject      string   `json:"subject"`
	ClientID     string   `json:"client_id"`
	Registration string   `json:"registration"`
	Redirect     string   `json:"redirect_uri"`
	Scopes       []string `json:"scopes"`
	Challenge    string   `json:"challenge"`
	CodeHash     string   `json:"code_hash"`
	TokenHash    string   `json:"token_hash,omitempty"`
	LastUsedAt   int64    `json:"last_used_at,omitempty"`
	Epoch        uint64   `json:"epoch,omitempty"`
	FamilyHash   string   `json:"family_hash,omitempty"`
	RefreshHash  string   `json:"refresh_hash,omitempty"`
	AccessUntil  int64    `json:"access_until,omitempty"`
	IdleUntil    int64    `json:"idle_until,omitempty"`
	ExpiresAt    int64    `json:"expires_at"`
}

func (c client) fingerprint() string {
	b, _ := json.Marshal(c)
	return digest(string(b))
}

func private(info os.FileInfo) bool {
	// Windows uses the ACL inherited from the operator's private data root.
	return runtime.GOOS == "windows" || info.Mode().Perm()&0077 == 0
}

func (s *Server) readFile(name string) ([]byte, error) {
	path := filepath.Join(s.dir, name)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || !private(info) || info.Size() > maxState {
		return nil, errStorage
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errStorage
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errStorage
	}
	data, err := io.ReadAll(io.LimitReader(f, maxState+1))
	if err != nil || len(data) == 0 || len(data) > maxState {
		return nil, errStorage
	}
	return data, nil
}

func (s *Server) open() error {
	if os.MkdirAll(s.dir, 0700) != nil {
		return errStorage
	}
	info, err := os.Lstat(s.dir)
	if err != nil || !info.IsDir() || !private(info) {
		return errStorage
	}
	config, err := s.readFile("clients.json")
	if err != nil || (config != nil && !s.loadStatic(config)) {
		return errors.New("invalid private consent client configuration")
	}
	data, err := s.readFile(stateName)
	if err != nil {
		return err
	}
	if data == nil {
		s.db = database{Version: 1, Resource: s.resource, Clients: make(map[string]client), Grants: make(map[string]grant)}
		return s.save()
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&s.db) != nil || d.Decode(new(any)) != io.EOF || s.db.Version != 1 || s.db.Resource != s.resource ||
		s.db.Clients == nil || s.db.Grants == nil || len(s.db.Clients) > maxClients || len(s.db.Grants) > maxGrants {
		return errStorage
	}
	for id, c := range s.db.Clients {
		raw, ok := strings.CutPrefix(id, nativePrefix)
		if !ok || !validDigest(raw) || !s.validClient(c, true) || c.ExpiresAt <= 0 {
			return errStorage
		}
	}
	changed := s.prune(s.now().Unix())
	// Keep registrations across restarts, but never reactivate an administrator session.
	if s.admin != nil && len(s.db.Grants) > 0 {
		clear(s.db.Grants)
		changed = true
	}
	for id, g := range s.db.Grants {
		// Removing or changing a static registration invalidates old grants
		// instead of silently transferring them to the next client.
		c, ok := s.client(g.ClientID)
		if !ok || g.Registration != c.fingerprint() || (slices.Contains(g.Scopes, "games.read") && !slices.Contains(s.enabled, "games.read")) {
			delete(s.db.Grants, id)
			changed = true
			continue
		}
		if !g.validSessionState(c) || !validDigest(id) || !validSubject(g.Subject) || !validDigest(g.CodeHash) || !validDigest(g.Challenge) ||
			(g.TokenHash != "" && !validDigest(g.TokenHash)) || !subset(g.Scopes, s.allowed(c)) || !slices.Contains(c.Redirects, g.Redirect) ||
			(c.ExpiresAt > 0 && g.ExpiresAt > c.ExpiresAt) {
			return errStorage
		}
	}
	if changed {
		return s.save()
	}
	return nil
}

// All changes, including spending a code or revoking an application, are made
// under this lock. Never return a success (or continue using tentative state)
// if publishing the entire snapshot fails. Reopen after fixing storage.
func (s *Server) locked(fn func(now int64) reply) reply {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		return unavailable()
	}
	now := s.now().Unix()
	expired := s.prune(now)
	if s.failed {
		return unavailable()
	}
	out := fn(now)
	if (expired || out.persist) && !s.commit() {
		return unavailable()
	}
	return out
}

func (s *Server) commit() bool {
	if s.save() != nil {
		s.failed = true
		return false
	}
	return true
}

func (s *Server) prune(now int64) bool {
	s.policy, s.epoch = s.settings()
	if !s.policy.Valid() {
		s.failed = true
		return false
	}
	for id, a := range s.pending {
		if a.expiresAt <= now || a.epoch != s.epoch {
			delete(s.pending, id)
		}
	}
	changed := false
	for id, c := range s.db.Clients {
		if c.ExpiresAt <= now {
			delete(s.db.Clients, id)
			changed = true
		}
	}
	for id, g := range s.db.Grants {
		// open() runs before the policy source is installed; never discard
		// a saved non-zero epoch until its real policy is available.
		if g.deadline() <= now || (s.source != nil && g.Epoch != s.epoch) {
			delete(s.db.Grants, id)
			changed = true
		}
	}
	return changed
}

func (s *Server) save() error {
	data, err := json.Marshal(s.db)
	if err != nil || len(data) > maxState {
		return errStorage
	}
	tmp, err := os.CreateTemp(s.dir, ".consent-*")
	if err != nil {
		return errStorage
	}
	name := tmp.Name()
	defer os.Remove(name)
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if tmp.Close() != nil || err != nil || os.Rename(name, filepath.Join(s.dir, stateName)) != nil {
		return errStorage
	}
	if runtime.GOOS != "windows" {
		dir, err := os.Open(s.dir)
		if err != nil {
			return errStorage
		}
		defer dir.Close()
		if dir.Sync() != nil {
			return errStorage
		}
	}
	return nil
}
