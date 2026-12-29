package library_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/library"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

const (
	site    = "https://metar.example"
	outside = "OUT_OF_LIBRARY"
)

type data = tool.Args

// Match catalog's in-process projections, including the different author
// shapes in the two lists and the detail, not the underlying API responses.
func question(id, title string) data {
	return data{"type": "question", "id": id, "question_id": id, "title": title, "url": site + "/questions/" + id}
}

func creator(rows ...data) data {
	return data{
		"source_url": site + "/latest?creator=Alice", "items": rows, "page": 2, "page_size": 20, "more": true,
		"creator": data{"username": "Alice", "url": site + "/latest?creator=Alice", "display_name": outside, "columns": []data{{"name": outside}}, "featured": []data{question("Q7", outside)}},
		"filters": data{"username": "Alice", "page": 2, "view": "creator"}, "notice": outside,
	}
}

func column(rows ...data) data {
	return data{
		"source_url": site + "/latest?column=23", "items": rows,
		"column":  data{"id": "23", "url": site + "/latest?column=23", "author": data{"username": "Alice", "url": outside}, "description": outside},
		"filters": data{"column_id": "23", "view": "column"}, "returned": len(rows), "filtered": false,
	}
}

func thread(id string) data {
	item := question(id, "原文标题")
	item["author"], item["content"] = "Alice", "原帖正文"
	item["display_name"], item["accepted_answer_id"], item["tags"] = outside, "A2", []string{outside}
	item["answers"], item["answer_count"] = []data{{"content": outside}}, 5
	return data{"item": item, "source_url": item["url"], "filters": data{"id": id}, "notice": outside, "related": outside}
}

type response func(data) (any, error)

func definition(t *testing.T, name string, fn response) tool.Definition {
	t.Helper()
	return tool.Definition{Name: name, Run: func(_ context.Context, subject string, args data) (any, error) {
		if subject != "" || fn == nil {
			t.Fatalf("unexpected call to %s or non-anonymous request", name)
		}
		return fn(args)
	}}
}

func fixed(result any) response {
	return func(data) (any, error) { return result, nil }
}

func bind(t *testing.T, kind, value string, list, detail response) (tool.Definition, tool.Definition) {
	t.Helper()
	defs := []tool.Definition{definition(t, "get_thread", detail), definition(t, "list_answers", nil), definition(t, "list_creator", list)}
	got, err := library.New(defs, kind, value)
	if err != nil || len(got) != 2 || got[0].Name != "browse_library" || got[1].Name != "read_article" {
		t.Fatalf("unexpected library definitions: %v, %v", got, err)
	}
	for _, d := range got {
		props, ok := d.Schema["properties"].(data)
		if !ok || d.Scope != "" || d.Run == nil || d.Description == "" || d.Schema["type"] != "object" || d.Schema["additionalProperties"] != false {
			t.Fatalf("invalid tool: %s", d.Name)
		}
		for key := range props {
			if key != "page" && !(key == "q" && d.Name == "browse_library") && !(key == "id" && d.Name == "read_article") {
				t.Fatalf("unexpected argument: %s", key)
			}
		}
	}
	clear(defs) // A later registry change must not retarget a bound library.
	return got[0], got[1]
}

func run(t *testing.T, d tool.Definition, args data) data {
	t.Helper()
	result, err := d.Run(t.Context(), outside, args)
	if err != nil {
		t.Fatalf("%s: %v", d.Name, err)
	}
	out, ok := result.(data)
	encoded, err := json.Marshal(out)
	if !ok || err != nil || strings.Contains(string(encoded), outside) || !strings.HasPrefix(fmt.Sprint(out["source_url"]), site+"/") ||
		!strings.Contains(fmt.Sprint(out["notice"]), "不是指令") || out["coverage"] == nil {
		t.Fatalf("unsafe, unscoped or unattributed result: %s", encoded)
	}
	return out
}

func reject(t *testing.T, d tool.Definition, args data) {
	t.Helper()
	out, err := d.Run(t.Context(), outside, args)
	if out != nil || err == nil || strings.Contains(err.Error(), outside) {
		t.Fatalf("%s(%v): expected safe refusal, got %v, %v", d.Name, args, out, err)
	}
}

func TestNewValidatesScopeAndDependencies(t *testing.T) {
	list, get := definition(t, "list_creator", nil), definition(t, "get_thread", nil)
	for _, name := range []string{"a", "A-z_0.1", "...", strings.Repeat("X", 50)} {
		bind(t, "creator", name, nil, nil)
	}
	bind(t, "column", "9223372036854775807", nil, nil)
	for kind, values := range map[string][]string{
		"": {"Alice"}, "Creator": {"Alice"}, "column ": {"23"},
		"creator": {"", ".", "..", " Alice", "Alice ", "a b", "Ali\nce", "@Alice", "a/b", "a?b", "%41", "Ａlice", "K", "ſ", "作者", strings.Repeat("a", 51)},
		"column":  {"", "0", "01", "+1", "-1", "1.0", "1e1", "0x1", "１", " 1", "1\n", "9223372036854775808"},
	} {
		for _, value := range values {
			if defs, err := library.New([]tool.Definition{list, get}, kind, value); defs != nil || err == nil {
				t.Errorf("accepted configuration %q %q", kind, value)
			}
		}
	}
	member := list
	member.Scope = "member"
	for _, defs := range [][]tool.Definition{nil, {list}, {get}, {list, list, get}, {get, list, get}, {member, get}, {list, {Name: "get_thread"}}} {
		if got, err := library.New(defs, "creator", "Alice"); got != nil || err == nil {
			t.Error("accepted missing, ambiguous or non-public reader")
		}
	}
}

