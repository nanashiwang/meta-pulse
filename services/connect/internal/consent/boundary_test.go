package consent

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestDiscoveryAndMethodBoundaries(t *testing.T) {
	f := setup(t)
	for _, path := range []string{"/.well-known/oauth-protected-resource/mcp/member", "/.well-known/oauth-protected-resource"} {
		var doc struct {
			Resource string   `json:"resource"`
			Servers  []string `json:"authorization_servers"`
			Scopes   []string `json:"scopes_supported"`
			Methods  []string `json:"bearer_methods_supported"`
		}
		r := request("GET", path, "", "", "")
		r.Header.Set("X-Forwarded-Host", "other.example")
		f.decode(r, 200, &doc)
		if doc.Resource != resource || !slices.Equal(doc.Servers, []string{site}) || !slices.Equal(doc.Methods, []string{"header"}) || !slices.Equal(doc.Scopes, []string{"profile.read"}) {
			t.Error("invalid or over-broad resource metadata")
		}
	}
	var meta map[string]json.RawMessage
	f.decode(request("GET", "/.well-known/oauth-authorization-server", "", "", ""), 200, &meta)
	for key, want := range map[string]string{"issuer": site, "authorization_endpoint": site + prefix + "authorize", "token_endpoint": site + prefix + "token", "registration_endpoint": site + prefix + "register"} {
		var v string
		if json.Unmarshal(meta[key], &v) != nil || v != want {
			t.Errorf("wrong %s", key)
		}
	}
	for key, want := range map[string][]string{
		"scopes_supported":                 {"profile.read", "library.read", "inbox.read", "draft.write"},
		"code_challenge_methods_supported": {"S256"}, "response_types_supported": {"code"},
		"token_endpoint_auth_methods_supported": {"none"}, "grant_types_supported": {"authorization_code", "refresh_token"},
	} {
		var v []string
		if json.Unmarshal(meta[key], &v) != nil || !slices.Equal(v, want) {
			t.Errorf("wrong %s", key)
		}
	}
	if string(meta["authorization_response_iss_parameter_supported"]) != "true" || meta["revocation_endpoint"] != nil || meta["client_id_metadata_document_supported"] != nil {
		t.Fatal("incorrect advertised capabilities")
	}
	for _, name := range []string{"authorize", "token", "register", "revoke", "consent", "grants"} {
		w := f.check(request("HEAD", prefix+name, "", "", ""), 405)
		if w.Header().Get("Allow") == "" {
			t.Error("missing method list")
		}
	}
	for _, path := range []string{"/mcp/member", "/connect", "/connect/oauth/other"} {
		if f.serve(request("GET", path, "", "", "")).Code != 404 {
			t.Error("mounted unrelated route")
		}
	}
	r := request("GET", serverMetadata, "", "", "")
	r.Host = "elsewhere.example"
	f.check(r, 400)
	f.check(request("GET", prefix+"%67rants", "", "", browserA), 400)
}

func TestRestrictedNativeRegistration(t *testing.T) {
	f := setup(t)
	for _, redirect := range []string{
		"", "http://localhost:9000/cb", "https://remote.example/cb", "https://127.0.0.1/cb",
		"http://127.0.0.1.remote.example/cb", "http://127.0.0.1@remote.example/cb", "http://name@127.0.0.1/cb",
		"http://0.0.0.0/cb", "http://127.1/cb", "http://2130706433/cb", "http://[::ffff:127.0.0.1]/cb",
		"http://[::1%25zone]:8181/cb", "http://[::]/cb", "http://127.0.0.1:0/", "http://127.0.0.1:70000/",
		"http://127.0.0.1:/", "http://127.0.0.1:08181/", "//127.0.0.1/cb", "my.app:/cb", callback + "#", callback + "#code",
		callback + "?next=x", callback + "?", callback + "/*", callback + "%2f", callback + "//test", callback + "/../x", callback + "\\x",
	} {
		f.check(jsonRequest("register", "", map[string]any{"redirect_uris": []string{callback, redirect}}), 400)
	}
	for key, value := range map[string]any{
		"application_type": "web", "token_endpoint_auth_method": "client_secret_basic", "grant_types": []string{"password"},
		"response_types": []string{"token"}, "client_name": "bad\u202ename", "scope": "profile.read other",
		"client_id": "reserved", "client_secret": "not-a-credential", "software_statement": "unsupported",
		"logo_uri": true, "jwks_uri": "https://untrusted.invalid/", "request_uris": []string{callback},
	} {
		f.check(jsonRequest("register", "", map[string]any{"redirect_uris": []string{callback}, key: value}), 400)
	}
	if len(f.s.db.Clients) != 0 {
		t.Fatal("failed registrations persisted")
	}
	var reply struct {
		ID string `json:"client_id"`
	}
	f.decode(jsonRequest("register", "", map[string]any{"redirect_uris": []string{callback}, "scope": "profile.read"}), 201, &reply)
	f.check(authorizeRequest(newFlow(reply.ID, "draft.write").query()), 400)
	f.check(authorizeRequest(newFlow(reply.ID).query()), 302)
}

