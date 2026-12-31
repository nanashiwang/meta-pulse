package pulse_user_center

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	mysql "github.com/go-sql-driver/mysql"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/events"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/rewarddelivery"
)

// Standalone opt-in database: the event store suite owns a different schema.
func packetFixture(t *testing.T, n int) *events.Store {
	t.Helper()
	dsn := os.Getenv("NEWYEAR_ROUTES_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("dedicated routes fixture not configured")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || !strings.HasSuffix(cfg.DBName, "_routes_test") || cfg.MultiStatements {
		t.Fatal("isolated _routes_test database required")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	run(`DROP TABLE IF EXISTS metar_newyear_2027_packet,metar_newyear_2027,metar_ops_label,user_external_login,user_role_rel,user`)
	run(`CREATE TABLE user(id BIGINT UNSIGNED PRIMARY KEY,status INT,mail_status INT,created_at DATETIME)`)
	run(`CREATE TABLE user_role_rel(user_id BIGINT UNSIGNED PRIMARY KEY,role_id INT)`)
	run(`CREATE TABLE metar_ops_label(user_id BIGINT UNSIGNED PRIMARY KEY,label VARCHAR(32))`)
	run(`CREATE TABLE user_external_login(id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,user_id BIGINT UNSIGNED,external_id VARCHAR(40),provider VARCHAR(60),created_at DATETIME,
        meta_pulse_user_id_guard BIGINT UNSIGNED AS (user_id) STORED UNIQUE,meta_pulse_external_id_guard VARCHAR(40) AS (external_id) STORED UNIQUE)`)
	run(`INSERT INTO user VALUES(1,1,1,'2026-11-01')`)
	run(`INSERT INTO user_role_rel VALUES(1,2)`)
	run(`INSERT INTO user (id,status,mail_status,created_at) WITH RECURSIVE users(x) AS (SELECT 2 UNION ALL SELECT x+1 FROM users WHERE x<=?) SELECT x,1,1,'2026-11-01' FROM users`, n)
	run(`INSERT INTO user_external_login(user_id,external_id,provider,created_at) SELECT id,id+1000,'pulse_user_center','2026-11-01' FROM user WHERE id>1`)
	s := events.New(db)
	if err = s.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.Now = events.NewYearFreezeAt
	return s
}

func newYearTestRecipient(id int, usage, contribution int64) events.NewYearRecipient {
	return events.NewYearRecipient{
		NewYearAllocation: events.NewYearAllocation{
			UserID:            strconv.Itoa(id),
			UsageCents:        usage,
			ContributionCents: contribution,
			TotalCents:        usage + contribution,
		},
		ExternalID: strconv.Itoa(id + 1000),
	}
}

func TestMySQLNewYearProjectionToDelivery(t *testing.T) {
	ctx := context.Background()
	s := packetFixture(t, 3)
	const actor = "1"
	roster := []events.NewYearRecipient{
		newYearTestRecipient(2, 58, 2500),
		newYearTestRecipient(3, 117, 0),
		newYearTestRecipient(4, 11688, 0),
	}
	for i := 0; i < 2; i++ {
		if err := s.FreezeNewYear(ctx, actor, roster); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	settled := false
	submit := func(_ context.Context, r, u, a uint64, e string, v, tickets int64) (giftSettlement, bool, error) {
		calls++
		if r != rewarddelivery.NewYear2027 || r >= rewarddelivery.AwardBase || u != 2 || a != 1 || e != "1002" || v != 2558 || tickets != 0 {
			t.Fatal("delivery identity or amount changed")
		}
		if calls == 1 {
			return giftSettlement{}, false, context.DeadlineExceeded
		}
		return giftSettlement{Flash: settled}, true, nil
	}
	check := func(id, phase string, amount, total int64) {
		t.Helper()
		state, err := s.NewYearStatus(ctx, id)
		if err != nil || state.Phase != phase || state.AmountCents != amount || state.TotalCents != total {
			t.Fatal(state, err)
		}
	}
	check("", "waiting", 0, 0)
	check("2", "waiting", 0, 0)
	s.Now = events.NewYearOpenAt
	check("2", "open", 0, 0)
	for i := 0; i < 2; i++ {
		state, err := claimAndDeliverNewYear(ctx, s, "2", submit)
		if err != nil || state.Phase != "pending" || state.AmountCents != 0 || state.TotalCents != 0 || calls != 1 {
			t.Fatal("claim response", state, err, calls)
		}
	}
	var after string
	if n, err := syncNewYearBatch(ctx, s, &after, submit); n != 1 || err != nil || after != "" {
		t.Fatal(n, err)
	}
	check("2", "pending", 0, 0)
	s.Now = events.NewYearEndAt
	if state, err := claimAndDeliverNewYear(ctx, s, "3", submit); err != nil || state.Phase != "closed" {
		t.Fatal("expired packet", state, err)
	}
	settled = true
	for i := 1; i >= 0; i-- {
		if n, err := syncNewYearBatch(ctx, s, &after, submit); n != i || err != nil {
			t.Fatal(n, err)
		}
	}
	check("2", "paid", 2558, 2558)
	check("3", "closed", 0, 2558)
	check("", "closed", 0, 2558)
	if calls != 3 {
		t.Fatal(calls)
	}
	uc := &UserCenter{eventStore: s}
	site := func() string { return "https://forum.test" }
	setNewYearTestEnv(t, nil)
	for _, user := range []string{"", "2", "3"} {
		var session func(*gin.Context) (string, error)
		if user != "" {
			session = func(*gin.Context) (string, error) { return user, nil }
		}
		w := newYearTestRequest(uc.newYearHandler(session, site, false), "GET", "", site(), "local", "")
		var resp struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &resp) != nil || string(resp.Data["total_cents"]) != "2558" {
			t.Fatal("projection")
		}
		want := 3
		if user == "2" {
			want++
			if string(resp.Data["amount_cents"]) != "2558" {
				t.Fatal("missing personal payment")
			}
		}
		if len(resp.Data) != want {
			t.Fatal("unexpected fields in member projection")
		}
	}
}

func TestMySQLNewYearRecoverySkipsBlockedRecipient(t *testing.T) {
	ctx := context.Background()
	s := packetFixture(t, 35)
	const actor = "1"
	roster := make([]events.NewYearRecipient, 35)
	for i := range roster {
		roster[i] = newYearTestRecipient(i+2, 147, 0)
	}
	if err := s.FreezeNewYear(ctx, actor, roster); err != nil {
		t.Fatal(err)
	}
	s.Now = events.NewYearOpenAt
	for _, r := range roster {
		v, e := s.ClaimNewYear(ctx, r.UserID)
		if e != nil || !v.FirstClaim {
			t.Fatal(e)
		}
	}
	allow := false
	submit := func(_ context.Context, _, u, _ uint64, _ string, _, _ int64) (giftSettlement, bool, error) {
		if u == 2 && !allow {
			return giftSettlement{}, false, nil
		}
		return giftSettlement{Flash: true}, true, nil
	}
	var after string
	if n, err := syncNewYearBatch(ctx, s, &after, submit); n != 32 || !errors.Is(err, events.ErrForbidden) || after == "" {
		t.Fatal(n, err)
	}
	if n, err := syncNewYearBatch(ctx, s, &after, submit); n != 3 || err != nil || after != "" {
		t.Fatal(n, err)
	}
	allow = true
	if n, err := syncNewYearBatch(ctx, s, &after, submit); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if got, e := s.NewYearStatus(ctx, "2"); e != nil || got.TotalCents != 35*147 || got.AmountCents != 147 || got.Phase != "paid" {
		t.Fatal(got, e)
	}
}
