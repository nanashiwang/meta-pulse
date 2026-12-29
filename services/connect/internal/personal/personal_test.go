package personal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

func TestBridgeSessionAndMemberAreSeparate(t *testing.T) {
	var calls atomic.Int32
	forum := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Cookie") != "" {
			t.Error("unexpected cookie")
		}
		switch r.URL.Path {
		case "/answer/api/v1/metar/connect/identity":
			if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer browser" || r.Header.Get("X-Connect-Bridge") != "" {
				t.Error("incorrect web credential boundary")
			}
			w.Write([]byte(`{"data":{"subject":"101","admin":true}}`))
		case "/answer/api/v1/metar/connect/read":
			if r.Method != "POST" || r.Header.Get("Authorization") != "" || len(r.Header.Get("X-Connect-Bridge")) != 32 {
				t.Error("incorrect service credential boundary")
			}
			var args struct {
				Subject, View string
				Page          int
			}
			if json.NewDecoder(r.Body).Decode(&args) != nil || args.Subject != "101" {
				t.Error("identity mismatch")
			}
			if args.View == "active" {
				w.Write([]byte(`{"data":{"active":true}}`))
				return
			}
			if args.View != "bookmarks" || args.Page != 2 {
				t.Error("unexpected request")
			}
			w.Write([]byte(`{"data":{"items":[]}}`))
		default:
			t.Error("unknown path")
			w.WriteHeader(404)
		}
	}))
	defer forum.Close()
	bridge := NewBridge(forum.URL, strings.Repeat("b", 32))
	ctx := context.Background()
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Cookie", "not-a-session")
	if _, err := bridge.Subject(req); err == nil {
		t.Fatal("accepted cookie")
	}
	req.Header.Set("Authorization", "Bearer browser")
	who, admin, err := bridge.Identity(req)
	if err != nil || who != "101" || !admin || !bridge.Active(ctx, who) {
		t.Fatal("incorrect auth projection")
	}
	for _, d := range bridge.Tools() {
		if d.Name == "my_bookmarks" {
			if _, err := d.Run(ctx, who, tool.Args{"subject": "202", "page": float64(2)}); err != nil {
				t.Error(err)
			}
		}
	}
	if calls.Load() != 3 || NewBridge(forum.URL, "").Active(ctx, who) {
		t.Error("disabled bridge made reads")
	}
}
func TestHandoffOwnershipIdempotencyAndExpiration(t *testing.T) {
	dir := t.TempDir()
	d, err := NewDrafts(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	a := tool.Args{"kind": "question", "body": "The body", "title": "A question"}
	for _, bad := range []tool.Args{{"kind": "answer", "question_id": "-1", "body": "text"}, {"kind": "question", "title": "title", "body": "password: example-only"}, {"kind": "question", "title": "", "body": "text"}} {
		if _, err := d.stage(ctx, "A", bad); err == nil {
			t.Error("accepted invalid handoff")
		}
	}
	for range 2 {
		if _, err := d.stage(ctx, "A", a); err != nil {
			t.Fatal(err)
		}
	}
	d, err = NewDrafts(dir)
	if err != nil || len(d.rows) != 1 {
		t.Fatal("handoff not durable or duplicated")
	}
	id := d.rows[0].ID
	mux := http.NewServeMux()
	d.Register(mux, func(r *http.Request) (string, error) {
		if r.Header.Get("Actor") == "" {
			return "", errors.New("missing")
		}
		return r.Header.Get("Actor"), nil
	})
	call := func(method, actor string) string {
		path := "/connect/api/drafts"
		if method == "POST" {
			path += "/discard"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(`{"id":"`+id+`"}`))
		r.Header.Set("Actor", actor)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Body.String()
	}
	if strings.Contains(call("GET", "B"), id) || strings.Contains(call("GET", ""), id) {
		t.Error("owner isolation failed")
	}
	call("POST", "B")
	if data := call("GET", "A"); !strings.Contains(data, id) || strings.Contains(data, "owner") {
		t.Error("invalid handoff response")
	}
	call("POST", "A")
	if len(d.rows) != 0 {
		t.Fatal("discard did not persist")
	}
	if _, err = d.stage(ctx, "A", a); err != nil {
		t.Fatal(err)
	}
	expires := d.rows[0].Created.Add(lifetime)
	d.now = func() time.Time { return expires }
	if strings.Contains(call("GET", "A"), "The body") || d.Cleanup() != nil || len(d.rows) != 0 {
		t.Error("expired content survived")
	}
}
