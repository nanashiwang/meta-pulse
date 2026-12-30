package market

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	site      = "https://market.test"
	id        = "10010000000000108"
	owner     = "10020000000000991"
	moderator = "10020000000000992"
	reader    = "10020000000000993"
)

func identity(r *http.Request) (string, bool, error) {
	key := r.Header.Get("Authorization")
	if !strings.HasPrefix(key, "Test ") {
		return moderator, true, errors.New("no identity")
	}
	key = strings.TrimPrefix(key, "Test ")
	return key, key == moderator, nil
}

func original(key string) post {
	p := post{ID: key, Title: "Private-test original title", Operation: "asked", Status: 1, Show: 1}
	p.Author = &author{}
	p.Author.ID = owner
	p.Author.Username = "alex"
	p.Author.Status = "normal"
	return p
}

type fixture struct {
	t     *testing.T
	s     *Server
	mux   *http.ServeMux
	dir   string
	forum *httptest.Server
	rows  []post
	hook  func(http.ResponseWriter, *http.Request) bool
	mu    sync.Mutex
	calls atomic.Int32
}

func setup(t *testing.T) *fixture {
	x := &fixture{t: t, dir: t.TempDir(), rows: []post{original(id)}}
	x.forum = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		x.calls.Add(1)
		q := r.URL.Query()
		if r.Method != "GET" || r.URL.Path != "/answer/api/v1/question/page" || q.Get("order") != "newest" || q.Get("username") != "alex" || q.Get("page_size") != strconv.Itoa(sourceSize) || len(q) != 4 || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected forum request")
			w.WriteHeader(400)
			return
		}
		x.mu.Lock()
		hook := x.hook
		rows := append([]post{}, x.rows...)
		x.mu.Unlock()
		if hook != nil && hook(w, r) {
			return
		}
		page, _ := strconv.Atoi(q.Get("page"))
		from := min((page-1)*sourceSize, len(rows))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": postPage{Count: len(rows), List: rows[from:min(from+sourceSize, len(rows))]}})
	}))
	t.Cleanup(x.forum.Close)
	x.restart()
	return x
}
func (x *fixture) restart() {
	s, err := New(x.dir, x.forum.URL, site, identity)
	if err != nil {
		x.t.Fatal(err)
	}
	x.s = s
	x.mux = http.NewServeMux()
	s.Register(x.mux)
}
func (x *fixture) change(p post) { x.mu.Lock(); defer x.mu.Unlock(); x.rows = []post{p} }
func (x *fixture) intercept(fn func(http.ResponseWriter, *http.Request) bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.hook = fn
}
func (x *fixture) call(who, path, body string) (int, string) {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, site+prefix+path, strings.NewReader(body))
	r.Header.Set("Cookie", "test-session=fake")
	if who != "" {
		r.Header.Set("Authorization", "Test "+who)
	}
	r.Header.Set("Origin", site)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	x.mux.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}
func (x *fixture) want(who, path string, payload any, want int) string {
	x.t.Helper()
	body := ""
	if payload != nil {
		if str, ok := payload.(string); ok {
			body = str
		} else {
			b, err := json.Marshal(payload)
			if err != nil {
				x.t.Fatal(err)
			}
			body = string(b)
		}
	}
	code, result := x.call(who, path, body)
	if code != want {
		x.t.Fatalf("%s: want %d, got %d: %.160s", path, want, code, result)
	}
	return result
}
func command(rev int, version string) submission {
	return submission{ID: id, Username: "alex", SourcePage: 1, Revision: &rev, Entry: entry{Kind: "mcp", Name: "Paper search", Summary: "Search titles by keyword", Tags: []string{"Research", "文献"}, Version: version, Changes: "Added search " + version, Config: "Configure APP_KEY locally.\nRead the original post.", Permissions: []string{"network", "account"}, Safety: "Only selected titles are sent."}}
}
func act(rev int, action, note string) decision {
	return decision{ID: id, Revision: rev, Action: action, Note: note}
}
func markAs(action string, value int) reaction {
	return reaction{ID: id, Action: action, Value: &value}
}
func (x *fixture) publish() {
	x.t.Helper()
	x.want(owner, "submit", command(0, "1.0"), 200)
	x.want(moderator, "decide", act(1, "approve", ""), 200)
}
func contains(t *testing.T, s string, keys ...string) {
	t.Helper()
	for _, key := range keys {
		if !strings.Contains(s, key) {
			t.Fatalf("missing %q from %.400s", key, s)
		}
	}
}
func excludes(t *testing.T, s string, keys ...string) {
	t.Helper()
	for _, key := range keys {
		if strings.Contains(s, key) {
			t.Fatalf("leaked %q", key)
		}
	}
}

