package consent

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// SecurityPolicy controls the *session* limit. Short bearer lifetimes, review,
// replay revocation and role verification cannot be relaxed by this policy.
type SecurityPolicy struct {
	Revision       uint64 `json:"revision"`
	MemberMinutes  int    `json:"member_minutes"`
	ReadMinutes    int    `json:"read_minutes"`
	ReportMinutes  int    `json:"report_minutes"`
	RequestMinutes int    `json:"request_minutes"`
	IdleMinutes    int    `json:"idle_minutes"`
	MaxAdminApps   int    `json:"max_admin_apps"`
	AutoRefresh    bool   `json:"auto_refresh"`
}

func DefaultSecurityPolicy() SecurityPolicy {
	return SecurityPolicy{MemberMinutes: 1440, ReadMinutes: 1440, ReportMinutes: 1440, RequestMinutes: 120, IdleMinutes: 30, MaxAdminApps: 5, AutoRefresh: true}
}

func (p SecurityPolicy) Valid() bool {
	regular := []int{30, 120, 480, 1440}
	readonly := []int{30, 120, 480, 1440, 10080}
	return slices.Contains(regular, p.MemberMinutes) && slices.Contains(regular, p.RequestMinutes) &&
		slices.Contains(readonly, p.ReadMinutes) && slices.Contains(readonly, p.ReportMinutes) &&
		slices.Contains([]int{15, 30, 60}, p.IdleMinutes) && p.MaxAdminApps >= 1 && p.MaxAdminApps <= 10
}

// Scopes not requested by the app are never advertised on its consent screen.
func (p SecurityPolicy) minutes(scope string) int {
	switch scope {
	case AdminRead:
		return p.ReadMinutes
	case AdminReport:
		return p.ReportMinutes
	case AdminRequest:
		return p.RequestMinutes
	default:
		return p.MemberMinutes
	}
}

func (p SecurityPolicy) lifetime(scopes []string) int64 {
	limit := p.minutes(scopes[0])
	for _, sc := range scopes[1:] {
		limit = min(limit, p.minutes(sc))
	}
	return int64(limit) * 60
}

// ConfigureSessions is called before serving any requests, including when the
// administrator UI is disabled. Each resource has an independent revocation
// epoch. The callback only reads the policy snapshot; it must not call back
// into either consent store. Never contact the identity bridge under s.mu.
func (s *Server) ConfigureSessions(source func(bool) (SecurityPolicy, uint64), active func(context.Context, string) bool) error {
	if source == nil || (s.admin == nil && active == nil) {
		return errStorage
	}
	s.source, s.active = source, active
	if s.locked(func(_ int64) reply { return ok(nil) }).status != 200 {
		return errStorage
	}
	return nil
}

func (s *Server) settings() (SecurityPolicy, uint64) {
	if s.source == nil {
		return DefaultSecurityPolicy(), 0
	}
	return s.source(s.admin != nil)
}

func (s *Server) accessLifetime() int64 {
	if s.admin != nil {
		return 600
	}
	return tokenLifetime
}

func (s *Server) canRefresh(p SecurityPolicy) bool {
	return p.AutoRefresh && (s.admin != nil || s.active != nil)
}

func (s *Server) previewSession(c client, scopes []string) map[string]any {
	limits := make(map[string]int, len(scopes))
	longest := 0
	for _, scope := range scopes {
		limits[scope] = s.policy.minutes(scope)
		longest = max(longest, limits[scope])
	}
	now := s.now().Unix()
	renewable := c.Refresh && s.canRefresh(s.policy) && c.deadline(now+int64(longest)*60) > now+s.accessLifetime()
	idle := 0
	if s.admin != nil {
		idle = s.policy.IdleMinutes
	}
	return map[string]any{"refresh": renewable, "access_minutes": s.accessLifetime() / 60, "idle_minutes": idle, "scope_minutes": limits}
}

func (g grant) deadline() int64 {
	if g.IdleUntil != 0 {
		return min(g.ExpiresAt, g.IdleUntil)
	}
	return g.ExpiresAt
}