func TestAuthorizationParameterBinding(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register())
	for _, key := range []string{"client_id", "redirect_uri", "response_type", "code_challenge", "code_challenge_method", "resource"} {
		q := a.query()
		q.Del(key)
		f.check(authorizeRequest(q), 400)
	}
	for key, values := range map[string][]string{
		"client_id":     {"https://untrusted.invalid/metadata", "unregistered"},
		"redirect_uri":  {callback + "/", callback + "?", callback + "#", strings.Replace(callback, "cb", "CB", 1), strings.Replace(callback, "49167", "49166", 1), "http://127.0.0.1:49167/%63b"},
		"response_type": {"token", "id_token", "code token"}, "response_mode": {"fragment"},
		"resource":              {site, resource + "/", resource + "?", resource + "#", site + "/mcp", site + "/mcp/%6dember", "https://other.example/mcp/member"},
		"code_challenge_method": {"plain", "s256"}, "code_challenge": {"short", randomID() + "=", strings.Repeat("_", 43), strings.Repeat("~", 43)},
		"scope": {"profile.read profile.read", "draft.write  profile.read", "inbox.read\tprofile.read", "admin"},
		"state": {"state\n", strings.Repeat("x", 1025)}, "request_uri": {"https://untrusted.invalid/"},
	} {
		for _, value := range values {
			q := a.query()
			q.Set(key, value)
			f.check(authorizeRequest(q), 400)
		}
	}
	for key := range a.query() {
		q := a.query()
		q.Add(key, q.Get(key))
		f.check(authorizeRequest(q), 400)
	}
	if len(f.s.pending) != 0 {
		t.Fatal("invalid request created a consent")
	}
	if f.begin(a) == f.begin(a) {
		t.Fatal("handoff reused")
	}
}

func TestTokenBindingReplayAndRestart(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register())
	a.verifier = strings.Repeat("a", 124) + "-._~" // maximum length, full RFC 7636 alphabet
	code := f.approve(a, browserA, "profile.read")
	f.reopen()
	for key, values := range map[string][]string{
		"client_id": {f.register()}, "redirect_uri": {"", callback6, callback + "/"}, "code": {randomID()},
		"code_verifier": {randomID(), strings.Repeat("a", 42), strings.Repeat("b", 129), randomID() + "="},
		"resource":      {resource + "/", site + "/mcp", "https://other.example/mcp/member"},
		"grant_type":    {"refresh_token"}, "scope": {"draft.write"}, "client_secret": {"unsupported"},
	} {
		for _, value := range values {
			v := a.exchange(code)
			v.Set(key, value)
			f.check(tokenRequest(v), 400)
		}
	}
	for key := range a.exchange(code) {
		v := a.exchange(code)
		v.Add(key, v.Get(key))
		f.check(tokenRequest(v), 400)
		if key != "redirect_uri" {
			v.Del(key)
			f.check(tokenRequest(v), 400)
		}
	}
	for _, header := range []string{"Cookie", "Authorization", "Proxy-Authorization"} {
		r := tokenRequest(a.exchange(code))
		r.Header.Set(header, "not-allowed")
		f.check(r, 400)
	}
	v := a.exchange(code)
	f.check(request("POST", prefix+"token?"+url.Values{"client_id": {a.client}}.Encode(), formType, v.Encode(), ""), 400)
	v.Del("redirect_uri") // OAuth 2.1; authorization is still bound to the original callback.
	token := f.exchange(v, "profile.read")
	f.reopen()
	badProof := a.exchange(code)
	badProof.Set("code_verifier", randomID())
	f.check(tokenRequest(badProof), 400)
	f.verify(token, "first", "profile.read")
	var replay map[string]string
	f.decode(tokenRequest(a.exchange(code)), 400, &replay)
	if replay["error"] != "invalid_grant" {
		t.Fatal("unexpected replay error")
	}
	f.reopen()
	f.rejected(member(token))
	if len(f.grants(browserA)) != 0 {
		t.Fatal("replayed code's grant survived restart")
	}
}

