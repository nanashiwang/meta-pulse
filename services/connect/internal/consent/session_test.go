package consent

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type sessionPair struct {
	Access    string `json:"access_token"`
	Refresh   string `json:"refresh_token"`
	Remaining int64  `json:"expires_in"`
	Scope     string `json:"scope"`
}

func (f *fixture) renewable() string {
	f.Helper()
	var reg struct {
		ID string `json:"client_id"`
	}
	f.decode(request("POST", f.s.base+"register", jsonType, `{"client_name":"Test App","redirect_uris":["`+callback+`"],"grant_types":["authorization_code","refresh_token"]}`, ""), 201, &reg)
	if reg.ID == "" {
		f.Fatal("missing app ID")
	}
	return reg.ID
}

func (f *fixture) session(a flow, chosen ...string) sessionPair {
	f.Helper()
	q := a.query()
	q.Set("resource", f.s.resource)
	w := f.check(request("GET", f.s.base+"authorize?"+q.Encode(), "", "", ""), 302)
	_, id, _ := strings.Cut(w.Header().Get("Location"), "=")
	var view struct {
		Session struct {
			Refresh bool           `json:"refresh"`
			Limits  map[string]int `json:"scope_minutes"`
			Access  int64          `json:"access_minutes"`
			Idle    int            `json:"idle_minutes"`
		} `json:"session"`
	}
	f.decode(request("GET", f.s.base+"consent?id="+id, "", "", browserA), 200, &view)
	if !view.Session.Refresh || view.Session.Access*60 != f.s.accessLifetime() || len(view.Session.Limits) != len(strings.Fields(a.requested)) {
		f.Fatal("incomplete preview")
	}
	if (f.s.admin != nil) != (view.Session.Idle != 0) {
		f.Fatal("incorrect inactivity preview")
	}
	var out map[string]string
	f.decode(jsonRequest(strings.TrimPrefix(f.s.base, prefix)+"consent", browserA, map[string]any{"id": id, "allow": true, "scopes": chosen}), 200, &out)
	u, err := url.Parse(out["redirect_uri"])
	if err != nil {
		f.Fatal("bad redirect")
	}
	v := a.exchange(u.Query().Get("code"))
	v.Set("resource", f.s.resource)
	var pair sessionPair
	f.decode(request("POST", f.s.base+"token", formType, v.Encode(), ""), 200, &pair)
	if pair.Access == "" || pair.Refresh == "" || pair.Scope != strings.Join(chosen, " ") || pair.Remaining != f.s.accessLifetime() {
		f.Fatal("unexpected initial pair")
	}
	return pair
}

func refreshForm(clientID, token string) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "resource": {resource}, "client_id": {clientID}, "refresh_token": {token}}
}

func (f *fixture) rotate(app string, pair sessionPair, want int) sessionPair {
	f.Helper()
	v := refreshForm(app, pair.Refresh)
	v.Set("resource", f.s.resource)
	var next sessionPair
	f.decode(request("POST", f.s.base+"token", formType, v.Encode(), ""), want, &next)
	if want == 200 && (next.Access == "" || next.Refresh == "" || next.Access == pair.Access || next.Refresh == pair.Refresh || next.Scope != pair.Scope || next.Remaining <= 0) {
		f.Fatal("did not rotate both credentials")
	}
	return next
}