func (g grant) validAccess(now int64, epoch uint64) bool {
	// Unextended legacy/code-only grants have only a single deadline.
	return g.Epoch == epoch && g.TokenHash != "" && g.deadline() > now && (g.AccessUntil == 0 || g.AccessUntil > now)
}

func (g grant) validSessionState(c client) bool {
	// Only member sessions can be reloaded.
	if g.IdleUntil != 0 {
		return false
	}
	if g.RefreshHash == "" {
		return g.FamilyHash == "" && g.AccessUntil == 0
	}
	return c.Refresh && g.TokenHash != "" && validDigest(g.FamilyHash) && validDigest(g.RefreshHash) && g.AccessUntil > 0 && g.AccessUntil <= g.ExpiresAt
}

const refreshPrefix = tokenPrefix + "refresh_"

// A confidential, unguessable family selector and a single-use random value.
// Neither part is persisted. The selector alone cannot authorize a request;
// reuse of any prior value within this family revokes even the latest pair.
// Constant storage per grant, independent of renewal count and frequency.
func (s *Server) issue(id string, g grant, family string, now int64) reply {
	access := tokenPrefix + randomID()
	g.TokenHash = digest(access)
	until := min(g.deadline(), now+s.accessLifetime())
	body := map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": until - now, "scope": strings.Join(g.Scopes, " ")}
	if family != "" {
		refresh := refreshPrefix + family + "." + randomID()
		g.FamilyHash = digest(family)
		g.RefreshHash = digest(refresh)
		g.AccessUntil = until
		body["refresh_token"] = refresh
	} else {
		g.ExpiresAt = until
	}
	s.db.Grants[id] = g
	return reply{status: 200, persist: true, body: body}
}

func (s *Server) refresh(r *http.Request, v url.Values) reply {
	invalid := failure(400, "invalid_grant")
	if v.Get("client_id") == "" || !v.Has("refresh_token") || v.Has("code") || v.Has("code_verifier") || v.Has("redirect_uri") {
		return badRequest()
	}
	// Some OAuth token sources omit resource on renewals. This issuer can
	// only renew its own single, already-bound audience. Never re-target it.
	if v.Has("resource") && v.Get("resource") != s.resource {
		return failure(400, "invalid_target")
	}
	raw := v.Get("refresh_token")
	parts, found := strings.CutPrefix(raw, refreshPrefix)
	family, nonce, split := strings.Cut(parts, ".")
	if !found || !split || !validDigest(family) || !validDigest(nonce) {
		return invalid
	}
	selector, hash := digest(family), digest(raw)
	var id, subject string
	// Bind to a real grant before a remote lookup. Re-check everything under
	// the store lock after the lookup, including concurrent rotation/revocation.
	lookup := s.locked(func(_ int64) reply {
		for key, g := range s.db.Grants {
			if g.FamilyHash != selector || g.ClientID != v.Get("client_id") {
				continue
			}
			if g.RefreshHash != hash {
				delete(s.db.Grants, key)
				invalid.persist = true
				return invalid
			}
			if v.Has("scope") {
				requested := strings.Split(v.Get("scope"), " ")
				if len(requested) != len(g.Scopes) || !subset(requested, g.Scopes) {
					return failure(400, "invalid_scope")
				}
			}
			id, subject = key, g.Subject
			return ok(nil)
		}
		return invalid
	})
	if lookup.status != 200 {
		return lookup
	}
	active := false
	if s.admin != nil {
		active = s.CheckRole(r.Context(), subject)
	} else if s.active != nil {
		active = s.active(r.Context(), subject)
	}
	return s.locked(func(now int64) reply {
		g, ok := s.db.Grants[id]
		if !ok || g.FamilyHash != selector || g.Subject != subject || g.ClientID != v.Get("client_id") {
			return invalid
		}
		c, ok := s.client(g.ClientID)
		if !active || r.Context().Err() != nil || !ok || !c.Refresh || c.fingerprint() != g.Registration || !s.canRefresh(s.policy) || g.RefreshHash != hash {
			delete(s.db.Grants, id)
			invalid.persist = true
			return invalid
		}
		return s.issue(id, g, family, now)
	})
}
