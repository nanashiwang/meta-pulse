// Package consent issues short-lived, resource-bound MCP authorizations. It
// neither signs in users nor calls MCP tools. Use one Server per data directory.
package consent

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	memberPath        = "/mcp/member"
	prefix            = "/connect/oauth/"
	protectedMetadata = "/.well-known/oauth-protected-resource"
	serverMetadata    = "/.well-known/oauth-authorization-server"
	defaultScope      = "profile.read"
	tokenPrefix       = "mcp_"
	maxQuery          = 8192
)

var (
	scopes          = []string{defaultScope, "library.read", "inbox.read", "draft.write", "games.read"}
	errUnauthorized = errors.New("invalid MCP authorization")
)

// Identity must authenticate the Answer bearer and return the active user's
// stable Answer ID. It is never called to authenticate an MCP request.
type Identity func(*http.Request) (string, error)

// Server owns application registrations, interactive consents and MCP grants.
type Server struct {
	origin, host, resource, dir string
	enabled                     []string
	identity                    Identity
	admin                       func(context.Context, string) bool
	base, path, issuer, initial string
	now                         func() time.Time
	static                      map[string]client
	source                      func(bool) (SecurityPolicy, uint64)
	active                      func(context.Context, string) bool
	// Snapshot for the current locked transaction, refreshed before pruning.
	policy SecurityPolicy
	epoch  uint64

	mu      sync.Mutex
	pending map[string]authorization // In-memory only: never persist client state.
	db      database
	failed  bool
}

// New anchors discovery and the protected resource to a configured HTTPS
// origin, never to forwarded headers. dir/consent must be private. The optional
// clients.json there is an array of pre-approved public client registrations
// (client_id, client_name, redirect_uris, optional space-separated scope).
func New(origin, dir string, identity Identity) (*Server, error) {
	return NewWithGames(origin, dir, identity, false)
}

// NewWithGames only advertises the additional consent when a separately
// provisioned read-only data provider is available on this installation.
func NewWithGames(origin, dir string, identity Identity, games bool) (*Server, error) {
	return newServer(origin, dir, identity, games, nil)
}

func newServer(origin, dir string, identity Identity, games bool, admin func(context.Context, string) bool) (*Server, error) {
	origin = strings.TrimSuffix(origin, "/")
	u, err := url.Parse(origin)
	if err != nil || !validHTTPS(u) || origin != "https://"+u.Host || identity == nil || strings.TrimSpace(dir) == "" {
		return nil, errors.New("invalid consent configuration")
	}
	s := &Server{
		origin: origin, host: u.Host, resource: origin + memberPath, base: prefix, path: memberPath, issuer: origin, initial: defaultScope,
		dir: filepath.Join(dir, "consent"), identity: identity, now: time.Now,
		static: make(map[string]client), pending: make(map[string]authorization),
	}
	s.enabled = slices.Clone(scopes)
	if !games {
		s.enabled = slices.DeleteFunc(s.enabled, func(v string) bool { return v == "games.read" })
	}
	if admin != nil {
		s.admin = admin
		s.enabled = []string{AdminRead, AdminReport, AdminRequest}
		s.base = prefix + "admin/"
		s.initial = AdminRead
		s.path = AdminPath
		s.resource = origin + AdminPath
		s.issuer = origin + strings.TrimSuffix(s.base, "/")
		s.dir = filepath.Join(dir, "admin-consent")
	}
	if err := s.open(); err != nil {
		return nil, err
	}
	return s, nil
}

// Register mounts only discovery and OAuth endpoints. /connect and the MCP
// transport belong to the caller. Preserve the external Host at the proxy.
func (s *Server) Register(mux *http.ServeMux) {
	s.route(mux, protectedMetadata+s.path, "GET", s.protectedResource)
	if s.admin == nil {
		s.route(mux, protectedMetadata, "GET", s.protectedResource)
	}
	s.route(mux, serverMetadata+strings.TrimPrefix(s.issuer, s.origin), "GET", s.metadata)
	s.route(mux, s.base+"register", "POST", s.registerClient)
	s.route(mux, s.base+"authorize", "GET", s.authorize)
	s.route(mux, s.base+"token", "POST", s.token)
	s.route(mux, s.base+"consent", "GET, POST", s.browser)
	s.route(mux, s.base+"grants", "GET", s.browser)
	s.route(mux, s.base+"revoke", "POST", s.browser)
	s.route(mux, s.base+"revoke-all", "POST", s.browser)
}

func (s *Server) target(r *http.Request, path string) bool {
	return r != nil && r.URL != nil && strings.EqualFold(r.Host, s.host) &&
		(r.URL.Host == "" || strings.EqualFold(r.URL.Host, s.host)) &&
		(r.URL.Scheme == "" || r.URL.Scheme == "https") && r.URL.User == nil &&
		r.URL.Opaque == "" && r.URL.EscapedPath() == path && r.URL.Fragment == ""
}

