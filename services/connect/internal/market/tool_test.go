package market

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnonymousSearchToolProjection(t *testing.T) {
	x := setup(t)
	def := x.s.Tool()
	if def.Name != "search_tool_market" || def.Scope != "" || def.Schema["additionalProperties"] != false {
		t.Fatal("invalid public schema")
	}
	search := func(query map[string]any) string {
		t.Helper()
		result, err := def.Run(context.Background(), moderator, query)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	for _, args := range []map[string]any{{"subject": owner}, {"kind": "unknown"}, {"kind": 0}, {"q": "https://not-a-source.test"}, {"q": " "}, {"q": strings.Repeat("z", 81)}, {"after": "-1"}, {"scope": "follow"}, {"admin": true}} {
		if _, err := def.Run(context.Background(), "", args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if x.calls.Load() != 0 {
		t.Fatal("unexpected network work")
	}
	x.want(owner, "submit", command(0, "1.0"), 200)
	excludes(t, search(nil), id)
	x.want(moderator, "decide", act(1, "approve", ""), 200)
	x.want(reader, "react", markAs("rating", 5), 200)
	c := command(2, "2.0")
	c.Entry.Name = "Secret pending revision"
	x.want(owner, "submit", c, 200)
	x.want(moderator, "decide", act(3, "return", "Private feedback"), 200)
	result := search(map[string]any{"q": "文献 search", "kind": "mcp"})
	contains(t, result, "Paper search", "Search titles by keyword", "1.0", site+"/questions/"+id)
	excludes(t, result, "alex", owner, moderator, reader, "Private feedback", "pending", "APP_KEY", "Added search", "private", "2.0", "permissions", "changes", "rating", "safety", "history")
	var out struct {
		Items []map[string]string `json:"items"`
	}
	if json.Unmarshal([]byte(result), &out) != nil || len(out.Items) != 1 || len(out.Items[0]) != 5 {
		t.Fatal("unexpected external fields")
	}
	for _, key := range []string{"name", "kind", "summary", "version", "url"} {
		if out.Items[0][key] == "" {
			t.Fatal(key)
		}
	}
	excludes(t, search(map[string]any{"q": "pending"}), id)
	excludes(t, search(map[string]any{"kind": "agent"}), id)
	p := original(id)
	p.Show = 2
	x.change(p)
	excludes(t, search(nil), id)
	p.Show = 1
	p.Author.ID = reader
	x.change(p)
	excludes(t, search(nil), id)
	x.intercept(func(w http.ResponseWriter, r *http.Request) bool { w.WriteHeader(503); return true })
	if _, err := def.Run(context.Background(), "", nil); err == nil {
		t.Fatal("stale results during outage")
	}
	x.want(owner, "decide", act(4, "unlist", ""), 200)
	excludes(t, search(nil), id)
}

func TestCursorAcrossKindsHiddenAndOlderPosts(t *testing.T) {
	x := setup(t)
	x.rows = nil
	for i := 0; i < sourceSize+1; i++ {
		x.rows = append(x.rows, original(fmt.Sprintf("1001000000000%04d", i)))
	}
	for n := 0; n < pageSize+2; n++ {
		c := command(0, "1.2")
		c.Entry.Kind = kinds[n%4]
		c.ID = x.rows[n].ID
		if n == 0 {
			c.ID = x.rows[sourceSize].ID
			c.SourcePage = 2
		}
		x.want(owner, "submit", c, 200)
		x.want(moderator, "decide", decision{ID: c.ID, Action: "approve", Revision: 1}, 200)
	}
	x.mu.Lock()
	x.rows[3].Show = 2
	x.mu.Unlock()
	contains(t, x.want(owner, "posts?username=alex&page=2", nil, 200), x.rows[sourceSize].ID)
	var out publicPage
	before := x.calls.Load()
	first := x.want("", "items", nil, 200)
	if got := x.calls.Load() - before; got != 2 {
		t.Fatalf("wanted one read per author page, got %d", got)
	}
	x.want("", "items?after="+x.rows[3].ID, nil, 409)
	if _, err := x.s.Tool().Run(context.Background(), "", map[string]any{"after": x.rows[3].ID}); err != errConflict {
		t.Fatal("hidden cursor accepted")
	}
	if json.Unmarshal([]byte(first), &out) != nil || len(out.Items) != pageSize || out.Next == "" {
		t.Fatal("missing cursor")
	}
	excludes(t, first, x.rows[3].ID)
	second := x.want("", "items?after="+out.Next, nil, 200)
	excludes(t, second, x.rows[3].ID, out.Next)
	var last publicPage
	if json.Unmarshal([]byte(second), &last) != nil || len(last.Items) != 1 || last.Next != "" {
		t.Fatal("wrong number of visible posts")
	}
	mcp, err := x.s.Tool().Run(context.Background(), "", map[string]any{"after": out.Next})
	raw, _ := json.Marshal(mcp)
	if err != nil || !strings.Contains(string(raw), last.Items[0].ID) {
		t.Fatal("MCP cursor did not match web")
	}
	for _, k := range kinds {
		contains(t, x.want("", "items?kind="+k, nil, 200), `"kind":"`+k+`"`)
	}
}

func TestRequestBoundaries(t *testing.T) {
	x := setup(t)
	x.want("", "admin", nil, 401)
	x.want("", "mine", nil, 401)
	x.want("", "items?scope=favorite", nil, 401)
	x.want("001", "mine", nil, 401)
	x.want("", "submit", command(0, "1.0"), 401)
	x.want(owner, "submit", nil, 405)
	for _, path := range []string{"items?kind=mcp&kind=agent", "mine?user_id=7", "admin?admin=true", "posts?username=https%3A%2F%2Fother.test&page=1", "items?scope=admin", "items?kind=unknown", "detail?id=bogus", "items?q=%zz"} {
		x.want(moderator, path, nil, 400)
	}
	for _, body := range []string{`{}`, `{"id":"4","id":"5"}`, `{"ID":"1"}`, `{"entry":{"name":"n","name":"m"}}`, `{"owner":"1"}`, `{} {}`, `{"revision":null}`, strings.Repeat("x", maxBody+1)} {
		x.want(owner, "submit", body, 400)
	}
	c := command(0, "1.0")
	c.Entry.Permissions = []string{"none", "network"}
	x.want(owner, "submit", c, 400)
	c.Entry.Permissions = []string{"root"}
	x.want(owner, "submit", c, 400)
	c = command(0, "1.0")
	c.Entry.Tags = []string{"AAA", "aaa"}
	x.want(owner, "submit", c, 400)
	c = command(0, "1.0")
	c.Entry.Summary = strings.Repeat("字", 241)
	x.want(owner, "submit", c, 400)
	c = command(0, "1.0")
	c.ID = "https://invalid.test"
	x.want(owner, "submit", c, 400)
	for _, unsafe := range []string{"https://external.test", "Bearer demo-only", "api_key: unsafe", "-----BEGIN PRIVATE KEY-----", "密码：样例", "sk-fixtureOnly", "ENV=abc", "secret: abc"} {
		c = command(0, "1.0")
		c.Entry.Config = unsafe
		excludes(t, x.want(owner, "submit", c, 422), unsafe)
	}
	if x.calls.Load() != 0 {
		t.Fatal("bad input reached Answer")
	}
	c = command(0, "1.0")
	c.Entry.Name = "mcp-server-filesystem"
	x.want(owner, "submit", c, 200)
	x.want(moderator, "decide", act(1, "return", "Token: unsafe"), 422)
	raw, err := os.ReadFile(x.s.store.file)
	if err != nil {
		t.Fatal(err)
	}
	excludes(t, string(raw), "unsafe", "external.test")
	for _, u := range []string{"", "ftp://forum", "https://forum/path", "https://user@forum", "https://forum?foo", "https://forum#bad", "https://forum:65536"} {
		if _, err := New(t.TempDir(), u, site, identity); err == nil {
			t.Fatal("accepted unsafe origin")
		}
	}
	if _, err := New(x.dir, x.forum.URL, site, nil); err == nil {
		t.Fatal("nil identity")
	}
	d := t.TempDir()
	if os.Symlink(x.s.store.dir, filepath.Join(d, "market")) == nil {
		if _, err := New(d, x.forum.URL, site, identity); err == nil {
			t.Fatal("symlinked storage")
		}
	}
}
