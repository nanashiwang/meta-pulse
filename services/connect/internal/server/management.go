package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/consent"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/market"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

// Management is wired explicitly. None of its definitions enter Web.Tools.
type Management struct {
	OAuth, Members *consent.Server
	Market         *market.Server
	Report         func(context.Context, string) (any, error)
}

type panel struct {
	*Management
	registry *registry
	policy   *policy
	mu       sync.Mutex
	pending  map[string]change
	now      func() time.Time
}

type change struct {
	ID             string                  `json:"id"`
	Action         string                  `json:"action"`
	Target         string                  `json:"target"`
	Label          string                  `json:"label"`
	Reason         string                  `json:"reason,omitempty"`
	Revision       int                     `json:"revision,omitempty"`
	PolicyRevision uint64                  `json:"policy_revision"`
	Until          int64                   `json:"until"`
	External       bool                    `json:"external"`
	Application    string                  `json:"application,omitempty"`
	Affected       int                     `json:"affected,omitempty"`
	Security       *consent.SecurityPolicy `json:"security,omitempty"`
	owner, proof   string
}

var errChange = errors.New("unavailable or expired change")

const managementHome = "/connect/api/admin/"

func registerManagement(mux *http.ServeMux, cfg Web, reg *registry, p *policy) error {
	a := cfg.Admin
	if !a.OAuth.IsAdminResource(cfg.Origin) || cfg.Identity == nil || a.Members == nil || a.Market == nil || a.Report == nil || p.file == "" {
		return errors.New("incomplete administrator configuration")
	}
	if cfg.Member != a.Members {
		return errors.New("different member consent store")
	}
	if err := a.OAuth.ConfigureSessions(p.sessionPolicy, nil); err != nil {
		return err
	}
	hub := &panel{Management: a, registry: reg, policy: p, now: time.Now, pending: map[string]change{}}
	if _, err := buildRegistry(hub.tools(""), true); err != nil {
		return err
	}
	a.OAuth.Register(mux)
	mux.HandleFunc(consent.AdminPath, func(w http.ResponseWriter, r *http.Request) {
		id, scopes, err := a.OAuth.Verify(r)
		if err != nil || id == "" {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+cfg.Origin+`/.well-known/oauth-protected-resource`+consent.AdminPath+`"`)
			reject(w, 401)
			return
		}
		admin, err := buildRegistry(hub.tools(a.OAuth.Proof(r)), true)
		if err != nil {
			reject(w, 503)
			return
		}
		stream(func(*http.Request) *mcp.Server { return admin.protocol(id, scopes) }).ServeHTTP(w, r)
	})
	for _, action := range []string{"dashboard", "propose", "decide"} {
		mux.HandleFunc(managementHome+action, func(w http.ResponseWriter, r *http.Request) {
			site := r.Header.Values("Sec-Fetch-Site")
			if len(site) > 0 && (len(site) != 1 || site[0] != "same-origin") || r.URL.RawQuery != "" || r.URL.ForceQuery ||
				len(r.Header.Values("Authorization")) != 1 || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || strings.HasPrefix(r.Header.Get("Authorization"), "Bearer mcp_") {
				reject(w, 403)
				return
			}
			if (action == "dashboard" && (r.Method != "GET" || r.ContentLength != 0)) || (action != "dashboard" && r.Method != "POST") {
				reject(w, 405)
				return
			}
			// Parse the bounded input before looking up the live account. A slow
			// body must not extend an authorization check past a role change.
			var in tool.Args
			if action != "dashboard" {
				var ok bool
				in, ok = controlInput(r)
				if !ok {
					reject(w, 400)
					return
				}
			}
			id, admin, err := cfg.Identity(r)
			if err != nil || id == "" || !a.OAuth.CheckRole(r.Context(), id) || !admin {
				reject(w, 403)
				return
			}
			if action == "dashboard" {
				d, err := hub.dashboard(id)
				if err != nil {
					reject(w, 503)
					return
				}
				respond(w, 200, d)
				return
			}
			if action == "propose" {
				c, err := hub.stage(id, "", in)
				if err != nil {
					reject(w, 409)
					return
				}
				respond(w, 200, c)
				return
			}
			ticket, _ := in["id"].(string)
			allow, ok := in["allow"].(bool)
			if len(in) != 2 || !ok || ticket == "" {
				reject(w, 400)
				return
			}
			if err := hub.decide(r.Context(), id, ticket, allow); err != nil {
				reject(w, 409)
				return
			}
			respond(w, 200, map[string]bool{"ok": true})
		})
	}
	return nil
}
func controlInput(r *http.Request) (tool.Args, bool) {
	if len(r.Header.Values("Content-Type")) != 1 || len(r.Header.Values("Content-Encoding")) != 0 {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2049))
	if err != nil || len(raw) > 2048 {
		return nil, false
	}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	fields := tool.Args{}
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil, false
	}
	for d.More() {
		k, err := d.Token()
		key, ok := k.(string)
		if !ok || err != nil || fields[key] != nil {
			return nil, false
		}
		var value any
		if d.Decode(&value) != nil || value == nil {
			return nil, false
		}
		if number, ok := value.(json.Number); ok {
			n, err := number.Int64()
			if err != nil || n < 0 || n > 1<<53-1 {
				return nil, false
			}
			value = float64(n)
		}
		fields[key] = value
	}
	end, err := d.Token()
	return fields, err == nil && end == json.Delim('}') && d.Decode(new(any)) == io.EOF
}

