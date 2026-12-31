package events

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestGreetingCalendar(t *testing.T) {
	for _, x := range []struct{ at, phase string }{
		{"2026-12-31T15:59:59.999Z", "waiting"}, {"2026-12-31T16:00:00Z", "login"},
		{"2027-01-07T15:59:59.999Z", "login"}, {"2027-01-07T16:00:00Z", "closed"},
	} {
		now, err := time.Parse(time.RFC3339Nano, x.at)
		if err != nil || GreetingAt(now).Phase != x.phase {
			t.Fatal(x, err)
		}
	}
}

func TestMySQLNewYearGreetingWeek(t *testing.T) {
	ctx := context.Background()
	s := nyFixture(t)
	nyExec(t, s, "DELETE FROM metar_greeting_2027")
	check := func(user string, submit bool, phase string, first bool) GreetingState {
		t.Helper()
		v, err := s.Greeting(ctx, user, submit)
		if err != nil || v.Phase != phase || (v.First != nil) != first || (phase == "paid") != (v.AmountCents == 2027) {
			t.Fatal(user, phase, v.Phase, err)
		}
		return v
	}
	nyAt(s, GreetingOpens().Add(-time.Nanosecond))
	check("2", true, "waiting", false)
	nyAt(s, GreetingOpens())
	check("", false, "login", false)
	check("2", false, "open", false)
	for _, id := range []string{"4", "5"} {
		check(id, true, "unavailable", false)
	}
	for _, id := range []string{"0", "02", "2x"} {
		if _, err := s.Greeting(ctx, id, true); !errors.Is(err, ErrForbidden) {
			t.Fatal(id, err)
		}
	}
	check("8", true, "unbound", false)
	if list, err := s.PendingGreetings(ctx, "", 20); err != nil || len(list) != 0 {
		t.Fatal("read or invalid entry created participant")
	}
	nyAt(s, GreetingOpens().Add(4*24*time.Hour))
	nyExec(t, s, `INSERT INTO user_external_login(user_id,external_id,provider,created_at) VALUES (8,'48','pulse_user_center','2027-01-05')`)
	nyExec(t, s, `UPDATE user SET created_at='2027-01-05' WHERE id=8`)
	check("8", false, "open", false)
	item := *check("8", true, "pending", true).First
	if item.AmountCents != 2027 || item.Actor != "8" || item.ExternalID != "48" {
		t.Fatal("unexpected entry")
	}
	check("8", true, "pending", false)
	check("7", true, "pending", true)
	nyAt(s, GreetingCloses().Add(-time.Millisecond))
	check("2", true, "pending", true)
	nyAt(s, GreetingCloses())
	check("3", true, "closed", false)
	check("", false, "closed", false)
	check("8", true, "pending", false)
	wrong := item
	wrong.AmountCents++
	if err := s.ConfirmGreeting(ctx, wrong); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	wrong = item
	wrong.ExternalID = "49"
	if err := s.ConfirmGreeting(ctx, wrong); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	check("8", false, "pending", false)
	for i := 0; i < 2; i++ {
		if err := s.ConfirmGreeting(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	check("8", true, "paid", false)
	nyExec(t, s, `UPDATE user_external_login SET external_id='98' WHERE user_id=8 AND provider='pulse_user_center'`)
	if _, err := s.Greeting(ctx, "8", false); !errors.Is(err, ErrConflict) {
		t.Fatal("receipt visible to another binding", err)
	}
}

func TestMySQLNewYearGreetingConcurrent(t *testing.T) {
	ctx := context.Background()
	s := nyFixture(t)
	nyExec(t, s, "DELETE FROM metar_greeting_2027")
	nyAt(s, GreetingOpens())
	var wg sync.WaitGroup
	var count atomic.Int32
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := s.Greeting(ctx, "2", true)
			if err != nil || v.Phase != "pending" {
				t.Errorf("duplicate: %s %v", v.Phase, err)
				return
			}
			if v.First != nil {
				count.Add(1)
			}
		}()
	}
	wg.Wait()
	rows, err := s.PendingGreetings(ctx, "", 32)
	if count.Load() != 1 || err != nil || len(rows) != 1 || rows[0].AmountCents != 2027 {
		t.Fatal(count.Load(), err, len(rows))
	}
	// A claimant cannot move their entry or repeat through another forum account.
	nyExec(t, s, `UPDATE user_external_login SET external_id='99' WHERE user_id=2`)
	nyExec(t, s, `UPDATE user_external_login SET external_id='42' WHERE user_id=3`)
	for _, id := range []string{"2", "3"} {
		if _, err := s.Greeting(ctx, id, true); err == nil {
			t.Fatal("identity reused", id)
		}
	}
	// Even if an in-flight request started before midnight, eligibility is
	// determined after the member lock and account/binding read.
	calls := 0
	s.Now = func() time.Time {
		calls++
		if calls == 1 {
			return GreetingCloses().Add(-time.Millisecond)
		}
		return GreetingCloses()
	}
	if v, err := s.Greeting(ctx, "7", true); err != nil || v.Phase != "closed" {
		t.Fatal(v.Phase, err)
	}
	if rows, err = s.PendingGreetings(ctx, "", 32); err != nil || len(rows) != 1 {
		t.Fatal(err, len(rows))
	}
}
