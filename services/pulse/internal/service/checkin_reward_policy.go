package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nanashiwang/meta-pulse/internal/domain/period"
	"github.com/nanashiwang/meta-pulse/internal/ports"
)

const CheckinRewardPolicyKey = "rules-checkin-20261117-v1"

// CheckinRewardPrizes has exactly 2.5 units of quota expectation per ticket,
// including the 10% experience-only outcomes in the denominator.
func CheckinRewardPrizes(unit int64) ([]PeriodRewardSpec, error) {
	if unit <= 0 || unit > int64(maxPublicRewardInteger)/100 {
		return nil, ErrInvalidPeriod
	}
	tiers := [][2]int64{{1, 450}, {2, 300}, {5, 100}, {10, 40}, {50, 9}, {100, 1}}
	rows := make([]PeriodRewardSpec, 0, 9)
	for _, t := range tiers {
		rows = append(rows, PeriodRewardSpec{Key: fmt.Sprintf("api-%d", t[0]), RewardType: "newapi_quota", Amount: unit * t[0], Weight: uint64(t[1])})
	}
	for _, t := range [][2]int64{{1, 50}, {4, 30}, {20, 20}} {
		rows = append(rows, PeriodRewardSpec{Key: fmt.Sprintf("exp-%d", t[0]), RewardType: ExperienceRewardType, Amount: t[0], Weight: uint64(t[1])})
	}
	return rows, nil
}

// ApplyCheckinRewardPolicy runs only during the explicit deployment upgrade.
// A permanent rule key makes future upgrades preserve later administrator rules.
// Create still owns CAS, immutable economics, idempotency, locks and audit.
func (s *PeriodCreateService) ApplyCheckinRewardPolicy(ctx context.Context, unit int64) (PeriodCreateResult, error) {
	return s.applyCheckinRewardPolicy(ctx, unit, CheckinRewardPolicyKey, "周一周五签到各赠3券，发布每券期望2.5闪的奖池")
}

const SigninBudgetPolicyKey = drawBonusVersionPrefix + "signin-budget-20261118"

func SigninBudgetPrizes(unit int64) ([]PeriodRewardSpec, error) {
	rows, err := CheckinRewardPrizes(unit)
	if err != nil {
		return nil, err
	}
	for i, w := range []uint64{570, 300, 100, 20, 9, 1} {
		rows[i].Weight = w
	}
	return rows, nil
}

func (s *PeriodCreateService) ApplySigninBudgetPolicy(ctx context.Context, unit int64) (PeriodCreateResult, error) {
	return s.applyCheckinRewardPolicy(ctx, unit, SigninBudgetPolicyKey, "仅签到赠新券；有效券每抽期望2.42闪")
}

// This named continuous snapshot takes effect no earlier than Shanghai New Year.
// Existing rows are never edited, including after a later operator change.
const initialLongTermPolicyKey = drawBonusVersionPrefix + "long-term-20270101"

// A different key also supersedes a previously staged January rule without
// changing its immutable definitions or its recorded outcomes.
const LongTermPolicyKey = initialLongTermPolicyKey + "-r2"

func isLongTermPolicy(key string) bool {
	return key == LongTermPolicyKey || key == initialLongTermPolicyKey
}

func longTermStart() time.Time {
	return time.Date(2027, 1, 1, 0, 0, 0, 0, communityZone)
}

func LongTermPrizes(unit int64) ([]PeriodRewardSpec, error) {
	if unit <= 0 || unit%2 != 0 || unit > int64(maxPublicRewardInteger)/50 {
		return nil, ErrInvalidPeriod
	}
	// Shift 60% of draws from one unit to half a unit. Higher tiers and
	// the independent EXP roll are unchanged. Never round a fractional unit.
	rows := []PeriodRewardSpec{{Key: "api-half", RewardType: "newapi_quota", Amount: unit / 2, Weight: 6000}}
	for _, tier := range [][2]int64{{1, 3300}, {2, 550}, {5, 100}, {10, 35}, {50, 15}} {
		rows = append(rows, PeriodRewardSpec{Key: fmt.Sprintf("api-%d", tier[0]), RewardType: "newapi_quota", Amount: unit * tier[0], Weight: uint64(tier[1])})
	}
	for _, tier := range [][2]int64{{1, 50}, {4, 30}, {20, 20}} {
		rows = append(rows, PeriodRewardSpec{Key: fmt.Sprintf("exp-%d", tier[0]), RewardType: ExperienceRewardType, Amount: tier[0], Weight: uint64(tier[1])})
	}
	return rows, nil
}

func (s *PeriodCreateService) ApplyLongTermPolicy(ctx context.Context, unit int64) (PeriodCreateResult, error) {
	return s.applyCheckinRewardPolicy(ctx, unit, LongTermPolicyKey, "长期签到：新券最低0.50闪、每券期望0.90闪，保留10%附加经验")
}

// ApplyDrawBonusPolicy leaves both voucher grant records and the original
// check-in policy key untouched; the latter is also the ticket rollout cutoff.
func (s *PeriodCreateService) ApplyDrawBonusPolicy(ctx context.Context, unit int64) (PeriodCreateResult, error) {
	return s.applyCheckinRewardPolicy(ctx, unit, DrawBonusPolicyKey, "有效券必得闪，10%附加经验，到期券保持仅经验")
}

