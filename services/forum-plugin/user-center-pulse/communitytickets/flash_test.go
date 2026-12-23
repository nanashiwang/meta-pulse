package communitytickets

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/growth"
)

func TestMySQLFlashOnlyAndNormalClaimsOnTicketDays(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	// Use the real growth event writer instead of fabricating a check-in.
	must(t, s.DB, "DROP TABLE IF EXISTS metar_exp_event,metar_exp_account,metar_exp_ledger,metar_exp_config")
	g := growth.New(s.DB)
	g.Now = s.Now
	if err := g.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	for i, day := range []string{"2026-12-25", "2026-12-28", "2027-01-01"} {
		*now, _ = time.Parse("2006-01-02", day)
		if ScheduledCheckinTickets(day) != 3 {
			t.Fatal("fixture must be a ticket day")
		}
		quota := int64(0)
		if i == 2 {
			quota = 1
		}
		if err := g.Checkin(ctx, "2", "102", func(context.Context, string, string, string) (*int64, error) { return &quota, nil }); err != nil {
			t.Fatal(err)
		}
		if ok, err := s.FlashEligible(ctx, "2", day); !ok || err != nil {
			t.Fatal("missing flash claim", err)
		}
		if i == 0 {
			if err := s.PrepareFlash(ctx, "2"); err != nil {
				t.Fatal(err)
			}
		}
		collect(t, s)
		p, err := s.Progress(ctx, "2")
		if err != nil || p.CheckinFlashOnly != (quota == 0) || p.CheckedIn != (quota > 0) || p.CheckinTicketTarget != int(quota)*3 || p.Earned != int(quota)*3 {
			t.Fatal("incorrect ticket eligibility", day, p, err)
		}
	}
	// A delayed repair after the year boundary must never upgrade a fixed claim.
	if err := s.CollectFlash(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.PrepareFlash(ctx, "2"); err != nil {
		t.Fatal(err)
	}
	for day, max := range map[string]int64{"2026-12-25": 1, "2026-12-28": 1, "2027-01-01": 75} {
		v, err := s.Flash(ctx, "2", day)
		if err != nil || v.Cents < 1 || v.Cents > max || v.Status != "pending" {
			t.Fatal("incorrect flash", day, v.Cents, err)
		}
	}
}

func TestRandomFlashCentsBounds(t *testing.T) {
	for i := 0; i < 1000; i++ {
		c, err := flashCentsForDay(LongTermFlashDay, randomCentIndex)
		if err != nil || c < 1 || c > 75 {
			t.Fatal(c, err)
		}
	}
}
func TestFlashDistributionByEarnedDay(t *testing.T) {
	midnight := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC)
	if Day(midnight) != LongTermFlashDay {
		t.Fatal("incorrect Shanghai boundary")
	}
	for _, n := range []int64{0, 149} {
		c, err := flashCentsForDay(Day(midnight.Add(-time.Nanosecond)), func(limit int64) (int64, error) {
			if limit != 150 {
				t.Fatal("old receipt changed bands")
			}
			return n, nil
		})
		if err != nil || c != n+1 {
			t.Fatal(c, err)
		}
	}
	var twiceSum int64
	for bucket := int64(0); bucket < 100; bucket++ {
		lo, hi := flashBand(bucket)
		twiceSum += lo + hi
		for offset := int64(0); offset <= hi-lo; offset++ {
			calls := 0
			amount, err := flashCentsForDay(Day(midnight), func(limit int64) (int64, error) {
				calls++
				if calls == 1 && limit == 100 {
					return bucket, nil
				}
				if calls == 2 && limit == hi-lo+1 {
					return offset, nil
				}
				t.Fatalf("unexpected range %d", limit)
				return 0, nil
			})
			if err != nil || calls != 2 || amount != lo+offset {
				t.Fatal(bucket, amount, err)
			}
		}
	}
	if twiceSum != 2*100*30 {
		t.Fatal(twiceSum)
	}
	for _, v := range [][3]int64{{0, 1, 40}, {74, 1, 40}, {75, 41, 69}, {94, 41, 69}, {95, 70, 75}, {99, 70, 75}} {
		lo, hi := flashBand(v[0])
		if lo != v[1] || hi != v[2] {
			t.Fatal(v, lo, hi)
		}
	}
	for failAt := 1; failAt <= 2; failAt++ {
		calls := 0
		_, err := flashCentsForDay(LongTermFlashDay, func(int64) (int64, error) {
			calls++
			if calls == failAt {
				return 0, sql.ErrConnDone
			}
			return 0, nil
		})
		if !errors.Is(err, sql.ErrConnDone) {
			t.Fatal("ignored random source error")
		}
	}
}

