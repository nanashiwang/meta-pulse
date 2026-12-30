package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	sessionOrigin   = "https://sessions.example"
	sessionCallback = "http://127.0.0.1:49177/cb"
	sessionOwner    = "forum-owner"
	sessionOther    = "forum-other-admin"
	sessionMember   = "forum-member"
	sessionPanel    = "/connect/api/admin/"
)

type sessionIssuer struct {
	base, path, consentKey, issuer string
	browser, scope, tool           string
	accessSeconds                  int
}

var (
	memberSessions = sessionIssuer{
		base: "/connect/oauth/", path: "/mcp/member", consentKey: "consent", issuer: sessionOrigin,
		browser: sessionMember, scope: "profile.read", tool: "my_profile", accessSeconds: 1800,
	}
	adminSessions = sessionIssuer{
		base: "/connect/oauth/admin/", path: "/mcp/admin", consentKey: "admin_consent", issuer: sessionOrigin + "/connect/oauth/admin",
		browser: sessionOwner, scope: "admin.read admin.report admin.request", tool: "admin_overview", accessSeconds: 600,
	}
)

// Only Answer is synthetic. The real handler owns both issuers, the MCP
// transports, the management panel and a private, per-test data directory.
type sessionSite struct {
	*testing.T
	h       http.Handler
	stop    context.CancelFunc
	demoted atomic.Bool
}

func newSessionSite(t *testing.T) *sessionSite {
	t.Helper()
	f := &sessionSite{T: t}
	bridge := strings.Repeat("s", 40)
	answer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var subject string
		switch r.URL.Path {
		case "/answer/api/v1/metar/connect/identity":
			if r.Method != "GET" || r.Header.Get("X-Connect-Bridge") != "" {
				t.Error("unexpected identity request")
			}
			switch r.Header.Get("Authorization") {
			case "Bearer " + sessionOwner:
				subject = "101"
			case "Bearer " + sessionOther:
				subject = "102"
			case "Bearer " + sessionMember:
				subject = "103"
			default:
				t.Error("non-browser credential sent to Answer")
				w.WriteHeader(401)
				return
			}
		case "/answer/api/v1/metar/connect/read":
			var q struct{ Subject, View string }
			if r.Method != "POST" || r.Header.Get("Authorization") != "" ||
				r.Header.Get("X-Connect-Bridge") != bridge || json.NewDecoder(r.Body).Decode(&q) != nil {
				t.Error("incorrect projection request")
				w.WriteHeader(400)
				return
			}
			subject = q.Subject
			switch q.View {
			case "active", "profile":
				if subject != "103" {
					t.Error("member session changed subject")
				}
				fmt.Fprint(w, `{"data":{"active":true,"name":"Example"}}`)
				return
			case "admin_role":
			default:
				t.Error("unexpected Answer projection")
				w.WriteHeader(400)
				return
			}
		default:
			t.Error("unexpected upstream request")
			w.WriteHeader(404)
			return
		}
		admin := subject == "102" || (subject == "101" && !f.demoted.Load())
		fmt.Fprintf(w, `{"data":{"subject":%q,"admin":%t}}`, subject, admin)
	}))
	t.Cleanup(answer.Close)
	for _, key := range []string{
		"CONNECT_SUMMARY_KEY", "CONNECT_SUMMARY_URL", "CONNECT_SUMMARY_MODEL",
		"CONNECT_GAMES_PROVIDER", "CONNECT_GAMES_CERT_DIR", "CONNECT_BEHIND_GATEWAY",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("CONNECT_ORIGIN", sessionOrigin)
	t.Setenv("CONNECT_FORUM", answer.URL)
	t.Setenv("CONNECT_INTEL", answer.URL)
	t.Setenv("CONNECT_BRIDGE_KEY", bridge)
	t.Setenv("CONNECT_ADMIN_ENABLED", "true")
	t.Setenv("CONNECT_DATA_DIR", t.TempDir())
	f.start()
	return f
}

func (f *sessionSite) start() {
	f.Helper()
	if f.stop != nil {
		f.stop()
	}
	ctx, cancel := context.WithCancel(f.Context())
	f.stop = cancel
	f.Cleanup(cancel)
	h, err := handler(ctx)
	if err != nil {
		f.Fatal("could not start local Connect handler")
	}
	f.h = h
}

