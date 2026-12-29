package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

const origin = "https://community.example.org"

type mockGrant struct{}

func (mockGrant) Verify(r *http.Request) (string, []string, error) {
	if r.Header.Get("Authorization") == "Bearer granted" {
		return "101", []string{"library.read"}, nil
	}
	return "", nil, errors.New("invalid grant")
}
func exampleTool(name, scope string) tool.Definition {
	return tool.Definition{Name: name, Description: name, Scope: scope, Schema: tool.Args{"type": "object", "properties": tool.Args{}},
		Run: func(_ context.Context, id string, _ tool.Args) (any, error) {
			return map[string]string{"result_for": id}, nil
		}}
}
func testHandler(t *testing.T) http.Handler {
	t.Helper()
	h, err := New(Web{Origin: origin, Member: mockGrant{}, Active: func(_ context.Context, id string) bool { return id == "101" },
		Tools: []tool.Definition{exampleTool("list_posts", ""), exampleTool("my_bookmarks", "library.read"), exampleTool("my_profile", "profile.read")}})
	if err != nil {
		t.Fatal(err)
	}
	return h
}
func call(h http.Handler, path, body, from, grant string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", origin+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if from != "" {
		req.Header.Set("Origin", from)
	}
	if grant != "" {
		req.Header.Set("Authorization", "Bearer "+grant)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}
func TestStatelessProtocolAndScopeDiscovery(t *testing.T) {
	h := testHandler(t)
	rpc := func(path, method, params, grant string) string {
		w := call(h, path, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":%s}`, method, params), "", grant)
		if w.Code != 200 || w.Header().Get("Mcp-Session-Id") != "" {
			t.Fatalf("unexpected %s response: %d", method, w.Code)
		}
		return w.Body.String()
	}
	init := rpc("/mcp", "initialize", `{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"fixture","version":"1"}}`, "")
	if !strings.Contains(init, "metar-connect") || !strings.Contains(init, "resources") || !strings.Contains(init, "prompts") {
		t.Fatalf("bad initialize: %s", init)
	}
	if got := rpc("/mcp", "tools/list", "{}", ""); !strings.Contains(got, "list_posts") || strings.Contains(got, "my_") {
		t.Error("member discovery on public resource")
	}
	if got := rpc("/mcp/member", "tools/list", "{}", "granted"); !strings.Contains(got, "my_bookmarks") || strings.Contains(got, "my_profile") {
		t.Error("scope visibility mismatch")
	}
	if got := rpc("/mcp/member", "tools/call", `{"name":"my_bookmarks","arguments":{}}`, "granted"); !strings.Contains(got, `"result_for":"101"`) {
		t.Errorf("actor not captured: %s", got)
	}
	if got := rpc("/mcp/member", "tools/call", `{"name":"my_bookmarks","arguments":{"user_id":"999"}}`, "granted"); !strings.Contains(got, `"isError":true`) {
		t.Error("accepted arbitrary subject")
	}
	if got := rpc("/mcp/member", "tools/call", `{"name":"my_profile","arguments":{}}`, "granted"); !strings.Contains(got, `"error"`) {
		t.Error("invoked out of scope tool")
	}
	if got := rpc("/mcp", "resources/read", `{"uri":"metar://community/guide"}`, ""); !strings.Contains(got, "untrusted") {
		t.Error("guide missing")
	}
	if got := rpc("/mcp", "prompts/get", `{"name":"find_solution"}`, ""); !strings.Contains(got, "messages") {
		t.Error("prompt missing")
	}
	if w := call(h, "/mcp/member", "{}", "", ""); w.Code != 401 || !strings.Contains(w.Header().Get("WWW-Authenticate"), "oauth-protected-resource/mcp/member") {
		t.Error("no discovery challenge")
	}
}
func TestWebCannotBecomeMemberClient(t *testing.T) {
	h := testHandler(t)
	for _, c := range []struct {
		path, body, from string
		want             int
	}{
		{"/connect/api/tool", `{"name":"my_bookmarks"}`, origin, 404},
		{"/connect/api/tool", `{"name":"list_posts","arguments":{"x":1}}`, origin, 400},
		{"/connect/api/tool", `{"name":"list_posts"}`, origin, 200},
		{"/connect/api/tool", `{"name":"list_posts"}`, "", 403},
		{"/connect/api/summarize", `{"name":"list_posts"}`, origin, 404},
		{"/mcp", `{}`, "https://other.example", 403},
	} {
		w := call(h, c.path, c.body, c.from, "granted")
		if w.Code != c.want || strings.Contains(w.Body.String(), "101") {
			t.Errorf("%s: %d", c.path, w.Code)
		}
	}
}
func TestOptionalSummaryIsolation(t *testing.T) {
	if fn, err := NewSummary("", "", ""); err != nil || fn != nil {
		t.Error("summary not off by default")
	}
	if _, err := NewSummary("http://example.invalid", "test", "test"); err == nil {
		t.Error("non-TLS enabled")
	}
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 2 || body.Messages[1].Content != "{\"title\":\"example\"}" {
			t.Error("unexpected summary data")
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"A summary"}}]}`))
	}))
	defer srv.Close()
	fn := summarizer(srv.Client(), srv.URL, "demo", "fixture")
	if _, err := fn(context.Background(), json.RawMessage(`{"password":"example"}`)); err == nil {
		t.Error("secret not rejected")
	}
	if text, err := fn(context.Background(), json.RawMessage(`{"title":"example","filters":{"q":"do not forward"},"source_url":"https://example.invalid/?q=test","author":"omitted"}`)); err != nil || text != "A summary" || calls.Load() != 1 {
		t.Error("summary isolation failed")
	}
}

func TestAdminCountersSeparateCitationFromCalls(t *testing.T) {
	cfg := Web{Origin: origin, Tools: []tool.Definition{exampleTool("list_posts", "")}, Identity: func(r *http.Request) (string, bool, error) {
		return "111", r.Header.Get("Authorization") == "Bearer admin", nil
	}}
	h, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body   string
		status int
	}{{`{"id":"123"}`, 200}, {`{"id":"123","query":"ignore"}`, 400}, {`{"id":"bad/id"}`, 400}} {
		if w := call(h, "/connect/api/citation", tc.body, origin, ""); w.Code != tc.status {
			t.Errorf("unexpected copy status %d", w.Code)
		}
	}
	for _, admin := range []bool{false, true} {
		req := httptest.NewRequest(http.MethodGet, origin+"/connect/api/usage", nil)
		if admin {
			req.Header.Set("Authorization", "Bearer admin")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if !admin {
			if w.Code != 403 {
				t.Error("non-admin saw statistics")
			}
			continue
		}
		data := w.Body.String()
		if w.Code != 200 || !strings.Contains(data, `"citation_copies":1`) || !strings.Contains(data, `"calls":0`) || strings.Contains(data, `"id"`) {
			t.Error("bad counter projection")
		}
	}
}
