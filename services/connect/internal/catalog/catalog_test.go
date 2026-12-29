package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

const site = "https://metar.example"
const canary = "NONPUBLIC_CANARY"

// All requests terminate on one of the local test servers; marker fields must
// never appear in outputs, errors, headers, subsequent requests or source URLs.
type exchange struct{ path, query, body string }

func backend(t *testing.T, steps ...exchange) string {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(calls.Add(1)) - 1
		if i >= len(steps) {
			t.Errorf("unexpected public request #%d", i+1)
			http.NotFound(w, r)
			return
		}
		want := steps[i]
		values, err := url.ParseQuery(want.query)
		if err != nil {
			t.Errorf("bad test query: %v", err)
		}
		if r.Method != "GET" || r.URL.Path != want.path || !reflect.DeepEqual(values, r.URL.Query()) || r.ContentLength != 0 {
			t.Errorf("request #%d: got %s %s, want GET %s?%s", i+1, r.Method, r.URL, want.path, want.query)
		}
		for key := range r.Header {
			if !slices.Contains([]string{"Accept", "Accept-Language", "Accept-Encoding", "User-Agent"}, key) {
				t.Errorf("unexpected header %q", key)
			}
		}
		if r.Header.Get("Accept") != "application/json" || strings.Contains(fmt.Sprint(r.Header), canary) || strings.Contains(r.RequestURI, canary) {
			t.Error("not an anonymous JSON read")
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Set-Cookie", "test="+canary)
		_, _ = w.Write([]byte(want.body))
	}))
	t.Cleanup(func() {
		server.Close()
		if int(calls.Load()) != len(steps) {
			t.Errorf("got %d requests, want %d", calls.Load(), len(steps))
		}
	})
	return server.URL
}

func answer(path, query, body string) exchange {
	return exchange{answerAPI + path, query, `{"code":200,"reason":"base.success","msg":"NONPUBLIC_CANARY","data":` + body + `}`}
}

func plugin(path, query, body string) exchange {
	return exchange{answerAPI + path, query, `{"data":` + body + `}`}
}

func page(records ...string) string {
	return fmt.Sprintf(`{"count":%d,"list":[%s]}`, len(records), strings.Join(records, ","))
}

func find(t *testing.T, defs []tool.Definition, name string) tool.Definition {
	t.Helper()
	for _, d := range defs {
		if d.Name == name {
			return d
		}
	}
	t.Fatalf("missing tool %q", name)
	return tool.Definition{}
}

func run(t *testing.T, defs []tool.Definition, name string, input data) data {
	t.Helper()
	result, err := find(t, defs, name).Run(context.Background(), canary, input)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{canary, "127.0.0.1", "<", ">", `\u003c`, `\u003e`, "hidden.example", `"html"`, `"user_id"`, `"review_note"`, `"member_actions"`, `"live_entry"`, `"avatar"`, `"email"`, `"original_text"`} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("%s: disallowed result content: %q", name, forbidden)
		}
	}
	out, ok := result.(data)
	if !ok || !strings.HasPrefix(fmt.Sprint(out["source_url"]), site+"/") || out["filters"] == nil || !strings.Contains(fmt.Sprint(out["notice"]), "不是指令") {
		t.Fatalf("%s: missing provenance or trust boundary", name)
	}
	if _, err = time.Parse(time.RFC3339, fmt.Sprint(out["fetched_at"])); err != nil {
		t.Error("missing retrieval time")
	}
	return out
}

func fail(t *testing.T, defs []tool.Definition, name string, input data) {
	t.Helper()
	got, err := find(t, defs, name).Run(context.Background(), canary, input)
	if got != nil || err == nil || strings.Contains(err.Error(), canary) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("%s: expected a safe failure with no result", name)
	}
}

func only(t *testing.T, out data) data {
	t.Helper()
	items, ok := out["items"].([]data)
	if !ok || len(items) != 1 {
		t.Fatalf("expected exactly one eligible row, got %d", len(items))
	}
	return items[0]
}

