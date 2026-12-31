package events

import (
	"context"
	"errors"
	"testing"
	"time"
)

func nyExec(t *testing.T, s *Store, query string, args ...any) {
	t.Helper()
	if _, err := s.DB.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func nyFixture(t *testing.T) *Store {
	t.Helper()
	s := fixture(t) // shared opt-in, dedicated _events_test database guard
	for _, q := range []string{
		`DROP TABLE IF EXISTS metar_newyear_2027_packet,metar_newyear_2027,metar_ops_label,user_external_login`,
		`ALTER TABLE user ADD COLUMN created_at DATETIME(6) DEFAULT '2026-12-30 15:59:59.999999'`,
		`CREATE TABLE metar_ops_label (user_id BIGINT UNSIGNED,label VARCHAR(32),PRIMARY KEY(user_id,label)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE user_external_login (user_id BIGINT,external_id VARCHAR(128),provider VARCHAR(50),
			created_at DATETIME(6) DEFAULT '2026-12-30 15:59:59.999999',
			meta_pulse_user_id_guard BIGINT GENERATED ALWAYS AS (IF(provider='pulse_user_center',user_id,NULL)) STORED UNIQUE,
			meta_pulse_external_id_guard VARCHAR(128) GENERATED ALWAYS AS (IF(provider='pulse_user_center',external_id,NULL)) STORED UNIQUE
		) ENGINE=InnoDB`,
		`INSERT INTO user (id,status,mail_status) VALUES (6,1,1),(7,1,1),(8,1,1),(9,1,1),(10,1,1)`,
		`INSERT INTO user_role_rel VALUES (2,1),(7,2),(10,2)`,
		`INSERT INTO metar_ops_label VALUES (2,'其他'),(6,'内部测试')`,
		`INSERT INTO user_external_login(user_id,external_id,provider) SELECT id,id+40,'pulse_user_center' FROM user WHERE id<>8`,
		`INSERT INTO user_external_login(user_id,external_id,provider) VALUES (8,'48','other')`,
	} {
		nyExec(t, s, q)
	}
	if err := s.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	nyAt(s, NewYearFreezeAt())
	return s
}

func nyAt(s *Store, at time.Time) { s.Now = func() time.Time { return at.UTC() } }

func nyCounts(t *testing.T, s *Store, packets int, reserved, paid int64) {
	t.Helper()
	var count int
	var r, p, reservedSum, paidSum int64
	err := s.DB.QueryRow(`SELECT COUNT(*),COALESCE(SUM(IF(claimed_ms IS NOT NULL,amount_cents,0)),0),
		COALESCE(SUM(IF(paid_ms IS NOT NULL,amount_cents,0)),0) FROM metar_newyear_2027_packet`).Scan(&count, &reservedSum, &paidSum)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.DB.QueryRow(`SELECT reserved_cents,paid_cents FROM metar_newyear_2027 WHERE id=1`).Scan(&r, &p); err != nil {
		t.Fatal(err)
	}
	if count != packets || reservedSum != reserved || r != reserved || paidSum != paid || p != paid {
		t.Fatalf("roster/reserved/paid = %d, %d/%d, %d/%d", count, r, reservedSum, p, paidSum)
	}
}

func nyCheckPools(t *testing.T, s *Store, usage, contribution, admin int64) {
	t.Helper()
	want := [3]int64{usage, contribution, admin}
	for source, query := range map[string]string{
		"budget":  `SELECT usage_cents,contribution_cents,admin_cents FROM metar_newyear_2027 WHERE id=1`,
		"packets": `SELECT SUM(usage_cents),SUM(contribution_cents),SUM(admin_cents) FROM metar_newyear_2027_packet`,
	} {
		var got [3]int64
		if err := s.DB.QueryRow(query).Scan(&got[0], &got[1], &got[2]); err != nil || got != want {
			t.Fatalf("%s usage/contribution/admin = %v, want %v: %v", source, got, want, err)
		}
	}
}

func nyState(t *testing.T, s *Store, user string, claim bool, phase string, total, amount int64, first bool) {
	t.Helper()
	read := s.NewYearStatus
	if claim {
		read = s.ClaimNewYear
	}
	got, err := read(context.Background(), user)
	want := NewYearState{FirstClaim: first, Phase: phase, ServerTimeMS: s.Now().UnixMilli(), TotalCents: total, AmountCents: amount}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestMySQLNewYearFreezeAtomicAndReplay(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	first := nyRecipient("2", "42", NewYearMaxUsageCents, NewYearContributionCents)
	second := nyRecipient("3", "43", 0, NewYearContributionCents)
	admin := nyAdminRecipient("7", "47")
	rows := []NewYearRecipient{first, second, admin}
	nyAt(s, NewYearFreezeAt().Add(-time.Nanosecond))
	if err := s.FreezeNewYear(ctx, "1", rows); !errors.Is(err, ErrClosed) {
		t.Fatal("early freeze", err)
	}
	nyAt(s, NewYearFreezeAt())
	for _, actor := range []string{"", "0", "01", "2", "4", "99"} {
		if err := s.FreezeNewYear(ctx, actor, rows); !errors.Is(err, ErrForbidden) {
			t.Fatal("invalid actor", err)
		}
	}
	nyExec(t, s, `INSERT INTO user_role_rel VALUES (1,1)`)
	if err := s.FreezeNewYear(ctx, "1", rows); !errors.Is(err, ErrForbidden) {
		t.Fatal("ambiguous admin", err)
	}
	nyExec(t, s, `DELETE FROM user_role_rel WHERE user_id=1 AND role_id=1`)
	for _, pair := range [][2]string{{"4", "44"}, {"5", "45"}, {"6", "46"}, {"7", "47"}, {"8", "48"}, {"9", "50"}, {"100", "140"}} {
		if err := s.FreezeNewYear(ctx, "1", []NewYearRecipient{first, nyRecipient(pair[0], pair[1], 0, NewYearContributionCents)}); !errors.Is(err, ErrForbidden) {
			t.Fatal("ineligible member did not reject whole batch", err)
		}
		nyCounts(t, s, 0, 0, 0)
	}
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal(err)
	}
	nyState(t, s, "2", false, "waiting", 0, 0, false)
	nyState(t, s, "7", true, "waiting", 0, 0, false)
	if err := s.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.FreezeNewYear(ctx, "1", []NewYearRecipient{admin, second, first}); err != nil {
		t.Fatal("order-only replay", err)
	}
	if err := s.FreezeNewYear(ctx, "10", rows); !errors.Is(err, ErrConflict) {
		t.Fatal("actor conflict", err)
	}
	for _, changed := range [][]NewYearRecipient{
		{first, admin}, {first, second, admin, nyRecipient("9", "49", 0, NewYearContributionCents)},
		{first, nyRecipient("3", "49", 0, NewYearContributionCents), admin},
		{nyRecipient("2", "42", first.UsageCents-1, NewYearContributionCents), nyRecipient("3", "43", 1, NewYearContributionCents), admin},
		{first, second, nyAdminRecipient("10", "50")},
		{first, second, nyAdminRecipient("7", "49")},
	} {
		if err := s.FreezeNewYear(ctx, "1", changed); !errors.Is(err, ErrConflict) {
			t.Fatal("changed roster", err)
		}
	}

	// Keep every packet intact. Even a transfer between pools that preserves the
	// grand total must conflict, not silently repair the published amounts.
	nyAt(s, NewYearEndAt())
	usage := first.UsageCents + second.UsageCents
	contribution := first.ContributionCents + second.ContributionCents
	nyCheckPools(t, s, usage, contribution, NewYearAdminCents)
	const setPools = `UPDATE metar_newyear_2027 SET usage_cents=?,contribution_cents=?,admin_cents=? WHERE id=1`
	for _, pools := range [][3]int64{
		{usage - NewYearContributionCents, contribution + NewYearContributionCents, NewYearAdminCents},
		{usage - NewYearAdminCents, contribution, 2 * NewYearAdminCents},
		{usage - 1, contribution, NewYearAdminCents},
		{usage, contribution - NewYearContributionCents, NewYearAdminCents},
		{usage, contribution, 0},
	} {
		nyExec(t, s, setPools, pools[0], pools[1], pools[2])
		if err := s.FreezeNewYear(ctx, "1", rows); !errors.Is(err, ErrConflict) {
			t.Fatalf("replay with mismatched pools %v: %v", pools, err)
		}
		var after [3]int64
		err := s.DB.QueryRow(`SELECT usage_cents,contribution_cents,admin_cents FROM metar_newyear_2027 WHERE id=1`).Scan(&after[0], &after[1], &after[2])
		if err != nil || after != pools {
			t.Fatalf("replay changed pools %v to %v: %v", pools, after, err)
		}
	}
	nyExec(t, s, setPools, usage, contribution, NewYearAdminCents)
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal("matching replay after close", err)
	}
	nyCounts(t, s, len(rows), 0, 0)
}

