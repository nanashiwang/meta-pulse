package server

import (
	"context"
	"encoding/json"
	"maps"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/consent"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

func testPanel(t *testing.T) *panel {
	t.Helper()
	reg, err := newRegistry([]tool.Definition{exampleTool("list_posts", ""), exampleTool("profile", "profile.read")})
	if err != nil {
		t.Fatal(err)
	}
	p, err := openPolicy(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reg.paused = p.disabled
	return &panel{registry: reg, policy: p, pending: map[string]change{}, now: time.Now}
}
func TestReviewIsScopedBoundedAndSingleUse(t *testing.T) {
	h := testPanel(t)
	clock := time.Now()
	h.now = func() time.Time { return clock }
	args := tool.Args{"action": "pause", "target": "list_posts"}
	staged, err := h.stage("1", "", args)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := h.stage("1", "", args); err != nil || c.ID != staged.ID {
		t.Fatal("duplicate submission")
	}
	if h.decide(t.Context(), "2", staged.ID, true) == nil || len(h.mine("2")) != 0 || len(h.mine("1")) != 1 {
		t.Fatal("review ownership")
	}
	clock = clock.Add(5 * time.Minute)
	if h.decide(t.Context(), "1", staged.ID, true) == nil || h.policy.disabled("list_posts") {
		t.Fatal("expired change applied")
	}
	c, err := h.stage("1", "", args)
	if err != nil || h.decide(t.Context(), "1", c.ID, false) != nil || h.policy.disabled("list_posts") {
		t.Fatal("denied change applied")
	}
	if h.decide(t.Context(), "1", c.ID, true) == nil {
		t.Fatal("decision replayed")
	}
	c, err = h.stage("1", "", args)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := h.stage("2", "", args)
	if err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if h.decide(t.Context(), "1", c.ID, true) == nil {
				count.Add(1)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 || !h.policy.disabled("list_posts") {
		t.Fatal("concurrent approval did not apply exactly once")
	}
	if _, err = h.registry.invoke(context.Background(), h.registry.entries[0], "", nil); err == nil {
		t.Fatal("cached registration ran a paused tool")
	}
	loaded, err := openPolicy(filepath.Dir(h.policy.file))
	if err != nil || !loaded.disabled("list_posts") {
		t.Fatal("pause lost after restart")
	}
	c, err = h.stage("1", "", tool.Args{"action": "resume", "target": "list_posts"})
	if err != nil || h.decide(t.Context(), "1", c.ID, true) != nil || h.policy.disabled("list_posts") {
		t.Fatal("resume failed")
	}
	if h.decide(t.Context(), "2", stale.ID, true) == nil || h.policy.disabled("list_posts") {
		t.Fatal("stale request applied after re-enable")
	}
	if op := h.audit("1")[0]; op["result"] != "conflict" || op["mine"] != false {
		t.Fatal("wrong history")
	}
}
func TestInvalidControlConfigurationsFailClosed(t *testing.T) {
	for _, scope := range []string{consent.AdminRead, consent.AdminRequest, consent.AdminReport} {
		if _, err := newRegistry([]tool.Definition{exampleTool("leak", scope)}); err == nil {
			t.Fatal("management in public registry")
		}
	}
	if _, err := buildRegistry([]tool.Definition{exampleTool("leak", "")}, true); err == nil {
		t.Fatal("public in management registry")
	}
	h := testPanel(t)
	for _, args := range []tool.Args{{"action": "pause", "target": "admin_overview"}, {"action": "pause", "target": "profile", "admin": true}, {"action": "approve", "target": "234"}, {"action": "resume", "target": "profile"}} {
		if _, err := h.stage("1", "", args); err == nil {
			t.Fatal("accepted unsupported action")
		}
	}
	c, err := h.stage("1", "", tool.Args{"action": "pause", "target": "profile"})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(h.policy.file+".bad", 0700); err != nil {
		t.Fatal(err)
	}
	h.policy.file += ".bad"
	if h.decide(t.Context(), "1", c.ID, true) == nil || h.policy.disabled("profile") {
		t.Fatal("applied without durable decision")
	}
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "tool-policy.json"), []byte(`{"version":1,"paused":null,"events":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = openPolicy(d); err == nil {
		t.Fatal("malformed policy accepted")
	}
}
func TestHistoryBoundAndPrivateFields(t *testing.T) {
	h := testPanel(t)
	h.policy.state.Events = make([]auditEvent, auditLimit)
	for i := range h.policy.state.Events {
		h.policy.state.Events[i].At = time.Now().Unix()
	}
	app := strings.Repeat("B", 43)
	if err := h.policy.record("1", change{ID: strings.Repeat("A", 32), Action: "disconnect", Target: app, proof: "never-save", Label: "user text"}, "executing"); err != nil {
		t.Fatal(err)
	}
	if len(h.policy.snapshot().Events) != auditLimit || len(h.audit("1")) != 200 {
		t.Fatal("retention")
	}
	data, err := os.ReadFile(h.policy.file)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"never-save", "user text", app, strings.Repeat("A", 32)} {
		if strings.Contains(string(data), s) {
			t.Fatal("private field in event")
		}
	}
}

func TestNoOverwriteOfExternallyReplacedPolicy(t *testing.T) {
	h := testPanel(t)
	c, err := h.stage("1", "", tool.Args{"action": "pause", "target": "list_posts"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(h.policy.file, h.policy.file+".prior"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.policy.file, []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	if h.decide(t.Context(), "1", c.ID, true) == nil || h.policy.disabled("list_posts") {
		t.Fatal("stale writer approved")
	}
	data, err := os.ReadFile(h.policy.file)
	if err != nil || string(data) != "external" {
		t.Fatal("overwrote another snapshot")
	}
}

func TestForumSessionPolicyValidationAndIndependentReviews(t *testing.T) {
	h := testPanel(t)
	raw, _ := json.Marshal(consent.DefaultSecurityPolicy())
	var in tool.Args
	if json.Unmarshal(raw, &in) != nil {
		t.Fatal("default policy is not JSON")
	}
	in["action"] = "security"
	if _, err := h.stage("1", "", in); err == nil {
		t.Fatal("accepted unchanged policy")
	}
	in["read_minutes"] = 10080.0
	if _, err := h.stage("1", "external", in); err == nil {
		t.Fatal("external client proposed its own policy")
	}
	for key, bad := range map[string]any{"revision": 1.0, "member_minutes": 10080.0, "report_minutes": 45.0, "request_minutes": 10080.0, "idle_minutes": 0.0, "max_admin_apps": 11.0, "auto_refresh": 1.0, "unrecognized": true} {
		malformed := maps.Clone(in)
		malformed[key] = bad
		if _, err := h.stage("1", "", malformed); err == nil {
			t.Errorf("invalid setting: %s", key)
		}
		if key != "unrecognized" {
			delete(malformed, key)
			if _, err := h.stage("1", "", malformed); err == nil {
				t.Errorf("missing setting: %s", key)
			}
		}
	}
	for _, body := range []string{`{"revision":0,"revision":0}`, `{"revision":0.00000000000000001}`, `{"revision":9007199254740993}`, `{"read_minutes":120.00000000000001}`} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if _, ok := controlInput(r); ok {
			t.Error("accepted ambiguous numeric input")
		}
	}
	proposal, err := h.stage("1", "", in)
	if err != nil {
		t.Fatal(err)
	}
	if duplicate, err := h.stage("1", "", in); err != nil || duplicate.ID != proposal.ID {
		t.Fatal("duplicate did not reuse proposal")
	}
	in["report_minutes"] = 480.0
	other, err := h.stage("1", "", in)
	if err != nil || other.ID == proposal.ID || len(h.mine("1")) != 2 {
		t.Fatal("different policies collapsed into one review")
	}
	if h.decide(t.Context(), "1", proposal.ID, true) != nil || h.decide(t.Context(), "1", other.ID, true) == nil {
		t.Fatal("stale decision overwrote policy")
	}
	got := h.policy.security()
	if got.Revision != 1 || got.ReadMinutes != 10080 || got.ReportMinutes != 1440 {
		t.Fatal("applied wrong proposal")
	}
}