// nil is a GET, url.Values a token exchange, everything else a JSON POST.
// Never include query strings, callbacks, credentials or bodies in failures.
func (f *sessionSite) send(path, bearer string, body any, want int, out any) *httptest.ResponseRecorder {
	f.Helper()
	method, media, payload := "POST", "application/json", ""
	switch v := body.(type) {
	case nil:
		method, media = "GET", ""
	case url.Values:
		media, payload = "application/x-www-form-urlencoded", v.Encode()
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			f.Fatal("invalid test request")
		}
		payload = string(raw)
	}
	r := httptest.NewRequestWithContext(f.Context(), method, sessionOrigin+path, strings.NewReader(payload))
	r.Header.Set("Accept", "application/json, text/event-stream")
	if media != "" {
		r.Header.Set("Content-Type", media)
	}
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	// Give the browser, MCP transport and OAuth client separate loopback
	// addresses. Even negative panel tests must pass the same-origin check.
	switch {
	case strings.HasPrefix(path, "/mcp"):
		r.RemoteAddr = "127.0.0.1:5101"
	case bearer != "" || strings.HasPrefix(path, sessionPanel):
		r.RemoteAddr = "127.0.0.2:5102"
		r.Header.Set("Origin", sessionOrigin)
	default:
		r.RemoteAddr = "127.0.0.3:5103"
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != want {
		f.Fatalf("%s %s: got HTTP %d, want %d", method, r.URL.Path, w.Code, want)
	}
	if out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
		f.Fatalf("%s %s: invalid JSON response", method, r.URL.Path)
	}
	return w
}

// Keep the registration separate from the credentials: re-consenting the
// same client is a new delegation, whereas rotating a pair is not.
type sessionGrant struct {
	*sessionSite
	sessionIssuer
	clientID, access, refresh string
}

func (f *sessionSite) register(issuer sessionIssuer, grants ...string) sessionGrant {
	f.Helper()
	in := map[string]any{"client_name": "Session Test", "redirect_uris": []string{sessionCallback}, "token_endpoint_auth_method": "none"}
	if grants != nil {
		in["grant_types"] = grants
	} else {
		grants = []string{"authorization_code"}
	}
	var reg struct {
		ID     string   `json:"client_id"`
		Grants []string `json:"grant_types"`
	}
	f.send(issuer.base+"register", "", in, 201, &reg)
	if reg.ID == "" || !slices.Equal(reg.Grants, grants) {
		f.Fatal("registration changed the requested grant types")
	}
	g := sessionGrant{sessionSite: f, sessionIssuer: issuer, clientID: reg.ID}
	return g.authorize(slices.Contains(grants, "refresh_token"))
}

func (f *sessionSite) connect(issuer sessionIssuer) sessionGrant {
	f.Helper()
	return f.register(issuer, "authorization_code", "refresh_token")
}

func (g sessionGrant) authorize(renewable bool) sessionGrant {
	g.Helper()
	verifier := strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id": {g.clientID}, "response_type": {"code"}, "redirect_uri": {sessionCallback},
		"scope": {g.scope}, "resource": {sessionOrigin + g.path}, "state": {"fixture"},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	w := g.send(g.base+"authorize?"+q.Encode(), "", nil, 302, nil)
	handoff, err := url.Parse(w.Header().Get("Location"))
	if err != nil || handoff.Query().Get(g.consentKey) == "" {
		g.Fatal("wrong consent handoff")
	}
	id := handoff.Query().Get(g.consentKey)
	var preview struct{ Session struct{ Refresh bool } }
	g.send(g.base+"consent?id="+url.QueryEscape(id), g.browser, nil, 200, &preview)
	if preview.Session.Refresh != renewable {
		g.Fatal("consent preview disagrees with renewal policy")
	}
	var approved struct {
		Redirect string `json:"redirect_uri"`
	}
	g.send(g.base+"consent", g.browser, map[string]any{"id": id, "allow": true, "scopes": strings.Fields(g.scope)}, 200, &approved)
	callback, err := url.Parse(approved.Redirect)
	if err != nil || callback.Query().Get("iss") != g.issuer || callback.Query().Get("code") == "" || callback.Query().Get("state") != "fixture" {
		g.Fatal("incorrect consent callback or issuer")
	}
	return g.exchange(url.Values{
		"grant_type": {"authorization_code"}, "code": {callback.Query().Get("code")}, "code_verifier": {verifier},
	}, renewable)
}