func TestMCPRejectsMixedCredentialsAndWrongTarget(t *testing.T) {
	f := setup(t)
	token := f.issue(newFlow(f.register()), browserA, "profile.read")
	f.s.identity = func(*http.Request) (string, error) { t.Fatal("Answer authentication called"); return "", nil }
	f.rejected(nil)
	for _, value := range []string{"", browserA, "Bearer " + token, token + ", other", token + " "} {
		f.rejected(member(value))
	}
	for _, path := range []string{"/mcp", memberPath + "/", memberPath + "?access_token=foo", memberPath + "?other=value", "/mcp/%6dember"} {
		f.rejected(request("POST", path, jsonType, "{}", token))
	}
	for key, value := range map[string]string{"Authorization": "Bearer " + browserA, "Cookie": "visit=browser", "Proxy-Authorization": "other", "Origin": "https://other.example"} {
		r := member(token)
		r.Header.Add(key, value)
		f.rejected(r)
	}
	r := member(token)
	r.Host = "other.example"
	r.Header.Set("X-Forwarded-Host", "example.org")
	f.rejected(r)
	r = member(token)
	r.URL.Scheme = "http"
	f.rejected(r)
	f.check(request("GET", prefix+"grants", "", "", token), 401)
	f.verify(token, "first", "profile.read")
}

func TestBrowserIdentityAndOrigin(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register())
	id := f.begin(a)
	r := previewRequest(id, "")
	r.Header.Set("Cookie", "visit=browser")
	f.check(r, 401)
	r = previewRequest(id, browserA)
	r.Header.Add("Authorization", "Bearer "+browserB)
	f.check(r, 401)
	r = previewRequest(id, browserA)
	r.Header.Set("Origin", "https://other.example")
	f.check(r, 403)
	r = previewRequest(id, browserA)
	r.Header.Set("Sec-Fetch-Site", "same-site")
	f.check(r, 403)
	r = previewRequest(id, browserA)
	r.Header.Set("Cookie", "visit=browser")
	r.Header.Set("X-User-ID", "second")
	f.check(r, 200)
	for _, values := range [][]string{nil, {""}, {"null"}, {site + "/"}, {site, site}, {site + ".elsewhere"}} {
		for _, r := range []*http.Request{decision(id, browserA, true, []string{"profile.read"}), revokeRequest(id, browserA)} {
			r.Header["Origin"] = values
			f.check(r, 403)
		}
	}
	f.check(previewRequest(id+"&id="+id, browserA), 400)
	f.check(previewRequest(id+"&subject=second", browserA), 400)
	f.check(request("GET", prefix+"grants?user_id=first", "", "", browserA), 400)
	f.check(previewRequest(id, "invalid"), 401)
	f.s.identity = func(*http.Request) (string, error) { return "  ", nil }
	f.check(previewRequest(id, browserA), 401)
	f.s.identity = func(*http.Request) (string, error) { return "first", errors.New("private detail") }
	f.check(previewRequest(id, browserA), 401)
}

