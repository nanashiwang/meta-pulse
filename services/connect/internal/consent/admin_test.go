package consent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

func TestAdminSDKDiscoveryIsolationAndRevocation(t *testing.T) {
	f := setup(t)
	memberIssuer := f.s
	memberToken := f.issue(newFlow(f.register()), browserA, defaultScope)
	current := true
	check := func(ctx context.Context, id string) bool { return current && id == "first" }
	s, err := NewAdmin(site, f.root, fakeIdentity, check)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return f.now }
	s.Register(f.mux)
	const base = prefix + "admin/"
	const target = site + AdminPath
	for _, p := range []string{prefix + "register", base + "register"} {
		f.check(request("POST", p, jsonType, `{"redirect_uris":["`+callback+`"],"scope":"profile.read admin.read"}`, ""), 400)
	}
	get := func(token string) *http.Request { return request("POST", AdminPath, jsonType, "{}", token) }
	issue := func() string {
		client, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
			Client:                          &http.Client{Transport: sdkTransport{f}},
			DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{ClientName: "Admin Test", RedirectURIs: []string{callback}, TokenEndpointAuthMethod: "none", GrantTypes: []string{"authorization_code"}, ResponseTypes: []string{"code"}}},
			ScopeFilter: func(discovered []string) []string {
				if !slices.Equal(discovered, []string{AdminRead}) {
					t.Fatal("unexpected admin discovery")
				}
				return []string{AdminRead, AdminRequest}
			},
			AuthorizationCodeFetcher: func(ctx context.Context, a *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
				u, e := url.Parse(a.URL)
				if e != nil || u.Path != base+"authorize" || u.Query().Get("resource") != target {
					t.Fatal("wrong issuer or audience")
				}
				w := f.check(httptest.NewRequestWithContext(ctx, "GET", a.URL, nil), 302)
				id, ok := strings.CutPrefix(w.Header().Get("Location"), "/connect?admin_consent=")
				if !ok || !validDigest(id) {
					t.Fatal("admin consent route")
				}
				f.check(request("GET", base+"consent?id="+id, "", "", browserB), 401)
				f.check(previewRequest(id, browserA), 404)
				f.check(request("GET", base+"consent?id="+id, "", "", browserA), 200)
				var result map[string]string
				f.decode(jsonRequest("admin/consent", browserA, map[string]any{"id": id, "allow": true, "scopes": []string{AdminRead, AdminRequest}}), 200, &result)
				redirect, _ := url.Parse(result["redirect_uri"])
				q := redirect.Query()
				if q.Get("iss") != site+"/connect/oauth/admin" {
					t.Fatal("issuer mismatch")
				}
				return &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		resp := &http.Response{StatusCode: 401, Header: make(http.Header), Body: http.NoBody}
		resp.Header.Set("WWW-Authenticate", `Bearer resource_metadata="`+site+protectedMetadata+AdminPath+`"`)
		if err = client.Authorize(t.Context(), get(""), resp); err != nil {
			t.Fatalf("admin SDK authorization failure: %v", err)
		}
		source, err := client.TokenSource(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		tok, err := source.Token()
		if err != nil || tok.RefreshToken != "" {
			t.Fatal("bad token")
		}
		return tok.AccessToken
	}
	token := issue()
	for _, r := range []*http.Request{get(memberToken), member(token), get(browserA)} {
		if _, _, e := s.Verify(r); e == nil {
			t.Fatal("accepted another resource")
		}
	}
	if _, _, e := memberIssuer.Verify(member(token)); e == nil {
		t.Fatal("admin token accepted as member")
	}
	if id, scopes, e := s.Verify(get(token)); e != nil || id != "first" || !slices.Equal(scopes, []string{AdminRead, AdminRequest}) {
		t.Fatal("unexpected principal")
	}
	current = false
	if _, _, e := s.Verify(get(token)); e == nil {
		t.Fatal("demotion ineffective")
	}
	current = true
	if _, _, e := s.Verify(get(token)); e == nil {
		t.Fatal("revived an old grant")
	}
	token = issue()
	f.now = f.now.Add(10 * time.Minute)
	if _, _, e := s.Verify(get(token)); e == nil {
		t.Fatal("expired grant")
	}
	token = issue()
	restarted, e := NewAdmin(site, f.root, fakeIdentity, check)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e := restarted.Verify(get(token)); e == nil {
		t.Fatal("admin grant survived restart")
	}
	f.verify(memberToken, "first", defaultScope)
}
func TestDisconnectExactAuthorizationSnapshot(t *testing.T) {
	f := setup(t)
	c := f.register()
	flow := newFlow(c, defaultScope)
	one := f.issue(flow, browserA, defaultScope)
	rows, _ := f.s.Applications()
	if len(rows) != 1 || rows[0].Count != 1 {
		t.Fatal("expected one app")
	}
	old := rows[0].Ref
	two := f.issue(flow, browserB, defaultScope)
	if f.s.Disconnect(old) {
		t.Fatal("reused stale decision")
	}
	f.verify(one, "first", defaultScope)
	f.verify(two, "second", defaultScope)
	rows, _ = f.s.Applications()
	raw, _ := json.Marshal(rows)
	for _, value := range []string{c, one, two, callback, "first", "second"} {
		if strings.Contains(string(raw), value) {
			t.Fatal("private data in app summary")
		}
	}
	if len(rows) != 1 || rows[0].Count != 2 || !f.s.Disconnect(rows[0].Ref) || f.s.Disconnect(rows[0].Ref) {
		t.Fatal("disconnect must be single-use")
	}
	f.rejected(member(one))
	f.rejected(member(two))
}

func TestAdminExchangeRejectsRoleLossAfterConsent(t *testing.T) {
	f := setup(t)
	active := true
	s, err := NewAdmin(site, f.root, fakeIdentity, func(context.Context, string) bool { return active })
	if err != nil {
		t.Fatal(err)
	}
	s.Register(f.mux)
	var reg map[string]any
	f.decode(jsonRequest("admin/register", "", map[string]any{"redirect_uris": []string{callback}}), 201, &reg)
	a := newFlow(reg["client_id"].(string), AdminRead)
	q := a.query()
	q.Set("resource", site+AdminPath)
	w := f.check(request("GET", s.base+"authorize?"+q.Encode(), "", "", ""), 302)
	id := strings.TrimPrefix(w.Header().Get("Location"), "/connect?admin_consent=")
	f.check(request("GET", s.base+"consent?id="+id, "", "", browserA), 200)
	var out map[string]string
	f.decode(jsonRequest("admin/consent", browserA, map[string]any{"id": id, "allow": true, "scopes": []string{AdminRead}}), 200, &out)
	result, _ := url.Parse(out["redirect_uri"])
	v := a.exchange(result.Query().Get("code"))
	v.Set("resource", site+AdminPath)
	active = false
	f.check(request("POST", s.base+"token", formType, v.Encode(), ""), 400)
	active = true
	f.check(request("POST", s.base+"token", formType, v.Encode(), ""), 400)
	if len(s.db.Grants) > 0 {
		t.Fatal("lost admin role but code survived")
	}
}
