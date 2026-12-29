package catalog

import (
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	objectID  = regexp.MustCompile(`^[A-Za-z0-9]{1,20}$`)
	numericID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
	userName  = regexp.MustCompile(`^[\p{L}\p{N}_. -]+$`)
	tagSlug   = regexp.MustCompile(`^[\p{L}\p{N}_.+#-]*[\p{L}\p{N}+#_-][\p{L}\p{N}_.+#-]*$`)
	modelSlug = regexp.MustCompile(`^[a-z0-9]+([.-][a-z0-9]+)*$`)
	keywords  = regexp.MustCompile(`^[^<>@\[\]\\\r\n]+$`)
	operator  = regexp.MustCompile(`(?i)\w+:\S|://|www\.|%[a-f\d]{2}|(?:\d[ ().+-]*){9,}|[\w-]{32,}|[\w-]+\.(?:com|org|net|io|cn|dev|ai)\b`)
	postKinds = []string{"discussion", "help", "tutorial", "resource", "project", "poll"}
	workTypes = []string{"tool", "visual", "animation", "game", "workflow", "prompt", "model_practice", "other"}
	topics    = []string{"build", "art", "play", "automation", "learning", "research"}
	useCases  = []string{"productivity", "content", "development", "education", "experiment", "other"}
	periods   = []int{7, 30, 90, 365}
)

// A single set of constraints drives discovery and direct calls to Run. In
// particular, direct callers cannot supply extra query keys or coerce strings.
type field struct {
	kind, desc     string
	max            int
	pattern        *regexp.Regexp
	required, days bool
	values         []string
	fallback       any
}

type fields map[string]field
type params map[string]any

func text(desc string, max int, re *regexp.Regexp, required bool) field {
	return field{kind: "string", desc: desc, max: max, pattern: re, required: required}
}

func integer(desc string, max, fallback int) field {
	return field{kind: "integer", desc: desc, max: max, fallback: fallback}
}

func optional(desc string, values ...string) field {
	return field{kind: "string", desc: desc, values: values}
}

func choice(desc string, values ...string) field {
	f := optional(desc, values...)
	f.fallback = values[0]
	return f
}

func (f fields) with(key string, v field) fields {
	fs := maps.Clone(f)
	fs[key] = v
	return fs
}

func (f field) schema() data {
	s := data{"type": f.kind, "description": f.desc}
	if f.fallback != nil {
		s["default"] = f.fallback
	}
	switch {
	case f.days:
		s["enum"] = slices.Clone(periods)
	case f.kind == "integer":
		s["minimum"], s["maximum"] = 1, f.max
	case f.kind == "array":
		s["minItems"], s["maxItems"], s["uniqueItems"] = 2, 4, true
		s["items"] = text("模型 slug", 80, modelSlug, true).schema()
	case f.values != nil:
		s["enum"] = slices.Clone(f.values)
	case f.kind == "string":
		s["minLength"], s["maxLength"], s["pattern"] = 1, f.max, f.pattern.String()
	}
	return s
}

func (f fields) schema(name string) data {
	props := data{}
	required := []string{}
	for key, v := range f {
		props[key] = v.schema()
		if v.required {
			required = append(required, key)
		}
	}
	slices.Sort(required)
	s := data{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	switch name {
	case "list_creator":
		s["not"] = data{"required": []string{"column_id"}, "anyOf": []data{{"required": []string{"page"}}, {"required": []string{"username"}}}}
	case "search_projects":
		s["not"] = data{"required": []string{"kind"}, "properties": data{"kind": data{"const": "idea"}}, "anyOf": []data{{"required": []string{"creator"}}, {"required": []string{"work_type"}}, {"required": []string{"topic"}}}}
	}
	return s
}

func (f fields) parse(name string, in data) (params, bool) {
	a := params{}
	for k := range in {
		if _, ok := f[k]; !ok {
			return nil, false
		}
	}
	for k, v := range f {
		raw, ok := in[k]
		if !ok {
			if v.required {
				return nil, false
			}
			if v.fallback != nil {
				a[k] = v.fallback
			}
			continue
		}
		value, ok := v.parse(raw)
		if !ok {
			return nil, false
		}
		a[k] = value
	}
	if name == "list_creator" && a["column_id"] != nil {
		if a["username"] != nil || in["page"] != nil {
			return nil, false
		}
		if _, err := strconv.ParseInt(a.str("column_id"), 10, 64); err != nil {
			return nil, false
		}
		delete(a, "page")
	}
	if a["kind"] == "idea" && (a["creator"] != nil || a["work_type"] != nil || a["topic"] != nil) {
		return nil, false
	}
	if name == "search_solved" {
		a["scope"] = "solved"
	}
	return a, true
}

func (f field) parse(raw any) (any, bool) {
	switch f.kind {
	case "integer":
		var n int64
		switch v := raw.(type) {
		case int:
			n = int64(v)
		case int64:
			n = v
		case float64:
			n = int64(v)
			if float64(n) != v {
				return nil, false
			}
		case json.Number:
			var err error
			n, err = v.Int64()
			if err != nil {
				return nil, false
			}
		default:
			return nil, false
		}
		if f.days {
			return int(n), n > 0 && n <= 365 && slices.Contains(periods, int(n))
		}
		return int(n), n > 0 && n <= int64(f.max)
	case "boolean":
		v, ok := raw.(bool)
		return v, ok
	case "array":
		var slugs []string
		switch v := raw.(type) {
		case []string:
			slugs = v
		case []any:
			if len(v) > 4 {
				return nil, false
			}
			for _, s := range v {
				str, ok := s.(string)
				if !ok {
					return nil, false
				}
				slugs = append(slugs, str)
			}
		}
		if len(slugs) < 2 || len(slugs) > 4 {
			return nil, false
		}
		for i, s := range slugs {
			if !validSlug(s) || slices.Contains(slugs[:i], s) {
				return nil, false
			}
		}
		return slices.Clone(slugs), true
	case "string":
		s, ok := raw.(string)
		if !ok {
			return nil, false
		}
		if f.values != nil {
			return s, slices.Contains(f.values, s)
		}
		if !validString(s, f.max, f.pattern) {
			return nil, false
		}
		switch f.pattern {
		case objectID:
			return s, validObjectID(s)
		case numericID:
			return s, validNumberID(s)
		case keywords:
			// Answer has a separate query grammar. Keep public filters explicit;
			// don't let operators select a different search path.
			return s, !operator.MatchString(s) && strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) >= 0
		}
		return s, true
	}
	return nil, false
}

func validString(s string, max int, re *regexp.Regexp) bool {
	return len(s) > 0 && len(s) <= max*4 && utf8.ValidString(s) && utf8.RuneCountInString(s) <= max &&
		strings.TrimSpace(s) == s && re.MatchString(s) && !strings.ContainsFunc(s, unsafeRune) && !sensitive(s)
}

func validNumberID(s string) bool {
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil && numericID.MatchString(s)
}

func validObjectID(s string) bool {
	switch strings.ToLower(s) {
	case "ask", "add", "edit", "linked", "new", "delete":
		return false
	}
	return objectID.MatchString(s) && strings.Trim(s, "0") != ""
}

func validSlug(s string) bool { return validString(s, 80, modelSlug) }

func (a params) str(key string) string { s, _ := a[key].(string); return s }

func (a params) number(key string) int { n, _ := a[key].(int); return n }

func (a params) query(keys ...string) url.Values {
	q := url.Values{}
	for _, k := range keys {
		switch v := a[k].(type) {
		case string:
			q.Set(k, v)
		case int:
			q.Set(k, strconv.Itoa(v))
		}
	}
	return q
}