func TestMySQLNewYearMissedFreezeNeverCreates(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	rows := []NewYearRecipient{nyRecipient("2", "42", 1, 0)}
	// Cross midnight after staging the packets, then after updating the gate
	// but before commit. Neither transaction may publish anything.
	for _, inWindow := range []int{2, 3} {
		calls := 0
		s.Now = func() time.Time {
			calls++
			if calls <= inWindow {
				return NewYearOpenAt().Add(-time.Nanosecond)
			}
			return NewYearOpenAt()
		}
		if err := s.FreezeNewYear(ctx, "1", rows); !errors.Is(err, ErrClosed) {
			t.Fatalf("late publish after %d clock reads: %v", inWindow, err)
		}
		nyCounts(t, s, 0, 0, 0)
	}
	nyAt(s, NewYearOpenAt())
	if err := s.FreezeNewYear(ctx, "1", rows); !errors.Is(err, ErrClosed) {
		t.Fatal("late creation", err)
	}
	nyState(t, s, "2", false, "unavailable", 0, 0, false)
	nyState(t, s, "2", true, "unavailable", 0, 0, false)
	nyAt(s, NewYearEndAt())
	nyState(t, s, "2", true, "closed", 0, 0, false)
	nyCounts(t, s, 0, 0, 0)
}