func TestRenewableGrantDeadlinesAndReplayAcrossRestart(t *testing.T) {
	f := setup(t)
	app := f.renewable()
	a := newFlow(app, defaultScope, "library.read")
	pair := f.session(a, defaultScope)
	started := f.now
	f.rejected(member(pair.Refresh))
	rows := f.grants(browserA)
	if len(rows) != 1 || !rows[0].Refresh || !rows[0].ExpiresAt.Equal(started.Add(24*time.Hour)) || rows[0].IdleExpiresAt != nil {
		t.Fatal("wrong absolute session deadline")
	}
	data, err := f.s.readFile(stateName)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range append([]string{pair.Access, pair.Refresh}, strings.Split(strings.TrimPrefix(pair.Refresh, refreshPrefix), ".")...) {
		if bytes.Contains(data, []byte(s)) {
			t.Fatal("stored a raw credential")
		}
	}
	for k, values := range map[string][]string{"client_id": {"", f.register()}, "resource": {"", site + AdminPath}, "scope": {"library.read", defaultScope + " library.read"}, "code_verifier": {a.verifier}, "code": {randomID()}, "redirect_uri": {callback}, "refresh_token": {pair.Access, "bad"}} {
		for _, value := range values {
			v := refreshForm(app, pair.Refresh)
			v.Set(k, value)
			f.check(tokenRequest(v), 400)
		}
	}
	v := refreshForm(app, pair.Refresh)
	v.Add("refresh_token", pair.Refresh)
	f.check(tokenRequest(v), 400)
	q := a.query()
	q.Set("refresh_token", pair.Refresh)
	f.check(authorizeRequest(q), 400)
	f.verify(pair.Access, "first", defaultScope)
	f.now = started.Add(30 * time.Minute)
	f.rejected(member(pair.Access))
	f.reopen()
	second := f.rotate(app, pair, 200)
	third := f.rotate(app, second, 200)
	f.rejected(member(second.Access))
	f.verify(third.Access, "first", defaultScope)
	f.reopen()
	f.rotate(app, pair, 400) // not just the most recently spent token
	f.reopen()
	f.rejected(member(third.Access))
	f.rotate(app, third, 400)
	fresh := f.session(a, defaultScope)
	f.rotate(app, third, 400)
	f.verify(fresh.Access, "first", defaultScope)
	f.now = f.now.Add(24*time.Hour - time.Second)
	last := f.rotate(app, fresh, 200)
	if last.Remaining != 1 {
		t.Fatal("renewal bypassed absolute deadline")
	}
	f.now = f.now.Add(time.Second)
	f.rejected(member(last.Access))
	f.rotate(app, last, 400)
	if len(f.grants(browserA)) != 0 {
		t.Fatal("expired grant listed")
	}
}

