package consent

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	site      = "https://example.org"
	resource  = site + "/mcp/member"
	callback  = "http://127.0.0.1:49167/cb"
	callback6 = "http://[::1]:49168/cb"
	jsonType  = "application/json"
	formType  = "application/x-www-form-urlencoded"
	browserA  = "answer-a"
	browserB  = "answer-b"
	testState = "a + b&not_a_field=42#ok"
)

func fakeIdentity(r *http.Request) (string, error) {
	if len(r.Header) != 1 || r.Body != http.NoBody {
		return "", errors.New("unexpected credential source")
	}
	switch r.Header.Get("Authorization") {
	case "Bearer " + browserA:
		return "first", nil
	case "Bearer " + browserB:
		return "second", nil
	default:
		return "", errors.New("private identity adapter failure")
	}
}

type fixture struct {
	*testing.T
	s    *Server
	mux  *http.ServeMux
	root string
	now  time.Time
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{T: t, root: t.TempDir(), now: time.Now().UTC().Truncate(time.Second)}
	f.reopen()
	return f
}

func (f *fixture) reopen() {
	f.Helper()
	s, err := New(site, f.root, fakeIdentity)
	if err != nil {
		f.Fatal(err)
	}
	s.now = func() time.Time { return f.now }
	if err := s.ConfigureSessions(func(bool) (SecurityPolicy, uint64) { return DefaultSecurityPolicy(), 0 }, func(context.Context, string) bool { return true }); err != nil {
		f.Fatal(err)
	}
	f.s = s
	f.mux = http.NewServeMux()
	s.Register(f.mux)
}

func request(method, path, media, body, session string) *http.Request {
	r := httptest.NewRequest(method, site+path, strings.NewReader(body))
	if media != "" {
		r.Header.Set("Content-Type", media)
	}
	if session != "" {
		r.Header.Set("Authorization", "Bearer "+session)
		if method == "POST" {
			r.Header.Set("Origin", site)
		}
	}
	return r
}

func (f *fixture) serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	return w
}

func (f *fixture) check(r *http.Request, want int) *httptest.ResponseRecorder {
	f.Helper()
	w := f.serve(r)
	if w.Code != want {
		f.Fatalf("%s %s: status %d, expected %d", r.Method, r.URL.Path, w.Code, want)
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Set-Cookie") != "" {
		f.Fatal("unsafe response headers")
	}
	if want >= 400 {
		var fields map[string]string
		if w.Header().Get("Location") != "" || json.Unmarshal(w.Body.Bytes(), &fields) != nil || len(fields) != 1 || fields["error"] == "" || strings.Contains(fields["error"], "private") {
			f.Fatal("unsafe error response")
		}
	}
	return w
}

func (f *fixture) decode(r *http.Request, status int, into any) {
	f.Helper()
	w := f.check(r, status)
	if !strings.HasPrefix(w.Header().Get("Content-Type"), jsonType) || json.Unmarshal(w.Body.Bytes(), into) != nil {
		f.Fatal("invalid JSON response")
	}
}

func jsonRequest(path, session string, body any) *http.Request {
	data, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	return request("POST", prefix+path, jsonType, string(data), session)
}

func (f *fixture) register() string {
	f.Helper()
	var reg map[string]any
	f.decode(jsonRequest("register", "", map[string]any{
		"client_name": "Test App", "redirect_uris": []string{callback, callback6},
		"application_type": "native", "token_endpoint_auth_method": "none",
		"grant_types": []string{"authorization_code"}, "response_types": []string{"code"},
	}), 201, &reg)
	id, _ := reg["client_id"].(string)
	if id == "" || reg["client_secret"] != nil || reg["token_endpoint_auth_method"] != "none" {
		f.Fatal("expected public registration")
	}
	return id
}

type flow struct {
	client, redirect, verifier, requested string
}

func newFlow(client string, requested ...string) flow {
	return flow{client: client, redirect: callback, verifier: randomID(), requested: strings.Join(requested, " ")}
}

func (a flow) query() url.Values {
	hash := sha256.Sum256([]byte(a.verifier))
	q := url.Values{
		"client_id": {a.client}, "redirect_uri": {a.redirect}, "response_type": {"code"},
		"resource": {resource}, "code_challenge_method": {"S256"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])}, "state": {testState},
	}
	if a.requested != "" {
		q.Set("scope", a.requested)
	}
	return q
}

func authorizeRequest(q url.Values) *http.Request {
	return request("GET", prefix+"authorize?"+q.Encode(), "", "", "")
}

