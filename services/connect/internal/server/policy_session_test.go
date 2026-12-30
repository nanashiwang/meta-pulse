package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/consent"
)

func loadSessionPolicy(t *testing.T, dir string) *policy {
	t.Helper()
	p, err := openPolicy(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func policyBytes(t *testing.T, file string) []byte {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func checkSessionPolicy(t *testing.T, p *policy, want consent.SecurityPolicy, member, admin uint64) {
	t.Helper()
	m, me := p.sessionPolicy(false)
	a, ae := p.sessionPolicy(true)
	if p.security() != want || m != want || a != want || me != member || ae != admin {
		t.Fatalf("revision %d: got policy %+v, epochs (%d,%d); want %+v, (%d,%d)", want.Revision, p.security(), me, ae, want, member, admin)
	}
}

func TestPolicyV1MigrationAndSessionEpochs(t *testing.T) {
	dir := t.TempDir()
	legacy := fmt.Sprintf(`{"version":1,"revision":17,"paused":{"list_posts":true},"events":[{"at":%d,"operator":"7","action":"pause","target":"list_posts","result":"applied","ticket":"legacy"}]}`, time.Now().Unix())
	if err := os.WriteFile(filepath.Join(dir, "tool-policy.json"), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	p := loadSessionPolicy(t, dir)
	want := consent.DefaultSecurityPolicy()
	checkSessionPolicy(t, p, want, 0, 0)
	apply := func(member, admin uint64) {
		t.Helper()
		proposal := want
		if err := p.record("7", change{Action: "security", Security: &proposal}, "applied"); err != nil {
			t.Fatal(err)
		}
		if proposal != want {
			t.Fatal("mutated the caller's CAS proposal")
		}
		want.Revision++
		checkSessionPolicy(t, p, want, member, admin)
		p = loadSessionPolicy(t, dir)
		checkSessionPolicy(t, p, want, member, admin)
		state := p.snapshot()
		if state.Version != 2 || p.revision() != 17 || !p.disabled("list_posts") || len(state.Events) != int(want.Revision)+1 || state.Events[len(state.Events)-1].Ticket != "legacy" {
			t.Fatal("lost pause, tool revision or history on upgrade/restart")
		}
	}
	want.MemberMinutes = 480
	apply(1, 0)
	want.ReadMinutes = 120
	apply(1, 2)
	want.ReportMinutes = 480
	apply(1, 3)
	want.RequestMinutes = 30
	apply(1, 4)
	want.IdleMinutes = 15
	apply(1, 5)
	want.MaxAdminApps = 1
	apply(1, 6)
	want.AutoRefresh = false
	apply(7, 7)
	// Returning to old limits must never return to an earlier grant epoch.
	want = consent.DefaultSecurityPolicy()
	want.Revision = 7
	apply(8, 8)
	if err := p.record("7", change{Action: "resume", Target: "list_posts", PolicyRevision: 17}, "applied"); err != nil {
		t.Fatal(err)
	}
	checkSessionPolicy(t, loadSessionPolicy(t, dir), want, 8, 8)
}

func TestPolicyRejectsNoncanonicalOrIncompleteSnapshots(t *testing.T) {
	p := loadSessionPolicy(t, "")
	encode := func(v any) string {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	legacy := `{"version":1,"revision":0,"paused":{},"events":[]}`
	st := p.state
	// Invalid snapshots must not be "repaired" by startup pruning.
	st.Events = []auditEvent{{At: 1, Action: "pause"}}
	modern := encode(st)
	bad := map[string]string{
		"legacy duplicate":       strings.Replace(legacy, `"revision":0`, `"revision":7,"revision":0`, 1),
		"legacy alias":           strings.Replace(legacy, `"paused"`, `"Paused"`, 1),
		"legacy with new fields": strings.Replace(modern, `"version":2`, `"version":1`, 1),
		"legacy over capacity":   encode(policyV1{Version: 1, Paused: map[string]bool{}, Events: make([]auditEvent, 201)}),
		"missing security":       strings.Replace(legacy, `"version":1`, `"version":2`, 1),
		"missing epoch":          strings.Replace(modern, `,"member_epoch":0`, "", 1),
		"unknown version":        strings.Replace(modern, `"version":2`, `"version":3`, 1),
		"duplicate security key": strings.Replace(modern, `"auto_refresh":true`, `"auto_refresh":false,"auto_refresh":true`, 1),
		"trailing value":         modern + `{}`,
	}
	stripped := st.policyV1
	stripped.Version = 1
	stripped.Events = []auditEvent{{At: 1, Action: "security", Result: "applied"}}
	bad["stripped security policy"] = encode(stripped)
	st.Security.IdleMinutes = 0
	bad["invalid duration"] = encode(st)
	st.Security = consent.DefaultSecurityPolicy()
	st.Security.Revision = 1
	bad["revision without epoch"] = encode(st)
	st.AdminEpoch = 2
	bad["future epoch"] = encode(st)
	st.AdminEpoch = 1
	st.Security.AutoRefresh = false
	bad["refresh changed without member epoch"] = encode(st)
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "tool-policy.json")
			if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			if got, err := openPolicy(dir); got != nil || err != errPolicy || string(policyBytes(t, file)) != raw {
				t.Fatal("accepted or rewrote malformed policy")
			}
		})
	}
}

func TestPolicySecurityCASAndTerminalAudit(t *testing.T) {
	dir := t.TempDir()
	p := loadSessionPolicy(t, dir)
	current := p.security()
	next := current
	next.AutoRefresh = false
	invalid := next
	invalid.MemberMinutes = 0
	future := next
	future.Revision++
	for _, c := range []change{
		{Action: "security"}, {Action: "security", External: true, Security: &next},
		{Action: "security", Security: &invalid}, {Action: "security", Security: &current}, {Action: "security", Security: &future},
	} {
		for _, result := range []string{"pending", "applied"} {
			if p.record("1", c, result) != errPolicy {
				t.Fatalf("accepted invalid %s", result)
			}
		}
	}
	if _, err := os.Stat(p.file); !os.IsNotExist(err) {
		t.Fatal("rejected proposals created a snapshot")
	}
	c := change{ID: "123456789012-private", Action: "security", Target: "private target", Label: "private label", proof: "private proof", Security: &next}
	if err := p.record("1", c, "pending"); err != nil {
		t.Fatal(err)
	}
	checkSessionPolicy(t, loadSessionPolicy(t, dir), current, 0, 0)
	var successes atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 12 {
		wg.Go(func() {
			<-start
			if err := p.record("1", c, "applied"); err == nil {
				successes.Add(1)
			} else if err != errPolicy {
				t.Error(err)
			}
		})
	}
	wg.Go(func() {
		<-start
		for range 100 {
			rules, epoch := p.sessionPolicy(true)
			if rules.Revision != epoch || rules.AutoRefresh != (epoch == 0) {
				t.Error("read mixed policy and epoch")
			}
		}
		if err := p.cleanup(); err != nil {
			t.Error(err)
		}
	})
	close(start)
	wg.Wait()
	if successes.Load() != 1 || p.record("1", c, "pending") != errPolicy || p.record("1", c, "applied") != errPolicy {
		t.Fatal("stale proposal or replay accepted")
	}
	for _, result := range []string{"conflict", "denied", "invalidated"} {
		if err := p.record("1", c, result); err != nil {
			t.Fatal(err)
		}
	}
	next.Revision++
	checkSessionPolicy(t, p, next, 1, 1)
	p = loadSessionPolicy(t, dir)
	checkSessionPolicy(t, p, next, 1, 1)
	var results []string
	for _, e := range p.snapshot().Events {
		if e.Ticket != "123456789012" || e.Target != "session_policy" || e.Action != "security" {
			t.Fatal("unexpected security audit fields")
		}
		results = append(results, e.Result)
	}
	if !slices.Equal(results, []string{"invalidated", "denied", "conflict", "applied", "pending"}) || bytes.Contains(policyBytes(t, p.file), []byte("private")) {
		t.Fatalf("unexpected audit: %v", results)
	}
}

func TestPolicyAuditNinetyDayBoundary(t *testing.T) {
	for _, mode := range []string{"cleanup", "write", "restart"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			p := loadSessionPolicy(t, dir)
			base := time.Now().Truncate(time.Second)
			clock := base.Add(-89 * 24 * time.Hour)
			p.now = func() time.Time { return clock }
			if err := p.record("1", change{Action: "pause", Target: "profile"}, "applied"); err != nil {
				t.Fatal(err)
			}
			// Simulate clock skew: the oldest entry is not at the end.
			clock = base.Add(-90 * 24 * time.Hour)
			rules := p.security()
			rules.IdleMinutes = 15
			if err := p.record("1", change{Action: "security", Security: &rules}, "applied"); err != nil {
				t.Fatal(err)
			}
			rules.Revision++
			before := policyBytes(t, p.file)
			clock = base.Add(-time.Second)
			if len(p.snapshot().Events) != 2 {
				t.Fatal("expired a live event")
			}
			clock = base
			if events := p.snapshot().Events; len(events) != 1 || events[0].Action != "pause" || !bytes.Equal(before, policyBytes(t, p.file)) {
				t.Fatal("read did not filter at exactly 90 days or modified the file")
			}
			want := 1
			switch mode {
			case "cleanup":
				if err := p.cleanup(); err != nil {
					t.Fatal(err)
				}
			case "write":
				if err := p.record("1", change{Action: "resume", Target: "profile"}, "denied"); err != nil {
					t.Fatal(err)
				}
				want++
			case "restart":
				p = loadSessionPolicy(t, dir)
			}
			var disk policyState
			if json.Unmarshal(policyBytes(t, p.file), &disk) != nil || len(disk.Events) != want || !slices.Equal(disk.Events, p.state.Events) || disk.Events[want-1].Action != "pause" || !disk.Paused["profile"] {
				t.Fatal("pruning did not preserve live state on disk")
			}
			checkSessionPolicy(t, p, rules, 0, 1)
			previous := p.current
			if err := p.cleanup(); err != nil || !os.SameFile(previous, p.current) {
				t.Fatal("no-op cleanup rewrote the snapshot")
			}
		})
	}
}