func TestStrictAndBoundedRequests(t *testing.T) {
	f := setup(t)
	id := f.preview(newFlow(f.register()), browserA)
	for _, tail := range []string{
		`"allow":true,"scopes":["profile.read"],"subject":"second"}`, `"Allow":false}`,
		`"allow":true,"\u0061llow":false}`, `"allow":false,"id":"again"}`, `"allow":null}`,
		`"allow":"false"}`, `"allow":true,"scopes":null}`, `"scopes":[]}`, `"allow":false} {}`, `"allow":false`,
	} {
		f.check(request("POST", prefix+"consent", jsonType, `{"id":"`+id+`",`+tail, browserA), 400)
	}
	for _, media := range []string{"", "text/plain", formType, "application/json; charset=utf-16"} {
		f.check(request("POST", prefix+"consent", media, `{"id":"`+id+`","allow":false}`, browserA), 400)
	}
	for _, name := range []string{"register", "consent", "revoke", "token"} {
		media, who := jsonType, browserA
		if name == "register" {
			who = ""
		}
		if name == "token" {
			media, who = formType, ""
		}
		for _, streaming := range []bool{false, true} {
			r := request("POST", prefix+name, media, strings.Repeat(" ", maxBody+1), who)
			if streaming {
				r.ContentLength = -1
			}
			f.check(r, 400)
		}
	}
	f.check(request("GET", prefix+"authorize?"+strings.Repeat("a", maxQuery+1), "", "", ""), 400)
	f.check(previewRequest(id, browserA), 200)
}

func TestDCRNarrowsMetadata(t *testing.T) {
	f := setup(t)
	for _, grants := range [][]string{{"refresh_token"}, {"authorization_code", "client_credentials"}, {"authorization_code", "authorization_code"}, {}} {
		f.check(jsonRequest("register", "", map[string]any{"redirect_uris": []string{callback}, "grant_types": grants}), 400)
	}
	const ignored = "https://untrusted.invalid/never-used"
	reg := map[string]any{
		"client_name": "Native Example", "redirect_uris": []string{callback},
		"token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "software_id": "unknown", "software_version": "2.0",
		"sdk_hint": map[string]string{"ignore": ignored}, "logo_uri": ignored, "client_uri": ignored, "policy_uri": ignored, "tos_uri": ignored, "contacts": []string{"ignored"},
	}
	w := f.check(jsonRequest("register", "", reg), 201)
	var data map[string]json.RawMessage
	if json.Unmarshal(w.Body.Bytes(), &data) != nil || string(data["grant_types"]) != `["authorization_code","refresh_token"]` || string(data["application_type"]) != `"native"` {
		t.Fatal("registration dropped the requested renewal capability")
	}
	for _, key := range []string{"sdk_hint", "client_uri", "logo_uri", "policy_uri", "tos_uri", "contacts", "software_id", "software_version", "client_secret", "registration_access_token"} {
		if data[key] != nil {
			t.Error("returned unnecessary metadata")
		}
	}
	b, err := f.s.readFile(stateName)
	if err != nil || strings.Contains(string(b), ignored) {
		t.Fatal("retained untrusted presentation metadata")
	}
	f.check(tokenRequest(url.Values{"grant_type": {"refresh_token"}, "resource": {resource}}), 400)
}

func TestOAuthOptionalExtensionsCannotChangeGrant(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register())
	q := a.query()
	q.Set("scope", "")
	q.Set("prompt", "consent")
	q.Set("ext_client_hint", "ignored")
	w := f.check(authorizeRequest(q), 302)
	id := strings.TrimPrefix(w.Header().Get("Location"), "/connect?consent=")
	var view struct {
		Scopes []string `json:"scopes"`
	}
	f.decode(previewRequest(id, browserA), 200, &view)
	if !slices.Equal(view.Scopes, []string{"profile.read"}) {
		t.Fatal("optional fields affected the default scope")
	}
	code := f.finish(a, decision(id, browserA, true, view.Scopes), true)
	v := a.exchange(code)
	v.Set("ext_hint", "ignored")
	token := f.exchange(v, "profile.read")
	f.verify(token, "first", "profile.read")
}