func (g sessionGrant) exchange(form url.Values, renewable bool) sessionGrant {
	g.Helper()
	form.Set("client_id", g.clientID)
	form.Set("resource", sessionOrigin+g.path)
	var result struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Scope   string `json:"scope"`
	}
	g.send(g.base+"token", "", form, 200, &result)
	if result.Access == "" || result.Access == g.access || (result.Refresh != "") != renewable || (renewable && result.Refresh == g.refresh) {
		g.Fatal("incorrect access or refresh token issuance")
	}
	if result.Scope != g.scope || result.Expires <= 0 || result.Expires > g.accessSeconds {
		g.Fatal("unexpected access lifetime or scope")
	}
	g.access, g.refresh = result.Access, result.Refresh
	return g
}

func (g sessionGrant) call(name string, args any, want int) json.RawMessage {
	g.Helper()
	in := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}}
	var rpc struct {
		Error  json.RawMessage
		Result struct {
			IsError           bool
			StructuredContent struct{ Result json.RawMessage }
		}
	}
	g.send(g.path, g.access, in, want, &rpc)
	if want != 200 || rpc.Result.IsError || rpc.Error != nil {
		return nil
	}
	if rpc.Result.StructuredContent.Result == nil {
		g.Fatal("missing MCP tool result")
	}
	return rpc.Result.StructuredContent.Result
}

func (g sessionGrant) checkAccess(want int) {
	g.Helper()
	if g.call(g.tool, map[string]any{}, want) == nil && want == 200 {
		g.Fatalf("%s: authorized tool call failed", g.tool)
	}
}

func (g sessionGrant) rotate() sessionGrant {
	g.Helper()
	next := g.exchange(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {g.refresh}}, true)
	g.checkAccess(401)
	next.checkAccess(200)
	return next
}

func (g sessionGrant) rejectRefresh(client, path, reason string) {
	g.Helper()
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {g.refresh}, "client_id": {client}, "resource": {sessionOrigin + path}}
	var failure struct{ Error string }
	g.send(g.base+"token", "", form, 400, &failure)
	if failure.Error != reason {
		g.Fatalf("expected %s on renewal", reason)
	}
}

func (g sessionGrant) checkRevoked() {
	g.Helper()
	g.checkAccess(401)
	g.rejectRefresh(g.clientID, g.path, "invalid_grant")
}

type sessionListing struct {
	ID      string
	Refresh bool
	Expires time.Time `json:"expires_at"`
	Idle    time.Time `json:"idle_expires_at"`
}

func (g sessionGrant) onlyGrant() sessionListing {
	g.Helper()
	var list struct{ Items []sessionListing }
	w := g.send(g.base+"grants", g.browser, nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].ID == "" || !list.Items[0].Refresh {
		g.Fatal("expected a single renewable browser grant")
	}
	if strings.Contains(w.Body.String(), g.access) || strings.Contains(w.Body.String(), g.refresh) {
		g.Fatal("browser listing exposed credentials")
	}
	return list.Items[0]
}

// Bound the issuance time by the actual request, without sleeps or a fake clock.
func (g sessionGrant) checkTier(start, minutes int64) {
	g.Helper()
	end := time.Now().Unix()
	entry := g.onlyGrant()
	if entry.Expires.Unix() < start+minutes*60 || entry.Expires.Unix() > end+minutes*60 {
		g.Fatalf("expected a %d-minute session on %s", minutes, g.path)
	}
	if g.path == adminSessions.path && minutes > 30 && (entry.Idle.Unix() < start+30*60 || entry.Idle.Unix() > end+30*60) {
		g.Fatal("wrong administrator idle deadline")
	}
}

func TestSessionRotation(t *testing.T) {
	for _, issuer := range []sessionIssuer{memberSessions, adminSessions} {
		t.Run(strings.TrimPrefix(issuer.path, "/mcp/"), func(t *testing.T) {
			f := newSessionSite(t)
			start := time.Now().Unix()
			first := f.connect(issuer)
			minutes, otherPath := int64(1440), adminSessions.path
			if issuer == adminSessions {
				// The request scope is shorter than both read-only scopes.
				minutes, otherPath = 120, memberSessions.path
			}
			first.checkTier(start, minutes)
			first.checkAccess(200)
			other := f.connect(issuer)
			first.rejectRefresh(other.clientID, first.path, "invalid_grant")
			first.rejectRefresh(first.clientID, otherPath, "invalid_target")
			latest := first.rotate().rotate()
			f.send(otherPath, latest.access, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, 401, nil)
			// An older generation ends this entire family, not other apps.
			first.rejectRefresh(first.clientID, first.path, "invalid_grant")
			latest.checkRevoked()
			other.rotate()
			f.register(issuer).checkAccess(200)
			f.register(issuer, "authorization_code").checkAccess(200)
		})
	}
}

