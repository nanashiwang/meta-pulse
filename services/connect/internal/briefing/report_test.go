package briefing

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func encode(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// Synthetic plugin response. Derive the expected day independently of the
// scheduler and mark only the final day as fully observed.
func sample(now time.Time) map[string]any {
	var daily []map[string]any
	for i := 0; i < 7; i++ {
		date := now.UTC().Add(8*time.Hour).AddDate(0, 0, i-7).Format(time.DateOnly)
		daily = append(daily, map[string]any{
			"date": date, "observed": i == 6, "registered": 100 + i, "effective": 200 + i,
			"authors": 10 + i, "posts": 20 + i, "answers": 30 + i,
		})
	}
	return map[string]any{"as_of": daily[6]["date"], "first_full_day": daily[6]["date"], "daily": daily}
}

func TestProjectionOnlyTwoCompleteDatesAndWhitelistedValues(t *testing.T) {
	now := time.Date(2024, 3, 1, 1, 0, 0, 0, time.UTC)
	report := sample(now)
	report["summary"] = map[string]any{"registered": 999999, "users": "sensitive"}
	days := report["daily"].([]map[string]any)
	days[6]["Registered"] = 123456
	days[6]["private"] = "sensitive"
	days[5]["effective"] = 999999
	got := project(encode(report), morning(now))
	const want = `[{"date":"2024-02-29","registered":106,"effective":206,"authors":16,"posts":26,"answers":36},{"date":"2024-02-28","registered":105,"effective":null,"authors":15,"posts":25,"answers":35}]`
	if string(encode(got)) != want {
		t.Fatalf("unexpected projection: %s", encode(got))
	}
	days[5]["observed"] = true // first_full_day independently suppresses this count
	days[6]["effective"] = 0
	got = project(encode(report), morning(now))
	if len(got) != 2 || got[1].Effective != nil || got[0].Effective == nil || *got[0].Effective != 0 {
		t.Fatal("lost distinction between unobserved and true zero")
	}
	days[6]["observed"] = false
	if got := project(encode(report), morning(now)); len(got) != 2 || got[0].Effective != nil {
		t.Fatal("observed=false must suppress effective")
	}
}

func TestRejectStaleAmbiguousOrIncompleteProjection(t *testing.T) {
	now := time.Date(2026, 12, 31, 16, 2, 0, 0, time.UTC)
	today := morning(now)
	for _, tc := range []string{"stale", "missing as_of", "invalid first", "no daily", "short", "order", "duplicate", "future", "gap", "negative", "fraction", "null", "missing", "bad flag", "bad effective", "case", "oversize", "duplicate key", "trailing"} {
		t.Run(tc, func(t *testing.T) {
			r := sample(now)
			days := r["daily"].([]map[string]any)
			switch tc {
			case "stale":
				r = sample(now.Add(-24 * time.Hour))
			case "missing as_of":
				delete(r, "as_of")
			case "invalid first":
				r["first_full_day"] = "none"
			case "no daily":
				delete(r, "daily")
			case "short":
				r["daily"] = days[1:]
			case "order":
				days[1], days[2] = days[2], days[1]
			case "duplicate":
				days[5] = days[6]
			case "future":
				days[6]["date"] = "2027-01-01"
			case "gap":
				days[5]["date"] = "2026-12-27"
			case "negative":
				days[6]["registered"] = -1
			case "fraction":
				days[5]["posts"] = 1.2
			case "null":
				days[5]["answers"] = nil
			case "missing":
				delete(days[6], "authors")
			case "bad flag":
				days[6]["observed"] = "true"
			case "bad effective":
				days[6]["effective"] = nil
			case "case":
				delete(days[6], "registered")
				days[6]["Registered"] = 9
			}
			raw := encode(r)
			switch tc {
			case "oversize":
				raw = append(raw, bytes.Repeat([]byte(" "), 1<<20)...)
			case "duplicate key":
				raw = bytes.Replace(raw, []byte(`"posts":26`), []byte(`"posts":1,"posts":26`), 1)
			case "trailing":
				raw = append(raw, []byte(`{}`)...)
			}
			if got := project(raw, today); got != nil {
				t.Fatalf("accepted invalid projection: %s", encode(got))
			}
		})
	}
}
