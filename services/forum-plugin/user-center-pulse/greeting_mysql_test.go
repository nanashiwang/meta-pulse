package pulse_user_center

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/events"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/rewarddelivery"
)

func TestMySQLNewYearGreetingAndRosterIndependent(t *testing.T) {
	ctx := context.Background()
	s := packetFixture(t, 3)
	if _, err := s.DB.Exec("DELETE FROM metar_greeting_2027"); err != nil {
		t.Fatal(err)
	}
	if err := s.FreezeNewYear(ctx, "1", []events.NewYearRecipient{newYearTestRecipient(2, 58, 2500)}); err != nil {
		t.Fatal(err)
	}
	s.Now = events.GreetingOpens
	original, err := s.ClaimNewYear(ctx, "2")
	if err != nil || !original.FirstClaim {
		t.Fatal(err)
	}
	calls := 0
	submit := func(_ context.Context, r, u, a uint64, ex string, amount, tickets int64) (giftSettlement, bool, error) {
		calls++
		if r != rewarddelivery.Greeting2027 || r == rewarddelivery.NewYear2027 || u != 2 || a != 2 || ex != "1002" || amount != 2027 || tickets != 0 {
			t.Fatal("receipt crossed campaign boundary")
		}
		if calls == 1 {
			return giftSettlement{}, false, context.DeadlineExceeded
		}
		return giftSettlement{Flash: true}, true, nil
	}
	for i := 0; i < 2; i++ {
		v, err := greetingParticipation(ctx, s, "2", true, submit)
		if err != nil || v.Phase != "pending" || calls != 1 {
			t.Fatal(err, calls, v.Phase)
		}
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), "1002") || strings.Contains(string(b), "amount") {
			t.Fatal("private/premature receipt")
		}
	}
	s.Now = events.GreetingCloses
	var after string
	if n, err := syncPacketBatch(ctx, s, &after, submit, s.PendingGreetings, deliverGreeting); err != nil || n != 1 || calls != 2 {
		t.Fatal(err, n, calls)
	}
	if v, err := greetingParticipation(ctx, s, "2", true, submit); err != nil || v.AmountCents != 2027 || v.Phase != "paid" || calls != 2 {
		t.Fatal(err, v.Phase)
	}
	if v, err := s.NewYearStatus(ctx, "2"); err != nil || v.Phase != "pending" || v.TotalCents != 0 {
		t.Fatal("other activity was modified", err)
	}
	if n, err := syncPacketBatch(ctx, s, &after, submit, s.PendingGreetings, deliverGreeting); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	wrong := events.NewYearDelivery{UserID: "2", Actor: "2", ExternalID: "1002", AmountCents: 2028}
	if err := deliverGreeting(ctx, s, wrong, submit); !errors.Is(err, events.ErrInvalid) {
		t.Fatal(err)
	}
}

func TestCommunityGreetingVisibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &events.Store{Now: events.GreetingOpens}
	uc := &UserCenter{eventStore: store}
	read := uc.greetingHandler(nil, nil, false)
	t.Setenv(newYearInputEnv, "")
	t.Setenv("METAR_COMMUNITY_GREETING_2027", "0")
	if w := newYearTestRequest(read, "GET", "", "", "", ""); w.Code != 404 {
		t.Fatal("not hidden while off")
	}
	t.Setenv("METAR_COMMUNITY_GREETING_2027", "1")
	for _, want := range []string{"login", "closed"} {
		w := newYearTestRequest(read, "GET", "", "", "", "")
		var body struct {
			Data map[string]any `json:"data"`
		}
		if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Data) != 2 || body.Data["phase"] != want {
			t.Fatal("public state mismatch", want)
		}
		store.Now = events.GreetingCloses
	}
}

// Check the real registration hooks, not only the handlers in isolation. Both
// member operations must stay behind the session group after a route move.
func TestNewYearRouteGroups(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("FORUM_BINDING_GUARD_DSN", "")
	t.Setenv("METAR_MOBILE_PUSH_ENABLED", "")
	t.Setenv(newYearInputEnv, "")
	t.Setenv("METAR_COMMUNITY_GREETING_2027", "0")
	r := gin.New()
	uc := new(UserCenter)
	uc.RegisterUnAuthRouter(r.Group("/guest"))
	uc.RegisterAuthUserRouter(r.Group("/member", func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) }))
	for _, campaign := range []struct{ name, public, member string }{
		{"sealed", newYearPublicPath, newYearMemberPath},
		{"greeting", greetingPublicPath, greetingMemberPath},
	} {
		t.Run(campaign.name, func(t *testing.T) {
			check := func(method, path string, want int) {
				t.Helper()
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
				if w.Code != want {
					t.Fatalf("%s returned %d, want %d", method, w.Code, want)
				}
			}
			check(http.MethodGet, "/member"+campaign.member, http.StatusUnauthorized)
			check(http.MethodPost, "/member"+campaign.member, http.StatusUnauthorized)
			check(http.MethodPost, "/guest"+campaign.public, http.StatusNotFound)
			check(http.MethodPost, "/guest"+campaign.member, http.StatusNotFound)
			found := false
			for _, route := range r.Routes() {
				if route.Method == http.MethodGet && route.Path == "/guest"+campaign.public {
					found = true
				}
			}
			if !found {
				t.Fatal("public read-only view not registered")
			}
		})
	}
}
