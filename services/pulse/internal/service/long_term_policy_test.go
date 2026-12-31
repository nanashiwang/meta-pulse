package service

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/nanashiwang/meta-pulse/internal/ports"
	mysqlstore "github.com/nanashiwang/meta-pulse/internal/store/mysql"
)

func TestLongTermPrizeDistribution(t *testing.T) {
	for _, unit := range []int64{2, 100, 500000, int64(maxPublicRewardInteger) / 100 * 2} {
		rows, err := LongTermPrizes(unit)
		if err != nil || len(rows) != 9 {
			t.Fatal(err, len(rows))
		}
		var total, exp uint64
		sum := new(big.Int)
		for i, p := range rows {
			if p.Weight != []uint64{6000, 3300, 550, 100, 35, 15, 50, 30, 20}[i] {
				t.Fatal(i, p.Weight)
			}
			if i < 6 {
				if p.Amount != (unit/2)*[]int64{1, 2, 4, 10, 20, 100}[i] || p.RewardType != "newapi_quota" {
					t.Fatal(p)
				}
				total += p.Weight
				sum.Add(sum, new(big.Int).Mul(big.NewInt(p.Amount), new(big.Int).SetUint64(p.Weight)))
			} else {
				if p.Amount != []int64{1, 4, 20}[i-6] || p.RewardType != ExperienceRewardType {
					t.Fatal(p)
				}
				exp += p.Weight
			}
		}
		if total != 10000 || exp != 100 || sum.Cmp(new(big.Int).Mul(big.NewInt(9000), big.NewInt(unit))) != 0 || !usesDrawBonus(LongTermPolicyKey) || drawBonusPercentage != 10 {
			t.Fatal(sum, total, exp)
		}
	}
	for _, unit := range []int64{0, -1, 1, 3, 500001, int64(maxPublicRewardInteger)/50 + 1} {
		if _, err := LongTermPrizes(unit); !errors.Is(err, ErrInvalidPeriod) {
			t.Fatal(unit)
		}
	}
}

func TestLongTermPolicySchedulesOnceAndDoesNotBackdate(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC)
	for _, late := range []bool{false, true} {
		u, svc, now := policyFixture(t, true)
		when := start
		if late {
			now = start.Add(12 * time.Hour)
			when = now
		}
		svc.now = func() time.Time { return now }
		result, err := svc.ApplyLongTermPolicy(ctx, 500000)
		if err != nil || result.Key != LongTermPolicyKey || !result.StartsAt.Equal(when) || result.QuotaValidityDays != 30 || len(u.admin.periods) != 2 || len(u.audit.logs) != 1 {
			t.Fatal(result, err)
		}
		p := checkinPolicyPeriods{u.admin}
		old, err := p.FindActiveAt(ctx, when.Add(-time.Nanosecond))
		if err != nil || old.ID != 1 {
			t.Fatal(old, err)
		}
		next, err := p.FindActiveAt(ctx, when)
		if err != nil || next.Key != LongTermPolicyKey {
			t.Fatal(next, err)
		}
		now = when.Add(time.Hour)
		after := next
		after.ID = 99
		after.Key = "operator"
		after.StartsAt = now
		after.ConfigVersion = "operator"
		u.admin.periods = append(u.admin.periods, after)
		replay, err := svc.ApplyLongTermPolicy(ctx, 500000)
		if err != nil || replay.PeriodID != next.ID || !replay.StartsAt.Equal(when) || len(u.audit.logs) != 1 || len(u.admin.periods) != 3 {
			t.Fatal(replay, err)
		}
		lot := &ports.TicketLot{EarnedAt: when.Add(-time.Hour), QuotaExpiresAt: now.Add(time.Hour)}
		selected, err := ticketPool(ctx, p, after, old, lot, now)
		if err != nil || selected.ID != old.ID {
			t.Fatal(selected, err)
		}
		lot.EarnedAt = when
		selected, err = ticketPool(ctx, p, after, next, lot, now)
		if err != nil || selected.ID != after.ID {
			t.Fatal(selected, err)
		}
		lot.EarnedAt = when.Add(-time.Hour)
		lot.QuotaExpiresAt = now
		selected, err = ticketPool(ctx, p, after, old, lot, now)
		if err != nil || selected.ID != after.ID {
			t.Fatal(selected, err)
		}
	}
}

