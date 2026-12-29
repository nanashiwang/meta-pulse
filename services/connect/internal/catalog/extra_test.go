package catalog

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

// backend, run and fail are the package's httptest harness: it asserts method,
// exact query, read count, absence of credentials and output field hygiene.
func TestExtrasSchemasAndInvalidArgumentsDoNotRead(t *testing.T) {
	s := backend(t)
	defs := Extras(s, s, site)
	if len(defs) != 3 {
		t.Fatalf("unexpected extra tool count %d", len(defs))
	}
	for _, name := range []string{"estimate_model_cost", "list_creator_games", "search_game_guides"} {
		d := find(t, defs, name)
		if d.Scope != "" || d.Run == nil || d.Description == "" {
			t.Fatalf("unexpected public tool: %s", name)
		}
		check(t, d.Schema, data{"type": "object", "additionalProperties": false})
		fail(t, defs, name, nil)
	}
	cost := find(t, defs, "estimate_model_cost").Schema
	check(t, cost, data{"required": []string{"input_tokens", "output_tokens", "slug"}})
	for _, k := range []string{"input_tokens", "output_tokens"} {
		prop := cost["properties"].(data)[k].(data)
		check(t, prop, data{"type": "integer", "minimum": 0, "maximum": 1_000_000_000})
		if _, ok := prop["default"]; ok {
			t.Error("required counts must not be inferred")
		}
		for _, bad := range []any{-1, -0.5, 1.25, "0", nil, true, []string{"1"}, data{}, json.Number("2.5"), int64(1_000_000_001), json.Number("18446744073709551616")} {
			args := data{"slug": "small", "input_tokens": 0, "output_tokens": 0}
			args[k] = bad
			fail(t, defs, "estimate_model_cost", args)
		}
	}
	for _, args := range []data{
		{"slug": "small", "input_tokens": 0}, {"slug": "small", "output_tokens": 1},
		{"slug": "../a", "input_tokens": 1, "output_tokens": 2},
		{"slug": "small", "input_tokens": 1, "output_tokens": 0, "input_micro_usd": 5},
		{"slug": "small", "input_tokens": 1, "output_tokens": 0, "user_id": "me"},
	} {
		fail(t, defs, "estimate_model_cost", args)
	}
	for _, args := range []data{
		{"username": ""}, {"username": "user@example.invalid"}, {"username": "../game"},
		{"username": "alice", "ids": []string{"1"}}, {"username": "joe", "user_id": "1"},
	} {
		fail(t, defs, "list_creator_games", args)
	}
	for _, args := range []data{
		{"game": "all"}, {"game": "farm", "page": 0}, {"game": "treasure", "page_size": 6},
		{"game": "farm", "kind": "discussion"}, {"game": "farm", "q": "is:private"},
		{"game": "farm", "q": "https://hidden.example"}, {"game": "farm", "scope": "answer"}, {"game": "farm", "progress": true},
	} {
		fail(t, defs, "search_game_guides", args)
	}
}

func TestExtrasEstimateUsesExactReferencePrices(t *testing.T) {
	for _, tc := range []struct {
		name, prices  string
		input, output any
		want          string
	}{
		{"ordinary", `"input_micro_usd":1250000,"output_micro_usd":3750000`, json.Number("1000000"), 500000.0, "3.125000000000"},
		{"one pico dollar", `"input_micro_usd":1,"output_micro_usd":0`, 1, int64(0), "0.000000000001"},
		{"real zero price", `"input_micro_usd":0,"output_micro_usd":0`, 1, 2, "0.000000000000"},
		{"explicit zero counts", `"input_micro_usd":13,"output_micro_usd":12345`, json.Number("0"), 0.0, "0.000000000000"},
		{"larger than int64 product", `"input_micro_usd":9007199254740991,"output_micro_usd":9007199254740991`, 1_000_000_000, int64(1_000_000_000), "18014398509481.982000000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Replace(modelDetailRow, `"input_micro_usd":0,"output_micro_usd":1234567890123`, tc.prices, 1)
			intel := backend(t, exchange{intelAPI + "/models/model-one", "", raw})
			args := data{"slug": "model-one", "input_tokens": tc.input, "output_tokens": tc.output}
			out := run(t, Extras(backend(t), intel, site), "estimate_model_cost", args)
			check(t, out, data{"source_url": site + "/model/model-one", "name": "Model One", "estimated_usd": tc.want, "verified": true, "currency": "USD"})
			check(t, args, data{"input_tokens": tc.input, "output_tokens": tc.output})
			if !strings.Contains(out["units"].(string), "每百万 token") || !strings.Contains(out["disclaimer"].(string), "非本站账单") || out["offerings"] != nil {
				t.Error("incorrect estimate scope")
			}
		})
	}
}

