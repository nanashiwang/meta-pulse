package consent

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	nativePrefix   = "native_"
	clientLifetime = 7 * 24 * 60 * 60
	maxClients     = 1024
)

type client struct {
	Name      string   `json:"client_name"`
	Redirects []string `json:"redirect_uris"`
	Scope     string   `json:"scope,omitempty"`
	ExpiresAt int64    `json:"expires_at,omitempty"`
	Refresh   bool     `json:"refresh,omitempty"`
}

func (s *Server) allowed(c client) []string {
	if c.Scope == "" {
		return s.universe()
	}
	return strings.Split(c.Scope, " ")
}

func (c client) label(id string) string {
	if c.ExpiresAt == 0 {
		return c.Name
	}
	// The native client's name is self-asserted, not proof of identity.
	return "未验证的本机应用 · " + c.Name + " · " + strings.TrimPrefix(id, nativePrefix)[:8]
}

func validPort(u *url.URL) bool {
	if u.Port() == "" {
		return !strings.HasSuffix(u.Host, ":")
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port != 0 && strconv.FormatUint(port, 10) == u.Port()
}

func validHTTPS(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || !validPort(u) || len(u.Host) > 259 {
		return false
	}
	// Only configured DNS names or IP literals. No wildcard, zone, Unicode
	// look-alike, percent-encoded authority or userinfo handling.
	host := u.Hostname()
	if strings.Contains(host, ":") {
		ip, err := netip.ParseAddr(host)
		return err == nil && ip.Is6() && ip.Zone() == "" && strings.HasPrefix(u.Host, "[")
	}
	if strings.ContainsAny(u.Host, "[]") {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, ch := range part {
			if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-') {
				return false
			}
		}
	}
	return true
}

func validRedirect(raw string, native bool) bool {
	if len(raw) > 1024 || strings.ContainsAny(raw, "?#%\\") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || !validPort(u) || u.String() != raw {
		return false
	}
	if strings.Contains(u.Path, "//") || (u.Path != "" && !unreserved(u.Path, "/")) {
		return false
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	if u.Scheme == "http" {
		// DCR registers the listener after it binds. Match its complete URI,
		// including the actual port, at authorization and redemption.
		authority := u.Host
		if p := u.Port(); p != "" {
			authority = strings.TrimSuffix(authority, ":"+p)
		}
		return authority == "127.0.0.1" || authority == "[::1]"
	}
	return !native && validHTTPS(u)
}

func (s *Server) validClient(c client, native bool) bool {
	if len(c.Redirects) == 0 || len(c.Redirects) > 4 || !subset(s.allowed(c), s.universe()) ||
		c.Name == "" || strings.TrimSpace(c.Name) != c.Name || utf8.RuneCountInString(c.Name) > 64 {
		return false
	}
	for _, ch := range c.Name {
		if !unicode.IsLetter(ch) && !unicode.IsDigit(ch) && !strings.ContainsRune(" ._-+()", ch) {
			return false
		}
	}
	for i, uri := range c.Redirects {
		if !validRedirect(uri, native) || slices.Contains(c.Redirects[:i], uri) {
			return false
		}
	}
	return true
}

func (s *Server) loadStatic(data []byte) bool {
	var rows []json.RawMessage
	if !utf8.Valid(data) || json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > maxClients {
		return false
	}
	for _, row := range rows {
		var c client
		var id string
		var grants []string
		if !object(row, map[string]any{"client_id": &id, "client_name": &c.Name, "redirect_uris": &c.Redirects, "scope": &c.Scope, "grant_types": &grants}, false) ||
			!unreserved(id, "") || len(id) > 128 || strings.HasPrefix(id, nativePrefix) || !s.validClient(c, false) {
			return false
		}
		if grants != nil && !validGrants(grants) {
			return false
		}
		c.Refresh = slices.Contains(grants, "refresh_token")
		if _, exists := s.static[id]; exists {
			return false
		}
		s.static[id] = c
	}
	return true
}

func (s *Server) client(id string) (client, bool) {
	c, found := s.static[id]
	if !found {
		c, found = s.db.Clients[id]
	}
	return c, found
}

func validGrants(grants []string) bool {
	return slices.Contains(grants, "authorization_code") && subset(grants, []string{"authorization_code", "refresh_token"})
}

func (s *Server) registerClient(r *http.Request) reply {
	var c client
	var auth, app string
	var grants, responses []string
	// Some SDKs send presentation metadata. Type-check and discard it: never
	// resolve, display, persist, or echo links and software identity claims.
	var ignored string
	var contacts []string
	if hasCredentials(r.Header) || len(r.Header.Values("Authorization")) != 0 || !s.sameOrigin(r, false) {
		return failure(400, "invalid_client_metadata")
	}
	b, ok := readBody(r, "application/json")
	if !ok || !object(b, map[string]any{
		"client_name": &c.Name, "redirect_uris": &c.Redirects, "scope": &c.Scope,
		"token_endpoint_auth_method": &auth, "application_type": &app,
		"grant_types": &grants, "response_types": &responses,
		"client_uri": &ignored, "logo_uri": &ignored, "tos_uri": &ignored, "policy_uri": &ignored,
		"software_id": &ignored, "software_version": &ignored, "contacts": &contacts,
		// Ignore unknown extensions per RFC 7591, not known credentials,
		// signed claims or requests to resolve key material or request URIs.
		"client_id": nil, "client_secret": nil, "client_secret_expires_at": nil,
		"software_statement": nil, "jwks": nil, "jwks_uri": nil, "request_uris": nil,
		"registration_access_token": nil, "registration_client_uri": nil,
	}, true) {
		return failure(400, "invalid_client_metadata")
	}
	if len(c.Redirects) == 0 {
		return failure(400, "invalid_redirect_uri")
	}
	for _, uri := range c.Redirects {
		if !validRedirect(uri, true) {
			return failure(400, "invalid_redirect_uri")
		}
	}
	if c.Name == "" {
		c.Name = "MCP"
	}
	// Missing grant_types remains code-only. Never silently upgrade a
	// registration, even if the operator enables renewal later.
	if grants == nil {
		grants = []string{"authorization_code"}
	}
	if !s.validClient(c, true) || (c.Scope != "" && !subset(s.allowed(c), s.enabled)) || (app != "" && app != "native") || (auth != "" && auth != "none") ||
		!validGrants(grants) ||
		(responses != nil && !slices.Equal(responses, []string{"code"})) {
		return failure(400, "invalid_client_metadata")
	}
	return s.locked(func(now int64) reply {
		if len(s.db.Clients) >= maxClients {
			return failure(429, "temporarily_unavailable")
		}
		if !s.canRefresh(s.policy) {
			grants = []string{"authorization_code"}
		}
		c.Refresh = slices.Contains(grants, "refresh_token")
		id := nativePrefix + randomID()
		c.ExpiresAt = now + clientLifetime
		s.db.Clients[id] = c
		body := map[string]any{
			"client_id": id, "client_id_issued_at": now, "client_name": c.Name,
			"redirect_uris": c.Redirects, "token_endpoint_auth_method": "none", "application_type": "native",
			"grant_types": grants, "response_types": []string{"code"},
		}
		if c.Scope != "" {
			body["scope"] = c.Scope
		}
		return reply{status: 201, body: body, persist: true}
	})
}