func TestLongTermPolicyRevisesScheduledPoolOnlyOnce(t *testing.T) {
	ctx := context.Background()
	u, svc, now := policyFixture(t, true)
	old := u.admin.periods[0]
	v1 := old
	v1.ID = 2
	v1.Key = initialLongTermPolicyKey
	v1.ConfigVersion = v1.Key
	v1.StartsAt = longTermStart()
	u.admin.nextID = v1.ID
	u.admin.periods = append(u.admin.periods, v1)
	svc.now = func() time.Time { return now }
	periods := checkinPolicyPeriods{u.admin}
	// During a rolling upgrade the original snapshot may be the only one
	// present, even when an administrator has since saved a newer rule.
	manual := v1
	manual.ID = 99
	manual.Key = "newer-custom"
	manual.ConfigVersion = manual.Key
	manual.StartsAt = v1.StartsAt.Add(time.Minute)
	priorLot := &ports.TicketLot{EarnedAt: v1.StartsAt.Add(-time.Hour), QuotaExpiresAt: v1.StartsAt.Add(24 * time.Hour)}
	pool, err := ticketPool(ctx, periods, manual, old, priorLot, manual.StartsAt)
	if err != nil || pool.ID != old.ID {
		t.Fatal("pre-revision protection lost", err)
	}
	result, err := svc.ApplyLongTermPolicy(ctx, 500000)
	if err != nil || result.PeriodID == v1.ID || result.Key != LongTermPolicyKey || !result.StartsAt.Equal(v1.StartsAt) {
		t.Fatal(result, err)
	}
	before, err := periods.FindActiveAt(ctx, v1.StartsAt.Add(-time.Second))
	if err != nil || before.ID != old.ID {
		t.Fatal(before, err)
	}
	at, err := periods.FindActiveAt(ctx, v1.StartsAt)
	if err != nil || at.ID != result.PeriodID || u.admin.periods[1] != v1 {
		t.Fatal(at, err)
	}
	now = v1.StartsAt.Add(time.Hour)
	repeat, err := svc.ApplyLongTermPolicy(ctx, 500000)
	if err != nil || repeat.PeriodID != result.PeriodID || len(u.admin.periods) != 3 || len(u.audit.logs) != 1 {
		t.Fatal(repeat, err)
	}
}

func TestLongTermPolicyNoImplicitSiteOrMutableSnapshot(t *testing.T) {
	ctx := context.Background()
	u, svc, _ := policyFixture(t, true)
	u.admin.periods = nil
	if got, err := svc.ApplyLongTermPolicy(ctx, 500000); err != nil || got.PeriodID != 0 || len(u.audit.logs) != 0 {
		t.Fatal(got, err)
	}
	cmd := validCreateCommand()
	for _, key := range []string{initialLongTermPolicyKey, LongTermPolicyKey} {
		cmd.Key = key
		if _, err := svc.Create(ctx, cmd); !errors.Is(err, ErrInvalidPeriod) {
			t.Fatal(err)
		}
	}
}

