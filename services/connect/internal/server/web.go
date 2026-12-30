package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/consent"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/library"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
	"golang.org/x/time/rate"
)

// Web owns only the explicitly enabled add-ons. Answer sessions never authenticate
// MCP; similarly, MCP grants cannot operate the browser management endpoints.
type Web struct {
	Lifetime      context.Context
	Origin        string
	ControlDir    string
	Admin         *Management
	BehindGateway bool
	Tools         []tool.Definition
	Register      func(*http.ServeMux)
	Member        interface {
		Verify(*http.Request) (string, []string, error)
	}
	Active    func(context.Context, string) bool
	Identity  func(*http.Request) (string, bool, error)
	Summarize func(context.Context, json.RawMessage) (string, error)
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func reject(w http.ResponseWriter, status int) {
	respond(w, status, map[string]string{"error": http.StatusText(status)})
}

func New(cfg Web) (http.Handler, error) {
	u, err := url.Parse(cfg.Origin)
	if err != nil || u.Hostname() == "" || u.User != nil || cfg.Origin != "https://"+u.Host {
		return nil, errors.New("invalid site origin")
	}
	reg, err := newRegistry(cfg.Tools)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	if cfg.Register != nil {
		cfg.Register(mux)
	}
	policy, err := openPolicy(cfg.ControlDir)
	if err != nil {
		return nil, err
	}
	// Keep enforcing the member policy even if the admin surface is disabled.
	if members, ok := cfg.Member.(*consent.Server); ok {
		if err := members.ConfigureSessions(policy.sessionPolicy, cfg.Active); err != nil {
			return nil, err
		}
	}
	reg.paused = policy.disabled
	if cfg.Admin != nil {
		if err := registerManagement(mux, cfg, reg, policy); err != nil {
			return nil, err
		}
	}
	// Cache public servers by policy revision. A resume after process restart
	// must replace the list built while the tool was paused.
	var publicMu sync.Mutex
	var pub *mcp.Server
	var published uint64
	publicStream := stream(func(*http.Request) *mcp.Server {
		publicMu.Lock()
		defer publicMu.Unlock()
		revision := policy.revision()
		if pub == nil || published != revision {
			pub = reg.protocol("", nil)
			published = revision
		}
		return pub
	})
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			reject(w, 400)
			return
		}
		// Public clients can retain a Bearer after changing a URL. Drop it
		// here; it must never be interpreted as a session or forwarded.
		r.Header.Del("Authorization")
		publicStream.ServeHTTP(w, r)
	})
	// A scoped knowledge endpoint is public, never a filter over a member session.
	// Do not cache one server per arbitrary username/column.
	mux.HandleFunc("/mcp/library/{kind}/{value}", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
			reject(w, 400)
			return
		}
		defs, err := library.New(cfg.Tools, r.PathValue("kind"), r.PathValue("value"))
		if err != nil {
			reject(w, 404)
			return
		}
		narrow, err := newRegistry(defs)
		if err != nil {
			reject(w, 503)
			return
		}
		narrow.library = true
		narrow.parent = reg
		narrow.paused = func(name string) bool {
			return reg.disabled("list_creator") || (name == "read_article" && reg.disabled("get_thread"))
		}
		stream(func(*http.Request) *mcp.Server { return narrow.protocol("", nil) }).ServeHTTP(w, r)
	})
	if cfg.Member != nil {
		if cfg.Active == nil {
			return nil, errors.New("missing live identity guard")
		}
		mux.HandleFunc("/mcp/member", func(w http.ResponseWriter, r *http.Request) {
			subject, scopes, err := cfg.Member.Verify(r)
			if err != nil || subject == "" {
				w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+cfg.Origin+`/.well-known/oauth-protected-resource/mcp/member"`)
				reject(w, 401)
				return
			}
			if !cfg.Active(r.Context(), subject) {
				reject(w, 403)
				return
			}
			stream(func(*http.Request) *mcp.Server { return reg.protocol(subject, scopes) }).ServeHTTP(w, r)
		})
	}
	mux.HandleFunc("GET /connect/api/status", func(w http.ResponseWriter, _ *http.Request) {
		respond(w, 200, map[string]any{"available": true, "member": cfg.Member != nil, "summarize": cfg.Summarize != nil, "tools": reg.inventory(cfg.Member != nil)})
	})
	// Aggregate only. A copy is not an endorsement, unique person or solution.
	// Never persist even an article identifier alongside the counter.
	var copies atomic.Uint64
	validArticle := regexp.MustCompile(`^[a-zA-Z0-9]{1,20}$`)
	mux.HandleFunc("POST /connect/api/citation", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF || !validArticle.MatchString(in.ID) {
			reject(w, 400)
			return
		}
		copies.Add(1)
		respond(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /connect/api/usage", func(w http.ResponseWriter, r *http.Request) {
		if cfg.Identity == nil {
			reject(w, 403)
			return
		}
		id, admin, err := cfg.Identity(r)
		if err != nil || id == "" || !admin {
			reject(w, 403)
			return
		}
		reg.mu.Lock()
		stats := maps.Clone(reg.stats)
		reg.mu.Unlock()
		respond(w, 200, map[string]any{"started_at": reg.started, "tools": stats, "citation_copies": copies.Load()})
	})
	budget := newLimits(rate.Every(time.Minute), 3)
	sharedBudget := rate.NewLimiter(rate.Every(6*time.Second), 5)
	publicCall := func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string    `json:"name"`
			Args tool.Args `json:"arguments"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			reject(w, 400)
			return
		}
		summary := r.URL.Path == "/connect/api/summarize"
		if summary {
			if cfg.Summarize == nil || cfg.Identity == nil || !summarizable(in.Name) {
				reject(w, 404)
				return
			}
			id, _, err := cfg.Identity(r)
			if err != nil || id == "" {
				reject(w, 401)
				return
			}
			if !budget.allow(id) || !sharedBudget.Allow() {
				reject(w, 429)
				return
			}
		}
		for _, e := range reg.entries {
			if in.Name != e.Name || e.Scope != "" || reg.disabled(e.Name) {
				continue
			}
			result, err := reg.invoke(r.Context(), e, "", in.Args)
			if errors.Is(err, errInput) {
				reject(w, 400)
				return
			}
			if err != nil {
				reject(w, 502)
				return
			}
			if summary {
				text, err := cfg.Summarize(r.Context(), result)
				if err != nil {
					reject(w, 502)
					return
				}
				respond(w, 200, map[string]string{"text": text})
				return
			}
			respond(w, 200, map[string]any{"result": result})
			return
		}
		reject(w, 404)
	}
	mux.HandleFunc("POST /connect/api/tool", publicCall)
	mux.HandleFunc("POST /connect/api/summarize", publicCall)
	// The service has no host port in Compose. Only the gateway is allowed to
	// set the observed address, and the limiter never logs or persists it.
	if cfg.Lifetime != nil && cfg.Lifetime.Done() != nil && policy.file != "" {
		go func() {
			tick := time.NewTicker(time.Hour)
			defer tick.Stop()
			for {
				select {
				case <-cfg.Lifetime.Done():
					return
				case <-tick.C:
					if policy.cleanup() != nil {
						log.Print("Connect audit cleanup failed")
					}
				}
			}
		}()
	}
	ips := newLimits(2, 35)
	slots := make(chan struct{}, 64)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if r.URL.Path == "/readyz" && (r.Method == "GET" || r.Method == "HEAD") {
			respond(w, 200, map[string]bool{"ready": true})
			return
		}
		if !strings.EqualFold(r.Host, u.Host) || r.URL.EscapedPath() != r.URL.Path || len(r.URL.RawQuery) > 8192 || len(r.Header.Values("Origin")) > 1 {
			reject(w, 400)
			return
		}
		origin := r.Header.Get("Origin")
		if len(r.Header.Values("Origin")) != 0 && origin != cfg.Origin {
			reject(w, 403)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/connect/api/") && r.Method == http.MethodPost {
			media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if origin != cfg.Origin || err != nil || media != "application/json" {
				reject(w, 403)
				return
			}
		}
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if cfg.BehindGateway {
			if parsed := net.ParseIP(r.Header.Get("X-Real-IP")); parsed != nil {
				ip = parsed.String()
			}
		}
		if !ips.allow(ip) {
			w.Header().Set("Retry-After", "2")
			reject(w, 429)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			reject(w, 503)
			return
		}
		const maxBody = 96 << 10
		if r.ContentLength > maxBody {
			reject(w, 413)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		mux.ServeHTTP(w, r)
	}), nil
}

type quota struct {
	lim  *rate.Limiter
	last time.Time
}
type limits struct {
	mu          sync.Mutex
	byID        map[string]quota
	rate        rate.Limit
	burst       int
	nextCleanup time.Time
}

func newLimits(r rate.Limit, b int) *limits {
	return &limits{byID: make(map[string]quota), rate: r, burst: b}
}
func (l *limits) allow(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.After(l.nextCleanup) {
		l.nextCleanup = now.Add(time.Minute)
		for k, v := range l.byID {
			if now.Sub(v.last) > 5*time.Minute {
				delete(l.byID, k)
			}
		}
	}
	q, ok := l.byID[id]
	if !ok {
		if len(l.byID) >= 10000 {
			return false
		}
		q.lim = rate.NewLimiter(l.rate, l.burst)
	}
	q.last = now
	l.byID[id] = q
	return q.lim.Allow()
}
