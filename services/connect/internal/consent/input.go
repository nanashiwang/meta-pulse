package consent

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxBody = 16 << 10

func readBody(r *http.Request, want string) ([]byte, bool) {
	if r.Body == nil || r.ContentLength > maxBody || len(r.Header.Values("Content-Type")) != 1 || len(r.Header.Values("Content-Encoding")) != 0 {
		return nil, false
	}
	media, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != want || (len(params) > 0 && (len(params) != 1 || !strings.EqualFold(params["charset"], "utf-8"))) {
		return nil, false
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	return b, err == nil && len(b) <= maxBody && utf8.Valid(b)
}

// Decode only exact, unique keys. encoding/json's struct decoder otherwise
// accepts case aliases, null scalars and duplicate last-wins fields.
// nil entries forbid fields outright. Only DCR may ignore extensions.
func object(b []byte, fields map[string]any, ignoreUnknown bool) bool {
	dec := json.NewDecoder(bytes.NewReader(b))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return false
	}
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		dest, known := fields[name]
		if err != nil || !ok || (known && dest == nil) || (!known && !ignoreUnknown) {
			return false
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil || (known && (bytes.Equal(value, []byte("null")) || json.Unmarshal(value, dest) != nil)) {
			return false
		}
		fields[name] = nil // a second occurrence is invalid, including extensions
	}
	end, err := dec.Token()
	return err == nil && end == json.Delim('}') && dec.Decode(new(any)) == io.EOF
}

func jsonBody(r *http.Request, fields map[string]any) bool {
	b, ok := readBody(r, "application/json")
	return ok && object(b, fields, false)
}

// Parse one OAuth source, never the query/body union produced by ParseForm.
// OAuth 2.1 §§3.1–3.2: ignore unknown extensions and empty values. Refuse
// unsupported credential/indirection modes rather than silently downgrade them.
func oauthParams(raw string) (url.Values, bool) {
	v, err := url.ParseQuery(raw)
	if err != nil {
		return nil, false
	}
	for k, vs := range v {
		if len(vs) != 1 || !utf8.ValidString(vs[0]) {
			return nil, false
		}
		if vs[0] == "" && k != "redirect_uri" && k != "resource" && k != "refresh_token" {
			delete(v, k)
			continue
		}
		switch k {
		case "request", "request_uri", "client_secret", "client_assertion", "client_assertion_type", "access_token", "password":
			return nil, false
		}
	}
	return v, true
}

func unreserved(value, extra string) bool {
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~", c) || strings.ContainsRune(extra, c)) {
			return false
		}
	}
	return value != ""
}

func subset(chosen, allowed []string) bool {
	if len(chosen) == 0 || len(chosen) > len(allowed) {
		return false
	}
	for i, scope := range chosen {
		if !slices.Contains(allowed, scope) || slices.Contains(chosen[:i], scope) {
			return false
		}
	}
	return true
}