func TestExtrasMissingPriceDoesNotBecomeZeroOrAnotherOffering(t *testing.T) {
	for _, raw := range []string{
		strings.Replace(modelDetailRow, `"input_micro_usd":0`, `"input_micro_usd":null,"blended_micro_usd":10`, 1),
		strings.Replace(modelDetailRow, `"output_micro_usd":1234567890123`, `"blended_micro_usd":0`, 1),
		strings.Replace(noBoard, "model-two", "model-one", 1),
	} {
		intel := backend(t, exchange{intelAPI + "/models/model-one", "", raw})
		out := run(t, Extras(backend(t), intel, site), "estimate_model_cost", data{"slug": "model-one", "input_tokens": 0, "output_tokens": 1})
		if _, ok := out["estimated_usd"]; ok || out["verified"] != false || !strings.Contains(out["reason"].(string), "未验证") {
			t.Fatal("missing price became an estimate")
		}
	}
	for _, raw := range []string{strings.Replace(modelDetailRow, "1234567890123", "-1", 1), strings.Replace(modelDetailRow, "model-one", "other", 1)} {
		intel := backend(t, exchange{intelAPI + "/models/model-one", "", raw})
		fail(t, Extras(backend(t), intel, site), "estimate_model_cost", data{"slug": "model-one", "input_tokens": 1, "output_tokens": 1})
	}
}

func TestExtrasSpotlightIsASelectionNotGameAccess(t *testing.T) {
	var visits atomic.Int32
	game := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { visits.Add(1); w.WriteHeader(404) }))
	defer game.Close()
	const path = "/metar/spotlight/profile"
	profile := fmt.Sprintf(`{"username":"Alice","items":[{"id":"18446744073709551615","title":"<b>Token 农场</b>","cover":%q,"demo_url":%q,"progress":"NONPUBLIC_CANARY"},{"id":"36","hidden":true,"title":"NONPUBLIC_CANARY"},{"id":"2","title":"Token 夺宝","save":"NONPUBLIC_CANARY"}],"email":"NONPUBLIC_CANARY"}`, game.URL, game.URL)
	forum := backend(t, plugin(path, "creator=alice", profile), plugin(path, "creator=empty", `{"username":"","items":[]}`))
	defs := Extras(forum, backend(t), site)
	out := run(t, defs, "list_creator_games", data{"username": "alice"})
	check(t, out, data{"returned": 2, "source_url": site + "/latest?creator=alice"})
	check(t, out, data{"items": []data{
		{"id": "18446744073709551615", "title": "Token 农场", "url": site + "/marketplace/item/18446744073709551615"},
		{"id": "2", "title": "Token 夺宝", "url": site + "/marketplace/item/2"},
	}})
	check(t, run(t, defs, "list_creator_games", data{"username": "empty"}), data{"items": []data{}, "returned": 0})
	if visits.Load() != 0 {
		t.Fatal("a game URL was accessed")
	}
}

func TestExtrasRejectInvalidOrPrivateSpotlight(t *testing.T) {
	const one = `{"id":"12","title":"Post"}`
	for _, raw := range []string{
		`{"username":"bob","items":[]}`, `{"username":"","items":[` + one + `]}`,
		`{"username":"alice","version":2,"ids":[],"items":[]}`, `{"username":"alice","private":true,"items":[]}`,
		`{"username":"alice","items":[` + one + `,` + one + `]}`, `{"username":"alice","items":[{},{},{},{}]}`,
		`{"username":"alice","items":[{"id":"../game","title":"bad"}]}`, `{"username":"alice","items":null}`,
	} {
		s := backend(t, plugin("/metar/spotlight/profile", "creator=alice", raw))
		fail(t, Extras(s, backend(t), site), "list_creator_games", data{"username": "alice"})
	}
}

