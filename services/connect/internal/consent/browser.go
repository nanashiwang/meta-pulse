package consent

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func validSubject(id string) bool {
	return id != "" && len(id) <= 256 && utf8.ValidString(id) && strings.TrimSpace(id) == id && strings.IndexFunc(id, unicode.IsControl) < 0
}

func (s *Server) browser(r *http.Request) reply {
	// Same-origin GETs may omit Origin. Cross-site fetches and all writes
	// without a matching Origin fail before the identity adapter runs.
	site := r.Header.Values("Sec-Fetch-Site")
	if !s.sameOrigin(r, r.Method == "POST") || (len(site) > 0 && (len(site) != 1 || site[0] != "same-origin")) {
		return failure(403, "access_denied")
	}
	session := bearer(r.Header)
	if session == "" || strings.HasPrefix(session, tokenPrefix) {
		return failure(401, "unauthorized")
	}
	// Neither an ambient browser cookie nor a user/role header is a login.
	auth := r.Clone(r.Context())
	auth.Header = http.Header{"Authorization": {"Bearer " + session}}
	auth.Body = http.NoBody
	auth.ContentLength = 0
	subject, err := s.identity(auth)
	if err != nil || !validSubject(subject) || (s.admin != nil && !s.CheckRole(r.Context(), subject)) {
		return failure(401, "unauthorized")
	}
	switch r.URL.Path {
	case s.base + "grants":
		return s.list(subject)
	case s.base + "revoke-all":
		var confirm bool
		if !jsonBody(r, map[string]any{"confirm": &confirm}) || !confirm {
			return badRequest()
		}
		return s.locked(func(_ int64) reply {
			for key, attempt := range s.pending {
				if attempt.subject == subject {
					delete(s.pending, key)
				}
			}
			for id, g := range s.db.Grants {
				if g.Subject == subject {
					delete(s.db.Grants, id)
				}
			}
			return reply{status: 200, persist: true, body: map[string]bool{"ok": true}}
		})
	case s.base + "revoke":
		var id string
		if !jsonBody(r, map[string]any{"id": &id}) || !validDigest(id) {
			return badRequest()
		}
		return s.revoke(subject, id)
	case s.base + "consent":
		if r.Method == "GET" {
			q, err := url.ParseQuery(r.URL.RawQuery)
			if err != nil || len(q) != 1 || len(q["id"]) != 1 || !validDigest(q.Get("id")) {
				return badRequest()
			}
			return s.preview(subject, digest(q.Get("id")))
		}
		var id string
		var allow *bool
		var chosen []string
		if !jsonBody(r, map[string]any{"id": &id, "allow": &allow, "scopes": &chosen}) || !validDigest(id) || allow == nil {
			return badRequest()
		}
		return s.decide(subject, digest(id), *allow, chosen)
	default:
		return badRequest()
	}
}

func (s *Server) preview(subject, key string) reply {
	return s.locked(func(_ int64) reply {
		a, found := s.pending[key]
		if !found || (a.subject != "" && a.subject != subject) {
			return failure(404, "not_found")
		}
		c, found := s.client(a.clientID)
		if !found {
			return failure(404, "not_found")
		}
		a.subject = subject
		s.pending[key] = a
		return ok(map[string]any{"client": c.label(a.clientID), "redirect_uri": a.redirect, "scopes": a.scopes, "session": s.previewSession(c, a.scopes)})
	})
}

func (s *Server) decide(subject, key string, allow bool, chosen []string) reply {
	return s.locked(func(now int64) reply {
		a, found := s.pending[key]
		if !found || a.subject != subject {
			return failure(404, "not_found")
		}
		if (allow || len(chosen) > 0) && !subset(chosen, a.scopes) {
			return failure(400, "invalid_scope")
		}
		if !allow {
			delete(s.pending, key)
			return ok(map[string]string{"redirect_uri": a.callback(s.issuer, "")})
		}
		c, found := s.client(a.clientID)
		if !found {
			return failure(404, "not_found")
		}
		// Re-consent replaces, never unions, scopes and invalidates any older
		// code or bearer for this application and user. Preserve its revoke ID.
		var id string
		count := 0
		for old, g := range s.db.Grants {
			if g.Subject == subject {
				count++
				if g.ClientID == a.clientID {
					id = old
					break
				}
			}
		}
		if id == "" {
			if s.admin != nil && count >= s.policy.MaxAdminApps {
				return failure(409, "application_limit")
			}
			if len(s.db.Grants) >= maxGrants {
				return unavailable()
			}
			id = randomID()
		}
		delete(s.pending, key)
		code := randomID()
		s.db.Grants[id] = grant{
			Subject: subject, ClientID: a.clientID, Registration: c.fingerprint(), Redirect: a.redirect,
			Scopes: chosen, Epoch: s.epoch, Challenge: a.challenge, CodeHash: digest(code), ExpiresAt: c.deadline(now + codeLifetime),
		}
		return reply{status: 200, persist: true, body: map[string]string{"redirect_uri": a.callback(s.issuer, code)}}
	})
}

type item struct {
	ID            string     `json:"id"`
	Client        string     `json:"client"`
	Scopes        []string   `json:"scopes"`
	ExpiresAt     time.Time  `json:"expires_at"`
	LastUsedAt    *time.Time `json:"last_used_at,omitempty"`
	Refresh       bool       `json:"refresh"`
	IdleExpiresAt *time.Time `json:"idle_expires_at,omitempty"`
}

func (s *Server) list(subject string) reply {
	return s.locked(func(_ int64) reply {
		items := make([]item, 0)
		for id, g := range s.db.Grants {
			if g.Subject != subject {
				continue
			}
			c, found := s.client(g.ClientID)
			if !found {
				continue
			}
			var last *time.Time
			if g.LastUsedAt > 0 {
				stamp := time.Unix(g.LastUsedAt, 0).UTC()
				last = &stamp
			}
			var idle *time.Time
			if g.IdleUntil > 0 && g.IdleUntil < g.ExpiresAt {
				stamp := time.Unix(g.IdleUntil, 0).UTC()
				idle = &stamp
			}
			items = append(items, item{ID: id, Refresh: g.RefreshHash != "", IdleExpiresAt: idle, Client: c.label(g.ClientID), Scopes: g.Scopes, ExpiresAt: time.Unix(g.ExpiresAt, 0).UTC(), LastUsedAt: last})
		}
		slices.SortFunc(items, func(a, b item) int {
			if a.Client != b.Client {
				return strings.Compare(a.Client, b.Client)
			}
			return strings.Compare(a.ID, b.ID)
		})
		return ok(map[string]any{"items": items})
	})
}

func (s *Server) revoke(subject, id string) reply {
	return s.locked(func(_ int64) reply {
		g, found := s.db.Grants[id]
		if !found || g.Subject != subject {
			return failure(404, "not_found")
		}
		delete(s.db.Grants, id)
		for key, a := range s.pending {
			if a.subject == subject && a.clientID == g.ClientID {
				delete(s.pending, key)
			}
		}
		return reply{status: 200, persist: true, body: map[string]bool{"ok": true}}
	})
}