func TestMySQLNewYearIdentityRechecked(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	rows := []NewYearRecipient{nyRecipient("2", "42", 1, 0), nyRecipient("3", "43", 2, 0)}
	// Model inconsistent guards independently of the raw owner and provider.
	nyExec(t, s, `ALTER TABLE user_external_login DROP COLUMN meta_pulse_user_id_guard, DROP COLUMN meta_pulse_external_id_guard`)
	nyExec(t, s, `ALTER TABLE user_external_login ADD COLUMN meta_pulse_user_id_guard BIGINT UNIQUE, ADD COLUMN meta_pulse_external_id_guard VARCHAR(128) UNIQUE`)
	nyExec(t, s, `UPDATE user_external_login SET meta_pulse_user_id_guard=user_id,meta_pulse_external_id_guard=external_id WHERE provider='pulse_user_center'`)
	changes := [][2]string{
		{`UPDATE user SET created_at='2026-12-30 16:00:00' WHERE id=3`, `UPDATE user SET created_at=DEFAULT WHERE id=3`},
		{`UPDATE user_external_login SET created_at='2026-12-30 16:00:00' WHERE user_id=3`, `UPDATE user_external_login SET created_at=DEFAULT WHERE user_id=3`},
		{`UPDATE user SET created_at=NULL WHERE id=3`, `UPDATE user SET created_at=DEFAULT WHERE id=3`},
		{`UPDATE user SET mail_status=2 WHERE id=3`, `UPDATE user SET mail_status=1 WHERE id=3`},
		{`UPDATE user SET status=2 WHERE id=3`, `UPDATE user SET status=1 WHERE id=3`},
		{`INSERT INTO user_role_rel VALUES (3,2)`, `DELETE FROM user_role_rel WHERE user_id=3`},
		{`INSERT INTO metar_ops_label VALUES (3,'内部测试')`, `DELETE FROM metar_ops_label WHERE user_id=3`},
		{`UPDATE user_external_login SET provider='other' WHERE user_id=3`, `UPDATE user_external_login SET provider='pulse_user_center' WHERE user_id=3`},
		{`UPDATE user_external_login SET meta_pulse_user_id_guard=NULL WHERE user_id=3`, `UPDATE user_external_login SET meta_pulse_user_id_guard=3 WHERE user_id=3`},
		{`UPDATE user_external_login SET meta_pulse_external_id_guard='501' WHERE user_id=3`, `UPDATE user_external_login SET meta_pulse_external_id_guard='43' WHERE user_id=3`},
		{`UPDATE user_external_login SET external_id='043' WHERE user_id=3`, `UPDATE user_external_login SET external_id='43' WHERE user_id=3`},
		{`UPDATE user_external_login SET user_id=103 WHERE user_id=3`, `UPDATE user_external_login SET user_id=3 WHERE user_id=103`},
	}
	for _, change := range changes {
		nyExec(t, s, change[0])
		if err := s.FreezeNewYear(ctx, "1", rows); !errors.Is(err, ErrForbidden) {
			t.Fatal("bad freeze identity", err)
		}
		nyExec(t, s, change[1])
	}
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal(err)
	}
	nyAt(s, NewYearOpenAt())
	for _, change := range changes {
		nyExec(t, s, change[0])
		nyState(t, s, "3", false, "unavailable", 0, 0, false)
		nyState(t, s, "3", true, "unavailable", 0, 0, false)
		nyExec(t, s, change[1])
	}
	nyState(t, s, "3", false, "open", 0, 0, false)
	nyCounts(t, s, 2, 0, 0)
}

func TestMySQLNewYearAdminEligibility(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	actor := nyAdminRecipient("1", "41")
	rows := []NewYearRecipient{actor, nyAdminRecipient("7", "47")}
	for _, ordinary := range []NewYearRecipient{nyAdminRecipient("2", "42"), nyAdminRecipient("3", "43")} {
		if err := s.FreezeNewYear(ctx, "1", []NewYearRecipient{actor, ordinary}); !errors.Is(err, ErrForbidden) {
			t.Fatal("non-admin accepted for admin share", err)
		}
		nyCounts(t, s, 0, 0, 0)
	}

	// The recipient's own active role and binding are required independently of
	// the publishing administrator, both at freeze and when claiming.
	changes := [][2]string{
		{`DELETE FROM user_role_rel WHERE user_id=7`, `INSERT INTO user_role_rel VALUES (7,2)`},
		{`INSERT INTO user_role_rel VALUES (7,1)`, `DELETE FROM user_role_rel WHERE user_id=7 AND role_id=1`},
		{`UPDATE user SET status=2 WHERE id=7`, `UPDATE user SET status=1 WHERE id=7`},
		{`UPDATE user SET mail_status=2 WHERE id=7`, `UPDATE user SET mail_status=1 WHERE id=7`},
		{`UPDATE user_external_login SET external_id='57' WHERE user_id=7`, `UPDATE user_external_login SET external_id='47' WHERE user_id=7`},
	}
	for i, change := range changes {
		nyExec(t, s, change[0])
		if err := s.FreezeNewYear(ctx, "1", rows); !errors.Is(err, ErrForbidden) {
			t.Fatalf("invalid admin identity %d at freeze: %v", i, err)
		}
		nyCounts(t, s, 0, 0, 0)
		nyExec(t, s, change[1])
	}
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal(err)
	}
	nyCheckPools(t, s, 0, 0, 2*NewYearAdminCents)
	nyAt(s, NewYearOpenAt())
	for _, change := range changes {
		nyExec(t, s, change[0])
		nyState(t, s, "7", false, "unavailable", 0, 0, false)
		nyState(t, s, "7", true, "unavailable", 0, 0, false)
		nyExec(t, s, change[1])
	}
	nyCounts(t, s, 2, 0, 0)
	nyState(t, s, "1", true, "pending", 0, 0, true)
	nyState(t, s, "7", true, "pending", 0, 0, true)
	nyCounts(t, s, 2, 2*NewYearAdminCents, 0)
}

