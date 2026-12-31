package pulse_user_center

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/events"
)

const newYearTestMembers = 572

func syntheticNewYear() newYearSnapshot {
	v := newYearSnapshot{Version: 2, AsOf: events.NewYearFreezeAt().Unix(), Count: 574}
	// These are final cents, not inputs to an allocator.
	for _, tier := range []struct {
		cents int64
		count int
	}{
		{58, 261}, {117, 58}, {147, 62}, {205, 77}, {293, 41},
		{409, 26}, {584, 31}, {936, 7}, {2770, 4}, {11688, 5},
	} {
		for range tier.count {
			v.Users = append(v.Users, newYearInput{Usage: tier.cents})
		}
	}
	for range 2 {
		v.Users = append(v.Users, newYearInput{Admin: 2027})
	}
	for i := range v.Users {
		u := &v.Users[i]
		u.User = strconv.Itoa(i + 2)
		u.External = strconv.Itoa(i + 1002)
		// Exercise the contribution on both the lowest and highest tiers.
		if i < 13 || i == newYearTestMembers-1 {
			u.Contribution = 2500
		}
		u.Total = u.Usage + u.Contribution + u.Admin
	}
	return v
}

func envelopeBytes(t *testing.T, v newYearSnapshot) []byte {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestNewYearInputSealedAmounts(t *testing.T) {
	v := syntheticNewYear()
	for _, now := range []time.Time{events.NewYearFreezeAt(), events.NewYearOpenAt().Add(-time.Nanosecond)} {
		rows, err := parseNewYear(envelopeBytes(t, v), now)
		if err != nil || len(rows) != 574 {
			t.Fatalf("got %d recipients, want 574: %v", len(rows), err)
		}
		want := make(map[string]newYearInput, len(v.Users))
		for _, u := range v.Users {
			want[u.User] = u
		}
		var usage, contribution, admin, total, largest int64
		var members, contributors, admins int
		for i, r := range rows {
			u, ok := want[r.UserID]
			if !ok || r.ExternalID == "" || r.ExternalID != u.External || r.UsageCents != u.Usage ||
				r.ContributionCents != u.Contribution || r.AdminCents != u.Admin || r.TotalCents != u.Total {
				t.Fatalf("row %d does not match the sealed recipient", i)
			}
			delete(want, r.UserID)
			if r.UsageCents > 0 {
				members++
			}
			if r.ContributionCents > 0 {
				contributors++
			}
			if r.AdminCents > 0 {
				admins++
			}
			usage += r.UsageCents
			contribution += r.ContributionCents
			admin += r.AdminCents
			total += r.TotalCents
			largest = max(largest, r.TotalCents)
		}
		if len(want) != 0 || members != 572 || contributors != 14 || admins != 2 {
			t.Fatalf("unexpected roster: %d members, %d contributors, %d admins", members, contributors, admins)
		}
		if usage != 163_646 || contribution != 35_000 || admin != 4054 || total != 202_700 || largest != 14_188 {
			t.Fatal("sealed amounts changed", usage, contribution, admin, total, largest)
		}
		// Retrying with a different order must preserve every user's amounts.
		v.Users[0], v.Users[newYearTestMembers] = v.Users[newYearTestMembers], v.Users[0]
	}
}

func rejectNewYearInput(t *testing.T, data []byte, now time.Time) {
	t.Helper()
	if rows, err := parseNewYear(data, now); err == nil || rows != nil {
		t.Fatal("invalid input did not fail closed")
	}
}

func TestNewYearInputWindow(t *testing.T) {
	start := time.Date(2026, 12, 31, 0, 0, 0, 0, time.FixedZone("Beijing", 8*60*60))
	open := start.Add(24 * time.Hour)
	if !events.NewYearFreezeAt().Equal(start) || !events.NewYearOpenAt().Equal(open) {
		t.Fatal("expected the full Beijing day of December 31")
	}
	mid := start.Add(13*time.Hour + 24*time.Minute + 5*time.Second)
	last := open.Add(-time.Nanosecond)
	for _, tc := range []struct {
		name      string
		asOf, now time.Time
		valid     bool
	}{
		{"start", start, start, true},
		{"during day", mid, mid, true},
		{"earlier snapshot", mid, last, true},
		{"last second", last, last, true},
		{"previous day", start.Add(-time.Second), mid, false},
		{"before freeze", start, start.Add(-time.Nanosecond), false},
		{"future snapshot", mid, mid.Add(-time.Nanosecond), false},
		{"opening instant", start, open, false},
		{"next day", open, open.Add(time.Second), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := syntheticNewYear()
			v.AsOf = tc.asOf.Unix()
			data := envelopeBytes(t, v)
			if !tc.valid {
				rejectNewYearInput(t, data, tc.now.UTC())
				return
			}
			if rows, err := parseNewYear(data, tc.now.UTC()); err != nil || len(rows) != 574 {
				t.Fatalf("valid snapshot rejected: %v", err)
			}
		})
	}
}