func TestModerationAndPublicSnapshot(t *testing.T) {
	x := setup(t)
	contains(t, x.want(owner, "posts?username=alex&page=1", nil, 200), id, "original title")
	excludes(t, x.want(reader, "posts?username=alex&page=1", nil, 200), id)
	x.want(reader, "submit", command(0, "1.0"), 424)
	cmd := command(0, "1.0")
	cmd.ID = "D1m3" // optional Answer short ID for 10010000000000108
	contains(t, x.want(owner, "submit", cmd, 200), id)
	x.want(owner, "submit", command(0, "1.0"), 409)
	x.want(owner, "submit", command(1, "1.1"), 409)
	x.want(owner, "decide", act(1, "approve", ""), 403)
	x.want(reader, "decide", act(1, "approve", ""), 404)
	x.want(reader, "mine?id="+id, nil, 404)
	x.want(owner, "admin", nil, 403)
	contains(t, x.want(moderator, "admin?status=pending", nil, 200), "Paper search")
	excludes(t, x.want("", "items", nil, 200), id)
	x.want(owner, "detail?id="+id, nil, 404)
	x.want(moderator, "decide", act(1, "approve", ""), 200)
	x.want(moderator, "decide", act(1, "approve", ""), 409)
	contains(t, x.want("", "items?kind=mcp&q=paper+RESEARCH", nil, 200), id, "1.0")
	excludes(t, x.want("", "items", nil, 200), "APP_KEY", "permissions", "safety", "changes")
	excludes(t, x.want("", "items?kind=skill", nil, 200), id)
	x.want(owner, "submit", command(2, "1.0"), 400)
	update := command(2, "2.0")
	update.Entry.Name = "PendingUnseen"
	x.want(owner, "submit", update, 200)
	x.want(reader, "react", markAs("follow", 1), 200)
	excludes(t, x.want("", "items?q=PendingUnseen", nil, 200), id)
	excludes(t, x.want(reader, "items?scope=follow", nil, 200), "PendingUnseen", "2.0")
	x.want(moderator, "decide", act(3, "return", ""), 400)
	x.want(moderator, "decide", act(3, "return", "Private review"), 200)
	contains(t, x.want(owner, "mine?status=returned", nil, 200), "Private review", "PendingUnseen", "Paper search")
	x.restart()
	public := x.want("", "detail?id="+id, nil, 200)
	excludes(t, public, "Private review", "PendingUnseen", "2.0", reader, moderator, owner, "original title", "revision", "mine")
	contains(t, public, "Paper search", "APP_KEY", "1.0", "network")
	x.want(owner, "submit", command(4, "2.0"), 200)
	x.want(owner, "decide", act(5, "withdraw", ""), 200)
	contains(t, x.want("", "detail?id="+id, nil, 200), "1.0")
	x.want(owner, "submit", command(6, "2.0"), 200)
	x.want(moderator, "decide", act(7, "approve", ""), 200)
	contains(t, x.want(reader, "detail?id="+id, nil, 200), "Added search 2.0", "Added search 1.0", `"follow":true`)
	x.want(moderator, "decide", act(8, "unlist", ""), 400)
	x.want(moderator, "decide", act(8, "unlist", "Inaccurate permissions"), 200)
	x.want(moderator, "detail?id="+id, nil, 404)
	x.want(reader, "react", markAs("follow", 0), 404)
	excludes(t, x.want(reader, "items?scope=follow", nil, 200), id)
	x.want(owner, "submit", command(9, "3.0"), 200)
	x.want(moderator, "decide", act(10, "approve", ""), 200)
	excludes(t, x.want("", "detail?id="+id, nil, 200), "Added search 1.0", "Added search 2.0")
	x.want(owner, "decide", act(11, "unlist", ""), 200)
	x.want(owner, "submit", command(12, "4.0"), 200)
	x.want(owner, "decide", act(13, "withdraw", ""), 200)
	x.want(moderator, "decide", act(14, "approve", ""), 409)
}