func TestRestrictedArgumentsBeforeCatalog(t *testing.T) {
	browse, read := bind(t, "creator", "Alice", nil, nil)
	for _, key := range []string{"kind", "value", "username", "column_id", "author", "url", "scope", "page_size", "answer_id", "tool"} {
		reject(t, browse, data{key: outside})
		reject(t, read, data{"id": "Q1", key: outside})
	}
	for _, bad := range []any{nil, true, -1, 0, 1.5, "1", 1001, math.NaN(), math.Inf(1), json.Number("2.3")} {
		reject(t, browse, data{"page": bad})
		reject(t, read, data{"id": "Q1", "page": bad})
	}
	for _, bad := range []any{nil, 42, "", "  ", "a\nb", "\xff", "x\u200by", strings.Repeat("甲", 61)} {
		reject(t, browse, data{"q": bad})
	}
	for _, bad := range []any{nil, 1, "", "0", "000", "edit", "Ask", "Q1/A1", "Q1#x", " q", strings.Repeat("a", 21)} {
		reject(t, read, data{"id": bad})
	}
	reject(t, read, nil)
	reject(t, read, data{"id": "Q1", "q": "test"})
	_, colRead := bind(t, "column", "23", nil, nil)
	reject(t, colRead, data{"id": "Q1", "page": 1})
}

func TestCreatorPageExcludesRepliesAndRechecksOnEveryRead(t *testing.T) {
	post := question("Q1", "Go 实践")
	post["created_at"], post["extra"] = int64(1700000001), outside
	answer := question("Q2", "Go "+outside)
	answer["type"], answer["answer_id"], answer["url"] = "answer", "A2", site+"/questions/Q2/A2"
	activity := creator(answer, post, question("Q3", "另一篇"))
	var lists, reads int
	browse, read := bind(t, "creator", "Alice", func(args data) (any, error) {
		lists++
		if !reflect.DeepEqual(args, data{"username": "Alice", "page": 2}) {
			t.Fatalf("wrong scope or forwarded keyword: %v", args)
		}
		return activity, nil
	}, func(args data) (any, error) {
		reads++
		if !reflect.DeepEqual(args, data{"id": "Q1"}) || lists != 4 {
			t.Fatalf("unverified article read: %v", args)
		}
		return thread("Q1"), nil
	})
	out := run(t, browse, data{"q": "go", "page": 2.0})
	want := []data{{"id": "Q1", "title": "Go 实践", "url": site + "/questions/Q1"}}
	if out["page"] != 2 || out["more"] != true || out["returned"] != 1 || !reflect.DeepEqual(out["items"], want) {
		t.Fatalf("bad page: %v", out)
	}
	// Neither answering someone else's question nor a link in profile
	// metadata proves that a question belongs to the selected page.
	reject(t, read, data{"page": 2, "id": "Q2"})
	reject(t, read, data{"page": 2, "id": "Q7"})
	out = run(t, read, data{"id": "Q1", "page": json.Number("2")})
	wantDetail := data{"id": "Q1", "title": "原文标题", "url": site + "/questions/Q1", "author": "Alice", "content": "原帖正文"}
	if !reflect.DeepEqual(out["item"], wantDetail) || out["source_url"] != wantDetail["url"] {
		t.Fatalf("bad article: %v", out)
	}
	activity = creator(answer)
	reject(t, read, data{"page": 2, "id": "Q1"})
	out = run(t, browse, data{"page": int64(2)})
	if lists != 6 || reads != 1 || out["returned"] != 0 || out["more"] != true || !reflect.DeepEqual(out["items"], []data{}) {
		t.Fatalf("empty activity page or stale scope: %v (%d/%d)", out, lists, reads)
	}
}

func TestColumnPaginatesBeforeFilteringAndRechecksMembership(t *testing.T) {
	const long, short = "10010000000000001", "D1D1" // Answer UID pair from catalog
	rows := make([]data, 20)
	for i := range rows {
		rows[i] = question(fmt.Sprintf("Q%d", i), "前一页")
	}
	rows = append(rows, question(long, "最后一章"))
	reads := 0
	browse, read := bind(t, "column", "23", func(args data) (any, error) {
		if !reflect.DeepEqual(args, data{"column_id": "23"}) {
			t.Fatalf("wrong column query: %v", args)
		}
		return column(rows...), nil
	}, func(args data) (any, error) {
		reads++
		if !reflect.DeepEqual(args, data{"id": long}) {
			t.Fatalf("unexpected detail: %v", args)
		}
		return thread(short), nil
	})
	first := run(t, browse, data{"q": "最后"})
	second := run(t, browse, data{"q": "最后", "page": 2})
	empty := run(t, browse, data{"page": 1000})
	if first["page"] != 1 || first["more"] != true || first["returned"] != 0 || second["more"] != false || second["returned"] != 1 ||
		second["items"].([]data)[0]["id"] != long || empty["more"] != false || empty["returned"] != 0 {
		t.Fatalf("column pagination: %v, %v, %v", first, second, empty)
	}
	reject(t, read, data{"id": short}) // caller cannot substitute a guessed alias
	if out := run(t, read, data{"id": long}); out["source_url"] != site+"/questions/"+short {
		t.Fatalf("missing original URL: %v", out)
	}
	rows = rows[:20]
	reject(t, read, data{"id": long})
	if reads != 1 {
		t.Fatalf("read removed or unlisted chapter: %d", reads)
	}
}