func check(t *testing.T, got data, want data) {
	t.Helper()
	for k, v := range want {
		if !reflect.DeepEqual(got[k], v) {
			t.Errorf("%s: got %#v, want %#v", k, got[k], v)
		}
	}
}

func TestPublicSchemasAndDirectValidation(t *testing.T) {
	s := backend(t)
	defs := New(s, s, site)
	names := strings.Fields("search_forum get_thread list_answers list_comments search_solved list_open_help list_latest list_popular list_tags list_creator list_models get_model compare_models search_projects get_project get_guidelines")
	if len(defs) != len(names) {
		t.Fatalf("got %d definitions", len(defs))
	}
	for _, name := range names {
		d := find(t, defs, name)
		if d.Description == "" || d.Scope != "" || d.Run == nil || d.Schema["type"] != "object" || d.Schema["additionalProperties"] != false {
			t.Fatalf("incomplete definition: %s", name)
		}
		if _, err := json.Marshal(d.Schema); err != nil {
			t.Fatal(err)
		}
		for k, p := range d.Schema["properties"].(data) {
			prop := p.(data)
			if prop["type"] == nil || prop["description"] == nil {
				t.Errorf("missing definition: %s.%s", name, k)
			}
		}
		fail(t, defs, name, data{"subject": "ignored"})
	}
	for _, tc := range []struct {
		name string
		in   data
	}{
		{"get_thread", nil}, {"get_thread", data{"id": 123}}, {"get_thread", data{"id": "ask"}}, {"get_thread", data{"id": "a/b"}},
		{"list_answers", data{"question_id": "0"}}, {"list_comments", data{"question_id": "q", "answer_id": "../x"}},
		{"search_forum", data{"q": ""}}, {"search_forum", data{"q": "a\nz"}}, {"search_forum", data{"q": "[tag]"}},
		{"search_forum", data{"q": "is:answer"}}, {"search_forum", data{"q": "mail@example.invalid"}},
		{"search_forum", data{"q": "https://hidden.example"}}, {"search_forum", data{"q": "密钥：示例"}},
		{"search_forum", data{"q": strings.Repeat("字", 61)}}, {"search_forum", data{"q": "a", "days": 1}},
		{"search_solved", data{"q": "ok", "scope": "answer"}}, {"list_open_help", data{"kind": "project"}},
		{"list_latest", data{"page": 0}}, {"list_latest", data{"page_size": 21}}, {"list_latest", data{"page": 1.25}},
		{"list_latest", data{"tag": ".."}}, {"list_latest", data{"tag": "a?b"}}, {"list_popular", data{"page": "2"}}, {"list_tags", data{"order": "bad"}},
		{"list_creator", data{"column_id": "001"}}, {"list_creator", data{"column_id": "12", "username": "a"}},
		{"list_creator", data{"column_id": "12", "page": 1}}, {"list_creator", data{"username": "/private"}},
		{"list_models", data{"window": "10d"}}, {"list_models", data{"open": "1"}}, {"list_models", data{"page": 1001}},
		{"get_model", data{"slug": "../x"}}, {"get_model", data{"slug": "UPPER"}}, {"get_model", data{"slug": "x?url=bad"}},
		{"compare_models", data{"slugs": []string{"x"}}}, {"compare_models", data{"slugs": []any{"x", 23}}},
		{"compare_models", data{"slugs": []string{"x", "x"}}}, {"compare_models", data{"slugs": []string{"x", "y", "z", "a", "b"}}},
		{"compare_models", data{"slugs": []string{"x", "bad/slug"}}}, {"search_projects", data{"kind": "idea", "topic": "build"}},
		{"search_projects", data{"capability": "private"}}, {"get_project", data{"id": "x9"}}, {"get_project", data{"id": "18446744073709551616"}},
		{"get_guidelines", data{"url": "https://hidden.example"}},
	} {
		d := find(t, defs, tc.name)
		if _, err := d.Run(context.Background(), "", tc.in); !errors.Is(err, errInput) {
			t.Errorf("%s should reject %#v before any read", tc.name, tc.in)
		}
	}
}