func TestVisibilityAndRedirectBoundary(t *testing.T) {
	x := setup(t)
	x.want(owner, "submit", command(0, "1.0"), 200)
	p := original(id)
	p.Show = 2
	x.change(p)
	x.want(moderator, "decide", act(1, "approve", ""), 424)
	p.Show = 1
	p.Status = 2
	x.change(p)
	x.want(moderator, "decide", act(1, "approve", ""), 200)
	for _, mutate := range []func(*post){
		func(p *post) { p.Status = 3 },
		func(p *post) { p.Status = 0 },
		func(p *post) { p.Show = 2 },
		func(p *post) { p.Show = 0 },
		func(p *post) { p.Author.ID = reader },
		func(p *post) { p.Author.Status = "suspended" },
		func(p *post) { p.Author.Status = "" },
		func(p *post) { p.Author.Username = "renamed" },
		func(p *post) { p.Operator = p.Author; p.Author = nil; p.Operation = "modified" },
		func(p *post) { p.ID = "8" },
	} {
		p := original(id)
		mutate(&p)
		x.change(p)
		excludes(t, x.want("", "items", nil, 200), id)
		x.want(reader, "detail?id="+id, nil, 404)
		x.want(reader, "react", markAs("favorite", 1), 404)
		x.want(owner, "submit", command(2, "2.0"), 424)
	}
	var redirects atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirects.Add(1) }))
	defer trap.Close()
	x.intercept(func(w http.ResponseWriter, r *http.Request) bool { http.Redirect(w, r, trap.URL, 302); return true })
	x.want("", "items", nil, 503)
	if redirects.Load() != 0 {
		t.Fatal("followed redirect")
	}
	x.intercept(func(w http.ResponseWriter, r *http.Request) bool {
		_, _ = w.Write(bytes.Repeat([]byte("x"), maxForumBytes+1))
		return true
	})
	x.want("", "detail?id="+id, nil, 503)
	contains(t, x.want(owner, "mine", nil, 200), id)
	x.want(owner, "decide", act(2, "unlist", ""), 200)
}

func TestTakedownDuringPublicRead(t *testing.T) {
	x := setup(t)
	x.publish()
	seen, release := make(chan struct{}), make(chan struct{})
	x.intercept(func(w http.ResponseWriter, r *http.Request) bool {
		close(seen)
		select {
		case <-release:
		case <-r.Context().Done():
		}
		return false
	})
	done := make(chan string, 1)
	go func() { _, result := x.call("", "items", ""); done <- result }()
	select {
	case <-seen:
	case <-time.After(3 * time.Second):
		t.Fatal("forum not called")
	}
	x.want(owner, "decide", act(2, "unlist", ""), 200)
	close(release)
	excludes(t, <-done, id)
}

func TestStoreAndReactionRollback(t *testing.T) {
	x := setup(t)
	x.publish()
	x.want(reader, "react", markAs("favorite", 1), 200)
	path := x.s.store.file
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	excludes(t, string(raw), "test-session", "Authorization", "original title")
	saved := filepath.Join(x.dir, "saved.json")
	if os.Rename(path, saved) != nil {
		t.Fatal("could not arrange failed write")
	}
	if os.Mkdir(path, 0700) != nil {
		t.Fatal("could not arrange invalid target")
	}
	x.want(reader, "react", markAs("favorite", 0), 503)
	x.want(owner, "decide", act(2, "unlist", ""), 503)
	contains(t, x.want(reader, "detail?id="+id, nil, 200), `"favorite":true`)
	if os.Remove(path) != nil || os.Rename(saved, path) != nil {
		t.Fatal("restore")
	}
	x.restart()
	contains(t, x.want(reader, "items?scope=favorite", nil, 200), id)
	for _, bad := range [][]byte{nil, []byte(`{"schema":1,"site":"https://market.test","items":{},"items":{}}`), bytes.Replace(raw, []byte(`"published"`), []byte(`"fake"`), 1), bytes.Replace(raw, []byte(`"approved_by":"`+moderator), []byte(`"approved_by":"`+owner), 1), bytes.Repeat([]byte("x"), maxBytes+1)} {
		if os.WriteFile(path, bad, 0600) != nil {
			t.Fatal("fixture")
		}
		if _, err := New(x.dir, x.forum.URL, site, identity); err == nil {
			t.Fatal("invalid data loaded")
		}
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, bad) {
			t.Fatal("invalid data replaced")
		}
	}
	if os.WriteFile(path, raw, 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err := New(x.dir, x.forum.URL, "https://elsewhere.test", identity); err == nil {
		t.Fatal("cross-site storage")
	}
	if runtime.GOOS != "windows" {
		if os.Chmod(path, 0644) != nil {
			t.Fatal("chmod")
		}
		if _, err := New(x.dir, x.forum.URL, site, identity); err == nil {
			t.Fatal("world-readable data")
		}
	}
}

