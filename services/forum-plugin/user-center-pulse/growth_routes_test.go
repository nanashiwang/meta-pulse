package pulse_user_center

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/communitytickets"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/growth"
)

func TestCheckinRequiresLiveBindingBeforeUsage(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{{errCommunityBindingRequired, 403}, {errCommunityAccountUnavailable, 403}, {errors.New("offline"), 503}} {
		_, uc, guard := communityTestRouter(t, func(http.ResponseWriter, *http.Request) { t.Error("queried usage without verified binding") })
		guard.err = tc.err
		uc.growthStore = growth.New(nil) // No DB access is allowed for rejected requests.
		r := gin.New()
		r.POST("/", uc.experienceHandler("checkin", func(*gin.Context) (string, error) { return "7", nil }, false, func() string { return "https://community.test" }))
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/", bytes.NewBufferString("{}"))
		req.Header.Set("Authorization", "test")
		req.Header.Set("Origin", "https://community.test")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Metar-Request", "1")
		r.ServeHTTP(w, req)
		if guard.seen != "7" || w.Code != tc.code || tc.err == errCommunityBindingRequired && !bytes.Contains(w.Body.Bytes(), []byte("binding_required")) {
			t.Fatal(tc.err, w.Code, guard.seen)
		}
	}
}

func TestCheckinOnlyAcceptsVerifiedYesterday(t *testing.T) {
	for _, tc := range []struct {
		body             string
		want             int64
		missing, invalid bool
	}{
		{`{"Day":"2026-12-22","Quota":1}`, 1, false, false},
		{`{"Day":"2026-12-22","Quota":0}`, 0, false, false},
		{`{"Day":"2026-12-22","Quota":null}`, 0, true, false},
		{`{"Day":"2026-12-22"}`, 0, false, true},
		{`{"Day":"2026-12-23","Quota":1}`, 0, false, true},
		{`{"Day":"2026-12-22","Quota":-1}`, 0, false, true},
		{`{"Day":"2026-12-22","Quota":0.9}`, 0, false, true},
	} {
		_, uc, _ := communityTestRouter(t, func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(tc.body)) })
		q, err := uc.checkinUsage(context.Background(), "7", "42", "2026-12-22")
		if (err != nil) != tc.invalid || err == nil && ((q == nil) != tc.missing || q != nil && *q != tc.want) {
			t.Fatal(tc.body, q, err)
		}
	}
}

func TestCheckinPreviewUsesVerifiedShanghaiDay(t *testing.T) {
	for _, tc := range []struct {
		date, quota, mode string
		tickets           int
	}{
		{"2026-12-24", "7123456", "normal", 3}, // Friday midnight, UTC Thursday
		{"2026-12-27", "1", "normal", 3},
		{"2026-12-25", "1", "normal", 0},
		{"2026-12-24", "0", "flash_only", 0},
		{"2026-12-24", "null", "flash_only", 0},
		{"2026-12-24", "-1", "", 0},
	} {
		start, err := time.Parse(time.RFC3339, tc.date+"T16:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		_, uc, _ := communityTestRouter(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte(`{"Day":"` + tc.date + `","Quota":` + tc.quota + `}`))
		})
		v := uc.checkinPreview(context.Background(), "7", func() time.Time { return start })
		if tc.mode == "" {
			if v != nil {
				t.Fatal("unexpected preview for invalid usage")
			}
			continue
		}
		if v == nil || v.Day != growth.Day(start) || v.Mode != tc.mode || v.Tickets != tc.tickets {
			t.Fatal(tc, v)
		}
		b, _ := json.Marshal(v)
		if bytes.Contains(b, []byte("7123456")) || bytes.Contains(b, []byte("quota")) {
			t.Fatal("leaked usage")
		}
	}
}

