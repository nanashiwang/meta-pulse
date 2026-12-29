package pulse_user_center

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/connect"
)

const connectTestURL = "http://forum/answer/api/v1/metar/connect/"
const activeBody = `{"subject":"42","view":"active","page":1}`

// Only synthetic credentials and injected readers. No Answer DB, cookie jar,
// live session, listener or network client in these tests.
type stubConnect struct {
	calls int
	who   string
	query connect.Query
	admin bool
	err   error
}

func (s *stubConnect) open() (connectReader, error) {
	s.calls++
	return s, nil
}
func (s *stubConnect) Identity(ctx context.Context, id string) (connect.Identity, error) {
	s.who = id
	return connect.Identity{Subject: id, Admin: s.admin}, s.err
}
func (s *stubConnect) Read(ctx context.Context, q connect.Query) (any, error) {
	s.query = q
	return map[string]bool{"active": true}, s.err
}

func connectRequest(body string) *http.Request {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(http.MethodGet, connectTestURL+"identity", nil)
		req.Header.Set("Authorization", "Bearer synthetic")
	} else {
		req = httptest.NewRequest(http.MethodPost, connectTestURL+"read", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Connect-Bridge", strings.Repeat("x", 32))
	}
	req.RemoteAddr = "172.29.0.2:40321"
	return req
}

func connectRun(t *testing.T, h gin.HandlerFunc, r *http.Request, status int) string {
	t.Helper()
	w := httptest.NewRecorder()
	w.Header().Set("Set-Cookie", "visit=synthetic")
	c, _ := gin.CreateTestContext(w)
	c.Request = r
	h(c)
	if w.Code != status || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("got status %d (expected %d), or unsafe response headers", w.Code, status)
	}
	body := w.Body.String()
	if strings.Contains(body, "synthetic") || strings.Contains(body, "private") || (status != 200 && strings.Contains(body, `"data"`)) {
		t.Fatal("response leaked a credential, a diagnostic, or partial state")
	}
	return body
}

func TestConnectRoutesSeparateNativeAndBridgeAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("FORUM_BINDING_GUARD_DSN", "")
	t.Setenv("METAR_MOBILE_PUSH_ENABLED", "")
	t.Setenv("CONNECT_BRIDGE_KEY", "")
	r := gin.New()
	uc := new(UserCenter)
	const base = "/answer/api/v1"
	uc.RegisterUnAuthRouter(r.Group(base))
	uc.RegisterAuthUserRouter(r.Group(base, func(c *gin.Context) { c.AbortWithStatus(401) }))
	for _, tc := range []struct {
		body, method string
		code         int
	}{
		{"", "GET", 401}, {activeBody, "POST", 503}, {"", "POST", 404}, {activeBody, "GET", 404},
	} {
		req := connectRequest(tc.body)
		req.Method = tc.method
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Errorf("%s %s: status %d", req.Method, req.URL.Path, w.Code)
		}
	}
}

func TestConnectPersonalLoginRejectsSwitchedAccounts(t *testing.T) {
	for _, tc := range []struct {
		record any
		want   bool
	}{
		{struct{ ExternalID string }{""}, true},
		{struct{ ExternalID string }{"123"}, true},
		{struct{ ExternalID string }{"admin-switch:42"}, false},
		{struct{ ExternalID int }{42}, false},
		{struct{}{}, false},
	} {
		if connectPersonalLogin(reflect.ValueOf(tc.record)) != tc.want {
			t.Fatal("unexpected connector decision")
		}
	}
}