func TestConcurrentRotationAndRevocationDuringRoleLookup(t *testing.T) {
	f := setup(t)
	app := f.renewable()
	a := newFlow(app, defaultScope)
	pair := f.session(a, defaultScope)
	var accepted atomic.Int64
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := f.serve(tokenRequest(refreshForm(app, pair.Refresh)))
			switch w.Code {
			case 200:
				accepted.Add(1)
			case 400:
			default:
				t.Errorf("unexpected status: %d", w.Code)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 || len(f.grants(browserA)) != 0 {
		t.Fatal("duplicate rotation did not revoke the family")
	}
	pair = f.session(a, defaultScope)
	// An independent browser request can re-consent while the bridge is busy.
	// The stale response must neither revive the old family nor erase the new one.
	var replacement sessionPair
	f.s.active = func(context.Context, string) bool { replacement = f.session(a, defaultScope); return true }
	f.rotate(app, pair, 400)
	f.verify(replacement.Access, "first", defaultScope)
	f.s.active = func(context.Context, string) bool { return false }
	f.rotate(app, replacement, 400)
	f.rejected(member(replacement.Access))
	if len(f.grants(browserA)) != 0 {
		t.Fatal("inactive account retained a grant")
	}
}

func TestMemberPolicyEpochAndStaticRegistration(t *testing.T) {
	f := setup(t)
	cfg := filepath.Join(f.s.dir, "clients.json")
	if err := os.WriteFile(cfg, []byte(`[{"client_id":"curated","client_name":"Example","redirect_uris":["`+callback+`"],"grant_types":["authorization_code","refresh_token"]}]`), 0600); err != nil {
		t.Fatal(err)
	}
	f.reopen()
	a := newFlow("curated", defaultScope)
	p := DefaultSecurityPolicy()
	source := func(admin bool) (SecurityPolicy, uint64) {
		if admin {
			t.Fatal("member resource using admin policy")
		}
		return p, p.Revision
	}
	configure := func() {
		if err := f.s.ConfigureSessions(source, func(context.Context, string) bool { return true }); err != nil {
			t.Fatal(err)
		}
	}
	configure()
	old := f.session(a, defaultScope)
	preview := f.preview(a, browserA)
	p.MemberMinutes = 120
	p.Revision++
	if apps, _ := f.s.Applications(); len(apps) != 0 {
		t.Fatal("stale epoch in membership summary")
	}
	f.check(decision(preview, browserA, true, []string{defaultScope}), 404)
	f.rejected(member(old.Access))
	f.rotate(a.client, old, 400)
	current := f.session(a, defaultScope)
	if got := f.grants(browserA)[0].ExpiresAt; !got.Equal(f.now.Add(2 * time.Hour)) {
		t.Fatal("custom deadline ignored")
	}
	s, err := New(site, f.root, fakeIdentity)
	if err != nil {
		t.Fatal(err)
	}
	f.s = s
	f.mux = http.NewServeMux()
	s.Register(f.mux)
	configure()
	f.verify(current.Access, "first", defaultScope)
	p.AutoRefresh = false
	p.Revision++
	f.rotate(a.client, current, 400)
	var meta struct {
		Grants []string `json:"grant_types_supported"`
	}
	f.decode(request("GET", serverMetadata, "", "", ""), 200, &meta)
	if !slices.Equal(meta.Grants, []string{"authorization_code"}) {
		t.Fatal("advertised disabled refresh")
	}
	access := f.issue(a, browserA, defaultScope)
	f.verify(access, "first", defaultScope)
	if f.grants(browserA)[0].Refresh {
		t.Fatal("disabled renewal still available")
	}
}

func (f *fixture) asAdmin(active *bool) {
	f.Helper()
	s, err := NewAdmin(site, f.root, fakeIdentity, func(_ context.Context, id string) bool { return *active && id == "first" })
	if err != nil {
		f.Fatal(err)
	}
	f.s = s
	s.now = func() time.Time { return f.now }
	f.mux = http.NewServeMux()
	s.Register(f.mux)
}

func TestAdminIdleUsesToolsNotRefreshOrHandshake(t *testing.T) {
	f := setup(t)
	active := true
	f.asAdmin(&active)
	app := f.renewable()
	a := newFlow(app, AdminRead, AdminReport, AdminRequest)
	list := func() []item {
		var out struct {
			Items []item `json:"items"`
		}
		f.decode(request("GET", f.s.base+"grants", "", "", browserA), 200, &out)
		return out.Items
	}
	handshake := func(pair sessionPair) {
		if _, _, err := f.s.Verify(request("POST", AdminPath, jsonType, "{}", pair.Access)); err != nil {
			t.Fatal("failed handshake")
		}
	}
	pair := f.session(a, AdminRead, AdminReport)
	if rows := list(); len(rows) != 1 || !rows[0].ExpiresAt.Equal(f.now.Add(24*time.Hour)) || !rows[0].IdleExpiresAt.Equal(f.now.Add(30*time.Minute)) {
		t.Fatal("incorrect read-only deadline")
	}
	f.now = f.now.Add(29 * time.Minute)
	pair = f.rotate(app, pair, 200)
	handshake(pair)
	if pair.Remaining != 60 || list()[0].LastUsedAt != nil || f.s.CheckAccess(t.Context(), "first", digest(pair.Access), AdminRequest) {
		t.Fatal("unauthorized activity")
	}
	f.now = f.now.Add(time.Minute)
	f.rotate(app, pair, 400)
	if len(list()) != 0 {
		t.Fatal("idle session survived heartbeat")
	}
	pair = f.session(a, AdminRead, AdminRequest)
	if !list()[0].ExpiresAt.Equal(f.now.Add(2 * time.Hour)) {
		t.Fatal("mixed scopes must use shortest approved limit")
	}
	for range 4 {
		f.now = f.now.Add(29 * time.Minute)
		pair = f.rotate(app, pair, 200)
		if !f.s.CheckAccess(t.Context(), "first", digest(pair.Access), AdminRead) {
			t.Fatal("tool denied before timeout")
		}
		if !list()[0].LastUsedAt.Equal(f.now) {
			t.Fatal("tool did not record activity")
		}
	}
	pair = f.rotate(app, pair, 200)
	if pair.Remaining != 240 {
		t.Fatal("activity extended beyond hard deadline")
	}
	f.now = f.now.Add(4 * time.Minute)
	f.rotate(app, pair, 400)
	pair = f.session(a, AdminRequest)
	active = false
	f.rotate(app, pair, 400)
	active = true
	f.rotate(app, pair, 400)
	pair = f.session(a, AdminReport)
	f.asAdmin(&active)
	f.rotate(app, pair, 400)
	if len(list()) != 0 {
		t.Fatal("admin session recovered after restart")
	}
}

func TestAdminAppLimitIncludesOutstandingCodes(t *testing.T) {
	f := setup(t)
	active := true
	f.asAdmin(&active)
	var first flow
	for i := range 5 {
		a := newFlow(f.renewable(), AdminRead)
		if i == 0 {
			first = a
		}
		f.session(a, AdminRead)
	}
	f.session(first, AdminRead) // replacing an existing app is permitted
	a := newFlow(f.renewable(), AdminRead)
	q := a.query()
	q.Set("resource", site+AdminPath)
	w := f.check(request("GET", f.s.base+"authorize?"+q.Encode(), "", "", ""), 302)
	_, id, _ := strings.Cut(w.Header().Get("Location"), "=")
	f.check(request("GET", f.s.base+"consent?id="+id, "", "", browserA), 200)
	allow := func() *http.Request {
		return jsonRequest("admin/consent", browserA, map[string]any{"id": id, "allow": true, "scopes": []string{AdminRead}})
	}
	f.check(allow(), 409)
	for key := range f.s.db.Grants {
		f.check(jsonRequest("admin/revoke", browserA, map[string]string{"id": key}), 200)
		break
	}
	f.check(allow(), 200)
	if len(f.s.db.Grants) != 5 {
		t.Fatal("unexpected live application count")
	}
	// An approved sixth app cannot squeeze in while the fifth is waiting
	// for code redemption. Exactly at code expiry the slot becomes available.
	q.Set("client_id", f.renewable())
	w = f.check(request("GET", f.s.base+"authorize?"+q.Encode(), "", "", ""), 302)
	_, id, _ = strings.Cut(w.Header().Get("Location"), "=")
	f.check(request("GET", f.s.base+"consent?id="+id, "", "", browserA), 200)
	f.check(allow(), 409)
	f.now = f.now.Add(codeLifetime * time.Second)
	f.check(allow(), 200)
}

func TestMalformedRenewalSnapshotAndCommitFailure(t *testing.T) {
	f := setup(t)
	app := f.renewable()
	pair := f.session(newFlow(app, defaultScope), defaultScope)
	path := filepath.Join(f.s.dir, stateName)
	f.s.dir = path // cannot publish a snapshot under a regular file
	f.rotate(app, pair, 503)
	f.rejected(member(pair.Access))
	for k, g := range f.s.db.Grants {
		g.AccessUntil = 0
		f.s.db.Grants[k] = g
	}
	b, err := json.Marshal(f.s.db)
	if err != nil || os.WriteFile(path, b, 0600) != nil {
		t.Fatal("invalid test setup")
	}
	if _, err := New(site, f.root, fakeIdentity); err == nil {
		t.Fatal("missing short access deadline accepted")
	}
}

func TestRegistrationOrPolicyCanLimitARefreshCapableClientToOneBearer(t *testing.T) {
	for _, registrationLimit := range []bool{true, false} {
		f := setup(t)
		app := f.renewable()
		p := DefaultSecurityPolicy()
		if registrationLimit {
			f.now = time.Unix(f.s.db.Clients[app].ExpiresAt-120, 0)
		} else {
			p.MemberMinutes = 30
		}
		if err := f.s.ConfigureSessions(func(bool) (SecurityPolicy, uint64) { return p, 1 }, f.s.active); err != nil {
			t.Fatal(err)
		}
		a := newFlow(app, defaultScope)
		id := f.begin(a)
		var preview struct {
			Session struct {
				Refresh *bool `json:"refresh"`
			} `json:"session"`
		}
		f.decode(previewRequest(id, browserA), 200, &preview)
		if preview.Session.Refresh == nil || *preview.Session.Refresh {
			t.Fatal("offered renewal despite a shorter deadline")
		}
		code := f.finish(a, decision(id, browserA, true, []string{defaultScope}), true)
		token := f.exchange(a.exchange(code), defaultScope)
		f.verify(token, "first", defaultScope)
		end := f.now.Add(30 * time.Minute)
		if registrationLimit {
			end = f.now.Add(120 * time.Second)
		}
		if got := f.grants(browserA)[0]; got.Refresh || !got.ExpiresAt.Equal(end) {
			t.Fatal("deadline exceeded the shorter limit")
		}
		f.now = end
		f.rejected(member(token))
	}
}