func TestSessionRestart(t *testing.T) {
	f := newSessionSite(t)
	member := f.connect(memberSessions).rotate()
	admin := f.connect(adminSessions).rotate()
	f.start()
	member.checkAccess(200)
	member.rotate()
	admin.checkRevoked()
}

type sessionChange struct {
	ID, Action, Target string
	Until              int64
	External           bool
	Security           map[string]any
}

type sessionDashboard struct {
	Security map[string]any
	Pending  []sessionChange
}

func (f *sessionSite) dashboard(browser string) sessionDashboard {
	f.Helper()
	var d sessionDashboard
	f.send(sessionPanel+"dashboard", browser, nil, 200, &d)
	return d
}

func (f *sessionSite) decide(actor, id string, allow bool, want int) {
	f.Helper()
	f.send(sessionPanel+"decide", actor, map[string]any{"id": id, "allow": allow}, want, nil)
}

func TestSessionAdminReview(t *testing.T) {
	for _, action := range []string{"confirm", "revoke", "reauthorize", "demote", "demote_at_refresh", "reuse"} {
		t.Run(action, func(t *testing.T) {
			f := newSessionSite(t)
			original := f.connect(adminSessions)
			start := time.Now().Unix()
			result := original.call("admin_request_tool_change", map[string]any{"action": "pause", "target": "list_creator"}, 200)
			end := time.Now().Unix()
			pending := f.dashboard(sessionOwner).Pending
			if len(pending) != 1 || !pending[0].External || pending[0].ID == "" || pending[0].Action != "pause" || pending[0].Target != "list_creator" {
				t.Fatal("expected a pending external tool change")
			}
			change := pending[0]
			if !strings.Contains(string(result), "awaiting_forum_confirmation") || strings.Contains(string(result), change.ID) {
				t.Fatal("missing or unsafe review handoff")
			}
			current := original.rotate()
			pending = f.dashboard(sessionOwner).Pending
			if len(pending) != 1 || pending[0].ID != change.ID || pending[0].Until != change.Until ||
				change.Until < start+300 || change.Until > end+300 {
				t.Fatal("rotation dropped or extended the five-minute review")
			}
			switch action {
			case "confirm":
				f.decide(current.access, change.ID, true, 403)
				f.decide(sessionOther, change.ID, true, 409)
				f.decide(sessionOwner, change.ID, true, 200)
			case "revoke":
				f.send(current.base+"revoke", sessionOwner, map[string]string{"id": current.onlyGrant().ID}, 200, nil)
			case "reauthorize":
				current.authorize(true).checkAccess(200)
			case "demote":
				f.demoted.Store(true)
				f.decide(sessionOwner, change.ID, true, 403)
				f.demoted.Store(false)
			case "demote_at_refresh":
				f.demoted.Store(true)
				current.rejectRefresh(current.clientID, current.path, "invalid_grant")
				f.demoted.Store(false)
			case "reuse":
				original.rejectRefresh(original.clientID, original.path, "invalid_grant")
			}
			// A completed or invalidated change can never be approved again.
			f.decide(sessionOwner, change.ID, true, 409)
			if action != "confirm" {
				current.checkRevoked()
			}
			tools := f.send("/mcp", "", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, 200, nil)
			visible := strings.Contains(tools.Body.String(), `"name":"list_creator"`)
			if !strings.Contains(tools.Body.String(), `"name":"list_latest"`) || visible != (action != "confirm") {
				t.Fatal("public tools do not reflect the review outcome")
			}
		})
	}
}

// Compare the complete JSON object, including explicit zero and false values.
func sessionDefaults() map[string]any {
	return map[string]any{
		"revision": 0.0, "member_minutes": 1440.0, "read_minutes": 1440.0, "report_minutes": 1440.0,
		"request_minutes": 120.0, "idle_minutes": 30.0, "max_admin_apps": 5.0, "auto_refresh": true,
	}
}

func sessionProposal(policy map[string]any) map[string]any {
	in := maps.Clone(policy)
	in["action"] = "security"
	return in
}