func TestCheckinPreviewDoesNotAssumeZeroOrCrossDays(t *testing.T) {
	start := time.Date(2026, 12, 25, 23, 59, 59, 0, growth.Zone)
	var calls atomic.Int32
	_, uc, guard := communityTestRouter(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"Day":"2026-12-24","Quota":1}`))
	})
	ctx := context.Background()
	if uc.checkinPreview(ctx, "7", func() time.Time { return start.Add(time.Duration(calls.Load()) * time.Second) }) != nil {
		t.Fatal("crossed midnight")
	}
	guard.err = errCommunityBindingRequired
	if uc.checkinPreview(ctx, "7", time.Now) != nil || calls.Load() != 1 {
		t.Fatal("queried unbound member")
	}
}

func TestOnlyConfirmedWeeklyTicketsAppearOnCheckinReceipt(t *testing.T) {
	p := communitytickets.Progress{Day: "2026-12-25", CheckedIn: true, CheckinTicketTarget: 3, Delivered: 3}
	for _, mode := range []string{"pending", "delivered", "otherDay", "unbound", "flashOnly", "notScheduled"} {
		r := growth.CheckinReceipt{Day: p.Day}
		progress := p
		progress.CheckinDelivered = mode != "pending"
		switch mode {
		case "otherDay":
			progress.Day = "2026-12-28"
		case "unbound":
			progress.CheckinIneligibleReason = "before_binding"
		case "flashOnly":
			r.FlashOnly = true
		case "notScheduled":
			progress.CheckinTicketTarget = 0
		}
		projectCheckinTickets(&r, progress)
		if r.TicketsPending != (mode == "pending") || (r.TicketsDelivered == 3) != (mode == "delivered") {
			t.Fatal(mode, r)
		}
	}
}

func TestCheckinWaitsForColdSnapshotAndRechecksBinding(t *testing.T) {
	var calls atomic.Int32
	_, uc, guard := communityTestRouter(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"Day":"2026-12-22","Quota":1}`))
	})
	q, err := uc.checkinUsage(context.Background(), "7", "42", "2026-12-22")
	if err != nil || q == nil || *q != 1 || calls.Load() != 2 {
		t.Fatal(q, err, calls.Load())
	}
	guard.identity = "43"
	if _, err := uc.checkinUsage(context.Background(), "7", "42", "2026-12-22"); err == nil || calls.Load() != 2 {
		t.Fatal("accepted changed binding")
	}
}

func TestExperienceJSONRejectsAmbiguousPayloads(t *testing.T) {
	for _, raw := range []string{`{"rules":{"amount":1,"amount":2}}`, `{"x":1,"x":2}`, `{} {}`, `[]`, `{"user_id":"1"}`, `{"a":{}}`} {
		r := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(r)
		c.Request = httptest.NewRequest("POST", "/", bytes.NewBufferString(raw))
		c.Request.Header.Set("Content-Type", "application/json")
		var body struct{}
		if experienceJSON(c, &body) {
			t.Fatal("accepted", raw)
		}
	}
	if !uniqueExperienceJSON([]byte(`{"rules":{"amount":1},"items":[1,2]}`)) {
		t.Fatal("valid nested JSON")
	}
}
func TestExperienceIdentityAndOriginAreCheckedBeforeStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	uc := &UserCenter{}
	session := func(*gin.Context) (string, error) { return "2", nil }
	for _, tc := range []struct {
		url, token, origin string
		code               int
	}{{"/checkin?user_id=3", "ok", "https://metarhub.com", 400}, {"/checkin?Authorization=leak", "", "https://metarhub.com", 400}, {"/checkin?a=1;b=2", "ok", "https://metarhub.com", 400}, {"/checkin", "", "https://metarhub.com", 401}, {"/checkin", "ok", "https://evil.invalid", 403}} {
		r := gin.New()
		r.POST("/checkin", uc.experienceHandler("checkin", session, false, func() string { return "https://metarhub.com" }))
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", tc.url, bytes.NewBufferString("{}"))
		req.Header.Set("Authorization", tc.token)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-Metar-Request", "1")
		r.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatalf("%s %d want%d", tc.url, w.Code, tc.code)
		}
	}
	r := gin.New()
	r.GET("/summary", uc.experienceHandler("summary", func(*gin.Context) (string, error) { return "", errors.New("session unavailable") }, false, func() string { return "https://metarhub.com" }))
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/summary", nil)
	req.Header.Set("Authorization", "ok")
	r.ServeHTTP(w, req)
	if w.Code == 200 {
		t.Fatal("failed session succeeded")
	}
}
