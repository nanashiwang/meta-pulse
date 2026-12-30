package consent

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
)

const (
	AdminPath    = "/mcp/admin"
	AdminRead    = "admin.read"
	AdminReport  = "admin.report"
	AdminRequest = "admin.request"
)

// NewAdmin reuses PKCE and consent validation, not member registrations, grants,
// storage or scope defaults. Only the forum's live administrator check is trusted.
func NewAdmin(origin, dir string, identity Identity, check func(context.Context, string) bool) (*Server, error) {
	if check == nil {
		return nil, errors.New("missing administrator guard")
	}
	return newServer(origin, dir, identity, false, check)
}

func (s *Server) universe() []string {
	if s.admin != nil {
		return s.enabled
	}
	// Existing registrations may include the temporarily disabled games scope.
	return scopes
}

// CheckRole consults the same live Answer projection for browser and MCP operations.
func (s *Server) CheckRole(ctx context.Context, id string) bool {
	if s.admin == nil || !validSubject(id) {
		return false
	}
	if s.admin(ctx, id) && ctx.Err() == nil {
		return true
	}
	// A failed role check ends that account's privileged sessions rather than
	// letting a subsequent promotion silently revive a previous delegation.
	s.locked(func(_ int64) reply {
		for k, a := range s.pending {
			if a.subject == id {
				delete(s.pending, k)
			}
		}
		changed := false
		for k, g := range s.db.Grants {
			if g.Subject == id {
				delete(s.db.Grants, k)
				changed = true
			}
		}
		return reply{persist: changed}
	})
	return false
}

// Proof stays in process, never in an audit record or a browser response.
func (s *Server) Proof(r *http.Request) string { return digest(bearer(r.Header)) }

// Current must be called again at invocation and when a browser confirms a
// pending action. A new grant for the same client is not the same authorization.
func (s *Server) Current(ctx context.Context, id, proof, scope string) bool {
	if s.admin == nil || !validDigest(proof) || !s.CheckRole(ctx, id) {
		return false
	}
	_, _, ok := s.Source(id, proof, scope)
	return ok
}

// Source identifies the exact still-current app to its human reviewer. Never
// rely on the self-asserted display name as evidence of authorization.
func (s *Server) Source(id, proof, scope string) (string, int64, bool) {
	if s.admin == nil || !validDigest(proof) {
		return "", 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		return "", 0, false
	}
	for _, g := range s.db.Grants {
		if g.Subject == id && g.TokenHash == proof && g.ExpiresAt > s.now().Unix() && (scope == "" || slices.Contains(g.Scopes, scope)) {
			c, ok := s.client(g.ClientID)
			if !ok {
				return "", 0, false
			}
			return c.label(g.ClientID), g.ExpiresAt, true
		}
	}
	return "", 0, false
}

// Application contains no account IDs, callback addresses, grants, credentials
// or client secrets. Ref is a compare-and-swap key for this exact authorization set.
type Application struct {
	Ref       string   `json:"ref"`
	Name      string   `json:"name"`
	Count     int      `json:"count"`
	Scopes    []string `json:"scopes"`
	ExpiresAt int64    `json:"expires_at"`
}

func (s *Server) applications(now int64) map[string]Application {
	sets := make(map[string][]string)
	apps := make(map[string]Application)
	for _, g := range s.db.Grants {
		if g.ExpiresAt <= now {
			continue
		}
		key := g.ClientID
		a := apps[key]
		a.Count++
		a.ExpiresAt = max(a.ExpiresAt, g.ExpiresAt)
		for _, v := range g.Scopes {
			if !slices.Contains(a.Scopes, v) {
				a.Scopes = append(a.Scopes, v)
			}
		}
		sets[key] = append(sets[key], g.CodeHash)
		apps[key] = a
	}
	for k, a := range apps {
		c, _ := s.client(k)
		a.Name = c.label(k)
		slices.Sort(a.Scopes)
		slices.Sort(sets[k])
		a.Ref = digest(k + "\x00" + strings.Join(sets[k], "."))
		apps[k] = a
	}
	return apps
}

// Applications is only wired to the gated admin console, never to a member route.
func (s *Server) Applications() ([]Application, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed || s.admin != nil {
		return nil, errStorage
	}
	byClient := s.applications(s.now().Unix())
	out := make([]Application, 0, len(byClient))
	for _, a := range byClient {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Application) int {
		if a.Name != b.Name {
			return strings.Compare(a.Name, b.Name)
		}
		return strings.Compare(a.Ref, b.Ref)
	})
	return out, nil
}

// Disconnect removes this application's outstanding grants and pending requests,
// not its registration or membership. A client may request fresh consent later.
func (s *Server) Disconnect(ref string) bool {
	if s.admin != nil || !validDigest(ref) {
		return false
	}
	return s.locked(func(now int64) reply {
		for key, a := range s.applications(now) {
			if a.Ref != ref {
				continue
			}
			for k, g := range s.db.Grants {
				if g.ClientID == key {
					delete(s.db.Grants, k)
				}
			}
			for k, p := range s.pending {
				if p.clientID == key {
					delete(s.pending, k)
				}
			}
			return reply{status: 200, persist: true}
		}
		return badRequest()
	}).status == 200
}

// IsAdminResource prevents an incorrectly wired member issuer from ever
// authorizing management calls, even when the user also holds a forum role.
func (s *Server) IsAdminResource(origin string) bool {
	return s != nil && s.admin != nil && s.resource == origin+AdminPath
}