func TestConnectIdentityUsesSessionAndLiveRoleOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &stubConnect{admin: true}
	session := func(*gin.Context) (string, error) { return "42", nil }
	h := connectIdentity(session, s.open)
	r := connectRequest("")
	r.Header.Set("X-User-ID", "9")
	r.Header.Set("X-Admin", "true")
	if got := connectRun(t, h, r, 200); got != `{"data":{"subject":"42","admin":true}}` || s.who != "42" {
		t.Fatalf("wrong identity: %s", got)
	}
	s.admin = false
	if got := connectRun(t, h, r, 200); got != `{"data":{"subject":"42","admin":false}}` || s.calls != 2 {
		t.Fatal("stale role")
	}
	s.err = connect.ErrInactive
	connectRun(t, h, r, 403)
	s.err = errors.New("private database failure")
	connectRun(t, h, r, 503)
	before := s.calls
	connectRun(t, connectIdentity(connectSession, s.open), r, 401)
	connectRun(t, connectIdentity(func(c *gin.Context) (string, error) {
		c.Set("ctxUuidKey", &struct {
			UserID, ExternalID      string
			UserStatus, EmailStatus int
		}{"42", "", 1, 1})
		return connectSession(c)
	}, s.open), r, 401)
	connectRun(t, connectIdentity(func(*gin.Context) (string, error) { return "42", errCommunityAccountUnavailable }, s.open), r, 403)
	connectRun(t, connectIdentity(func(*gin.Context) (string, error) { return "042", nil }, s.open), r, 401)
	for _, auth := range []string{"", "synthetic", "Bearer ", "Bearer a b", "Bearer a,b", "Bearer " + strings.Repeat("x", 8192)} {
		req := connectRequest("")
		req.Header.Set("Authorization", auth)
		connectRun(t, h, req, 401)
	}
	for _, tc := range []struct {
		change func(*http.Request)
		code   int
	}{
		{func(r *http.Request) { r.Header.Add("Authorization", "Bearer synthetic") }, 401},
		{func(r *http.Request) { r.Header.Set("X-Connect-Bridge", "synthetic") }, 400},
		{func(r *http.Request) { r.URL.RawQuery = "subject=9" }, 400},
		{func(r *http.Request) { r.URL.RawQuery = "Authorization=synthetic" }, 400},
		{func(r *http.Request) { r.ContentLength = 10 }, 400},
		{func(r *http.Request) { r.TransferEncoding = []string{"chunked"} }, 400},
	} {
		req := connectRequest("")
		tc.change(req)
		connectRun(t, h, req, tc.code)
	}
	if s.calls != before {
		t.Fatal("invalid session accessed store")
	}
}

func TestConnectBridgeKeyIsolationAndTransport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := new(stubConnect)
	uc := new(UserCenter)
	h := uc.connectRead(s.open)
	key := strings.Repeat("x", 32)
	for _, value := range []string{"", key[:31], " " + key, key + " ", key + ",other", key + "\n"} {
		t.Setenv("CONNECT_BRIDGE_KEY", value)
		connectRun(t, h, connectRequest(activeBody), 503)
	}
	t.Setenv("CONNECT_BRIDGE_KEY", key)
	for _, cfg := range []*Config{{AdminHMACSecret: key}, {PulseHMACSecret: key}, {SSOHMACSecret: key}, {SSOHMACSecretPrevious: key}, {CommunityBFFHMACSecret: key}} {
		uc.Config = cfg
		connectRun(t, h, connectRequest(activeBody), 503)
	}
	uc.Config = nil
	t.Setenv("METAR_INTEL_ADMIN_HMAC_SECRET", key)
	connectRun(t, h, connectRequest(activeBody), 503)
	t.Setenv("METAR_INTEL_ADMIN_HMAC_SECRET", "")
	t.Setenv("PULSE_FORUM_HMAC_SECRET_PREVIOUS", key)
	connectRun(t, h, connectRequest(activeBody), 503)
	t.Setenv("PULSE_FORUM_HMAC_SECRET_PREVIOUS", "")
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.Header.Del("X-Connect-Bridge") },
		func(r *http.Request) { r.Header.Set("X-Connect-Bridge", key[:31]+"y") },
		func(r *http.Request) { r.Header.Set("X-Connect-Bridge", key+" ") },
		func(r *http.Request) { r.Header.Add("X-Connect-Bridge", key) },
	} {
		req := connectRequest(activeBody)
		change(req)
		connectRun(t, h, req, 401)
	}
	for _, name := range []string{"Cookie", "Origin", "Referer", "Authorization", "Sec-Fetch-Site", "Sec-Fetch-Mode", "Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-IP", "Proxy-Authorization"} {
		req := connectRequest(activeBody)
		req.Header.Set(name, "synthetic")
		connectRun(t, h, req, 403)
	}
	for _, peer := range []string{"203.0.113.2:3141", "[2001:db8::42]:3172", "not-an-address"} {
		req := connectRequest(activeBody)
		req.RemoteAddr = peer
		connectRun(t, h, req, 403)
	}
	r := connectRequest(activeBody)
	r.Host = "public.test"
	connectRun(t, h, r, 403)
	if s.calls != 0 {
		t.Fatal("untrusted request accessed store")
	}
	r = connectRequest(activeBody)
	if got := connectRun(t, h, r, 200); got != `{"data":{"active":true}}` || s.query != (connect.Query{Subject: "42", View: "active", Page: 1}) {
		t.Fatalf("wrong active contract: %s", got)
	}
	s.err = connect.ErrInactive
	connectRun(t, h, connectRequest(activeBody), 403)
	s.err = errors.New("private SQL error")
	connectRun(t, h, connectRequest(activeBody), 503)
	connectRun(t, uc.connectRead(func() (connectReader, error) { return nil, errors.New("private configuration") }), connectRequest(activeBody), 503)
}

func TestConnectReadStrictInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("CONNECT_BRIDGE_KEY", strings.Repeat("x", 32))
	s := new(stubConnect)
	h := new(UserCenter).connectRead(s.open)
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.URL.RawQuery = "subject=9" },
		func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		func(r *http.Request) { r.Header.Add("Content-Type", "application/json") },
		func(r *http.Request) { r.Header.Set("Content-Encoding", "gzip") },
		func(r *http.Request) { r.ContentLength = 1025 },
	} {
		req := connectRequest(activeBody)
		change(req)
		connectRun(t, h, req, 400)
	}
	for _, body := range []string{
		" ", "{}", "null", "[]", activeBody + "{}", activeBody + "\xff", activeBody + strings.Repeat(" ", 1024),
		`{"subject":"42","view":"active"}`, `{"subject":"42","view":"active","page":null}`,
		`{"Subject":"42","view":"active","page":1}`, `{"subject":"42","view":"active","page":1,"user_id":"9"}`,
		`{"subject":"42","view":"active","page":1,"subject":"9"}`, `{"subject":"42","view":"active","page":1,"\u0070age":1}`,
		`{"subject":"42","view":"active","page":1.0}`, `{"subject":"42","view":"active","page":"1"}`,
		`{"subject":42,"view":"active","page":1}`, `{"subject":"42","view":"chat","page":1}`,
		`{"subject":"42","view":"events","page":0}`, `{"subject":"42","view":"events","page":101}`,
		`{"subject":"42","view":"events","page":1,"event_id":5}`, `{"subject":"42","view":"events","page":1,"roster":true}`,
		`{"subject":"42","view":"profile","page":2}`, `{"subject":"42","view":"posts","page":101}`,
	} {
		r := connectRequest(body)
		r.ContentLength = -1
		connectRun(t, h, r, 400)
	}
	if s.calls != 0 {
		t.Fatal("malformed input accessed store")
	}
	for _, view := range []string{"active", "profile", "growth", "week", "posts", "answers", "bookmarks", "following", "notifications", "events"} {
		req := connectRequest(strings.Replace(activeBody, "active", view, 1))
		connectRun(t, h, req, 200)
		if s.query.Subject != "42" || s.query.View != view || s.query.Page != 1 {
			t.Fatal("wrong query")
		}
	}
}