func TestSessionPolicyForumOnly(t *testing.T) {
	f := newSessionSite(t)
	admin := f.connect(adminSessions)
	policy := sessionDefaults()
	policy["idle_minutes"] = 15.0
	in := sessionProposal(policy)
	// Even an admin.request grant cannot see or submit the policy through MCP.
	listing := f.send(admin.path, admin.access, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, 200, nil).Body.String()
	overview := admin.call("admin_overview", map[string]any{}, 200)
	if !strings.Contains(listing, "admin_request_tool_change") || overview == nil {
		t.Fatal("missing external management tools")
	}
	for _, field := range []string{"session_policy", "auto_refresh", `"security"`} {
		if strings.Contains(listing, field) || strings.Contains(string(overview), field) {
			t.Fatal("security policy exposed to external management tools")
		}
	}
	if admin.call("admin_request_tool_change", in, 200) != nil {
		t.Fatal("management tool accepted a security proposal")
	}
	for _, actor := range []string{sessionMember, admin.access} {
		f.send(sessionPanel+"dashboard", actor, nil, 403, nil)
		f.send(sessionPanel+"propose", actor, in, 403, nil)
	}
	if d := f.dashboard(sessionOwner); len(d.Pending) != 0 || !maps.Equal(d.Security, sessionDefaults()) {
		t.Fatal("unauthorized request reached the policy or review queue")
	}
	f.send(sessionPanel+"propose", sessionOwner, in, 200, nil)
	pending := f.dashboard(sessionOwner).Pending
	if len(pending) != 1 || len(f.dashboard(sessionOther).Pending) != 0 {
		t.Fatal("security proposal is not private to its author")
	}
	id := pending[0].ID
	f.decide(admin.access, id, true, 403)
	f.decide(sessionMember, id, true, 403)
	f.decide(sessionOther, id, true, 409)
	f.decide(sessionOwner, id, false, 200)
	f.decide(sessionOwner, id, true, 409)
	if d := f.dashboard(sessionOwner); len(d.Pending) != 0 || !maps.Equal(d.Security, sessionDefaults()) {
		t.Fatal("denied policy change took effect")
	}
	admin.rotate()
}

func TestSessionPolicyInvalidation(t *testing.T) {
	for _, tc := range []struct {
		field string
		value any
	}{
		{"member_minutes", 480.0},
		{"request_minutes", 30.0},
		{"auto_refresh", false},
	} {
		t.Run(tc.field, func(t *testing.T) {
			f := newSessionSite(t)
			member := f.connect(memberSessions)
			// Even a request-only policy edit must end read-only admin grants.
			readOnly := adminSessions
			readOnly.scope = "admin.read"
			start := time.Now().Unix()
			admin := f.connect(readOnly)
			admin.checkTier(start, 1440)
			next := sessionDefaults()
			next[tc.field] = tc.value
			proposal := sessionProposal(next)
			f.send(sessionPanel+"propose", sessionOwner, proposal, 200, nil)
			d := f.dashboard(sessionOwner)
			if !maps.Equal(d.Security, sessionDefaults()) || len(d.Pending) != 1 {
				t.Fatal("proposal must leave current settings intact until confirmation")
			}
			c := d.Pending[0]
			if c.ID == "" || c.External || c.Action != "security" || c.Target != "session_policy" || !maps.Equal(c.Security, next) {
				t.Fatal("incorrect security review payload")
			}
			member.checkAccess(200)
			admin.checkAccess(200)
			f.decide(sessionOwner, c.ID, true, 200)
			// Check old grants before any page reload or new authorization.
			switch tc.field {
			case "member_minutes":
				member.checkRevoked()
				admin.checkAccess(200)
				admin.rotate()
				start = time.Now().Unix()
				member.authorize(true).checkTier(start, 480)
			case "request_minutes":
				admin.checkRevoked()
				member.checkAccess(200)
				member.rotate()
				admin.scope = adminSessions.scope
				start = time.Now().Unix()
				admin.authorize(true).checkTier(start, 30)
			case "auto_refresh":
				member.checkRevoked()
				admin.checkRevoked()
				member.authorize(false).checkAccess(200)
				admin.authorize(false).checkAccess(200)
			}
			next["revision"] = 1.0
			if after := f.dashboard(sessionOwner); len(after.Pending) != 0 || !maps.Equal(after.Security, next) {
				t.Fatal("policy confirmation did not advance exactly one revision")
			}
			f.send(sessionPanel+"propose", sessionOwner, proposal, 409, nil)
			f.decide(sessionOwner, c.ID, true, 409)
			f.start()
			if !maps.Equal(f.dashboard(sessionOwner).Security, next) {
				t.Fatal("confirmed session policy did not survive restart")
			}
		})
	}
}