func extraHit(id string) string {
	return fmt.Sprintf(`{"object_type":"question","object":{"id":%q,"question_id":%q,"title":"NONPUBLIC_CANARY","excerpt":"stale","status":"available","accepted":true}}`, id, id)
}
func extraDetail(id, kind, title, body string) exchange {
	return answer("/question/info", "id="+id, fmt.Sprintf(`{"id":%q,"title":%q,"metar_kind":%q,"show":1,"status":1,"content":%q,"accepted_answer_id":"0","create_time":1700000000,"html":"NONPUBLIC_CANARY"}`, id, title, kind, body))
}

func TestExtrasGuidesUseCurrentPublicPostKindsNotSearchGuesses(t *testing.T) {
	query := "q=" + url.QueryEscape("农场") + "&scope=post&order=relevance&page=1&size=5"
	list := page(extraHit("Q1"), extraHit("Q2"), extraHit("Q3"), extraHit("Q4"), extraHit("Q5"))
	forum := backend(t,
		answer("/search", query, strings.Replace(list, `"count":5`, `"count":8`, 1)),
		extraDetail("Q1", "tutorial", "Token 农场：入门", "<b>种植</b> [示例](https://hidden.example/path)"),
		extraDetail("Q2", "help", "提问", "农场页面打不开"),
		extraDetail("Q3", "discussion", "农场教程", "并非教程分类"),
		extraDetail("Q4", "", "农场求助", "未分类"),
		extraDetail("Q5", "tutorial", "夺宝教程", "只涉及另一款游戏"),
	)
	out := run(t, Extras(forum, backend(t), site), "search_game_guides", data{"game": "farm"})
	check(t, out, data{"returned": 2, "more_candidates": true, "page_size": 5, "page": 1})
	if out["total"] != nil || out["more"] != nil {
		t.Error("candidate count reported as guide count")
	}
	items := out["items"].([]data)
	check(t, items[0], data{"title": "Token 农场：入门", "kind": "tutorial", "url": site + "/questions/Q1", "excerpt": "种植 示例", "solved": false})
	check(t, items[1], data{"kind": "help", "url": site + "/questions/Q2", "created_at": int64(1700000000)})
}

func TestExtrasGuidesLimitCandidatesAndApplyLocalPhrase(t *testing.T) {
	query := "q=" + url.QueryEscape("夺宝") + "&scope=post&order=relevance&page=2&size=5"
	forum := backend(t,
		answer("/search", query, page(extraHit("Q1"), extraHit("Q1"), extraHit("Q2"), extraHit("Q3"), answerHit)),
		extraDetail("Q1", "help", "夺宝界面", "UI 布局问题"),
		extraDetail("Q2", "help", "夺宝", "没有匹配关键词"),
		extraDetail("Q3", "tutorial", "夺宝 UI", "教程"),
	)
	out := run(t, Extras(forum, backend(t), site), "search_game_guides", data{"game": "treasure", "page": 2, "kind": "help", "q": "ui"})
	check(t, only(t, out), data{"id": "Q1", "kind": "help", "url": site + "/questions/Q1"})
	if strings.Contains(out["source_url"].(string), "ui") {
		t.Error("local term forwarded to forum")
	}
}

func TestExtrasGuidesFailClosedOnVisibilityOrIdentityChange(t *testing.T) {
	for _, change := range [][2]string{
		{`"id":"Q1"`, `"id":"Q2"`}, {`"show":1`, `"show":0`},
		{`"show":1`, `"show":1,"hidden":true`}, {`"show":1`, `"show":1,"is_private":true`},
	} {
		detail := extraDetail("Q1", "help", "农场", "NONPUBLIC_CANARY")
		detail.body = strings.Replace(detail.body, change[0], change[1], 1)
		forum := backend(t, answer("/search", "q=农场&scope=post&order=relevance&page=1&size=5", page(extraHit("Q1"))), detail)
		fail(t, Extras(forum, backend(t), site), "search_game_guides", data{"game": "farm"})
	}
}
