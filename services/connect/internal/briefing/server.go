// Package briefing provides opt-in daily operations figures for the signed-in
// Answer administrator. Only the separately authorized recent aggregate is shared.
package briefing

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const path = "/connect/api/briefing"

type Server struct {
	identity func(*http.Request) (string, bool, error)
	read     func(context.Context, string) (json.RawMessage, error)
	wake     chan struct{}
	runner   sync.Mutex

	mu      sync.Mutex // never held while calling either adapter
	store   *store
	reading string
	cancel  context.CancelFunc
}

type response struct {
	Enabled bool   `json:"enabled"`
	Items   []item `json:"items"`
}

// New opens a private, single-writer store under dir. identity must verify the
// current browser session and role on every request. read must recheck that the
// given Answer subject is still an administrator before and after the report
// query, and honor cancellation. It receives no browser credentials.
func New(dir string, identity func(*http.Request) (string, bool, error), read func(context.Context, string) (json.RawMessage, error)) (*Server, error) {
	if strings.TrimSpace(dir) == "" || identity == nil || read == nil {
		return nil, errors.New("invalid briefing configuration")
	}
	st, err := openStore(dir)
	if err != nil {
		return nil, err
	}
	return &Server{store: st, identity: identity, read: read, wake: make(chan struct{}, 1)}, nil
}

// Register mounts only the site endpoint. Connect's enclosing web handler
// validates the configured public Host, HTTPS origin and request rate.
func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc(path, s.handle)
}

func validSubject(id string) bool {
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == id
}

func (s *Server) admin(r *http.Request) (id string, status int) {
	defer func() {
		if recover() != nil {
			id, status = "", http.StatusServiceUnavailable
		}
	}()
	id, admin, err := s.identity(r)
	if err != nil || !validSubject(id) {
		return "", http.StatusUnauthorized
	}
	if !admin {
		return "", http.StatusForbidden
	}
	return id, http.StatusOK
}

func sameOrigin(r *http.Request) bool {
	if site := r.Header.Values("Sec-Fetch-Site"); len(site) > 0 && (len(site) != 1 || site[0] != "same-origin") {
		return false
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return r.Method == http.MethodGet
	}
	return len(origins) == 1 && r.Host != "" && strings.EqualFold(origins[0], "https://"+r.Host)
}

func toggle(r *http.Request) (bool, bool) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 || len(r.Header.Values("Content-Encoding")) != 0 {
		return false, false
	}
	const limit = 1024
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil || len(raw) > limit {
		return false, false
	}
	obj := object(raw)
	var enabled bool
	ok := len(obj) == 1 && obj.get("enabled", &enabled)
	return enabled, ok
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(status int) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": http.StatusText(status)})
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		fail(http.StatusMethodNotAllowed)
		return
	}
	if r.URL.EscapedPath() != path || r.URL.RawQuery != "" || r.URL.ForceQuery || (r.Method == http.MethodGet && r.ContentLength != 0) {
		fail(http.StatusBadRequest)
		return
	}
	if !sameOrigin(r) {
		fail(http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	id, status := s.admin(r.WithContext(ctx))
	if status != http.StatusOK {
		fail(status)
		return
	}
	var change *bool
	if r.Method == http.MethodPost {
		enabled, ok := toggle(r)
		if !ok {
			fail(http.StatusBadRequest)
			return
		}
		change = &enabled
	}
	out, err := s.settings(ctx, id, change)
	if err != nil {
		fail(http.StatusServiceUnavailable)
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) settings(ctx context.Context, id string, change *bool) (response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil || !s.store.unchanged() {
		return response{}, errStore
	}
	a := s.store.accounts[id]
	if change != nil && a.Enabled != *change {
		a.Enabled = *change
		if !a.Enabled {
			a.Items = nil
		}
		if err := s.store.put(id, a); err != nil {
			return response{}, err
		}
		if a.Enabled {
			// Coalesce wakeups. Only Run can fetch, never an HTTP request.
			select {
			case s.wake <- struct{}{}:
			default:
			}
		} else if s.reading == id {
			s.cancel()
		}
	}
	if a.Items == nil {
		a.Items = []item{}
	}
	return response{Enabled: a.Enabled, Items: a.Items}, nil
}

// Recent reuses the validated aggregate projection without returning the admin's
// private subscription, history, or unobserved activity as zero.
func (s *Server) Recent(ctx context.Context, id string) (any, error) {
	raw, err := s.read(ctx, id)
	if err != nil {
		return nil, err
	}
	rows := project(raw, time.Now().In(beijing))
	if len(rows) != 2 {
		return nil, errors.New("aggregate unavailable")
	}
	return map[string]any{"days": rows, "timezone": "Asia/Shanghai"}, nil
}
