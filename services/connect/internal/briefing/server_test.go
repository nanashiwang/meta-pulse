package briefing

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	site = "https://site.invalid"
	on   = `{"enabled":true}`
	off  = `{"enabled":false}`
)

func identity(r *http.Request) (string, bool, error) {
	switch r.Header.Get("Authorization") {
	case "Bearer mock-A":
		return "1001", true, nil
	case "Bearer mock-B":
		return "1002", true, nil
	case "Bearer mock-member":
		return "1001", false, nil // same subject, administrator role revoked
	case "Bearer mock-invalid":
		return "01001", true, nil
	case "Bearer mock-panic":
		panic("sensitive test identity failure")
	default:
		return "1001", true, errors.New("sensitive test identity failure")
	}
}

func setup(t *testing.T, dir string, read func(context.Context, string) (json.RawMessage, error)) (*Server, *http.ServeMux) {
	t.Helper()
	s, err := New(dir, identity, read)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Register(mux)
	return s, mux
}

func request(method, who, body string) *http.Request {
	r := httptest.NewRequest(method, site+path, strings.NewReader(body))
	if who != "" {
		r.Header.Set("Authorization", "Bearer mock-"+who)
	}
	r.Header.Set("Cookie", "browser=mock-cookie")
	if method == "POST" {
		r.Header.Set("Origin", site)
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	return r
}

func serve(t *testing.T, mux *http.ServeMux, r *http.Request, status int) string {
	t.Helper()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	body := strings.TrimSpace(w.Body.String())
	if w.Code != status || !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("%s: got %d %s, want %d with uncached JSON", r.Method, w.Code, body, status)
	}
	if strings.Contains(body, "sensitive") || strings.Contains(body, "mock-") || (status != 200 && strings.Contains(body, "items")) {
		t.Fatalf("unsafe response: %s", body)
	}
	return body
}

func settings(t *testing.T, mux *http.ServeMux, who, body string) response {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	raw := serve(t, mux, request(method, who, body), 200)
	var out response
	if json.Unmarshal([]byte(raw), &out) != nil || out.Items == nil || raw != string(encode(out)) {
		t.Fatalf("wrong response shape: %s", raw)
	}
	return out
}

func state(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "briefing", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"mock-", "sensitive", "Authorization", "Cookie", "daily", "summary", "first_full_day", "observed"} {
		if strings.Contains(string(data), bad) {
			t.Fatalf("unexpected %q in persisted state", bad)
		}
	}
	return string(data)
}

func TestAdminOnlyAndNoRequestDrivenReports(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	_, mux := setup(t, dir, func(context.Context, string) (json.RawMessage, error) {
		calls++
		return nil, errors.New("not expected")
	})
	if got := serve(t, mux, request("GET", "A", ""), 200); got != `{"enabled":false,"items":[]}` {
		t.Fatal(got)
	}
	if got := serve(t, mux, request("POST", "A", on), 200); got != `{"enabled":true,"items":[]}` {
		t.Fatal(got)
	}
	for who, status := range map[string]int{"": 401, "invalid": 401, "member": 403, "panic": 503, "failed": 401} {
		serve(t, mux, request("GET", who, ""), status)
		serve(t, mux, request("POST", who, off), status)
	}
	if !settings(t, mux, "A", "").Enabled || settings(t, mux, "B", "").Enabled {
		t.Fatal("settings crossed subjects or were mutated by a rejected request")
	}
	if calls != 0 {
		t.Fatal("browser requests must not generate a report")
	}
	if !strings.Contains(state(t, dir), "1001") {
		t.Fatal("missing opt-in after POST")
	}
	_, mux = setup(t, dir, goodReport)
	if !settings(t, mux, "A", "").Enabled || settings(t, mux, "A", off).Enabled || strings.Contains(state(t, dir), "1001") {
		t.Fatal("failed to restore or clear unprocessed opt-in")
	}
}

func TestStrictBrowserInput(t *testing.T) {
	_, mux := setup(t, t.TempDir(), goodReport)
	for _, body := range []string{"", `{}`, `null`, `[]`, `{"enabled":null}`, `{"enabled":"true"}`, `{"enabled":1}`,
		`{"Enabled":true}`, `{"enabled":true,"subject":"1002"}`, `{"enabled":false,"enabled":true}`,
		`{"enabled":false,"enabl\u0065d":true}`, on + `{}`, on + strings.Repeat(" ", 1024)} {
		serve(t, mux, request("POST", "A", body), 400)
	}
	for _, method := range []string{"PUT", "DELETE", "HEAD", "OPTIONS"} {
		serve(t, mux, request(method, "A", ""), 405)
	}
	for _, method := range []string{"GET", "POST"} {
		r := request(method, "A", "")
		r.URL.RawQuery = "id=1002"
		serve(t, mux, r, 400)
		r = request(method, "A", "")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		serve(t, mux, r, 403)
		r = request(method, "A", "")
		r.Header.Set("Origin", "https://other.invalid")
		serve(t, mux, r, 403)
	}
	r := request("POST", "A", on)
	r.Header.Del("Origin")
	serve(t, mux, r, 403)
	r.Header.Add("Origin", site)
	r.Header.Add("Origin", site)
	serve(t, mux, r, 403)
	for _, header := range []string{"Content-Type", "Content-Encoding"} {
		r := request("POST", "A", on)
		r.Header.Add(header, "text/plain")
		serve(t, mux, r, 400)
	}
	serve(t, mux, request("GET", "A", on), 400)
	if settings(t, mux, "A", "").Enabled {
		t.Fatal("invalid input enabled the job")
	}
}

func goodReport(context.Context, string) (json.RawMessage, error) {
	return encode(sample(time.Now())), nil
}