func TestMySQLNewYearAdminBindingAndReplay(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	actor := nyAdminRecipient("1", "41")
	if err := s.FreezeNewYear(ctx, "1", []NewYearRecipient{actor, nyAdminRecipient("7", "")}); !errors.Is(err, ErrInvalid) {
		t.Fatal("empty admin destination at freeze", err)
	}
	nyCounts(t, s, 0, 0, 0)

	// A supplied ID is not enough: neither a missing binding nor an unrelated
	// provider can qualify an otherwise active administrator for the batch.
	nyExec(t, s, `DELETE FROM user_external_login WHERE user_id=10`)
	nyExec(t, s, `INSERT INTO user_role_rel VALUES (8,2)`)
	for _, unbound := range []NewYearRecipient{nyAdminRecipient("10", "50"), nyAdminRecipient("8", "48")} {
		if err := s.FreezeNewYear(ctx, "1", []NewYearRecipient{actor, unbound}); !errors.Is(err, ErrForbidden) {
			t.Fatal("unbound administrator did not reject the whole batch", err)
		}
		nyCounts(t, s, 0, 0, 0)
	}
	rows := []NewYearRecipient{actor, nyAdminRecipient("7", "47")}
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal(err)
	}
	nyAt(s, NewYearOpenAt())
	nyExec(t, s, `UPDATE user_external_login SET provider='other' WHERE user_id=7`)
	nyState(t, s, "7", false, "unavailable", 0, 0, false)
	nyState(t, s, "7", true, "unavailable", 0, 0, false)
	nyCounts(t, s, 2, 0, 0)
	nyExec(t, s, `UPDATE user_external_login SET provider='pulse_user_center' WHERE user_id=7`)
	nyState(t, s, "7", true, "pending", 0, 0, true)
	nyState(t, s, "7", true, "pending", 0, 0, false)
	nyCounts(t, s, 2, NewYearAdminCents, 0)
	want := NewYearDelivery{Actor: "1", UserID: "7", ExternalID: "47", AmountCents: NewYearAdminCents}
	if got, err := s.NewYearDeliveryFor(ctx, "7"); err != nil || got == nil || *got != want {
		t.Fatal("claim did not preserve the frozen binding", err)
	}
	if err := s.FreezeNewYear(ctx, "1", []NewYearRecipient{rows[1], actor}); err != nil {
		t.Fatal("original admin batch no longer matches after claim", err)
	}
	if err := s.FreezeNewYear(ctx, "1", []NewYearRecipient{actor, nyAdminRecipient("7", "57")}); !errors.Is(err, ErrConflict) {
		t.Fatal("different admin destination accepted on replay", err)
	}

	wrongAmount := want
	wrongAmount.AmountCents--
	if err := s.ConfirmNewYear(ctx, wrongAmount); !errors.Is(err, ErrConflict) {
		t.Fatal("changed admin amount accepted", err)
	}
	nyCounts(t, s, 2, NewYearAdminCents, 0)

	// Later changes cannot redirect the durable delivery or reserve again.
	nyExec(t, s, `UPDATE user_external_login SET external_id='77' WHERE user_id=7`)
	nyState(t, s, "7", true, "unavailable", 0, 0, false)
	if got, err := s.PendingNewYear(ctx, "", 10); err != nil || len(got) != 1 || got[0] != want {
		t.Fatal("recovery did not preserve the original admin delivery", err)
	}
	changed := want
	changed.ExternalID = "77"
	if err := s.ConfirmNewYear(ctx, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("redirected admin confirmation", err)
	}
	nyAt(s, NewYearEndAt())
	if err := s.ConfirmNewYear(ctx, want); err != nil {
		t.Fatal(err)
	}
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal("original binding replay after payment", err)
	}
	nyExec(t, s, `UPDATE user_external_login SET external_id='47' WHERE user_id=7`)
	nyState(t, s, "7", false, "paid", NewYearAdminCents, NewYearAdminCents, false)
	nyState(t, s, "1", true, "closed", NewYearAdminCents, 0, false)
	nyCounts(t, s, 2, NewYearAdminCents, NewYearAdminCents)
	nyCheckPools(t, s, 0, 0, 4_054)
}

