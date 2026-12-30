package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Real Connect handler, synthetic Answer only. No browser role claim is trusted.
func TestAdministratorConnection(t *testing.T) {
	const origin = "https://admin-check.example"
	const browser = "forum-operator"
	const other = "another-operator"
	const user = "member"
	const auth = "/connect/oauth/admin/"
	const dashboard = "/connect/api/admin/dashboard"
	const endpoint = "/mcp/admin"
	const proposals = "/connect/api/admin/propose"
	const decisions = "/connect/api/admin/decide"
	const callback = "http://127.0.0.1:49901/cb"
	const jsonType = "application/json"
	const formType = "application/x-www-form-urlencoded"
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	var removed, unavailable atomic.Bool
	answer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", jsonType)
		if r.URL.Path == "/answer/api/v1/metar/connect/identity" {
			switch r.Header.Get("Authorization") {
			case "Bearer " + browser:
				fmt.Fprintf(w, `{"data":{"subject":"101","admin":%t}}`, !removed.Load())
			case "Bearer " + other:
				fmt.Fprint(w, `{"data":{"subject":"102","admin":true}}`)
			case "Bearer " + user:
				fmt.Fprint(w, `{"data":{"subject":"103","admin":false}}`)
			default:
				w.WriteHeader(401)
			}
			return
		}
		if r.URL.Path != "/answer/api/v1/metar/connect/read" || r.Header.Get("X-Connect-Bridge") == "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected adapter request")
			w.WriteHeader(400)
			return
		}
		var q struct{ Subject, View string }
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			t.Error("invalid projection")
			return
		}
		if q.View == "active" {
			fmt.Fprint(w, `{"data":{"active":true}}`)
			return
		}
		if unavailable.Load() || (q.Subject != "102" && (q.Subject != "101" || removed.Load())) {
			w.WriteHeader(403)
			return
		}
		switch q.View {
		case "admin_role":
			fmt.Fprintf(w, `{"data":{"subject":%q,"admin":true}}`, q.Subject)
		case "daily_briefing":
			today := time.Now().In(time.FixedZone("UTC+8", 8*3600))
			days := []any{}
			for n := -7; n <= -1; n++ {
				days = append(days, map[string]any{"date": today.AddDate(0, 0, n).Format(time.DateOnly), "observed": false, "registered": 2, "effective": 99, "authors": 4, "posts": 3, "answers": 3, "extra": "must-not-leak"})
			}
			json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"daily": days, "as_of": today.AddDate(0, 0, -1).Format(time.DateOnly), "first_full_day": "2020-01-01"}})
		default:
			t.Error("unexpected data view")
			w.WriteHeader(400)
		}
	}))
	defer answer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for _, k := range []string{"CONNECT_SUMMARY_KEY", "CONNECT_SUMMARY_URL", "CONNECT_SUMMARY_MODEL", "CONNECT_GAMES_PROVIDER", "CONNECT_GAMES_CERT_DIR"} {
		t.Setenv(k, "")
	}
	t.Setenv("CONNECT_ORIGIN", origin)
	t.Setenv("CONNECT_FORUM", answer.URL)
	t.Setenv("CONNECT_DATA_DIR", t.TempDir())
	t.Setenv("CONNECT_INTEL", answer.URL)
	t.Setenv("CONNECT_ADMIN_ENABLED", "true")
	t.Setenv("CONNECT_BRIDGE_KEY", "")
	if _, err := handler(ctx); err == nil {
		t.Fatal("admin without bridge")
	}
	t.Setenv("CONNECT_BRIDGE_KEY", strings.Repeat("b", 44))
	t.Setenv("CONNECT_ADMIN_ENABLED", "false")
	h, err := handler(ctx)
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path, body, bearer string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		// Model the browser, the CLI and the anonymous catalogue as separate
		// loopback clients, each under the normal per-client limiter.
		switch {
		case bearer == browser || bearer == other || bearer == user:
			r.RemoteAddr = "127.0.0.1:5101"
		case strings.HasPrefix(path, "/mcp/"):
			r.RemoteAddr = "127.0.0.2:5102"
		default:
			r.RemoteAddr = "127.0.0.3:5103"
		}
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("X-Admin", "true")
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		if method == "POST" {
			r.Header.Set("Content-Type", jsonType)
			if strings.HasSuffix(path, "/token") {
				r.Header.Set("Content-Type", formType)
			}
			if bearer == browser || bearer == other || bearer == user {
				r.Header.Set("Origin", origin)
			}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: expected %d got %d", r.URL.Path, want, w.Code)
		}
		return w
	}
	decode := func(w *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var v map[string]any
		if json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal("not JSON")
		}
		return v
	}
	send("POST", endpoint, list, browser, 404)
	send("GET", dashboard, "", browser, 404)
	t.Setenv("CONNECT_ADMIN_ENABLED", "true")
	h, err = handler(ctx)
	if err != nil {
		t.Fatal(err)
	}
	send("GET", dashboard, "", user, 403)
	send("GET", dashboard, "", "", 403)
	send("POST", proposals, `{"action":"pause","target":"list_latest"}`, user, 403)
	send("POST", endpoint, list, browser, 401)
	send("GET", auth+"grants", "", user, 401)
	if strings.Contains(send("GET", "/connect/api/status", "", "", 200).Body.String(), "admin_") {
		t.Fatal("management leaked to assistant")
	}
	send("POST", "/connect/api/tool", `{"name":"admin_overview"}`, browser, 404)
	issue := func(admin bool, scope string) string {
		t.Helper()
		base, path, key, actor := auth, endpoint, "admin_consent", browser
		if !admin {
			base, path, key, actor = "/connect/oauth/", "/mcp/member", "consent", user
		}
		reg := decode(send("POST", base+"register", `{"client_name":"Example","redirect_uris":["`+callback+`"]}`, "", 201))
		verifier := strings.Repeat("c", 50)
		sum := sha256.Sum256([]byte(verifier))
		audience := origin + path
		args := url.Values{"client_id": {reg["client_id"].(string)}, "response_type": {"code"}, "resource": {audience}, "scope": {scope}, "redirect_uri": {callback}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "state": {"fixture"}}
		handoff, _ := url.Parse(send("GET", base+"authorize?"+args.Encode(), "", "", 302).Header().Get("Location"))
		id := handoff.Query().Get(key)
		if admin {
			send("GET", base+"consent?id="+id, "", user, 401)
		}
		send("GET", base+"consent?id="+id, "", actor, 200)
		body, _ := json.Marshal(map[string]any{"id": id, "allow": true, "scopes": strings.Fields(scope)})
		approved := decode(send("POST", base+"consent", string(body), actor, 200))
		loc, _ := url.Parse(approved["redirect_uri"].(string))
		form := url.Values{"client_id": args["client_id"], "grant_type": {"authorization_code"}, "resource": {audience}, "code_verifier": {verifier}, "code": {loc.Query().Get("code")}}
		grant := decode(send("POST", base+"token", form.Encode(), "", 200))
		if admin && grant["expires_in"] != float64(600) {
			t.Fatal("admin lifetime")
		}
		return grant["access_token"].(string)
	}
	member := issue(false, "profile.read")
	send("POST", endpoint, list, member, 401)
	read := issue(true, "admin.read")
	send("GET", dashboard, "", read, 403)
	send("POST", "/mcp/member", list, read, 401)
	if strings.Contains(send("POST", "/mcp/member", list, member, 200).Body.String(), "admin_") {
		t.Fatal("admin in member list")
	}
	tools := func(grant string) []any {
		return decode(send("POST", endpoint, list, grant, 200))["result"].(map[string]any)["tools"].([]any)
	}
	if len(tools(read)) != 5 {
		t.Fatal("admin.read leaked additional tools")
	}
	full := issue(true, "admin.read admin.request admin.report")
	if len(tools(full)) != 9 {
		t.Fatal("admin tool inventory")
	}
	rpc := func(tok, name, args string) string {
		t.Helper()
		return send("POST", endpoint, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"`+name+`","arguments":`+args+`}}`, tok, 200).Body.String()
	}
	for _, name := range []string{"admin_overview", "admin_tool_usage", "admin_applications", "admin_market_queue", "admin_audit", "admin_forum_activity"} {
		raw := rpc(full, name, `{}`)
		if !strings.Contains(raw, "structuredContent") || strings.Contains(raw, "must-not-leak") || strings.Contains(raw, member) || strings.Contains(raw, callback) {
			t.Fatalf("bad management projection: %s", name)
		}
	}
	const change = `{"action":"pause","target":"list_creator"}`
	if !strings.Contains(rpc(read, "admin_request_tool_change", change), `"error"`) {
		t.Fatal("read grant may not submit changes")
	}
	if !strings.Contains(rpc(full, "admin_request_tool_change", `{"action":"pause","target":"list_creator","subject":"102"}`), `"isError":true`) {
		t.Fatal("untrusted subject accepted")
	}
	staged := rpc(full, "admin_request_tool_change", change)
	if !strings.Contains(staged, "awaiting_forum_confirmation") {
		t.Fatal("request not staged")
	}
	if !strings.Contains(send("POST", "/mcp", list, "", 200).Body.String(), `"name":"list_creator"`) {
		t.Fatal("tool changed before confirmation")
	}
	pending := func(who string) []any { return decode(send("GET", dashboard, "", who, 200))["pending"].([]any) }
	if len(pending(other)) != 0 || len(pending(browser)) != 1 {
		t.Fatal("operator isolation")
	}
	id := pending(browser)[0].(map[string]any)["id"].(string)
	if strings.Contains(staged, id) {
		t.Fatal("complete confirmation id leaked")
	}
	confirm := `{"id":"` + id + `","allow":true}`
	send("POST", decisions, confirm, full, 403)
	send("POST", decisions, confirm, other, 409)
	send("POST", decisions, confirm, user, 403)
	send("POST", decisions, `{"id":"`+id+`","allow":false,"allow":true}`, browser, 400)
	send("POST", decisions, confirm, browser, 200)
	send("POST", decisions, confirm, browser, 409)
	for _, item := range []struct{ path, auth, hide string }{{"/mcp", "", "list_creator"}, {"/mcp/member", member, "list_creator"}, {"/mcp/library/creator/alice", "", "browse_library"}} {
		if strings.Contains(send("POST", item.path, list, item.auth, 200).Body.String(), `"name":"`+item.hide+`"`) {
			t.Fatalf("paused tool in dependent registry: %s", item.path)
		}
	}
	send("POST", "/connect/api/tool", `{"name":"list_creator"}`, browser, 404)
	rpc(full, "admin_request_tool_change", `{"action":"resume","target":"list_creator"}`)
	id = pending(browser)[0].(map[string]any)["id"].(string)
	send("POST", auth+"revoke-all", `{"confirm":true}`, browser, 200)
	send("POST", decisions, `{"id":"`+id+`","allow":true}`, browser, 409)
	send("POST", endpoint, list, full, 401)
	send("POST", "/mcp/member", list, member, 200)
	full = issue(true, "admin.read")
	removed.Store(true)
	send("POST", endpoint, list, full, 401)
	send("GET", dashboard, "", browser, 403)
	removed.Store(false)
	send("POST", endpoint, list, full, 401)
	unavailable.Store(true)
	send("GET", dashboard, "", browser, 403)
	unavailable.Store(false)
	t.Setenv("CONNECT_ADMIN_ENABLED", "false")
	h, err = handler(ctx)
	if err != nil {
		t.Fatal(err)
	}
	send("POST", endpoint, list, full, 404)
	send("POST", "/connect/api/tool", `{"name":"list_creator"}`, browser, 404)
}
