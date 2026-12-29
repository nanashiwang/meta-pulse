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
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Exercise the built server, including the official SDK, on loopback only.
// These synthetic fixtures never use a real browser, account or model service.
func TestCommunityConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	answer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/answer/api/v1/search":
			if r.Header.Get("Authorization") != "" || r.URL.Query().Get("scope") != "solved" {
				t.Error("incorrect public search")
			}
			fmt.Fprint(w, `{"code":200,"data":{"count":1,"list":[{"object_type":"question","object":{"question_id":"123","id":"123","title":"Example tutorial","excerpt":"Confirmed","status":"available","accepted":true,"user_info":{"email":"omit-me"}}}]}}`)
		case "/answer/api/v1/metar/connect/identity":
			if r.Header.Get("Authorization") != "Bearer author" {
				w.WriteHeader(401)
				return
			}
			fmt.Fprint(w, `{"data":{"subject":"10000000000000001","admin":false}}`)
		case "/answer/api/v1/metar/connect/read":
			if r.Header.Get("Authorization") != "" || r.Header.Get("X-Connect-Bridge") == "" {
				t.Error("misrouted credentials")
			}
			fmt.Fprint(w, `{"data":{"active":true}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer answer.Close()
	s := httptest.NewUnstartedServer(nil)
	defer s.Close()
	site := "https://" + s.Listener.Addr().String()
	t.Setenv("CONNECT_ORIGIN", site)
	t.Setenv("CONNECT_FORUM", answer.URL)
	t.Setenv("CONNECT_INTEL", answer.URL)
	t.Setenv("CONNECT_BRIDGE_KEY", strings.Repeat("f", 40))
	t.Setenv("CONNECT_GAMES_PROVIDER", "")
	t.Setenv("CONNECT_GAMES_CERT_DIR", "")
	t.Setenv("CONNECT_DATA_DIR", t.TempDir())
	for _, key := range []string{"CONNECT_SUMMARY_URL", "CONNECT_SUMMARY_MODEL", "CONNECT_SUMMARY_KEY"} {
		t.Setenv(key, "")
	}
	h, err := handler(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s.Config.Handler = h
	s.StartTLS()
	client := mcp.NewClient(&mcp.Implementation{Name: "integration", Version: "1"}, nil)
	conn, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: site + "/mcp", HTTPClient: s.Client(), DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	listing, err := conn.ListTools(ctx, nil)
	if err != nil || len(listing.Tools) != 20 {
		t.Fatal("missing official tools", err)
	}
	for _, desc := range listing.Tools {
		if strings.HasPrefix(desc.Name, "my_") || desc.Name == "prepare_draft" {
			t.Fatal("private tool advertised on public transport")
		}
	}
	got, err := conn.CallTool(ctx, &mcp.CallToolParams{Name: "search_solved", Arguments: map[string]any{"q": "example"}})
	if err != nil || got.IsError {
		t.Fatal("public search failed", err)
	}
	data, _ := json.Marshal(got)
	if !strings.Contains(string(data), site+"/questions/123") || strings.Contains(string(data), "omit-me") {
		t.Fatal("citation or privacy mismatch")
	}
	// Register a loopback client, obtain the user's explicit decision in the
	// web UI and check the bearer on the member resource before/after revocation.
	send := func(method, path, mime, body, auth string, status int) (map[string]any, string) {
		t.Helper()
		r := httptest.NewRequest(method, site+path, strings.NewReader(body))
		if mime != "" {
			r.Header.Set("Content-Type", mime)
		}
		if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		if auth == "author" {
			r.Header.Set("Origin", site)
		}
		r.Header.Set("Accept", "application/json, text/event-stream")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: status %d, wanted %d", r.URL.Path, w.Code, status)
		}
		var result map[string]any
		if w.Body.Len() != 0 && json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal("invalid result")
		}
		return result, w.Header().Get("Location")
	}
	const jsonType = "application/json"
	const callback = "http://127.0.0.1:51111/cb"
	const oauth = "/connect/oauth/"
	status, _ := send("GET", "/connect/api/status", "", "", "", 200)
	if len(status["tools"].([]any)) != 30 || status["summarize"] != false || status["member"] != true {
		t.Fatal("wrong inventory")
	}
	send("GET", "/connect/api/briefing", "", "", "author", 403)
	send("POST", "/connect/api/tool", jsonType, `{"name":"daily_briefing"}`, "author", 404)
	restricted, _ := send("POST", "/mcp/library/creator/alice", jsonType, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, "", 200)
	entries := restricted["result"].(map[string]any)["tools"].([]any)
	if len(entries) != 2 {
		t.Fatal("creator resource leaked other tools")
	}
	for _, row := range entries {
		name := row.(map[string]any)["name"]
		if name != "read_article" && name != "browse_library" {
			t.Fatal("unknown creator tool")
		}
	}
	send("POST", "/mcp/library/column/invalid", jsonType, "{}", "", 404)
	send("POST", "/mcp/library/creator/alice", jsonType, "{}", "author", 400)
	reg, _ := send("POST", oauth+"register", jsonType, `{"client_name":"Test","redirect_uris":["`+callback+`"],"token_endpoint_auth_method":"none","scope":"draft.write"}`, "", 201)
	verifier := strings.Repeat("c", 50)
	hash := sha256.Sum256([]byte(verifier))
	params := url.Values{"client_id": {reg["client_id"].(string)}, "response_type": {"code"}, "resource": {site + "/mcp/member"}, "scope": {"draft.write"}, "redirect_uri": {callback}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])}, "state": {"fixture"}}
	_, location := send("GET", oauth+"authorize?"+params.Encode(), "", "", "", 302)
	handoff, _ := url.Parse(location)
	id := handoff.Query().Get("consent")
	send("GET", oauth+"consent?id="+id, "", "", "author", 200)
	reply, _ := send("POST", oauth+"consent", jsonType, `{"id":"`+id+`","allow":true,"scopes":["draft.write"]}`, "author", 200)
	target, _ := url.Parse(reply["redirect_uri"].(string))
	form := url.Values{"client_id": params["client_id"], "grant_type": {"authorization_code"}, "resource": params["resource"], "code_verifier": {verifier}, "code": {target.Query().Get("code")}}
	grant, _ := send("POST", oauth+"token", "application/x-www-form-urlencoded", form.Encode(), "", 200)
	raw := grant["access_token"].(string)
	const request = `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"prepare_draft","arguments":{"kind":"question","title":"Review me","body":"Draft text"}}}`
	receipt, _ := send("POST", "/mcp/member", jsonType, request, raw, 200)
	if receipt["result"] == nil {
		t.Fatal("no handoff")
	}
	drafts, _ := send("GET", "/connect/api/drafts", "", "", "author", 200)
	if len(drafts["items"].([]any)) != 1 {
		t.Fatal("author draft missing")
	}
	list, _ := send("GET", oauth+"grants", "", "", "author", 200)
	app := list["items"].([]any)[0].(map[string]any)
	send("POST", oauth+"revoke", jsonType, `{"id":"`+app["id"].(string)+`"}`, "author", 200)
	send("POST", "/mcp/member", jsonType, request, raw, 401)
}