func TestPolicyAuditCapacityAndDetachedViews(t *testing.T) {
	dir := t.TempDir()
	p := loadSessionPolicy(t, dir)
	now := time.Now().Unix()
	p.state.Events = make([]auditEvent, 5000)
	for i := range p.state.Events {
		p.state.Events[i] = auditEvent{At: now - int64(i), Action: "pause", Target: "list_posts", Result: "pending"}
	}
	if err := p.record("1", change{Action: "pause", Target: "list_posts"}, "applied"); err != nil {
		t.Fatal(err)
	}
	p = loadSessionPolicy(t, dir)
	view := p.snapshot()
	if len(view.Events) != 5000 || view.Events[0].Result != "applied" || view.Events[4999].At != now-4998 || p.toolState().Events != nil {
		t.Fatal("wrong eviction order or history copied into tool view")
	}
	view.Events[0].Result = "changed"
	delete(view.Paused, "list_posts")
	if !p.disabled("list_posts") || p.snapshot().Events[0].Result != "applied" {
		t.Fatal("mutable snapshot escaped")
	}
	if n := testing.AllocsPerRun(100, func() { p.security(); p.sessionPolicy(true) }); n != 0 {
		t.Fatalf("session reads allocated %v times", n)
	}
}

func TestPolicyRejectsRestoredFile(t *testing.T) {
	dir := t.TempDir()
	p := loadSessionPolicy(t, dir)
	rules := p.security()
	rules.MemberMinutes = 30
	if err := p.record("1", change{Action: "security", Security: &rules}, "applied"); err != nil {
		t.Fatal(err)
	}
	rules.Revision++
	if err := os.Rename(p.file, p.file+".previous"); err != nil {
		t.Fatal(err)
	}
	legacy := `{"version":1,"revision":0,"paused":{},"events":[]}`
	if err := os.WriteFile(p.file, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if p.cleanup() != errPolicy {
		t.Fatal("periodic check missed a restored file")
	}
	p.now = func() time.Time { return time.Now().Add(91 * 24 * time.Hour) }
	next := rules
	next.MemberMinutes = 1440
	if p.cleanup() != errPolicy || p.record("1", change{Action: "security", Security: &next}, "applied") != errPolicy {
		t.Fatal("stale writer replaced a restored policy")
	}
	checkSessionPolicy(t, p, rules, 1, 0)
	if len(p.state.Events) != 1 || len(p.snapshot().Events) != 0 || string(policyBytes(t, p.file)) != legacy {
		t.Fatal("failed commit mutated published state or exposed expired history")
	}
}

func TestPolicyRejectsRevisionWrap(t *testing.T) {
	p := loadSessionPolicy(t, t.TempDir())
	p.state.Security.Revision, p.state.MemberEpoch = math.MaxUint64, math.MaxUint64
	next := p.security()
	next.AutoRefresh = false
	if p.record("1", change{Action: "security", Security: &next}, "applied") != errPolicy || p.security().Revision != math.MaxUint64 {
		t.Fatal("security revision wrapped to zero")
	}
}

func TestPolicyIndeterminateCommitStopsServing(t *testing.T) {
	p := loadSessionPolicy(t, t.TempDir())
	next := p.security()
	next.IdleMinutes = 15
	p.failed = true // storage failed after the rename, before directory sync
	if p.security().Valid() || !p.disabled("profile") || p.cleanup() != errPolicy {
		t.Fatal("indeterminate policy still usable")
	}
	if admin, _ := p.sessionPolicy(true); admin.Valid() || p.record("1", change{Action: "security", Security: &next}, "applied") != errPolicy {
		t.Fatal("indeterminate policy accepted a session or another change")
	}
}
