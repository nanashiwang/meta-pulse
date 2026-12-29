package consent

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConcurrentDecisionAndOneTimeCode(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register())
	id := f.preview(a, browserA)
	// With identical simultaneous submissions exactly one succeeds. Do not
	// log response bodies (even the randomly generated test credentials).
	concurrent := func(makeRequest func() *http.Request, rejected int) []byte {
		t.Helper()
		var wg sync.WaitGroup
		const n = 32
		success := make(chan []byte, n)
		start := make(chan struct{})
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := makeRequest()
				<-start
				w := f.serve(r)
				switch w.Code {
				case 200:
					success <- w.Body.Bytes()
				case rejected:
				default:
					t.Errorf("unexpected status %d", w.Code)
				}
			}()
		}
		close(start)
		wg.Wait()
		if len(success) != 1 {
			t.Fatalf("wanted exactly one success, got %d", len(success))
		}
		return <-success
	}
	result := concurrent(func() *http.Request { return decision(id, browserA, true, []string{"profile.read"}) }, 404)
	var response map[string]string
	if json.Unmarshal(result, &response) != nil {
		t.Fatal("invalid consent response")
	}
	if len(f.s.db.Grants) != 1 {
		t.Fatal("concurrent approval created multiple grants")
	}
	v, ok := strings.CutPrefix(response["redirect_uri"], callback+"?")
	if !ok {
		t.Fatal("invalid redirect")
	}
	q, err := url.ParseQuery(v)
	if err != nil || !validDigest(q.Get("code")) {
		t.Fatal("invalid client callback")
	}
	form := a.exchange(q.Get("code"))
	result = concurrent(func() *http.Request { return tokenRequest(form) }, 400)
	var out struct {
		Token string `json:"access_token"`
	}
	if json.Unmarshal(result, &out) != nil || out.Token == "" {
		t.Fatal("missing token")
	}
	f.rejected(member(out.Token)) // the second valid presentation revokes it
	f.reopen()
	f.check(tokenRequest(form), 400)
}

func TestExclusiveExpiryAndCleanup(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register())
	id := f.preview(a, browserA)
	f.now = f.now.Add(consentLifetime * time.Second)
	f.check(previewRequest(id, browserA), 404)
	f.check(decision(id, browserA, true, []string{"profile.read"}), 404)
	if len(f.s.pending) != 0 {
		t.Fatal("expired consent retained")
	}
	code := f.approve(a, browserA, "profile.read")
	f.now = f.now.Add(codeLifetime * time.Second)
	f.check(tokenRequest(a.exchange(code)), 400)
	if len(f.grants(browserA)) != 0 {
		t.Fatal("expired code left an active grant")
	}
	token := f.issue(a, browserA, "profile.read")
	f.now = f.now.Add((tokenLifetime - 1) * time.Second)
	f.verify(token, "first", "profile.read")
	f.now = f.now.Add(time.Second)
	f.rejected(member(token))
	if len(f.s.db.Grants) != 0 || len(f.grants(browserA)) != 0 {
		t.Fatal("expired token left an active grant")
	}
	f.now = time.Unix(f.s.db.Clients[a.client].ExpiresAt-30, 0)
	last := f.issue(a, browserA, "profile.read")
	if !f.grants(browserA)[0].ExpiresAt.Equal(f.now.Add(30 * time.Second)) {
		t.Fatal("token outlives its registration")
	}
	f.now = f.now.Add(30 * time.Second)
	f.rejected(member(last))
	f.check(authorizeRequest(a.query()), 400)
	f.reopen()
	if len(f.s.db.Grants) != 0 || len(f.s.db.Clients) != 0 {
		t.Fatal("cleanup not committed")
	}
}