func (f *fixture) begin(a flow) string {
	f.Helper()
	w := f.check(authorizeRequest(a.query()), 302)
	location := w.Header().Get("Location")
	id, ok := strings.CutPrefix(location, "/connect?consent=")
	if !ok || !validDigest(id) || w.Body.Len() != 0 {
		f.Fatal("not an opaque internal handoff")
	}
	return id
}

func previewRequest(id, who string) *http.Request {
	return request("GET", prefix+"consent?id="+id, "", "", who)
}

func (f *fixture) preview(a flow, who string) string {
	f.Helper()
	id := f.begin(a)
	var view struct {
		Client   string   `json:"client"`
		Redirect string   `json:"redirect_uri"`
		Scopes   []string `json:"scopes"`
	}
	f.decode(previewRequest(id, who), 200, &view)
	want := a.requested
	if want == "" {
		want = "profile.read"
	}
	if view.Client == "" || view.Redirect != a.redirect || strings.Join(view.Scopes, " ") != want {
		f.Fatal("incorrect preview")
	}
	if strings.HasPrefix(a.client, nativePrefix) && (!strings.Contains(view.Client, "未验证") || !strings.Contains(view.Client, "Test App")) {
		f.Fatal("native label missing untrusted status or client name")
	}
	return id
}

func decision(id, who string, allow bool, scopes []string) *http.Request {
	return jsonRequest("consent", who, map[string]any{"id": id, "allow": allow, "scopes": scopes})
}

func (f *fixture) finish(a flow, r *http.Request, allow bool) string {
	f.Helper()
	var out map[string]string
	f.decode(r, 200, &out)
	u, err := url.Parse(out["redirect_uri"])
	if err != nil || len(out) != 1 || strings.Split(out["redirect_uri"], "?")[0] != a.redirect {
		f.Fatal("callback target changed")
	}
	q := u.Query()
	if u.Fragment != "" || len(q) != 3 || q.Get("state") != testState || q.Get("iss") != site {
		f.Fatal("bad state or issuer binding")
	}
	if allow && !validDigest(q.Get("code")) || !allow && q.Get("error") != "access_denied" {
		f.Fatal("wrong decision response")
	}
	return q.Get("code")
}

func (f *fixture) approve(a flow, who string, chosen ...string) string {
	f.Helper()
	return f.finish(a, decision(f.preview(a, who), who, true, chosen), true)
}

func (a flow) exchange(code string) url.Values {
	return url.Values{"client_id": {a.client}, "redirect_uri": {a.redirect}, "grant_type": {"authorization_code"},
		"resource": {resource}, "code": {code}, "code_verifier": {a.verifier}}
}

func tokenRequest(v url.Values) *http.Request {
	return request("POST", prefix+"token", formType, v.Encode(), "")
}

func (f *fixture) exchange(v url.Values, wantScope string) string {
	f.Helper()
	var result map[string]any
	f.decode(tokenRequest(v), 200, &result)
	token, _ := result["access_token"].(string)
	lifetime, _ := result["expires_in"].(float64)
	if len(result) != 4 || token == "" || result["token_type"] != "Bearer" || result["scope"] != wantScope || lifetime <= 0 || lifetime > 1800 {
		f.Fatal("unexpected token response")
	}
	return token
}

func (f *fixture) issue(a flow, who string, chosen ...string) string {
	f.Helper()
	return f.exchange(a.exchange(f.approve(a, who, chosen...)), strings.Join(chosen, " "))
}

func member(token string) *http.Request {
	return request("POST", memberPath, jsonType, "{}", token)
}

func (f *fixture) verify(token, who string, want ...string) {
	f.Helper()
	subject, scopes, err := f.s.Verify(member(token))
	if err != nil || subject != who || !slices.Equal(scopes, want) {
		f.Fatal("incorrect verified principal or scopes")
	}
	scopes[0] = "changed by caller"
}

func (f *fixture) rejected(r *http.Request) {
	f.Helper()
	subject, scopes, err := f.s.Verify(r)
	if err == nil || subject != "" || scopes != nil {
		f.Fatal("expected rejection without a principal or scopes")
	}
}

func (f *fixture) grants(who string) []item {
	f.Helper()
	var out struct {
		Items []item `json:"items"`
	}
	f.decode(request("GET", prefix+"grants", "", "", who), 200, &out)
	if out.Items == nil {
		f.Fatal("items must be an array")
	}
	return out.Items
}

func revokeRequest(id, who string) *http.Request {
	return jsonRequest("revoke", who, map[string]string{"id": id})
}