func TestConcurrentRatingsAndUniqueReplays(t *testing.T) {
	x := setup(t)
	x.publish()
	x.want(owner, "react", markAs("rating", 5), 403)
	x.want(reader, "react", markAs("rating", 6), 400)
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := `{"id":"` + id + `","action":"rating","value":4}`
			status, _ := x.call(fmt.Sprint(i%10+1), "react", body)
			if status != 200 {
				t.Errorf("rating code %d", status)
			}
		}()
	}
	wg.Wait()
	x.restart()
	contains(t, x.want("", "detail?id="+id, nil, 200), `"ratings":10`, `"stars":40`)
	contains(t, x.want("1", "react", markAs("rating", 5), 200), `"ratings":10`, `"stars":41`)
	contains(t, x.want("1", "react", markAs("rating", 0), 200), `"ratings":9`, `"stars":36`)
	x.want(reader, "react", markAs("favorite", 1), 200)
	x.want(reader, "react", markAs("favorite", 1), 200)
	x.want(reader, "react", markAs("follow", 1), 200)
	x.want(reader, "react", markAs("favorite", 0), 200)
	contains(t, x.want(reader, "items?scope=follow", nil, 200), id, `"followers":1`)
	excludes(t, x.want(reader, "items?scope=favorite", nil, 200), id)
	excludes(t, x.want(owner, "items?scope=follow", nil, 200), id)
	x.want(owner, "submit", command(2, "2.0"), 200)
}