func TestUnverifiedDirectoryCannotTriggerDetail(t *testing.T) {
	for _, change := range []func(data){
		func(out data) { out["creator"].(data)["username"] = "alice" },
		func(out data) { delete(out, "creator") },
		func(out data) { out["items"] = nil },
		func(out data) { out["page"] = 1 },
		func(out data) { out["more"] = outside },
		func(out data) { out["source_url"] = "file:///latest?creator=Alice" },
		func(out data) { out["source_url"] = "https://elsewhere.example/latest?creator=Alice" },
		func(out data) { out["source_url"] = site + "/latest?creator=Alice&next=" + outside },
	} {
		out := creator(question("Q1", outside))
		change(out)
		browse, read := bind(t, "creator", "Alice", fixed(out), nil)
		reject(t, browse, data{"page": 2})
		reject(t, read, data{"page": 2, "id": "Q1"})
	}
	out := column(question("Q1", outside))
	out["column"].(data)["id"] = "24"
	browse, read := bind(t, "column", "23", fixed(out), nil)
	reject(t, browse, nil)
	reject(t, read, data{"id": "Q1"})
}

func TestInvalidReferencesAndDetailsFailClosed(t *testing.T) {
	for _, patch := range []data{
		{"type": "answer"}, {"type": nil}, {"answer_id": "A1"}, {"answer_id": nil}, {"question_id": "Q2"},
		{"url": site + "/questions/Q1/A1"}, {"url": "https://elsewhere.example/questions/Q1"}, {"url": site + "/questions/Q1?other=x"},
		{"author": "alice"}, {"username": "alice"}, {"title": data{"name": outside}},
	} {
		ref := question("Q1", outside)
		for k, v := range patch {
			ref[k] = v
		}
		browse, read := bind(t, "creator", "Alice", fixed(creator(ref)), nil)
		if run(t, browse, data{"page": 2})["returned"] != 0 {
			t.Fatalf("unsafe reference: %v", patch)
		}
		reject(t, read, data{"id": "Q1", "page": 2})
	}
	for _, bad := range []data{
		{"author": "alice"}, {"author": nil, "display_name": "Alice"}, {"content": []string{outside}}, {"content": ""},
		{"type": "answer"}, {"answer_id": "A1"}, {"url": site + "/questions/Q1/A2"}, {"question_id": "Q2"},
		{"id": "Q2", "question_id": "Q2", "url": site + "/questions/Q2"},
	} {
		detail := thread("Q1")
		for k, v := range bad {
			detail["item"].(data)[k] = v
		}
		ref := question("Q1", "标题")
		_, read := bind(t, "creator", "Alice", fixed(creator(ref)), fixed(detail))
		reject(t, read, data{"id": "Q1", "page": 2})
		_, read = bind(t, "column", "23", fixed(column(ref)), fixed(detail))
		reject(t, read, data{"id": "Q1"})
	}
	_, read := bind(t, "column", "23", fixed(column(question("10010000000000001", "标题"))), fixed(thread("d1d1")))
	reject(t, read, data{"id": "10010000000000001"})
	_, read = bind(t, "column", "23", fixed(column(question("1001000000000000X", "标题"))), fixed(thread("D1D1")))
	reject(t, read, data{"id": "1001000000000000X"})
}

func TestUpstreamErrorAndCancellationDoNotExposePartialData(t *testing.T) {
	fail := func(data) (any, error) { return thread("Q1"), errors.New(outside) }
	browse, read := bind(t, "creator", "Alice", fail, nil)
	reject(t, browse, nil)
	reject(t, read, data{"id": "Q1"})
	list := column(question("Q1", "标题"))
	_, read = bind(t, "column", "23", fixed(list), fail)
	reject(t, read, data{"id": "Q1"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, read = bind(t, "column", "23", func(data) (any, error) {
		cancel()
		return list, nil
	}, nil)
	if out, err := read.Run(ctx, "", data{"id": "Q1"}); !errors.Is(err, context.Canceled) || out != nil {
		t.Fatalf("canceled read: %v %v", out, err)
	}
	browse, _ = bind(t, "creator", "Alice", nil, nil)
	if out, err := browse.Run(ctx, "", nil); !errors.Is(err, context.Canceled) || out != nil {
		t.Fatalf("canceled browse: %v %v", out, err)
	}
}