func TestCodeFlowAndApplicationRevocation(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register(), "profile.read", "library.read", "inbox.read", "draft.write")
	b := newFlow(f.register())
	b.redirect = callback6
	one := f.issue(a, browserA, "library.read", "draft.write")
	two := f.issue(a, browserB, "inbox.read")
	three := f.issue(b, browserA, "profile.read")
	f.verify(one, "first", "library.read", "draft.write")
	f.verify(one, "first", "library.read", "draft.write") // result slices must not alias storage
	items := f.grants(browserA)
	if len(items) != 2 || len(f.grants(browserB)) != 1 {
		t.Fatal("grants not isolated by subject and application")
	}
	var id string
	for _, v := range items {
		if v.Client == "" || !v.ExpiresAt.Equal(f.now.Add(30*time.Minute)) || !validDigest(v.ID) {
			t.Fatal("invalid grant projection")
		}
		if slices.Equal(v.Scopes, []string{"library.read", "draft.write"}) {
			id = v.ID
		}
	}
	if id == "" {
		t.Fatal("not showing granted subset")
	}
	f.check(revokeRequest(id, browserB), 404)
	f.verify(one, "first", "library.read", "draft.write")
	pending := f.preview(a, browserA)
	var ok map[string]bool
	f.decode(revokeRequest(id, browserA), 200, &ok)
	if !ok["ok"] {
		t.Fatal("revocation not acknowledged")
	}
	f.check(decision(pending, browserA, true, []string{"profile.read"}), 404)
	f.reopen()
	f.rejected(member(one))
	f.verify(two, "second", "inbox.read")
	f.verify(three, "first", "profile.read")
	if len(f.grants(browserA)) != 1 {
		t.Fatal("wrong grants after revoke")
	}
}

func TestExplicitPreviewDenyAndReconsent(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register(), "profile.read", "draft.write")
	id := f.begin(a)
	chosen := []string{"profile.read"}
	f.check(decision(id, browserA, true, chosen), 404)
	f.check(previewRequest(id, browserA), 200)
	f.check(previewRequest(id, browserB), 404)
	f.check(decision(id, browserB, true, chosen), 404)
	for _, values := range [][]string{{}, {"inbox.read"}, {"profile.read", "profile.read"}, {"profile.read", "admin"}} {
		f.check(decision(id, browserA, true, values), 400)
	}
	f.finish(a, decision(id, browserA, false, []string{}), false)
	f.check(decision(id, browserA, true, chosen), 404)
	if len(f.grants(browserA)) != 0 {
		t.Fatal("denial created a grant")
	}
	first := f.issue(a, browserA, "draft.write")
	oldID := f.grants(browserA)[0].ID
	second := f.issue(a, browserA, "profile.read")
	f.rejected(member(first))
	f.verify(second, "first", "profile.read")
	if grants := f.grants(browserA); len(grants) != 1 || grants[0].ID != oldID {
		t.Fatal("re-consent must replace the application grant")
	}
	code := f.approve(a, browserA, "profile.read")
	f.check(revokeRequest(oldID, browserA), 200)
	f.check(tokenRequest(a.exchange(code)), 400)
}

func TestLastUseAndOwnerDisconnectAll(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register(), defaultScope)
	b := newFlow(f.register(), defaultScope)
	first := f.issue(a, browserA, defaultScope)
	other := f.issue(a, browserB, defaultScope)
	if grants := f.grants(browserA); len(grants) != 1 || grants[0].LastUsedAt != nil {
		t.Fatal("unused grant has activity")
	}
	f.verify(first, "first", defaultScope)
	f.reopen()
	if grants := f.grants(browserA); len(grants) != 1 || grants[0].LastUsedAt == nil || !grants[0].LastUsedAt.Equal(f.now) {
		t.Fatal("missing last-used time")
	}
	another := f.issue(b, browserA, defaultScope)
	pending := f.preview(b, browserA)
	f.check(jsonRequest("revoke-all", browserA, map[string]bool{"confirm": false}), 400)
	f.check(jsonRequest("revoke-all", browserA, map[string]bool{"confirm": true}), 200)
	f.check(previewRequest(pending, browserA), 404)
	f.reopen()
	f.rejected(member(first))
	f.rejected(member(another))
	f.verify(other, "second", defaultScope)
}

func TestGameConsentIsOptIn(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register(), "games.read")
	f.check(authorizeRequest(a.query()), 400)
	s, err := NewWithGames(site, f.root, fakeIdentity, true)
	if err != nil {
		t.Fatal(err)
	}
	f.s = s
	f.mux = http.NewServeMux()
	s.Register(f.mux)
	token := f.issue(a, browserA, "games.read")
	f.verify(token, "first", "games.read")
	f.reopen()
	f.rejected(member(token))
}
