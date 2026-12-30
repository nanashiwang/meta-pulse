package consent

import (
	"context"
	"errors"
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

// Route the actual SDK's discovery, DCR and token requests to the in-memory
// mux. Neither the application nor the SDK can contact a real HTTP endpoint.
type sdkTransport struct{ f *fixture }

func (tr sdkTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != "example.org" {
		return nil, errors.New("unexpected destination")
	}
	if r.Body != nil {
		defer r.Body.Close()
	}
	w := tr.f.serve(r)
	if w.Code >= 400 {
		tr.f.Errorf("SDK %s %s: %d", r.Method, r.URL.Path, w.Code)
	}
	resp := w.Result()
	resp.Request = r
	return resp, nil
}

func TestSDKDiscoveryDCRAndScopeSelection(t *testing.T) {
	for _, test := range []struct {
		name      string
		configure []string
		first     []string
	}{
		{"minimal discovery", nil, []string{"profile.read"}},
		{"explicit first request", []string{"library.read", "draft.write"}, []string{"library.read", "draft.write"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := setup(t)
			expected := slices.Clone(test.first)
			slices.Sort(expected)
			metadata := &oauthex.ClientRegistrationMetadata{
				ClientName: "Example SDK", RedirectURIs: []string{callback},
				TokenEndpointAuthMethod: "none", GrantTypes: []string{"authorization_code", "refresh_token"},
				ResponseTypes: []string{"code"}, SoftwareVersion: "1.0",
			}
			// Only browser interaction is simulated. The SDK chooses its own
			// PKCE verifier and state and validates the issuer on the way back.
			browser := func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
				u, err := url.Parse(args.URL)
				if err != nil || u.Scheme+"://"+u.Host != site || u.Path != prefix+"authorize" || u.Query().Get("resource") != resource {
					t.Fatal("invalid discovered authorization URL")
				}
				w := f.check(httptest.NewRequestWithContext(ctx, http.MethodGet, args.URL, nil), 302)
				id := strings.TrimPrefix(w.Header().Get("Location"), "/connect?consent=")
				var view struct {
					Scopes []string `json:"scopes"`
				}
				f.decode(previewRequest(id, browserA), 200, &view)
				slices.Sort(view.Scopes) // Scope order is not significant.
				if !slices.Equal(view.Scopes, expected) {
					t.Fatal("unexpected scopes requested by the SDK")
				}
				var result map[string]string
				f.decode(decision(id, browserA, true, view.Scopes), 200, &result)
				redirect, err := url.Parse(result["redirect_uri"])
				if err != nil || redirect.Scheme+"://"+redirect.Host+redirect.Path != callback {
					t.Fatal("callback mismatch")
				}
				q := redirect.Query()
				return &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
			}
			cfg := &auth.AuthorizationCodeHandlerConfig{
				Client: &http.Client{Transport: sdkTransport{f}}, RequestRefreshToken: true,
				DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: metadata},
				AuthorizationCodeFetcher:        browser,
			}
			if test.configure != nil {
				cfg.ScopeFilter = func(discovered []string) []string {
					if !slices.Equal(discovered, []string{"profile.read"}) {
						t.Fatal("unexpected default discovery scopes")
					}
					return test.configure
				}
			}
			client, err := auth.NewAuthorizationCodeHandler(cfg)
			if err != nil {
				t.Fatal("could not initialize SDK")
			}
			challenge := func(status int, extra string) string {
				t.Helper()
				resp := &http.Response{StatusCode: status, Header: make(http.Header), Body: http.NoBody}
				resp.Header.Set("WWW-Authenticate", `Bearer resource_metadata="`+site+protectedMetadata+memberPath+`"`+extra)
				if err := client.Authorize(t.Context(), member(""), resp); err != nil {
					t.Fatalf("SDK authorization failed (%T)", err)
				}
				ts, err := client.TokenSource(t.Context())
				if err != nil || ts == nil {
					t.Fatal("no SDK token source")
				}
				tok, err := ts.Token()
				if err != nil || tok.RefreshToken == "" || tok.TokenType != "Bearer" {
					t.Fatal("unexpected SDK token result")
				}
				f.verify(tok.AccessToken, "first", expected...)
				// Advance the isolated clocks instead of sleeping for a real
				// access lifetime. Let the SDK's own token source do the POST.
				f.now = f.now.Add(30 * time.Minute)
				tok.Expiry = time.Now().Add(-time.Second)
				next, err := ts.Token()
				if err != nil || next.AccessToken == tok.AccessToken || next.RefreshToken == "" || next.RefreshToken == tok.RefreshToken {
					t.Fatal("SDK did not rotate the pair")
				}
				f.rejected(member(tok.AccessToken))
				f.verify(next.AccessToken, "first", expected...)
				return next.AccessToken
			}
			first := challenge(401, "")
			if test.configure == nil {
				expected = []string{"library.read", "profile.read"}
				challenge(403, `, error="insufficient_scope", scope="library.read"`)
				f.rejected(member(first))
				if len(f.s.db.Clients) != 1 || len(f.grants(browserA)) != 1 {
					t.Fatal("step-up should reuse the client registration")
				}
			}
		})
	}
}