func TestPrivateSnapshotAndStorageFailure(t *testing.T) {
	f := setup(t)
	a := newFlow(f.register())
	id := f.preview(a, browserA)
	code := f.finish(a, decision(id, browserA, true, []string{"profile.read"}), true)
	token := f.exchange(a.exchange(code), "profile.read")
	path := filepath.Join(f.s.dir, stateName)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{id, code, token, browserA, a.verifier, testState} {
		if bytes.Contains(b, []byte(raw)) {
			t.Fatal("credential or private transaction data on disk")
		}
	}
	if !bytes.Contains(b, []byte(digest(code))) || !bytes.Contains(b, []byte(digest(token))) {
		t.Fatal("missing credential digests")
	}
	if entries, err := os.ReadDir(f.s.dir); err != nil || len(entries) != 1 {
		t.Fatal("unexpected files in private directory")
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{f.s.dir, path} {
			info, err := os.Stat(name)
			if err != nil || info.Mode().Perm()&0077 != 0 {
				t.Fatal("storage is not private")
			}
		}
	}
	if _, err := New("https://elsewhere.example", f.root, fakeIdentity); err == nil {
		t.Fatal("cross-issuer state reuse")
	}
	pending := f.preview(a, browserA)
	f.reopen()
	f.check(previewRequest(pending, browserA), 404)
	f.verify(token, "first", "profile.read")
	other := newFlow(f.register())
	otherCode := f.approve(other, browserA, "profile.read")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Use an existing regular file as the temp directory: deterministic on
	// Windows and on Unix even when running the tests as an administrator.
	f.s.dir = path
	f.check(tokenRequest(other.exchange(otherCode)), 503)
	f.rejected(member(token))
	f.check(request("GET", prefix+"grants", "", "", browserA), 503)
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed commit damaged previous snapshot")
	}
	f.reopen()
	f.verify(token, "first", "profile.read")
	f.exchange(other.exchange(otherCode), "profile.read")
	if os.WriteFile(path, []byte(`{"version":1}`), 0600) != nil {
		t.Fatal("could not create invalid state fixture")
	}
	if _, err := New(site, f.root, fakeIdentity); err == nil {
		t.Fatal("accepted corrupt state")
	}
}

func TestStaticClientPinnedToConfiguration(t *testing.T) {
	f := setup(t)
	path := filepath.Join(f.s.dir, "clients.json")
	config := `[{"client_id":"curated","client_name":"Editorial","redirect_uris":["https://app.example/cb"],"scope":"profile.read library.read"}]`
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{
		`null`, `[] null`, strings.Replace(config, "curated", "native_bad", 1), strings.Replace(config, "profile.read", "manage", 1),
		strings.Replace(config, "app.example", "*.example", 1), strings.Replace(config, "https://", "http://", 1),
		strings.Replace(config, "app.example", "somebody@app.example", 1), strings.Replace(config, "/cb", "/cb?next=url", 1),
		strings.Replace(config, `"client_id":`, `"client_id":"dup","client_id":`, 1),
		strings.Replace(config, `"client_id":`, `"client_secret":"unsupported","client_id":`, 1),
	} {
		write(bad)
		if _, err := New(site, f.root, fakeIdentity); err == nil {
			t.Fatal("accepted unsafe client configuration")
		}
	}
	write(config)
	f.reopen()
	a := newFlow("curated", "library.read")
	a.redirect = "https://app.example/cb"
	q := a.query()
	q.Set("scope", "draft.write")
	f.check(authorizeRequest(q), 400)
	q = a.query()
	q.Set("redirect_uri", a.redirect+"/")
	f.check(authorizeRequest(q), 400)
	token := f.issue(a, browserA, "library.read")
	f.reopen()
	f.verify(token, "first", "library.read")
	if items := f.grants(browserA); len(items) != 1 || items[0].Client != "Editorial" {
		t.Fatal("incorrect curated app label")
	}
	write(strings.Replace(config, "Editorial", "New Name", 1))
	f.reopen()
	f.rejected(member(token))
	write(config)
	f.reopen()
	f.rejected(member(token))
}

func TestInvalidConfiguration(t *testing.T) {
	root := t.TempDir()
	for _, origin := range []string{"", "http://example.org", "https://", "https://user@example.org", "https://example.org:0", "https://example.org:70000", site + "/other", site + "?", site + "#", site + "#x", site + "//", "https://*.example", "https://bad_host"} {
		if _, err := New(origin, root, fakeIdentity); err == nil {
			t.Fatal("accepted invalid origin")
		}
	}
	if _, err := New(site, root, nil); err == nil {
		t.Fatal("identity must be required")
	}
	if _, err := New(site, "", fakeIdentity); err == nil {
		t.Fatal("storage must be required")
	}
	if runtime.GOOS != "windows" {
		path := filepath.Join(root, "consent")
		if os.Mkdir(path, 0700) != nil || os.Chmod(path, 0755) != nil {
			t.Fatal("could not set up public directory")
		}
		if _, err := New(site, root, fakeIdentity); err == nil {
			t.Fatal("accepted shared directory")
		}
	}
}