func TestNewYearRejectNonCanonicalInput(t *testing.T) {
	start := events.NewYearFreezeAt()
	input := envelopeBytes(t, syntheticNewYear())
	for _, tc := range []struct{ name, from, to string }{
		{"old version", `"version":2`, `"version":1`},
		{"duplicate key", `"version":2`, `"version":2,"version":2`},
		{"unknown field", `"version":2`, `"extra":1,"version":2`},
		{"embedded actor", `"count":574`, `"actor_id":"1","count":574`},
		{"wrong declared count", `"count":574`, `"count":573`},
		{"case alias", `"user_id"`, `"User_ID"`},
		{"amount alias", `"usage_cents":58`, `"USAGE_CENTS":1,"usage_cents":58`},
		{"missing zero", `,"admin_cents":0`, ``},
		{"null zero", `"admin_cents":0`, `"admin_cents":null`},
		{"fractional cents", `"usage_cents":58`, `"usage_cents":58.5`},
		{"negative cents", `"usage_cents":58`, `"usage_cents":-58`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := bytes.Replace(input, []byte(tc.from), []byte(tc.to), 1)
			if bytes.Equal(bad, input) {
				t.Fatal("missing fixture field")
			}
			rejectNewYearInput(t, bad, start)
		})
	}
	rejectNewYearInput(t, append(input, []byte(`{}`)...), start)
}

func TestNewYearRejectChangedRoster(t *testing.T) {
	const admin = newYearTestMembers
	for _, tc := range []struct {
		name   string
		change func([]newYearInput)
	}{
		{"duplicate user", func(u []newYearInput) { u[1].User = u[0].User }},
		{"duplicate binding", func(u []newYearInput) { u[admin].External = u[0].External }},
		{"user alias", func(u []newYearInput) { u[0].User = "02" }},
		{"binding alias", func(u []newYearInput) { u[0].External = "01002" }},
		{"unbound member", func(u []newYearInput) { u[0].External = "" }},
		{"unbound admin", func(u []newYearInput) { u[admin].External = "" }},
		{"changed usage sum", func(u []newYearInput) {
			u[0].Usage, u[0].Total = 117, 2617
		}},
		{"offsetting totals", func(u []newYearInput) {
			u[0].Total++
			u[1].Total--
		}},
		{"out of range usage", func(u []newYearInput) {
			u[0].Usage--
			u[0].Total--
			u[admin-1].Usage++
			u[admin-1].Total++
		}},
		{"missing contributor", func(u []newYearInput) {
			u[0].Contribution = 0
			u[0].Total -= 2500
		}},
		{"extra contributor", func(u []newYearInput) {
			u[13].Contribution = 2500
			u[13].Total += 2500
		}},
		{"stacked admin", func(u []newYearInput) {
			u[0].Contribution = 0
			u[0].Total -= 2500
			u[admin].Contribution = 2500
			u[admin].Total += 2500
		}},
		{"unequal admin amounts", func(u []newYearInput) {
			u[admin].Admin--
			u[admin].Total--
			u[admin+1].Admin++
			u[admin+1].Total++
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := syntheticNewYear()
			tc.change(v.Users)
			rejectNewYearInput(t, envelopeBytes(t, v), events.NewYearFreezeAt())
		})
	}
	// The declared count matching the slice is not enough.
	v := syntheticNewYear()
	v.Users = v.Users[:573]
	v.Count = len(v.Users)
	rejectNewYearInput(t, envelopeBytes(t, v), events.NewYearFreezeAt())
	v = syntheticNewYear()
	v.Users = append(v.Users, newYearInput{User: "999", External: "1999", Admin: 2027, Total: 2027})
	v.Count = len(v.Users)
	rejectNewYearInput(t, envelopeBytes(t, v), events.NewYearFreezeAt())
}

func setNewYearTestEnv(t *testing.T, data []byte) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "snapshot.json")
	t.Setenv(newYearInputEnv, name)
	t.Setenv(newYearActorEnv, "1")
	t.Setenv(newYearDigestEnv, fmt.Sprintf("%x", sha256.Sum256(data)))
	return name
}

