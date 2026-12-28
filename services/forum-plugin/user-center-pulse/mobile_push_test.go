package pulse_user_center

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/mobilepush"
)

type pushStub struct {
	actor string
	cmd   mobilepush.Command
	err   error
}

func (s *pushStub) Enabled(_ context.Context, actor string) (bool, error) {
	s.actor = actor
	return true, s.err
}
func (s *pushStub) Apply(_ context.Context, actor, _ string, cmd mobilepush.Command) (bool, error) {
	s.actor, s.cmd = actor, cmd
	return cmd.Op == "register", s.err
}

const pushRegistration = `{"op":"register","installation_id":"example_installation_123","platform":"ios","token":"synthetic-fixture:abcdefgh","quiet_start":22,"quiet_end":8,"chat":false,"notifications":true}`

func TestMobilePushRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const path = "/answer/api/v1/metar/mobile/push"
	site := func() string { return "https://forum.invalid" }
	session := func(*gin.Context) (string, error) { return "12", nil }
	backend := &pushStub{}
	h := mobilePushHandler(backend, session, site)
	router := gin.New()
	router.GET(path, h)
	router.POST(path, h)
	call := func(r http.Handler, method, body string, change func(*http.Request), status int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "synthetic-session")
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("Origin", site())
		req.Header.Set("Idempotency-Key", "request_id_123")
		req.Header.Set("X-Metar-Request", "1")
		if change != nil {
			change(req)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "synthetic") || strings.Contains(w.Body.String(), "installation") {
			t.Fatalf("unexpected or unsafe response status %d, wanted %d", w.Code, status)
		}
		return w.Body.String()
	}
	if got := call(router, "GET", "", nil, 200); got != `{"data":{"enabled":true}}` || backend.actor != "12" {
		t.Fatal("wrong capability contract")
	}
	if got := call(router, "POST", pushRegistration, nil, 200); got != `{"data":{"registered":true}}` || backend.actor != "12" || backend.cmd.Chat || !backend.cmd.Notifications || backend.cmd.QuietStart != 22 || backend.cmd.QuietEnd != 8 {
		t.Fatal("wrong registration contract")
	}
	for _, body := range []string{
		`{"op":"remove","installation_id":"example_installation_123"}`,
		`{"op":"remove","installation_id":"example_installation_123","quiet_start":-1,"quiet_end":-1}`,
		strings.Replace(pushRegistration, "register", "remove", 1),
	} {
		if got := call(router, "POST", body, nil, 200); got != `{"data":{"registered":false}}` {
			t.Fatal("wrong removal contract")
		}
	}
	backend.actor = ""
	call(router, "GET", "", func(r *http.Request) { r.Header.Del("Authorization") }, 401)
	call(router, "POST", pushRegistration, func(r *http.Request) { r.Header.Add("Authorization", "other") }, 401)
	call(router, "POST", pushRegistration, func(r *http.Request) { r.Header.Del("X-Metar-Request") }, 403)
	call(router, "POST", pushRegistration, func(r *http.Request) { r.Header.Set("Origin", "https://elsewhere.invalid") }, 403)
	call(router, "POST", pushRegistration, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403)
	call(router, "POST", pushRegistration, func(r *http.Request) { r.Header.Del("Idempotency-Key") }, 400)
	call(router, "POST", pushRegistration, func(r *http.Request) { r.Header.Add("Idempotency-Key", "other") }, 400)
	call(router, "POST", pushRegistration, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, 400)
	call(router, "POST", pushRegistration, func(r *http.Request) { r.URL.RawQuery = "actor=3" }, 400)
	for _, body := range []string{
		pushRegistration + `{}`, strings.Repeat(" ", 8193) + pushRegistration,
		`{"user_id":"3",` + pushRegistration[1:], `{"op":"remove",` + pushRegistration[1:],
		`{"TOKEN":"other",` + pushRegistration[1:], strings.Replace(pushRegistration, "false", "null", 1),
		strings.Replace(pushRegistration, "22", "24", 1), strings.Replace(pushRegistration, "22", "-1", 1),
		strings.Replace(pushRegistration, `"quiet_start":22,`, "", 1), strings.Replace(pushRegistration, "ios", "web", 1),
		strings.Replace(pushRegistration, "synthetic-fixture:abcdefgh", "", 1),
		strings.Replace(pushRegistration, "synthetic-fixture", `synthetic\nfixture`, 1),
		strings.Replace(pushRegistration, "example_installation_123", "short", 1),
	} {
		call(router, "POST", body, nil, 400)
	}
	if backend.actor != "" {
		t.Fatal("invalid command reached backend")
	}
	for _, tc := range []struct {
		err    error
		status int
	}{{mobilepush.ErrAccount, 403}, {mobilepush.ErrConflict, 409}, {mobilepush.ErrLimit, 429}, {errors.New("synthetic provider diagnostic"), 503}} {
		backend.err = tc.err
		call(router, "POST", pushRegistration, nil, tc.status)
	}
	// Mount the actual plugin hook, not the mock, without production state.
	t.Setenv("METAR_MOBILE_PUSH_ENABLED", "")
	off := gin.New()
	new(UserCenter).registerMobilePush(off.Group("/answer/api/v1"), session, site)
	if got := call(off, "GET", "", nil, 200); got != `{"data":{"enabled":false}}` {
		t.Fatal("push enabled by default")
	}
	if got := call(off, "POST", pushRegistration, nil, 503); got != `{"error":"push_unavailable"}` {
		t.Fatal("disabled mutation must not appear successful")
	}
}
