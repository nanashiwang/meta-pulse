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
	for _, unit := range []int64{1, 3, 500000, int64(maxPublicRewardInteger) / 50} {
		rows, err := LongTermPrizes(unit)
		if err != nil || len(rows) != 8 {
			t.Fatal(err, len(rows))
		}
		var total, exp uint64
		sum := new(big.Int)
		for i, p := range rows {
			if p.Weight != []uint64{9300, 550, 100, 35, 15, 50, 30, 20}[i] {
				t.Fatal(i, p.Weight)
			}
			if i < 5 {
				if p.Amount != unit*[]int64{1, 2, 5, 10, 50}[i] || p.RewardType != "newapi_quota" {
					t.Fatal(p)
				}
				total += p.Weight
				sum.Add(sum, new(big.Int).Mul(big.NewInt(p.Amount), new(big.Int).SetUint64(p.Weight)))
			} else {
				if p.Amount != []int64{1, 4, 20}[i-5] || p.RewardType != ExperienceRewardType {
					t.Fatal(p)
				}
				exp += p.Weight
			}
		}
		if total != 10000 || exp != 100 || sum.Cmp(new(big.Int).Mul(big.NewInt(12000), big.NewInt(unit))) != 0 || !usesDrawBonus(LongTermPolicyKey) || drawBonusPercentage != 10 {
			t.Fatal(sum, total, exp)
		}
	}
	for _, unit := range []int64{0, -1, int64(maxPublicRewardInteger)/50 + 1} {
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

func TestLongTermPolicyNoImplicitSiteOrMutableSnapshot(t *testing.T) {
	ctx := context.Background()
	u, svc, _ := policyFixture(t, true)
	u.admin.periods = nil
	if got, err := svc.ApplyLongTermPolicy(ctx, 500000); err != nil || got.PeriodID != 0 || len(u.audit.logs) != 0 {
		t.Fatal(got, err)
	}
	cmd := validCreateCommand()
	cmd.Key = LongTermPolicyKey
	if _, err := svc.Create(ctx, cmd); !errors.Is(err, ErrInvalidPeriod) {
		t.Fatal(err)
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
	t.Cleanup(func() { sqlDB.Exec("DELETE FROM pulse_period WHERE id=?", old.PeriodID) })
	// Keep the permanent policy key and request record isolated across reruns.
	t.Cleanup(func() {
		sqlDB.Exec("DELETE FROM pulse_idempotency WHERE scope=? AND idempotency_key=?", "period_create:deployment:checkin-reward-policy", LongTermPolicyKey)
	})
	fresh, err := creator.ApplyLongTermPolicy(ctx, 100)
	if err != nil || !fresh.StartsAt.Equal(cut) {
		t.Fatal(fresh, err)
	}
	t.Cleanup(func() { sqlDB.Exec("DELETE FROM pulse_period WHERE id=?", fresh.PeriodID) })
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
	if err != nil || latest.ProtectedPool || latest.SplitBatch || latest.BatchDrawCount != 3 || latest.TicketCount != 3 || latest.Period.ID != fresh.PeriodID || latest.TotalWeight != 10000 || latest.BonusExperiencePercent != 10 || len(latest.Rewards) != 5 {
		t.Fatal("new pool not applied", err)
	}
	if _, e := executor.Execute(ctx, command("-stale", mixed.Selection)); !errors.Is(e, ErrSelectionChanged) {
		t.Fatal("stale old selection", e)
	}
	next, err := executor.Execute(ctx, command("-third", latest.Selection))
	if err != nil || next.PeriodID != fresh.PeriodID || next.Amount%100 != 0 {
		t.Fatal("new ticket", err)
	}
	for i := 0; i < 100; i++ {
		res, e := executor.Execute(ctx, first)
		if e != nil || res.PeriodID != old.PeriodID || res.Amount != 777 {
			t.Fatal(i, e)
		}
	}
	final, err := rules.GetForUser(ctx, user)
	if err != nil || final.TicketCount != 2 {
		t.Fatal("replayed spend", err)
	}
}