func TestWriteOriginMediaAndExplicitIdentity(t *testing.T) {
	x := setup(t)
	payload, err := json.Marshal(command(0, "1.0"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		origin, media, body string
		code                int
	}{
		{"", "application/json", string(payload), 403},
		{"https://other.test", "application/json", string(payload), 403},
		{site, "text/plain", string(payload), 400},
		{site, "application/json", strings.Replace(string(payload), `"version":"1.0"`, `"version":"1.0","ver\u0073ion":"1.0"`, 1), 400},
		{site, "application/json", strings.Replace(string(payload), `"version":"1.0"`, `"version":"1.0","Version":"1.0"`, 1), 400},
		{site, "application/json", strings.Replace(string(payload), `"entry":`, `"user_id":"1","entry":`, 1), 400},
		{site, "application/json", string(payload) + " {}", 400},
	} {
		req := httptest.NewRequest("POST", site+prefix+"submit", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.media)
		req.Header.Set("Authorization", "Test "+owner)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		out := httptest.NewRecorder()
		x.mux.ServeHTTP(out, req)
		if out.Code != tc.code || !strings.Contains(out.Header().Get("Cache-Control"), "no-store") {
			t.Errorf("write check returned %d want %d", out.Code, tc.code)
		}
	}
	if x.calls.Load() != 0 || len(x.s.store.snapshot()) != 0 {
		t.Fatal("invalid write had side effects")
	}
	x.s.identity = func(r *http.Request) (string, bool, error) { return owner, true, nil }
	x.want(owner, "submit", string(payload), 200)
	x.want(owner, "decide", act(1, "approve", ""), 403)
	x.want(owner, "decide", act(1, "return", "self"), 403)
	x.want(owner, "decide", act(1, "withdraw", ""), 200)
	for _, key := range []string{"", "0", "-1", "01234", "9223372036854775808"} {
		x.s.identity = func(r *http.Request) (string, bool, error) { return key, true, nil }
		x.want(owner, "admin", nil, 401)
	}
}

func TestBoundedStoreAndNoPartialWrites(t *testing.T) {
	x := setup(t)
	x.publish()
	st := x.s.store
	current := st.snapshot()[id]
	if err := st.update(id, func(r *record) error { r.Entry.Config = ""; return nil }); err != errInvalid {
		t.Fatal("stored invalid record")
	}
	if err := st.update(id, func(r *record) error { r.Revision = maxRevision + 1; return nil }); err != errLimit {
		t.Fatal("unbounded revision")
	}
	if err := st.update(id, func(r *record) error {
		r.Marks = make(map[string]mark)
		for i := 1; i <= maxActors+1; i++ {
			r.Marks[strconv.Itoa(i)] = mark{Favorite: true}
		}
		return nil
	}); err != errLimit {
		t.Fatal("unbounded reactions")
	}
	if st.snapshot()[id] != current {
		t.Fatal("failed writes changed state")
	}
	for n := 1; n <= maxByOwner; n++ {
		err := st.update(strconv.Itoa(n), func(r *record) error { *r = *current; return nil })
		if n < maxByOwner && err != nil || n == maxByOwner && err != errLimit {
			t.Fatalf("owner limit failed at %d: %v", n, err)
		}
	}
	oversized := st.db
	oversized.Site = strings.Repeat("x", maxBytes+1)
	if st.commit(oversized) != errLimit {
		t.Fatal("unbounded file size")
	}
	x.restart()
	if len(x.s.store.snapshot()) != maxByOwner || x.s.store.snapshot()[id].Entry.Config == "" {
		t.Fatal("failed command persisted")
	}
	files, err := os.ReadDir(st.dir)
	if err != nil || len(files) != 1 || files[0].Name() != "state.json" {
		t.Fatal("staging files leaked")
	}
}

func TestAuthorProjectionAndLegacyOperator(t *testing.T) {
	x := setup(t)
	p := original(id)
	p.Operator = &author{ID: reader, Username: "alex", Status: "normal"}
	p.Operation = "answered"
	x.change(p)
	x.want(reader, "submit", command(0, "1.0"), 424)
	x.want(owner, "submit", command(0, "1.0"), 200)
	p.Operation = "asked"
	p.Operator = p.Author
	p.Author = &author{ID: reader, Username: "alex", Status: "normal"}
	x.change(p)
	x.want(moderator, "decide", act(1, "approve", ""), 424)
	p.Author = nil
	p.ID = "D1m3"
	x.change(p)
	x.want(moderator, "decide", act(1, "approve", ""), 200)
	contains(t, x.want("", "items", nil, 200), id)
	p.Operation = "answered"
	x.change(p)
	excludes(t, x.want("", "items", nil, 200), id)
}

func TestAdminQueueAndRestrictiveDecisions(t *testing.T) {
	x := setup(t)
	x.publish()
	x.want(owner, "submit", command(2, "2.0"), 200)
	rows := x.s.Reviews(moderator)
	if len(rows) != 1 || rows[0].Revision != 3 || rows[0].Own || !rows[0].Pending || rows[0].LiveVersion != "1.0" {
		t.Fatal("queue does not show separate pending/live states")
	}
	raw, _ := json.Marshal(rows)
	excludes(t, string(raw), owner, moderator, "APP_KEY", "changes", "config", "permissions", "safety", "summary")
	if !x.s.Reviews(owner)[0].Own {
		t.Fatal("missing owner warning")
	}
	for _, action := range []string{"approve", "return", "unlist", "withdraw"} {
		if x.s.Moderate(t.Context(), owner, id, 3, action, "test") {
			t.Fatal("owner review")
		}
	}
	if x.s.Moderate(t.Context(), moderator, id, 3, "approve", "") {
		t.Fatal("automatic publication")
	}
	if !x.s.Moderate(t.Context(), moderator, id, 3, "return", "Please check the version.") {
		t.Fatal("return failed")
	}
	if x.s.Moderate(t.Context(), moderator, id, 3, "unlist", "Please check the version.") {
		t.Fatal("stale revision")
	}
	if !x.s.Moderate(t.Context(), moderator, id, 4, "unlist", "Please check the version.") || len(x.s.Reviews(moderator)) != 0 {
		t.Fatal("unlist failed")
	}
}