func TestMySQLLongTermSplitBatchUsesEarnedPoolAndReplays(t *testing.T) {
	db, sqlDB := openMySQLIntegration(t)
	u, err := mysqlstore.NewUnitOfWork(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cut := longTermStart()
	now := cut.Add(-24 * time.Hour)
	key := fmt.Sprintf("lt-%d", time.Now().UnixNano())
	user := uint64(time.Now().UnixNano()%1_000_000_000) + 4_000_000_000
	creator, err := NewPeriodCreateService(u, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	req := PeriodAdminRequest{Key: key, Continuous: true, QuotaValidityDays: 30, MultiplierBps: 10000, TicketThresholdMilli: 1000, QuotaBudgetUnlimited: true, ExperienceBudgetUnlimited: true, DrawBonusExperience: true, Rewards: []PeriodRewardSpec{{Key: "old", Amount: 777, Weight: 1}, {Key: "exp", RewardType: ExperienceRewardType, Amount: 4, Weight: 1}}, Reason: "old ticket protection"}
	old, err := creator.CreateFromAdmin(ctx, req, "test", key)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanSettlementPeriod(t, sqlDB, old.PeriodID) })
	// Keep the permanent policy key and request record isolated across reruns.
	t.Cleanup(func() {
		sqlDB.Exec("DELETE FROM pulse_idempotency WHERE scope=? AND idempotency_key=?", "period_create:deployment:checkin-reward-policy", LongTermPolicyKey)
	})
	// An installation may already have scheduled the five-tier pool. Both
	// immutable snapshots share midnight; the newer one must win the tie.
	firstVersion := PeriodCreateCommand{
		Key: initialLongTermPolicyKey, ConfigVersion: initialLongTermPolicyKey, RandomVersion: initialLongTermPolicyKey,
		RequestID: key + "-scheduled", ActorType: "deployment", ActorID: "test", Reason: "pre-existing January rule",
		Activate: true, Continuous: true, QuotaValidityDays: 30, ExpectedPeriodID: old.PeriodID,
		QuotaBudgetUnlimited: true, ExperienceBudgetUnlimited: true, TicketThresholdMilli: 1000,
		Rules:   []PeriodRuleSpec{{Key: "default", Eligible: true, MultiplierBps: 10000}},
		Rewards: []PeriodRewardSpec{{Key: "one", Amount: 100, Weight: 9300}, {Key: "two", Amount: 200, Weight: 550}, {Key: "five", Amount: 500, Weight: 100}, {Key: "ten", Amount: 1000, Weight: 35}, {Key: "fifty", Amount: 5000, Weight: 15}, {Key: "exp", RewardType: ExperienceRewardType, Amount: 4, Weight: 1}},
	}
	previous, err := creator.create(ctx, firstVersion, cut)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanSettlementPeriod(t, sqlDB, previous.PeriodID) })
	fresh, err := creator.ApplyLongTermPolicy(ctx, 100)
	if err != nil || !fresh.StartsAt.Equal(cut) || fresh.PeriodID <= previous.PeriodID {
		t.Fatal(fresh, err)
	}
	t.Cleanup(func() { cleanSettlementPeriod(t, sqlDB, fresh.PeriodID) })
	seedLegacyTicketLot(t, u, user, old.PeriodID, key+"-old", 2, now, 30)
	rules := NewRewardRulesService(u, true)
	rules.now = func() time.Time { return now }
	rules.QuotaPerUnit = 100
	random := []byte("test-only-long-term-pool-fixture-32")
	rules.SelectionSecret = random
	executor, err := NewActionService(u, ActionConfig{RandomSecret: random, RequireVerifiedFunding: true, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	before, err := rules.GetForUser(ctx, user)
	if err != nil || before.Period.ID != old.PeriodID || before.ProtectedPool || !before.Enabled {
		t.Fatal("premature switch", err)
	}
	now = cut
	seedLegacyTicketLot(t, u, user, fresh.PeriodID, key+"-fresh", 3, now, 30)
	mixed, err := rules.GetForUser(ctx, user)
	if err != nil || mixed.TicketCount != 5 || !mixed.ProtectedPool || !mixed.SplitBatch || mixed.BatchDrawCount != 2 || len(mixed.Draws) != 2 || mixed.Period.ID != old.PeriodID || mixed.Rewards[0].Amount != 777 || !mixed.QuotaExpiresAt.Equal(*before.QuotaExpiresAt) {
		t.Fatal("old pool not isolated", err)
	}
	command := func(suffix, selection string) ActionCommand {
		return ActionCommand{ProtocolVersion: 3, Selection: selection, UserID: user, ActionID: key + suffix, IdempotencyKey: key + suffix, TriggerType: ActionTriggerType}
	}
	first := command("-first", mixed.Selection)
	for _, cmd := range []ActionCommand{first, command("-second", mixed.Draws[1].Selection)} {
		res, e := executor.Execute(ctx, cmd)
		if e != nil || res.PeriodID != old.PeriodID || res.Amount != 777 {
			t.Fatal("old ticket repriced", e)
		}
	}
	latest, err := rules.GetForUser(ctx, user)
	if err != nil || latest.ProtectedPool || latest.SplitBatch || latest.BatchDrawCount != 3 || latest.TicketCount != 3 || latest.Period.ID != fresh.PeriodID || latest.TotalWeight != 10000 || latest.BonusExperiencePercent != 10 || len(latest.Rewards) != 6 {
		t.Fatal("new pool not applied", err)
	}
	want, err := LongTermPrizes(100)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range want[:6] {
		found := false
		for _, p := range latest.Rewards {
			if p.Name == row.Key && p.Amount == row.Amount && p.Weight == row.Weight {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing tier %s in the real preview", row.Key)
		}
	}
	if _, e := executor.Execute(ctx, command("-stale", mixed.Selection)); !errors.Is(e, ErrSelectionChanged) {
		t.Fatal("stale old selection", e)
	}
	next, err := executor.Execute(ctx, command("-third", latest.Selection))
	if err != nil || next.PeriodID != fresh.PeriodID || next.Amount < 50 || next.Amount%50 != 0 {
		t.Fatal("new ticket", err)
	}
	for i := 0; i < 100; i++ {
		res, e := executor.Execute(ctx, first)
		if e != nil || res.PeriodID != old.PeriodID || res.Amount != 777 {
			t.Fatal(i, e)
		}
	}
	// Replaying the first draw must leave one queued settlement per real draw,
	// including both protected tickets and the ticket from the new pool.
	var queued, distinct int
	if err := sqlDB.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT g.id) FROM pulse_settlement_outbox o
		JOIN pulse_reward_grant g ON g.id=o.reward_grant_id
		WHERE g.user_id=? AND g.period_id IN (?,?) AND o.operation='grant' AND o.status='pending'`, user, old.PeriodID, fresh.PeriodID).Scan(&queued, &distinct); err != nil || queued != 3 || distinct != 3 {
		t.Fatalf("queued settlements=%d, distinct grants=%d, want 3 each: %v", queued, distinct, err)
	}
	final, err := rules.GetForUser(ctx, user)
	if err != nil || final.TicketCount != 2 {
		t.Fatal("replayed spend", err)
	}
}
