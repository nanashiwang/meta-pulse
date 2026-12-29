package catalog

import (
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// row is untrusted wire data. Only freshly built objects and explicitly named
// scalar fields cross the output boundary. Never merge or marshal a row.
type row map[string]any

func (r row) str(key string) string { s, _ := r[key].(string); return s }

func (r row) obj(key string) row { o, _ := r[key].(row); return o }

func (r row) number(key string) (int64, bool) {
	n, ok := r[key].(json.Number)
	if !ok {
		return 0, false
	}
	i, err := n.Int64()
	return i, err == nil && i >= -9007199254740991 && i <= 9007199254740991
}

func (r row) rows(key string, limit int) ([]row, error) {
	a, ok := r[key].([]any)
	if !ok || len(a) > limit {
		return nil, errData
	}
	result := make([]row, 0, len(a))
	for _, v := range a {
		item, ok := v.(row)
		if !ok {
			return nil, errData
		}
		result = append(result, item)
	}
	return result, nil
}

func (r row) visible() bool {
	if r == nil {
		return false
	}
	for _, key := range []string{"hidden", "deleted", "private", "pending", "draft", "is_hidden", "is_deleted", "is_private", "is_pending", "is_draft", "archived"} {
		if v, ok := r[key]; ok && v != false && v != json.Number("0") {
			return false
		}
	}
	for _, key := range []string{"public", "is_public", "visible", "is_visible", "published", "is_published"} {
		if v, ok := r[key]; ok && v != true && v != json.Number("1") {
			return false
		}
	}
	if v, ok := r["visibility"]; ok && v != "public" {
		return false
	}
	if v, ok := r["show"]; ok && v != json.Number("1") {
		return false
	}
	return true
}

// Only for public-only projections (comments, tags, creator library): the
// published query already checks status, and these DTOs do not require it.
func (r row) publicOnly() bool {
	status, ok := r["status"]
	return r.visible() && (!ok || status == json.Number("1") || status == "available" || status == "published" || status == "normal")
}

func (r row) counts(out data, keys ...string) error {
	for _, k := range keys {
		if _, exists := r[k]; !exists {
			continue
		}
		n, ok := r.number(k)
		if !ok || (n < 0 && k != "vote_count") {
			return errData
		}
		out[k] = n
	}
	return nil
}

func (r row) times(out data, keys ...string) error {
	for _, key := range keys {
		if _, exists := r[key]; !exists {
			continue
		}
		n, ok := r.number(key)
		if !ok || n > 253402300799 {
			return errData
		}
		if n > 0 {
			out[key] = n
		}
	}
	return nil
}

var (
	credential = regexp.MustCompile(`(?i)(?:\b(?:sk|rk|gh[pousr]|github_pat|xox[baprs])[-_][\w-]{4,}|\b(?:AKIA|ASIA)[A-Z0-9]{16}|` +
		`\beyJ[\w-]+\.[\w-]+\.[\w-]+|\b(?:bearer|basic)\s+\S+|-----BEGIN [\w ]*PRIVATE KEY-----|` +
		`(?:api[-_ ]?key|(?:access[-_ ]?|auth[-_ ]?|refresh[-_ ]?)?token|password|passwd|secret|cookie|authorization|session[-_ ]?id|` +
		`密码|密钥|口令|令牌|验证码|私钥)["']?\s*(?:[:=：]|是)|(?:api[-_ ]?key|password|token|密钥|密码)\s+[a-z0-9_-]{8,}|://[^\s/:@]+:[^\s/@]+@)`)
	contact      = regexp.MustCompile(`(?i)(?:[\w.+-]+@[\w.-]+\.[a-z]{2,}|\b1[3-9]\d{9}\b|\b[1-9]\d{5}(?:19|20)\d{9}[\dX]\b|\b(?:\d{1,3}\.){3}\d{1,3}\b|(?:手机|电话|微信|住址|邮箱|身份证|qq号)\s*[:=：是])`)
	dangerous    = regexp.MustCompile(`(?i)<\s*(?:script|style|iframe|object|embed|svg|template|!--)|(?:javascript|vbscript):|\bdata:(?:text|image|application)/`)
	markup       = regexp.MustCompile(`(?s)</?[a-zA-Z!][^<>]*>`)
	markdownLink = regexp.MustCompile(`!?\[([^\[\]]*)\]\([^)]*\)`)
	links        = regexp.MustCompile(`(?i)(?:https?://|www\.|mailto:)[^\s<>]+`)
	delimiters   = strings.NewReplacer("<", "＜", ">", "＞", "&", "＆")
)

func sensitive(s string) bool { return credential.MatchString(s) || contact.MatchString(s) }

func unsafeRune(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }

// Text only, not an HTML renderer. Discard suspect fields rather than
// attempting to redact a substring, and inspect the whole value before clipping.
func plain(s string, limit int) string {
	if len(s) > 256<<10 {
		return "[内容过长，请查原文]"
	}
	for i := 0; i < 3 && strings.Contains(s, "&"); i++ {
		decoded := html.UnescapeString(s)
		if decoded == s {
			break
		}
		s = decoded
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unsafeRune(r) {
			return -1
		}
		return r
	}, s)
	if dangerous.MatchString(s) || sensitive(s) {
		return "[已省略敏感或不安全内容]"
	}
	s = markup.ReplaceAllString(s, " ")
	s = markdownLink.ReplaceAllString(s, "$1")
	s = links.ReplaceAllString(s, " ")
	s = delimiters.Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	if sensitive(s) {
		return "[已省略敏感或不安全内容]"
	}
	if utf8.RuneCountInString(s) > limit {
		return string([]rune(s)[:limit]) + "…"
	}
	return s
}

func (r row) author(out data) {
	user := r.obj("user_info")
	if !user.publicOnly() {
		return
	}
	if name := user.str("username"); validString(name, 50, userName) {
		out["author"] = name
	}
	if s := plain(user.str("display_name"), 80); s != "" {
		out["display_name"] = s
	}
}

func link(base string, query url.Values) string {
	if len(query) == 0 {
		return base
	}
	return base + "?" + query.Encode()
}

// List readers may suppress explicitly non-public rows. Never expose a raw
// total for a page that failed a visibility check, nor claim it is complete.
type projector func(row) (data, error)

func projectRows(rows []row, project projector) ([]data, error) {
	items := make([]data, 0, len(rows))
	for _, r := range rows {
		if !r.visible() {
			continue
		}
		item, err := project(r)
		if err != nil {
			return nil, err
		}
		if item != nil {
			items = append(items, item)
		}
	}
	return items, nil
}

func pageResult(root row, key, totalKey string, page, size int, source string, project projector) (data, error) {
	if !root.publicOnly() {
		return nil, errData
	}
	rows, err := root.rows(key, size)
	total, ok := root.number(totalKey)
	if err != nil || !ok || total < int64(len(rows)) {
		return nil, errData
	}
	for k, n := range map[string]int{"page": page, "page_size": size} {
		if _, present := root[k]; present {
			if v, ok := root.number(k); !ok || int64(n) != v {
				return nil, errData
			}
		}
	}
	items, err := projectRows(rows, project)
	if err != nil {
		return nil, err
	}
	out := data{"source_url": source, "items": items, "page": page, "page_size": size, "returned": len(items)}
	if len(items) == len(rows) {
		out["total"], out["more"] = total, int64(size*page) < total
	} else {
		out["filtered"] = true
	}
	return out, nil
}