func TestNewYearInputConfiguration(t *testing.T) {
	name := setNewYearTestEnv(t, envelopeBytes(t, syntheticNewYear()))
	if newYearInputPath() != name {
		t.Fatal("complete configuration disabled event")
	}
	for _, tc := range []struct{ name, key, value string }{
		{"missing file", newYearInputEnv, ""},
		{"relative file", newYearInputEnv, "snapshot.json"},
		{"missing actor", newYearActorEnv, ""},
		{"zero actor", newYearActorEnv, "0"},
		{"actor alias", newYearActorEnv, "01"},
		{"missing digest", newYearDigestEnv, ""},
		{"short digest", newYearDigestEnv, strings.Repeat("a", 63)},
		{"long digest", newYearDigestEnv, strings.Repeat("a", 65)},
		{"uppercase digest", newYearDigestEnv, strings.Repeat("A", 64)},
		{"nonhex digest", newYearDigestEnv, strings.Repeat("g", 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if newYearInputPath() != "" {
				t.Fatal("invalid configuration enabled event")
			}
		})
	}
}

func TestNewYearInputFile(t *testing.T) {
	data := envelopeBytes(t, syntheticNewYear())
	name := setNewYearTestEnv(t, data)
	dir := filepath.Dir(name)
	if _, err := readNewYearInput(dir); err == nil {
		t.Fatal("directory accepted")
	}
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if _, err := readNewYearInput(name); err == nil {
			t.Fatal("writable Windows input accepted")
		}
		return
	}
	got, err := readNewYearInput(name)
	if err != nil || !bytes.Equal(data, got) {
		t.Fatal("private file", err)
	}
	link := filepath.Join(dir, "link.json")
	if err = os.Symlink(name, link); err != nil {
		t.Fatal(err)
	}
	if _, err = readNewYearInput(link); err == nil {
		t.Fatal("symlink accepted")
	}
	if err = os.Chmod(name, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = readNewYearInput(name); err == nil {
		t.Fatal("public file accepted")
	}
}

func newYearTestRequest(handler gin.HandlerFunc, method, raw, origin, auth, query string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, "/"+query, strings.NewReader(raw))
	if auth != "" {
		c.Request.Header.Set("Authorization", auth)
	}
	c.Request.Header.Set("Origin", origin)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("X-Metar-Request", "1")
	handler(c)
	c.Writer.WriteHeaderNow()
	return w
}

func TestNewYearMemberAndPublicProjection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	at := events.NewYearFreezeAt()
	uc := &UserCenter{eventStore: &events.Store{Now: func() time.Time { return at }}}
	session := func(*gin.Context) (string, error) { return "2", nil }
	site := func() string { return "https://forum.test" }
	member := uc.newYearHandler(session, site, true)
	public := uc.newYearHandler(nil, site, false)
	t.Setenv(newYearInputEnv, "")
	if w := newYearTestRequest(public, "GET", "", "", "", ""); w.Code != http.StatusNotFound {
		t.Fatal(w.Code)
	}
	setNewYearTestEnv(t, nil)
	for _, c := range []struct {
		body, origin, auth, query string
		want                      int
	}{
		{"{}", site(), "", "", 401}, {"{}", "https://unrelated.test", "x", "", 400}, {"{}", site(), "x", "?amount=1", 400},
		{`{"user_id":"2"}`, site(), "x", "", 400}, {`{"amount_cents":1}`, site(), "x", "", 400},
		{`null`, site(), "x", "", 400}, {`{} {}`, site(), "x", "", 400}, {`{}`, site(), "x", "", 200},
	} {
		w := newYearTestRequest(member, "POST", c.body, c.origin, c.auth, c.query)
		if w.Code != c.want {
			t.Fatalf("status %d want %d", w.Code, c.want)
		}
	}
	for _, now := range []time.Time{
		events.NewYearFreezeAt().Add(-time.Minute),
		events.NewYearFreezeAt(),
		events.NewYearOpenAt().Add(-time.Millisecond),
	} {
		at = now
		w := newYearTestRequest(public, "GET", "", "", "", "")
		var body struct {
			Data map[string]any `json:"data"`
		}
		if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Data) != 3 || body.Data["phase"] != "waiting" || body.Data["server_time_ms"] != float64(at.UnixMilli()) {
			t.Fatal("public clock must be private, uncached, minimal")
		}
	}
}