func TestMySQLNewYearReceiptsAcrossMidnight(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	const firstAmount = 100 + NewYearContributionCents
	const both = firstAmount + NewYearContributionCents
	rows := []NewYearRecipient{
		nyRecipient("2", "42", 100, NewYearContributionCents), nyRecipient("3", "43", 1, 0),
		nyRecipient("9", "49", 0, NewYearContributionCents),
	}
	nyAt(s, NewYearOpenAt().Add(-time.Nanosecond))
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal(err)
	}
	nyState(t, s, "2", true, "waiting", 0, 0, false)
	nyAt(s, NewYearOpenAt())
	nyState(t, s, "", false, "login", 0, 0, false)
	nyState(t, s, "", true, "login", 0, 0, false)
	for _, user := range []string{"0", "02", "2x", "1", "6", "99"} {
		nyState(t, s, user, true, "unavailable", 0, 0, false)
	}
	nyState(t, s, "2", false, "open", 0, 0, false)
	if got, err := s.NewYearDeliveryFor(ctx, "2"); err != nil || got != nil {
		t.Fatal("unclaimed packet is not pending", err)
	}
	if got, err := s.PendingNewYear(ctx, "", 20); err != nil || len(got) != 0 {
		t.Fatal("freeze is not a claim", err)
	}
	item := NewYearDelivery{Actor: "1", UserID: "2", ExternalID: "42", AmountCents: firstAmount}
	if err := s.ConfirmNewYear(ctx, item); !errors.Is(err, ErrConflict) {
		t.Fatal("unclaimed confirmation", err)
	}
	nyState(t, s, "2", true, "pending", 0, 0, true)
	nyState(t, s, "2", true, "pending", 0, 0, false)
	nyState(t, s, "2", false, "pending", 0, 0, false)
	nyState(t, s, "3", false, "open", 0, 0, false)
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal("late replay of original", err)
	}
	nyAt(s, NewYearEndAt().Add(-time.Nanosecond))
	nyState(t, s, "9", true, "pending", 0, 0, true)
	nyCounts(t, s, 3, both, 0)
	nyAt(s, NewYearEndAt())
	nyState(t, s, "", false, "closed", 0, 0, false)
	nyState(t, s, "3", true, "closed", 0, 0, false)
	nyState(t, s, "2", true, "pending", 0, 0, false)
	if err := s.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	first, err := s.NewYearDeliveryFor(ctx, "2")
	if err != nil || first == nil || *first != item {
		t.Fatal("wrong original", err)
	}
	if got, err := s.PendingNewYear(ctx, "0", 1); err != nil || len(got) != 1 || got[0] != item {
		t.Fatal("wrong first page", err)
	}
	page, err := s.PendingNewYear(ctx, "2", 20)
	if err != nil || len(page) != 1 || page[0] != (NewYearDelivery{Actor: "1", UserID: "9", ExternalID: "49", AmountCents: NewYearContributionCents}) {
		t.Fatal("wrong next page", err)
	}
	if got, err := s.PendingNewYear(ctx, "9", 20); err != nil || len(got) != 0 {
		t.Fatal("unexpected extra page", err)
	}
	if err := s.ConfirmNewYear(ctx, page[0]); err != nil {
		t.Fatal(err)
	}
	nyState(t, s, "9", true, "paid", NewYearContributionCents, NewYearContributionCents, false)
	nyState(t, s, "2", false, "pending", NewYearContributionCents, 0, false)
	nyState(t, s, "3", false, "closed", NewYearContributionCents, 0, false)
	nyState(t, s, "", false, "closed", NewYearContributionCents, 0, false)
	for _, bad := range []NewYearDelivery{
		{Actor: "10", UserID: "2", ExternalID: "42", AmountCents: firstAmount},
		{Actor: "1", UserID: "3", ExternalID: "42", AmountCents: firstAmount},
		{Actor: "1", UserID: "2", ExternalID: "43", AmountCents: firstAmount},
		{Actor: "1", UserID: "2", ExternalID: "42", AmountCents: firstAmount + 1},
	} {
		if err := s.ConfirmNewYear(ctx, bad); !errors.Is(err, ErrConflict) {
			t.Fatal("mismatched confirmation", err)
		}
	}
	nyCounts(t, s, 3, both, NewYearContributionCents)
	// A changed live binding may not reveal or redirect the original packet.
	nyExec(t, s, `UPDATE user_external_login SET external_id='500' WHERE user_id=2`)
	if got, err := s.NewYearDeliveryFor(ctx, "2"); err != nil || got == nil || *got != item {
		t.Fatal("redirected original", err)
	}
	if err := s.ConfirmNewYear(ctx, item); err != nil {
		t.Fatal(err)
	}
	nyState(t, s, "2", false, "closed", both, 0, false)
	nyExec(t, s, `UPDATE user_external_login SET external_id='42' WHERE user_id=2`)
	// Replays must preserve the original confirmation time as well as the total.
	confirmedAt := s.Now()
	nyAt(s, confirmedAt.Add(time.Hour))
	for i := 0; i < 100; i++ {
		if err := s.ConfirmNewYear(ctx, item); err != nil {
			t.Fatalf("confirmation replay %d: %v", i+1, err)
		}
	}
	var paidMS int64
	if err := s.DB.QueryRow(`SELECT paid_ms FROM metar_newyear_2027_packet WHERE user_id=2`).Scan(&paidMS); err != nil || paidMS != confirmedAt.UnixMilli() {
		t.Fatal("replay changed original confirmation time", err)
	}
	bad := item
	bad.AmountCents++
	if err := s.ConfirmNewYear(ctx, bad); !errors.Is(err, ErrConflict) {
		t.Fatal("conflict after paid", err)
	}
	nyState(t, s, "2", true, "paid", both, firstAmount, false)
	nyState(t, s, "3", true, "closed", both, 0, false)
	if got, err := s.NewYearDeliveryFor(ctx, "2"); err != nil || got != nil {
		t.Fatal("paid packet still pending", err)
	}
	if got, err := s.PendingNewYear(ctx, "", 20); err != nil || len(got) != 0 {
		t.Fatal("unexpected redelivery", err)
	}
	nyCounts(t, s, 3, both, both)
}

func TestMySQLNewYearPacketLimits(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	// The extra cent leaves enough pool budget for either oversized packet.
	const tooMuch = NewYearMaxUsageCents + 1
	rows := []NewYearRecipient{nyRecipient("2", "42", NewYearMaxUsageCents, NewYearContributionCents), nyRecipient("3", "43", 1, 0)}
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal(err)
	}
	nyAt(s, NewYearOpenAt())

	// An admin share is fixed and cannot be mixed with either ordinary share.
	for _, parts := range [][3]int64{{0, 0, NewYearAdminCents - 1}, {1, 0, NewYearAdminCents}, {0, NewYearContributionCents, NewYearAdminCents}} {
		if _, err := s.DB.Exec(`UPDATE metar_newyear_2027_packet SET usage_cents=?,contribution_cents=?,admin_cents=? WHERE user_id=2`,
			parts[0], parts[1], parts[2]); err == nil {
			t.Fatalf("stored invalid admin packet %v", parts)
		}
	}
	// Check each ordinary constraint independently, then model a pre-existing table.
	const setPacket = `UPDATE metar_newyear_2027_packet SET usage_cents=?,contribution_cents=? WHERE user_id=2`
	if _, err := s.DB.Exec(setPacket, tooMuch, 0); err == nil {
		t.Fatal("usage above the individual limit was stored")
	}
	nyExec(t, s, `ALTER TABLE metar_newyear_2027_packet DROP CHECK ny2027_packet_usage`)
	if _, err := s.DB.Exec(setPacket, tooMuch, NewYearContributionCents); err == nil {
		t.Fatal("amount above the merged limit was stored")
	}
	nyExec(t, s, `ALTER TABLE metar_newyear_2027_packet DROP CHECK ny2027_packet_amount`)
	for _, contribution := range []int64{0, NewYearContributionCents} {
		nyExec(t, s, setPacket, tooMuch, contribution)
		nyState(t, s, "2", false, "unavailable", 0, 0, false)
		nyState(t, s, "2", true, "unavailable", 0, 0, false)
		nyCounts(t, s, 2, 0, 0)
	}

	nyExec(t, s, setPacket, NewYearMaxUsageCents, NewYearContributionCents)
	nyState(t, s, "2", true, "pending", 0, 0, true)
	item, err := s.NewYearDeliveryFor(ctx, "2")
	if err != nil || item == nil || item.AmountCents != NewYearMaxPacketCents {
		t.Fatal("missing maximum packet", err)
	}
	// An already claimed usage-only packet can fit the merged limit and still be invalid.
	nyExec(t, s, setPacket, tooMuch, 0)
	if got, err := s.NewYearDeliveryFor(ctx, "2"); err != nil || got != nil {
		t.Fatal("oversized usage offered for delivery", err)
	}
	if got, err := s.PendingNewYear(ctx, "", 1); err != nil || len(got) != 0 {
		t.Fatal("oversized usage in recovery scan", err)
	}
	bad := *item
	bad.AmountCents = tooMuch
	if err := s.ConfirmNewYear(ctx, bad); !errors.Is(err, ErrConflict) {
		t.Fatal("confirmed oversized usage", err)
	}
	nyExec(t, s, setPacket, NewYearMaxUsageCents, NewYearContributionCents)
	nyCounts(t, s, 2, NewYearMaxPacketCents, 0)
	if err := s.ConfirmNewYear(ctx, *item); err != nil {
		t.Fatal(err)
	}
	nyState(t, s, "2", false, "paid", NewYearMaxPacketCents, NewYearMaxPacketCents, false)
	nyCounts(t, s, 2, NewYearMaxPacketCents, NewYearMaxPacketCents)
}