func publishedPolicy(p period.Period, key string) bool {
	if p.Status == period.StatusDraft {
		return false
	}
	return !isLongTermPolicy(key) || (p.Key == key && p.ConfigVersion == key && p.Continuous && p.Status == period.StatusActive && !p.StartsAt.Before(longTermStart()))
}

func (s *PeriodCreateService) applyCheckinRewardPolicy(ctx context.Context, unit int64, key, reason string) (PeriodCreateResult, error) {
	var cmd PeriodCreateCommand
	var existing PeriodCreateResult
	err := s.unit.Do(ctx, func(r ports.Repositories) error {
		if err := lockRewardRule(ctx, r.Idempotency); err != nil {
			return err
		}
		p, err := r.PeriodAdmin.FindByKeyForUpdate(ctx, key)
		if err == nil {
			if !publishedPolicy(p, key) {
				return errors.New("check-in policy key does not match a published rule")
			}
			existing = PeriodCreateResult{PeriodID: p.ID, Key: p.Key, Status: string(p.Status), StartsAt: p.StartsAt, EndsAt: p.EndsAt, Continuous: p.Continuous, QuotaValidityDays: p.QuotaValidityDays}
			return nil
		}
		if !errors.Is(err, ports.ErrNotFound) {
			return err
		}
		p, err = r.Period.FindActiveAtCurrent(ctx, s.now())
		if errors.Is(err, period.ErrNoActivePeriod) {
			return nil
		}
		if err != nil {
			return err
		}
		if !p.Continuous {
			return errors.New("check-in policy requires current continuous rules")
		}
		var prizes []PeriodRewardSpec
		if key == LongTermPolicyKey {
			prizes, err = LongTermPrizes(unit)
			if err != nil {
				return err
			}
		} else if key == SigninBudgetPolicyKey {
			prizes, err = SigninBudgetPrizes(unit)
			if err != nil {
				return err
			}
		} else if usesDrawBonus(key) {
			// Change how the existing weights are used, not the operator's tiers.
			defs, err := r.Reward.ListDefinitions(ctx, p.ID)
			if err != nil {
				return err
			}
			if err := validateRewardDefinitions(defs, p.ConfigVersion); err != nil {
				return err
			}
			for _, d := range defs {
				if d.Enabled {
					prizes = append(prizes, PeriodRewardSpec{Key: d.RewardKey, RewardType: d.RewardType, Amount: d.Amount, Weight: d.Weight})
				}
			}
		} else {
			prizes, err = CheckinRewardPrizes(unit)
			if err != nil {
				return err
			}
		}
		rules, err := r.Economics.ListRules(ctx, p.ID)
		if err != nil {
			return err
		}
		cmd = PeriodCreateCommand{Continuous: true, QuotaValidityDays: p.QuotaValidityDays, ExpectedPeriodID: p.ID, RequestID: key, ActorType: "deployment", ActorID: "checkin-reward-policy", Key: key, ConfigVersion: key, RandomVersion: key, Timezone: p.Timezone, Activate: true, TicketThresholdMilli: p.TicketThresholdMilli, Rewards: prizes, Reason: reason}
		if key == LongTermPolicyKey {
			cmd.QuotaValidityDays = 30
		}
		for _, rule := range rules {
			cmd.Rules = append(cmd.Rules, PeriodRuleSpec{Key: rule.Key, Priority: rule.Priority, ModelPattern: rule.ModelPattern, ChannelID: rule.ChannelID, Eligible: rule.Eligible, MultiplierBps: int32(rule.MultiplierBps)})
		}
		for _, kind := range []string{ActionBudgetType, ExperienceRewardType} {
			budget, err := r.Reward.GetBudget(ctx, p.ID, kind)
			if err != nil {
				return err
			}
			if kind == ActionBudgetType {
				cmd.QuotaBudgetUnlimited = budget.Unlimited
				cmd.RewardBudget = budget.HardCap
			} else {
				cmd.ExperienceBudgetUnlimited = budget.Unlimited
				cmd.ExperienceBudget = budget.HardCap
			}
		}
		return nil
	})
	if err != nil || existing.PeriodID != 0 || cmd.Key == "" {
		return existing, err
	}
	var notBefore time.Time
	if key == LongTermPolicyKey {
		notBefore = longTermStart()
	}
	result, err := s.create(ctx, cmd, notBefore)
	if err != nil {
		// Another deployment may have won after the read transaction. Only the
		// same permanent policy key proves completion; unrelated CAS conflicts fail.
		var winner period.Period
		queryErr := s.unit.Do(ctx, func(r ports.Repositories) error {
			var e error
			winner, e = r.PeriodAdmin.FindByKeyForUpdate(ctx, key)
			return e
		})
		if queryErr == nil && publishedPolicy(winner, key) {
			return PeriodCreateResult{PeriodID: winner.ID, Key: winner.Key, Status: string(winner.Status)}, nil
		}
	}
	return result, err
}
