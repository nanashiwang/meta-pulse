package catalog

import (
	"strings"
	"testing"
)

const (
	modelFields    = `"name":"Model One","provider":"example","provider_name":"Provider","open_weights":true,"status":"available","release_date":"2026-12-01T00:00:00Z","context_tokens":100000`
	modelRow       = `{"model":"model-one",` + modelFields + `,"rank":1,"composite_bps":12345,"reasoning_bps":null,"input_micro_usd":0,"output_micro_usd":1234567890123,"output_tokens_per_sec_milli":100010,"extra":"NONPUBLIC_CANARY"}`
	boardRow       = `{"method_version":"source-v3","sources":["llm-stats"],"computed_at":"2026-12-22T16:01:30+08:00","query":{"Window":"90d","OpenOnly":true,"Sort":"price","Asc":true,"Page":1},"page":1,"page_size":15,"total":1,"rows":[` + modelRow + `],"fingerprint":"NONPUBLIC_CANARY"}`
	modelDetailRow = `{"slug":"model-one",` + modelFields + `,"sources":["llm-stats"],"board":` + modelRow + `,"provider_website":"https://hidden.example","source_url":"https://hidden.example","max_output_tokens":4000,"modality":"llm","offerings":[{"provider":"example","offering":"standard-1","tier":"standard","input_micro_usd":1234,"cache_read_micro_usd":null,"effective_at":"2026-12-15T14:00:00Z","source_url":"NONPUBLIC_CANARY"}],"benchmark_results":[{"benchmark":"sample","name":"Benchmark","dimension":"coding","unit":"percent","value":9500,"higher_is_better":true,"published_at":"2026-12-15T14:00:00Z","settings":"NONPUBLIC_CANARY"}]}`
	noBoard        = `{"slug":"model-two","sources":[],"offerings":[],"benchmark_results":[],"name":"Model Two","provider":"example","open_weights":false,"status":"unreleased"}`
)

func TestIntelUsesSeparateAnonymousOriginAndSourceUnits(t *testing.T) {
	forum := backend(t)
	detail := exchange{"/v1/public/models/model-one", "", modelDetailRow}
	intel := backend(t, exchange{"/v1/public/leaderboard", "window=90d&page=1&sort=price&order=asc&open=1", boardRow}, detail, exchange{"/v1/public/models/model-two", "", noBoard}, detail)
	defs := New(forum, intel, site)
	board := run(t, defs, "list_models", data{"window": "90d", "sort": "price", "order": "asc", "open": true})
	check(t, board, data{"sources": []string{"llm-stats"}, "computed_at": "2026-12-22T08:01:30Z", "method_version": "source-v3", "total": int64(1), "page_size": 15})
	fields := data{"slug": "model-one", "name": "Model One", "url": site + "/model/model-one", "composite_bps": int64(12345), "input_micro_usd": int64(0), "output_micro_usd": int64(1234567890123), "output_tokens_per_sec_milli": int64(100010)}
	check(t, only(t, board), fields)
	if only(t, board)["reasoning_bps"] != nil {
		t.Error("unmeasured score fabricated")
	}
	item := run(t, defs, "get_model", data{"slug": "model-one"})["item"].(data)
	check(t, item, fields)
	check(t, item["offerings"].([]data)[0], data{"input_micro_usd": int64(1234), "effective_at": "2026-12-15T14:00:00Z"})
	check(t, item["benchmark_results"].([]data)[0], data{"value": int64(9500), "unit": "percent", "higher_is_better": true})
	comparison := run(t, defs, "compare_models", data{"slugs": []any{"model-two", "model-one"}})
	items := comparison["items"].([]data)
	if len(items) != 2 || items[0]["slug"] != "model-two" || items[0]["rank"] != nil || items[0]["input_micro_usd"] != nil || items[1]["slug"] != "model-one" {
		t.Fatal("wrong comparison order or inferred values")
	}
}

func TestIntelChecksIdentityStatusTimeAndPrecision(t *testing.T) {
	for _, body := range []string{
		strings.Replace(modelDetailRow, "model-one", "other", 1), strings.Replace(modelDetailRow, `"model":"model-one"`, `"model":"other"`, 1),
		strings.Replace(modelDetailRow, "available", "draft", 1), strings.Replace(modelDetailRow, `"rank":1`, `"rank":1.25`, 1),
		strings.Replace(modelDetailRow, "1234567890123", "1234567890123456789", 1), strings.Replace(modelDetailRow, "2026-12-01", "wrong", 1),
		strings.Replace(modelDetailRow, "percent", "unknown", 1), strings.Replace(modelDetailRow, `"board":`, `"is_private":true,"board":`, 1),
		`{"data":` + modelDetailRow + `}`, `{"error":"NONPUBLIC_CANARY"}`,
	} {
		s := backend(t, exchange{"/v1/public/models/model-one", "", body})
		fail(t, New("", s, site), "get_model", data{"slug": "model-one"})
	}
	s := backend(t, exchange{"/v1/public/leaderboard", "window=all&sort=score&order=desc&page=1", boardRow}, exchange{"/v1/public/models/model-one", "", modelDetailRow}, exchange{"/v1/public/models/model-two", "", `{"error":"not_found"}`})
	defs := New("", s, site)
	fail(t, defs, "list_models", nil)
	fail(t, defs, "compare_models", data{"slugs": []string{"model-one", "model-two"}})
}