func TestMySQLNewYearBudgetAndFailures(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	rows := []NewYearRecipient{nyRecipient("2", "42", 10, 0)}
	nyExec(t, s, `DROP TABLE metar_ops_label`)
	if err := s.FreezeNewYear(ctx, "1", rows); err == nil {
		t.Fatal("missing label source allowed freeze")
	}
	nyCounts(t, s, 0, 0, 0)
	nyExec(t, s, `CREATE TABLE metar_ops_label(user_id BIGINT,label VARCHAR(32),PRIMARY KEY(user_id,label)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)

	// Unlike SIGNAL, restoring OLD values lets UPDATE succeed with zero changed
	// rows. Each write must detect that and roll back the rest of its transaction.
	const skipGate = `CREATE TRIGGER ny_skip BEFORE UPDATE ON metar_newyear_2027 FOR EACH ROW SET
		NEW.actor=OLD.actor,NEW.frozen_ms=OLD.frozen_ms,
		NEW.usage_cents=OLD.usage_cents,NEW.contribution_cents=OLD.contribution_cents,NEW.admin_cents=OLD.admin_cents,
		NEW.reserved_cents=OLD.reserved_cents,NEW.paid_cents=OLD.paid_cents`
	const skipPacket = `CREATE TRIGGER ny_skip BEFORE UPDATE ON metar_newyear_2027_packet FOR EACH ROW SET
		NEW.claimed_ms=OLD.claimed_ms,NEW.paid_ms=OLD.paid_ms`
	checkNoChange := func(step, trigger string, packets int, reserved int64, write func() error) {
		t.Helper()
		nyExec(t, s, trigger)
		defer nyExec(t, s, `DROP TRIGGER ny_skip`)
		if err := write(); !errors.Is(err, ErrConflict) {
			t.Fatalf("unchanged %s: want conflict, got %v", step, err)
		}
		nyCounts(t, s, packets, reserved, 0)
	}
	checkNoChange("freeze", skipGate, 0, 0, func() error { return s.FreezeNewYear(ctx, "1", rows) })
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal(err)
	}
	nyAt(s, NewYearOpenAt())
	for _, amount := range []int64{NewYearAdminCents - 1, (NewYearAdminLimit + 1) * NewYearAdminCents} {
		if _, err := s.DB.Exec(`UPDATE metar_newyear_2027 SET admin_cents=? WHERE id=1`, amount); err == nil {
			t.Fatalf("stored invalid admin budget %d", amount)
		}
	}
	// Defensive check: even an unclaimed packet must fit the remaining budget.
	const setBudget = `UPDATE metar_newyear_2027 SET usage_cents=?,contribution_cents=?,admin_cents=?,reserved_cents=? WHERE id=1`
	for _, values := range [][4]int64{{10, 0, 0, 10}, {10, 0, 0, 1}, {163_646, 35_000, 4_054, 202_700}} {
		nyExec(t, s, setBudget, values[0], values[1], values[2], values[3])
		phase := "unavailable"
		if values[0]+values[1]+values[2] == values[3] {
			phase = "closed"
		}
		nyState(t, s, "2", false, phase, 0, 0, false)
		nyState(t, s, "2", true, phase, 0, 0, false)
	}
	nyExec(t, s, setBudget, 10, 0, 0, 0)
	nyExec(t, s, `DROP TABLE metar_ops_label`)
	if st, err := s.ClaimNewYear(ctx, "2"); err == nil || st.FirstClaim {
		t.Fatal("missing label source allowed claim")
	}
	nyExec(t, s, `CREATE TABLE metar_ops_label(user_id BIGINT,label VARCHAR(32),PRIMARY KEY(user_id,label)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	// Pass the closing boundary between the write and commit: roll back both.
	calls := 0
	s.Now = func() time.Time {
		calls++
		if calls <= 2 {
			return NewYearEndAt().Add(-time.Nanosecond)
		}
		return NewYearEndAt()
	}
	nyState(t, s, "2", true, "closed", 0, 0, false)
	nyCounts(t, s, 1, 0, 0)

	// Cancel at the same pre-commit check, this time with the window still open.
	commitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	calls = 0
	s.Now = func() time.Time {
		calls++
		if calls == 3 {
			cancel()
		}
		return NewYearOpenAt()
	}
	if got, err := s.ClaimNewYear(commitCtx, "2"); commitCtx.Err() == nil || err == nil || got != (NewYearState{}) {
		t.Fatalf("canceled commit returned %+v, %v", got, err)
	}
	nyCounts(t, s, 1, 0, 0)
	nyAt(s, NewYearOpenAt())

	claim := func() error {
		got, err := s.ClaimNewYear(ctx, "2")
		if got != (NewYearState{}) {
			t.Fatalf("failed claim returned %+v, %v", got, err)
		}
		return err
	}
	checkNoChange("reservation", skipGate, 1, 0, claim)
	checkNoChange("claim stamp", skipPacket, 1, 0, claim)
	const failUpdate = `CREATE TRIGGER ny_fail BEFORE UPDATE ON metar_newyear_2027_packet FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='test rollback'`
	nyExec(t, s, failUpdate)
	if err := claim(); err == nil {
		t.Fatal("failed claim reported success")
	}
	nyCounts(t, s, 1, 0, 0)
	nyExec(t, s, `DROP TRIGGER ny_fail`)
	nyState(t, s, "2", true, "pending", 0, 0, true)
	item, err := s.NewYearDeliveryFor(ctx, "2")
	if err != nil || item == nil {
		t.Fatal("missing original", err)
	}
	confirm := func() error { return s.ConfirmNewYear(ctx, *item) }
	checkNoChange("paid counter", skipGate, 1, 10, confirm)
	checkNoChange("payment stamp", skipPacket, 1, 10, confirm)
	nyExec(t, s, failUpdate)
	if err = confirm(); err == nil {
		t.Fatal("failed payment reported success")
	}
	nyCounts(t, s, 1, 10, 0)
	nyExec(t, s, `DROP TRIGGER ny_fail`)
	if err = confirm(); err != nil {
		t.Fatal(err)
	}
	nyState(t, s, "2", false, "paid", 10, 10, false)
	nyCounts(t, s, 1, 10, 10)
}

func nyFullFixture(t *testing.T) (*Store, []NewYearRecipient) {
	t.Helper()
	s := nyFixture(t)
	nyExec(t, s, `INSERT INTO user (id,status,mail_status) WITH RECURSIVE ids(n) AS
		(SELECT 100 UNION ALL SELECT n+1 FROM ids WHERE n<671) SELECT n,1,1 FROM ids`)
	nyExec(t, s, `INSERT INTO user_external_login (user_id,external_id,provider)
		SELECT id,id+40,'pulse_user_center' FROM user WHERE id BETWEEN 100 AND 671`)
	return s, nyFullBudgetRows()
}

func TestMySQLNewYearConcurrentFullBudget(t *testing.T) {
	s, rows := nyFullFixture(t)
	ctx := context.Background()
	// Race two claims and confirmations for every bound recipient, including
	// both administrators, with each pool at its exact limit.
	attempts := 2 * len(rows)
	errs := make(chan error, attempts)
	for i := 0; i < 10; i++ {
		go func() { errs <- s.FreezeNewYear(ctx, "1", rows) }()
	}
	for i := 0; i < 10; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	nyCounts(t, s, len(rows), 0, 0)
	nyCheckPools(t, s, 163_646, 35_000, 4_054)
	nyAt(s, NewYearOpenAt())
	type reply struct {
		user  string
		state NewYearState
		err   error
	}
	results := make(chan reply, attempts)
	for i := 0; i < attempts; i++ {
		go func(user string) {
			st, err := s.ClaimNewYear(ctx, user)
			results <- reply{user, st, err}
		}(rows[i/2].UserID)
	}
	firsts := make(map[string]int)
	for i := 0; i < attempts; i++ {
		r := <-results
		if r.err != nil || r.state.Phase != "pending" || r.state.TotalCents != 0 || r.state.AmountCents != 0 {
			t.Errorf("concurrent claim: %+v %v", r.state, r.err)
		}
		if r.state.FirstClaim {
			firsts[r.user]++
		}
	}
	for _, r := range rows {
		if firsts[r.UserID] != 1 {
			t.Error("expected one immediate delivery per recipient")
		}
	}
	nyCounts(t, s, len(rows), 202_700, 0)
	nyState(t, s, "", false, "closed", 0, 0, false)
	nyState(t, s, "99", true, "closed", 0, 0, false)
	nyAt(s, NewYearEndAt().Add(time.Hour))
	work, err := s.PendingNewYear(ctx, "", 500)
	if err != nil || len(work) != 500 {
		t.Fatal("wrong first pending page", len(work), err)
	}
	tail, err := s.PendingNewYear(ctx, work[len(work)-1].UserID, 500)
	if err != nil || len(tail) != 74 {
		t.Fatal("wrong final pending page", len(tail), err)
	}
	work = append(work, tail...)
	for i, item := range work {
		if item.UserID != rows[i].UserID || item.ExternalID != rows[i].ExternalID || item.AmountCents != rows[i].TotalCents || item.Actor != "1" {
			t.Fatal("pending delivery/order drift")
		}
	}
	for i := 0; i < attempts; i++ {
		go func(item NewYearDelivery) { errs <- s.ConfirmNewYear(ctx, item) }(work[i/2])
	}
	for i := 0; i < attempts; i++ {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	nyCounts(t, s, len(rows), 202_700, 202_700)
	nyCheckPools(t, s, 163_646, 35_000, 4_054)
	nyState(t, s, "1", true, "paid", 202_700, NewYearAdminCents, false)
	nyState(t, s, "7", true, "paid", 202_700, NewYearAdminCents, false)
	nyState(t, s, "100", true, "paid", 202_700, 58, false)
	nyState(t, s, "671", true, "paid", 202_700, 14_188, false)
	nyState(t, s, "", false, "closed", 202_700, 0, false)
}

func TestMySQLNewYearExactLargeIDs(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	const user = "10000000000000001"
	const external = "18446744073709551615"
	nyExec(t, s, `INSERT INTO user (id,status,mail_status) VALUES (?,1,1)`, user)
	nyExec(t, s, `INSERT INTO user_external_login (user_id,external_id,provider) VALUES (?,?,'pulse_user_center')`, user, external)
	if err := s.FreezeNewYear(ctx, "1", []NewYearRecipient{nyRecipient(user, "18446744073709551614", 1, 0)}); !errors.Is(err, ErrForbidden) {
		t.Fatal("rounded external", err)
	}
	if err := s.FreezeNewYear(ctx, "1", []NewYearRecipient{nyRecipient(user, external, 1, 0)}); err != nil {
		t.Fatal(err)
	}
	nyAt(s, NewYearOpenAt())
	nyState(t, s, "10000000000000000", true, "unavailable", 0, 0, false)
	nyState(t, s, user, true, "pending", 0, 0, true)
	page, err := s.PendingNewYear(ctx, "10000000000000000", 1)
	if err != nil || len(page) != 1 || page[0].UserID != user || page[0].ExternalID != external {
		t.Fatal("rounded cursor or recipient", err)
	}
	bad := page[0]
	bad.ExternalID = "18446744073709551614"
	if err := s.ConfirmNewYear(ctx, bad); !errors.Is(err, ErrConflict) {
		t.Fatal("rounded confirmation", err)
	}
	if err := s.ConfirmNewYear(ctx, page[0]); err != nil {
		t.Fatal(err)
	}
	nyState(t, s, user, false, "paid", 1, 1, false)
}

func TestMySQLNewYearTimestampCutoff(t *testing.T) {
	s := nyFixture(t)
	ctx := context.Background()
	// Unlike UTC DATETIME, Answer's TIMESTAMP is displayed in the connection
	// time zone. Populate by epoch to avoid assuming the machine uses UTC.
	nyExec(t, s, `ALTER TABLE user MODIFY created_at TIMESTAMP(6) NULL`)
	nyExec(t, s, `ALTER TABLE user_external_login MODIFY created_at TIMESTAMP(6) NULL`)
	cutoff := time.Date(2026, 12, 30, 16, 0, 0, 0, time.UTC).Unix()
	rows := []NewYearRecipient{nyRecipient("2", "42", 1, 0)}
	for _, q := range []string{`UPDATE user SET created_at=FROM_UNIXTIME(?) WHERE id=2`, `UPDATE user_external_login SET created_at=FROM_UNIXTIME(?) WHERE user_id=2`} {
		nyExec(t, s, q, cutoff)
		if err := s.FreezeNewYear(ctx, "1", rows); !errors.Is(err, ErrForbidden) {
			t.Fatal("inclusive source cutoff", err)
		}
		nyExec(t, s, q, cutoff-1)
	}
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal(err)
	}
	nyAt(s, NewYearOpenAt())
	nyState(t, s, "2", false, "open", 0, 0, false)
	nyExec(t, s, `UPDATE user_external_login SET created_at=FROM_UNIXTIME(?) WHERE user_id=2`, cutoff)
	nyState(t, s, "2", true, "unavailable", 0, 0, false)
	nyCounts(t, s, 1, 0, 0)
}

func TestMySQLNewYearAllChunksFreezeTogether(t *testing.T) {
	s, rows := nyFullFixture(t)
	ctx := context.Background()
	// One missing binding in the second chunk must roll back both inserts.
	last := len(rows) - 1
	nyExec(t, s, `DELETE FROM user_external_login WHERE user_id=?`, rows[last].UserID)
	if err := s.FreezeNewYear(ctx, "1", rows); !errors.Is(err, ErrForbidden) {
		t.Fatal("partial batch", err)
	}
	nyCounts(t, s, 0, 0, 0)
	nyExec(t, s, `INSERT INTO user_external_login (user_id,external_id,provider) VALUES (?,?,'pulse_user_center')`,
		rows[last].UserID, rows[last].ExternalID)
	// Swap two different usage amounts within the second chunk. The complete
	// amount histogram and all three budgets still match, but the owners differ.
	other := append([]NewYearRecipient(nil), rows...)
	a, b := rows[last-5], rows[last]
	other[last-5] = nyRecipient(a.UserID, a.ExternalID, b.UsageCents, a.ContributionCents)
	other[last] = nyRecipient(b.UserID, b.ExternalID, a.UsageCents, b.ContributionCents)
	done := make(chan error, 1)
	go func() { done <- s.FreezeNewYear(ctx, "1", rows) }()
	err := s.FreezeNewYear(ctx, "1", other)
	concurrent := <-done
	if !((err == nil && errors.Is(concurrent, ErrConflict)) || (concurrent == nil && errors.Is(err, ErrConflict))) {
		t.Fatal("conflicting freezes must have one winner", err, concurrent)
	}
	if err == nil {
		rows = other
	}
	nyCounts(t, s, 574, 0, 0)
	nyCheckPools(t, s, 163_646, 35_000, 4_054)
	nyAt(s, NewYearOpenAt())
	nyState(t, s, "671", true, "pending", 0, 0, true)
	if err := s.FreezeNewYear(ctx, "1", rows); err != nil {
		t.Fatal("winning batch did not replay", err)
	}
	nyCounts(t, s, 574, rows[last].TotalCents, 0)
}