func (h *panel) prune(now int64) {
	for k, c := range h.pending {
		revoked := false
		if c.External {
			_, _, ok := h.OAuth.Source(c.owner, c.proof)
			revoked = !ok
		}
		if now >= c.Until || revoked {
			delete(h.pending, k)
		}
	}
}
func (h *panel) mine(id string) []change {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.prune(h.now().Unix())
	out := []change{}
	for _, c := range h.pending {
		if c.owner == id {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b change) int {
		if a.Until == b.Until {
			return strings.Compare(a.ID, b.ID)
		}
		if a.Until < b.Until {
			return -1
		}
		return 1
	})
	return out
}

// Reason choices are fixed. An external assistant cannot insert instructions
// or free text into a moderator's notice or the operator's audit log.
var reasons = map[string]string{"incomplete": "请补充说明、权限与使用条件后再提交。", "inaccurate": "请核对版本、功能说明与原帖的一致性。", "unsafe": "请核对工具权限与安全风险后再提交。"}

func (h *panel) stage(id, proof string, args tool.Args) (change, error) {
	var zero change
	action, _ := args["action"].(string)
	target, _ := args["target"].(string)
	if action == "security" {
		// Only an authenticated forum proposal can reach this branch. An
		// external grant cannot alter the conditions of its own delegation.
		if proof != "" {
			return zero, errChange
		}
		target = "session_policy"
	}
	if id == "" || target == "" {
		return zero, errChange
	}
	if proof != "" {
		ref, ok := h.OAuth.RequestGrant(id, proof)
		if !ok {
			return zero, errChange
		}
		proof = ref
	}
	c := change{owner: id, proof: proof, Action: action, Target: target, External: proof != ""}
	switch action {
	case "security":
		proposed, ok := securityInput(args)
		current := h.policy.security()
		if !ok || proposed.Revision != current.Revision || proposed == current {
			return zero, errChange
		}
		c.Label = "MCP 会话安全策略"
		c.Security = &proposed
	case "pause", "resume":
		state := h.policy.toolState()
		if len(args) != 2 || state.Paused[target] != (action == "resume") || !slices.ContainsFunc(h.registry.entries, func(e entry) bool { return e.Name == target }) {
			return zero, errChange
		}
		c.PolicyRevision = state.Revision
		c.Label = target
	case "disconnect":
		if len(args) != 2 {
			return zero, errChange
		}
		apps, err := h.Members.Applications()
		if err != nil {
			return zero, errChange
		}
		for _, app := range apps {
			if app.Ref == target {
				c.Label = app.Name
				c.Affected = app.Count
				break
			}
		}
	case "return", "unlist":
		code, _ := args["reason"].(string)
		revision, _ := args["revision"].(float64)
		if len(args) != 4 || reasons[code] == "" || revision < 1 || revision > 1_000_000 || revision != float64(int(revision)) {
			return zero, errChange
		}
		for _, r := range h.Market.Reviews(id) {
			if r.ID != target || r.Own || r.Revision != int(revision) {
				continue
			}
			if action == "return" && r.Pending {
				c.Label = r.Name + " · " + r.Version
			}
			if action == "unlist" && r.LiveVersion != "" {
				c.Label = r.LiveName + " · " + r.LiveVersion
			}
			c.Revision = r.Revision
			c.Reason = reasons[code]
			break
		}
	default:
		return zero, errChange
	}
	if c.Label == "" {
		return zero, errChange
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now().Unix()
	h.prune(now)
	count := 0
	for _, v := range h.pending {
		if v.owner == id {
			count++
			if v.Action == action && v.Target == target && v.Revision == c.Revision && v.PolicyRevision == c.PolicyRevision && v.Reason == c.Reason && v.proof == proof && (c.Security == nil || v.Security != nil && *v.Security == *c.Security) {
				return v, nil
			}
		}
	}
	if count >= 16 || len(h.pending) >= 128 {
		return zero, errChange
	}
	var b [24]byte
	rand.Read(b[:])
	c.ID = base64.RawURLEncoding.EncodeToString(b[:])
	c.Until = now + 300
	if c.External {
		label, expiry, ok := h.OAuth.Source(id, proof)
		if !ok || expiry <= now {
			return zero, errChange
		}
		c.Application = label
		c.Until = min(c.Until, expiry)
	}
	if err := h.policy.record(id, c, "pending"); err != nil {
		return zero, err
	}
	h.pending[c.ID] = c
	return c, nil
}
func (h *panel) decide(ctx context.Context, id, ticket string, allow bool) error {
	h.mu.Lock()
	h.prune(h.now().Unix())
	c, ok := h.pending[ticket]
	if ok && c.owner == id {
		delete(h.pending, ticket)
	}
	h.mu.Unlock()
	if !ok || c.owner != id {
		return errChange
	}
	if !allow {
		return h.policy.record(id, c, "denied")
	}
	valid := true
	if c.External {
		valid = h.OAuth.CheckRole(ctx, id)
		if valid {
			_, _, valid = h.OAuth.Source(id, c.proof)
		}
	}
	if !valid || h.now().Unix() >= c.Until || ctx.Err() != nil {
		_ = h.policy.record(id, c, "invalidated")
		return errChange
	}
	if c.Action == "pause" || c.Action == "resume" || c.Action == "security" {
		if err := h.policy.record(id, c, "applied"); err != nil {
			_ = h.policy.record(id, c, "conflict")
			return errChange
		}
		return nil
	}
	if err := h.policy.record(id, c, "executing"); err != nil {
		return err
	}
	applied := false
	switch c.Action {
	case "disconnect":
		applied = h.Members.Disconnect(c.Target)
	case "return", "unlist":
		applied = h.Market.Moderate(ctx, id, c.Target, c.Revision, c.Action, c.Reason)
	}
	if !applied {
		_ = h.policy.record(id, c, "conflict")
		return errChange
	}
	return h.policy.record(id, c, "applied")
}

// controlInput enforces unique keys and integral, exactly representable JSON
// numbers. Require a complete current revision, not a patch with zero defaults.
func securityInput(args tool.Args) (consent.SecurityPolicy, bool) {
	var p consent.SecurityPolicy
	refresh, hasFlag := args["auto_refresh"].(bool)
	revision, hasRevision := args["revision"].(float64)
	if len(args) != 9 || args["action"] != "security" || !hasFlag || !hasRevision || revision < 0 || revision >= 1<<53-1 || revision != float64(uint64(revision)) {
		return p, false
	}
	p.AutoRefresh = refresh
	p.Revision = uint64(revision)
	for key, dst := range map[string]*int{
		"member_minutes": &p.MemberMinutes, "read_minutes": &p.ReadMinutes, "report_minutes": &p.ReportMinutes,
		"request_minutes": &p.RequestMinutes, "idle_minutes": &p.IdleMinutes, "max_admin_apps": &p.MaxAdminApps,
	} {
		v, ok := args[key].(float64)
		if !ok || v < 1 || v > 10080 || v != float64(int(v)) {
			return p, false
		}
		*dst = int(v)
	}
	return p, p.Valid()
}