func TestMySQLFlashNewYearRecoveryUsesOriginalDay(t *testing.T) {
	s, now := fixture(t)
	*now = time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	must(t, s.DB, "ALTER TABLE metar_exp_event ADD earned_day CHAR(10), ADD status VARCHAR(16)")
	must(t, s.DB, "INSERT INTO metar_exp_event(id,user_id,kind,occurred_at,earned_day,status) VALUES(1,2,'checkin',?,'2026-12-31','awarded'),(2,2,'checkin',?,'2027-01-01','awarded')", now.Add(-24*time.Hour).Unix(), now.Unix())
	must(t, s.DB, "INSERT INTO metar_checkin_flash(user_id,earned_day,event_id,external_id,cents) VALUES(2,'2026-12-31',1,'102',150)")
	ctx := context.Background()
	if err := s.CollectFlash(ctx); err != nil {
		t.Fatal(err)
	}
	old, err := s.Flash(ctx, "2", "2026-12-31")
	if err != nil || old.Cents != 150 {
		t.Fatal(old, err)
	}
	fresh, err := s.Flash(ctx, "2", "2027-01-01")
	if err != nil || fresh.Cents < 1 || fresh.Cents > 75 {
		t.Fatal(fresh, err)
	}
	*now = now.Add(24 * time.Hour)
	if err = s.PrepareFlash(ctx, "2"); err != nil {
		t.Fatal(err)
	}
	replay, err := s.Flash(ctx, "2", "2027-01-01")
	if err != nil || replay != fresh {
		t.Fatal(replay, err)
	}
}

func TestMySQLFlashStoredBeforeDeliveryAndNeverRerolled(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	*now = time.Date(2026, 11, 18, 1, 0, 0, 0, time.UTC)
	must(t, s.DB, "ALTER TABLE metar_exp_event ADD earned_day CHAR(10), ADD status VARCHAR(16)")
	must(t, s.DB, "INSERT INTO metar_exp_event(id,user_id,kind,occurred_at,earned_day,status) VALUES(1,2,'checkin',?,'2026-11-18','awarded'),(2,3,'checkin',?,'2026-11-18','awarded'),(3,4,'checkin',?,'2026-11-18','awarded')", now.Unix(), now.Unix(), now.Unix())
	if err := s.CollectFlash(ctx); err != nil {
		t.Fatal(err)
	}
	first, err := s.Flash(ctx, "2", "2026-11-18")
	if err != nil || first.Cents < 1 || first.Cents > 150 || first.GrantID != "" || first.Status != "pending" {
		t.Fatal(first, err)
	}
	for i := 0; i < 100; i++ {
		if err = s.PrepareFlash(ctx, "2"); err != nil {
			t.Fatal(err)
		}
	}
	again, err := s.Flash(ctx, "2", "2026-11-18")
	if err != nil || again != first {
		t.Fatal("rerolled", again, err)
	}
	for _, user := range []string{"3", "4"} {
		if _, err = s.Flash(ctx, user, "2026-11-18"); !errors.Is(err, sql.ErrNoRows) {
			t.Fatal("unbound/inactive eligible", user, err)
		}
	}
	if err = s.SaveFlash(ctx, first, "pg_one", "pending", first.Cents); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveFlash(ctx, first, "pg_one", "settled", first.Cents); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveFlash(ctx, first, "pg_one", "pending", first.Cents); err != nil {
		t.Fatal(err)
	}
	settled, err := s.Flash(ctx, "2", "2026-11-18")
	if err != nil || settled.Status != "settled" {
		t.Fatal("stale response regressed", settled, err)
	}
	if err = s.SaveFlash(ctx, first, "pg_one", "settled", first.Cents+1); err == nil {
		t.Fatal("amount mismatch accepted")
	}
	*now = now.AddDate(0, 0, 1)
	must(t, s.DB, "INSERT INTO metar_exp_event(id,user_id,kind,occurred_at,earned_day,status) VALUES(4,2,'checkin',?,'2026-11-19','awarded')", now.Unix())
	if err = s.CollectFlash(ctx); err != nil {
		t.Fatal(err)
	}
	next, err := s.Flash(ctx, "2", "2026-11-19")
	if err != nil || next.EventID == first.EventID {
		t.Fatal(next, err)
	}
}
