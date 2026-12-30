package consent

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// All deadlines in the store are exclusive Unix seconds.
const (
	consentLifetime = 5 * 60
	codeLifetime    = 90
	tokenLifetime   = 30 * 60
	maxPending      = 1024
)

type authorization struct {
	clientID, redirect, state, challenge string
	scopes                               []string
	subject                              string // assigned on the first authenticated preview
	expiresAt                            int64
	epoch                                uint64
}

func (c client) deadline(until int64) int64 {
	if c.ExpiresAt > 0 {
		return min(until, c.ExpiresAt)
	}
	return until
}

func (s *Server) authorize(r *http.Request) reply {
	q, ok := oauthParams(r.URL.RawQuery)
	if !ok || q.Get("client_id") == "" || q.Get("redirect_uri") == "" || q.Has("code_verifier") || q.Has("refresh_token") {
		return badRequest()
	}
	if q.Get("response_type") != "code" {
		return failure(400, "unsupported_response_type")
	}
	if q.Get("resource") != s.resource {
		return failure(400, "invalid_target")
	}
	a := authorization{clientID: q.Get("client_id"), redirect: q.Get("redirect_uri"), state: q.Get("state"), challenge: q.Get("code_challenge")}
	if q.Get("code_challenge_method") != "S256" || !validDigest(a.challenge) || len(a.state) > 1024 || (q.Has("response_mode") && q.Get("response_mode") != "query") {
		return badRequest()
	}
	for _, ch := range a.state {
		if ch < ' ' || ch > '~' {
			return badRequest()
		}
	}
	a.scopes = []string{s.initial}
	if q.Has("scope") {
		a.scopes = strings.Split(q.Get("scope"), " ")
	}
	return s.locked(func(now int64) reply {
		c, ok := s.client(a.clientID)
		// Do not navigate to a self-registered listener on a failed request.
		if !ok || !slices.Contains(c.Redirects, a.redirect) {
			return badRequest()
		}
		if !subset(a.scopes, s.allowed(c)) || !subset(a.scopes, s.enabled) {
			return failure(400, "invalid_scope")
		}
		if len(s.pending) >= maxPending {
			return failure(429, "temporarily_unavailable")
		}
		a.expiresAt = c.deadline(now + consentLifetime)
		a.epoch = s.epoch
		id := randomID()
		s.pending[digest(id)] = a
		key := "consent"
		if s.admin != nil {
			key = "admin_consent"
		}
		return reply{status: 302, location: "/connect?" + key + "=" + id}
	})
}

// Only the authenticated decision returns a callback. Registered URIs never
// contain a query or fragment. Encode state as a value, not as URL syntax.
func (a authorization) callback(issuer, code string) string {
	q := url.Values{"iss": {issuer}}
	if a.state != "" {
		q.Set("state", a.state)
	}
	if code == "" {
		q.Set("error", "access_denied")
	} else {
		q.Set("code", code)
	}
	return a.redirect + "?" + q.Encode()
}

func (s *Server) token(r *http.Request) reply {
	if hasCredentials(r.Header) || len(r.Header.Values("Authorization")) != 0 || !s.sameOrigin(r, false) {
		return badRequest()
	}
	b, ok := readBody(r, "application/x-www-form-urlencoded")
	if !ok {
		return badRequest()
	}
	v, ok := oauthParams(string(b))
	if !ok || !v.Has("grant_type") {
		return badRequest()
	}
	if v.Get("grant_type") == "refresh_token" {
		return s.refresh(r, v)
	}
	if v.Has("scope") || v.Has("refresh_token") {
		return badRequest()
	}
	if v.Get("grant_type") != "authorization_code" {
		return failure(400, "unsupported_grant_type")
	}
	if v.Get("resource") != s.resource {
		return failure(400, "invalid_target")
	}
	verifier := v.Get("code_verifier")
	if !v.Has("client_id") || !v.Has("code") || !v.Has("code_verifier") {
		return badRequest()
	}
	invalid := failure(400, "invalid_grant")
	if !validDigest(v.Get("code")) || len(verifier) < 43 || len(verifier) > 128 || !unreserved(verifier, "") {
		return invalid
	}
	hash, challenge := digest(v.Get("code")), digest(verifier)
	// Verify a matching PKCE exchange before a remote role lookup. Do not
	// block the state lock on a network call; the locked path rechecks the grant.
	var checked string
	if s.admin != nil {
		s.mu.Lock()
		for _, g := range s.db.Grants {
			if g.CodeHash == hash && g.ClientID == v.Get("client_id") && g.ExpiresAt > s.now().Unix() && subtle.ConstantTimeCompare([]byte(g.Challenge), []byte(challenge)) == 1 {
				checked = g.Subject
				break
			}
		}
		s.mu.Unlock()
		if checked == "" || !s.CheckRole(r.Context(), checked) {
			return invalid
		}
	}
	return s.locked(func(now int64) reply {
		for id, g := range s.db.Grants {
			if g.CodeHash != hash || (s.admin != nil && checked != g.Subject) {
				continue
			}
			// OAuth 2.1 omits redirect_uri from the token request. When
			// supplied by a 2.0 client it must match the original byte-for-byte.
			if g.ClientID != v.Get("client_id") || (v.Has("redirect_uri") && v.Get("redirect_uri") != g.Redirect) ||
				subtle.ConstantTimeCompare([]byte(g.Challenge), []byte(challenge)) != 1 {
				return invalid
			}
			if g.TokenHash != "" {
				// A verified replay also invalidates the token issued from it.
				delete(s.db.Grants, id)
				invalid.persist = true
				return invalid
			}
			c, ok := s.client(g.ClientID)
			if !ok {
				return invalid
			}
			g.ExpiresAt = c.deadline(now + s.policy.lifetime(g.Scopes))
			if s.admin != nil {
				g.IdleUntil = now + int64(s.policy.IdleMinutes)*60
			}
			family := ""
			if c.Refresh && s.canRefresh(s.policy) && g.ExpiresAt > now+s.accessLifetime() {
				family = randomID()
			}
			return s.issue(id, g, family, now)
		}
		return invalid
	})
}
