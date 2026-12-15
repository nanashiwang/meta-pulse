package communitytickets

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestRandomFlashCentsBounds(t *testing.T) {
	for i := 0; i < 1000; i++ {
		c, err := flashCentsForDay(LongTermFlashDay, randomCentIndex)
		if err != nil || c < 15 || c > 150 {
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
	if twiceSum != 2*100*35 {
		t.Fatal(twiceSum)
	}
	for _, v := range [][3]int64{{0, 15, 35}, {74, 15, 35}, {75, 36, 71}, {94, 36, 71}, {95, 72, 150}, {99, 72, 150}} {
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
	must(t, s.DB, "INSERT INTO metar_checkin_flash(user_id,earned_day,event_id,external_id,cents) VALUES(2,'2026-12-31',1,'102',1)")
	ctx := context.Background()
	if err := s.CollectFlash(ctx); err != nil {
		t.Fatal(err)
	}
	old, err := s.Flash(ctx, "2", "2026-12-31")
	if err != nil || old.Cents != 1 {
		t.Fatal(old, err)
	}
	fresh, err := s.Flash(ctx, "2", "2027-01-01")
	if err != nil || fresh.Cents < 15 || fresh.Cents > 150 {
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