func (s *Server) route(mux *http.ServeMux, path, methods string, handle func(*http.Request) reply) {
	allowed := strings.Split(methods, ", ")
	acceptsQuery := path == s.base+"authorize" || path == s.base+"consent"
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Pragma", "no-cache")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		var out reply
		switch {
		case !s.target(r, path) || len(r.URL.RawQuery) > maxQuery:
			out = badRequest()
		case !slices.Contains(allowed, r.Method):
			h.Set("Allow", methods)
			out = failure(405, "invalid_request")
		case r.ContentLength > maxBody || (r.Method == "GET" && r.ContentLength != 0):
			out = badRequest()
		case (r.URL.RawQuery != "" || r.URL.ForceQuery) && !(r.Method == "GET" && acceptsQuery):
			out = badRequest()
		default:
			out = handle(r)
		}
		// Never hold the storage lock while reading or writing to the network.
		if out.location != "" {
			h.Set("Location", out.location)
		} else {
			h.Set("Content-Type", "application/json; charset=utf-8")
		}
		w.WriteHeader(out.status)
		if out.body != nil {
			_ = json.NewEncoder(w).Encode(out.body)
		}
	})
}

type reply struct {
	status   int
	body     any
	location string
	persist  bool
}

func ok(body any) reply { return reply{status: 200, body: body} }
func failure(status int, code string) reply {
	return reply{status: status, body: map[string]string{"error": code}}
}
func badRequest() reply  { return failure(400, "invalid_request") }
func unavailable() reply { return failure(503, "temporarily_unavailable") }

func (s *Server) protectedResource(*http.Request) reply {
	// A client may request everything advertised here on its first visit.
	return ok(map[string]any{
		"resource": s.resource, "authorization_servers": []string{s.issuer},
		"bearer_methods_supported": []string{"header"}, "scopes_supported": []string{s.initial},
	})
}

func (s *Server) metadata(*http.Request) reply {
	p, _ := s.settings()
	grants := []string{"authorization_code"}
	if s.canRefresh(p) {
		grants = append(grants, "refresh_token")
	}
	return ok(map[string]any{
		"issuer":                                         s.issuer,
		"authorization_endpoint":                         s.origin + s.base + "authorize",
		"token_endpoint":                                 s.origin + s.base + "token",
		"registration_endpoint":                          s.origin + s.base + "register",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          grants,
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"code_challenge_methods_supported":               []string{"S256"},
		"authorization_response_iss_parameter_supported": true,
		"scopes_supported":                               s.enabled,
	})
}

func (s *Server) sameOrigin(r *http.Request, required bool) bool {
	v := r.Header.Values("Origin")
	return (!required && len(v) == 0) || (len(v) == 1 && v[0] == s.origin)
}

func bearer(h http.Header) string {
	values := h.Values("Authorization")
	if len(values) != 1 || len(values[0]) > 8192 {
		return ""
	}
	scheme, value, _ := strings.Cut(values[0], " ")
	if !strings.EqualFold(scheme, "Bearer") || !unreserved(strings.TrimRight(value, "="), "+/") {
		return ""
	}
	return value
}

func hasCredentials(h http.Header) bool {
	return len(h.Values("Cookie")) != 0 || len(h.Values("Proxy-Authorization")) != 0
}

// Verify accepts only an MCP bearer for this issuer’s exact resource. It returns
// a copy of the grant's scopes. The caller checks the tool-specific scope and
// current account status before accessing member data.
func (s *Server) Verify(r *http.Request) (subject string, scopes []string, err error) {
	subject, scopes, err = s.verifyToken(r)
	if err == nil && s.admin != nil && !s.CheckAccess(r.Context(), subject, s.Proof(r), "") {
		return "", nil, errUnauthorized
	}
	return
}

func (s *Server) verifyToken(r *http.Request) (string, []string, error) {
	if !s.target(r, s.path) || r.URL.RawQuery != "" || r.URL.ForceQuery ||
		!s.sameOrigin(r, false) || hasCredentials(r.Header) {
		return "", nil, errUnauthorized
	}
	token := bearer(r.Header)
	raw, found := strings.CutPrefix(token, tokenPrefix)
	if !found || !validDigest(raw) {
		return "", nil, errUnauthorized
	}
	key := digest(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		return "", nil, errUnauthorized
	}
	now := s.now().Unix()
	for id, g := range s.db.Grants {
		if g.TokenHash != key {
			continue
		}
		policy, epoch := s.settings()
		if policy.Valid() && g.validAccess(now, epoch) {
			// Coalesce observations to avoid rewriting the state file on every
			// discovery, ping and tool call. No request content is recorded.
			if s.admin == nil && (g.LastUsedAt == 0 || now-g.LastUsedAt >= 60) {
				g.LastUsedAt = now
				s.db.Grants[id] = g
				if !s.commit() {
					return "", nil, errUnauthorized
				}
			}
			return g.Subject, slices.Clone(g.Scopes), nil
		}
		// A short bearer may expire before its renewable grant.
		if s.prune(now) {
			s.commit()
		}
		break
	}
	return "", nil, errUnauthorized
}

func randomID() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// The same encoding is used for S256 challenges and opaque credential hashes.
func digest(value string) string {
	hash := sha256.Sum256([]byte(value))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}

func validDigest(value string) bool {
	if len(value) != 43 || !unreserved(value, "") {
		return false
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return err == nil && len(b) == sha256.Size
}
