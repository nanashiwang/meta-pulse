package briefing

import (
	"bytes"
	"encoding/json"
	"io"
	"time"
	"unicode/utf8"
)

const historyLimit = 7

// The sole persisted and browser-visible projection. In particular, neither a
// raw upstream row nor a partially observed effective count belongs here.
type item struct {
	Date       string `json:"date"`
	Registered int    `json:"registered"`
	Effective  *int   `json:"effective"`
	Authors    int    `json:"authors"`
	Posts      int    `json:"posts"`
	Answers    int    `json:"answers"`
}

func (i item) validCounts() bool {
	return i.Registered >= 0 && i.Authors >= 0 && i.Posts >= 0 && i.Answers >= 0 && (i.Effective == nil || *i.Effective >= 0)
}

type fields map[string]json.RawMessage

// Use exact keys, not encoding/json's case-insensitive struct matching or
// last-key-wins behavior. No unselected field is copied to an item.
func object(raw []byte) fields {
	if !utf8.Valid(raw) {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	out := fields{}
	for d.More() {
		tok, err := d.Token()
		key, ok := tok.(string)
		var value json.RawMessage
		if err != nil || !ok || len(out) >= 32 || out[key] != nil || d.Decode(&value) != nil {
			return nil
		}
		out[key] = value
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') || d.Decode(new(json.RawMessage)) != io.EOF {
		return nil
	}
	return out
}

func (f fields) get(key string, dst any) bool {
	raw := f[key]
	return len(raw) != 0 && !bytes.Equal(raw, []byte("null")) && json.Unmarshal(raw, dst) == nil
}

// project validates the seven consecutive, ascending Beijing dates supplied
// by analytics.Report. Never fall back to summary totals or the last available
// row: a stale or incomplete report is a failed attempt, not today's success.
func project(raw json.RawMessage, today time.Time) []item {
	// Seven projected days are normally about 1 KiB. Bound decoding as well
	// as storage, even if an adapter accidentally supplies a much larger view.
	if len(raw) > 16<<10 {
		return nil
	}
	data := object(raw)
	var asOf, first string
	var daily []json.RawMessage
	if !data.get("as_of", &asOf) || asOf != today.AddDate(0, 0, -1).Format(time.DateOnly) ||
		!data.get("first_full_day", &first) || !data.get("daily", &daily) || len(daily) != 7 {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, first); err != nil {
		return nil
	}
	out := make([]item, 2, historyLimit)
	for n, rawDay := range daily {
		day := object(rawDay)
		var date string
		if !day.get("date", &date) || date != today.AddDate(0, 0, n-len(daily)).Format(time.DateOnly) {
			return nil
		}
		age := len(daily) - 1 - n
		if age >= len(out) {
			continue
		}
		row := &out[age] // newest first
		row.Date = date
		var observed bool
		if !day.get("observed", &observed) || !day.get("registered", &row.Registered) ||
			!day.get("authors", &row.Authors) || !day.get("posts", &row.Posts) || !day.get("answers", &row.Answers) {
			return nil
		}
		if observed && date >= first && !day.get("effective", &row.Effective) {
			return nil
		}
		if !row.validCounts() {
			return nil
		}
	}
	return out
}

// The two fresh rows supersede any overlap with the previous snapshot.
func merge(fresh, older []item) []item {
	cutoff := fresh[len(fresh)-1].Date
	for _, row := range older {
		if row.Date < cutoff && len(fresh) < historyLimit {
			fresh = append(fresh, row)
		}
	}
	return fresh
}
