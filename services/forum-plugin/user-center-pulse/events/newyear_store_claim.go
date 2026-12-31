package events

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// NewYearState is the only public projection. A reservation reveals neither
// the personal amount nor any part of it in the confirmed aggregate.
type NewYearState struct {
	FirstClaim   bool   `json:"-"`
	Phase        string `json:"phase"`
	ServerTimeMS int64  `json:"server_time_ms"`
	TotalCents   int64  `json:"total_cents"`
	AmountCents  int64  `json:"amount_cents,omitempty"`
}

type NewYearDelivery struct {
	Actor       string `json:"-"`
	UserID      string `json:"-"`
	ExternalID  string `json:"-"`
	AmountCents int64  `json:"-"`
}

func (s *Store) NewYearStatus(ctx context.Context, user string) (NewYearState, error) {
	return s.newYear(ctx, user, false)
}

// ClaimNewYear takes only the authenticated forum identity. Its frozen packet
// is the idempotency key, including for retries after the event closes.
func (s *Store) ClaimNewYear(ctx context.Context, user string) (NewYearState, error) {
	return s.newYear(ctx, user, true)
}

func newYearPhase(now time.Time) NewYearState {
	state := NewYearState{Phase: "unavailable", ServerTimeMS: now.UnixMilli()}
	switch {
	case now.Before(NewYearOpenAt()):
		state.Phase = "waiting"
	case !now.Before(NewYearEndAt()):
		state.Phase = "closed"
	}
	return state
}

// Defend reads, reservations and confirmations even if a database check is missing.
var newYearPacketBounds = fmt.Sprintf(`p.user_id>0 AND p.external_id>0
	AND p.usage_cents BETWEEN 0 AND %d AND p.contribution_cents IN (0,%d)
	AND (p.admin_cents=0 OR (p.admin_cents=%d AND p.usage_cents=0 AND p.contribution_cents=0))
	AND p.amount_cents=p.usage_cents+p.contribution_cents+p.admin_cents
	AND p.amount_cents BETWEEN 1 AND %d`, NewYearMaxUsageCents, NewYearContributionCents, NewYearAdminCents, NewYearMaxPacketCents)

var newYearBudgetBounds = fmt.Sprintf(`a.actor IS NOT NULL AND a.actor>0 AND a.frozen_ms IS NOT NULL
	AND a.usage_cents BETWEEN 0 AND %d
	AND a.contribution_cents BETWEEN 0 AND %d AND MOD(a.contribution_cents,%d)=0
	AND a.admin_cents BETWEEN 0 AND %d AND MOD(a.admin_cents,%d)=0
	AND a.paid_cents<=a.reserved_cents AND a.reserved_cents<=a.usage_cents+a.contribution_cents+a.admin_cents`,
	NewYearUsageCap, NewYearContributionCap, NewYearContributionCents, NewYearAdminCap, NewYearAdminCents)

func (s *Store) newYear(ctx context.Context, user string, claim bool) (NewYearState, error) {
	now := s.Now()
	if now.Before(NewYearOpenAt()) {
		return newYearPhase(now), nil
	}
	id := user
	if !newYearID(id) {
		id = "0" // never allow MySQL to coerce a malformed ID into another account
	}
	var q queryer = s.DB
	var tx *sql.Tx
	var lock string
	if claim && id != "0" && now.Before(NewYearEndAt()) {
		var err error
		tx, err = s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if err != nil {
			return NewYearState{}, err
		}
		defer tx.Rollback()
		if _, err = lockNewYear(ctx, tx); err != nil {
			return NewYearState{}, err
		}
		q, lock = tx, " FOR SHARE"
	}

	// One snapshot for receipt and confirmed total, even when a worker is
	// committing concurrently. A new claim also locks the identity facts.
	var ready, eligible, claimed, paid bool
	var total, amount, budget, reserved int64
	err := q.QueryRowContext(ctx, newYearSelectUTC+newYearBudgetBounds+`,a.paid_cents,`+newYearEligible+`,
		COALESCE(p.amount_cents,0),p.claimed_ms IS NOT NULL,p.paid_ms IS NOT NULL,
		a.usage_cents+a.contribution_cents+a.admin_cents,a.reserved_cents
		FROM metar_newyear_2027 a LEFT JOIN metar_newyear_2027_packet p
		ON p.user_id=CAST(? AS UNSIGNED) AND `+newYearPacketBounds+newYearIdentity+` WHERE a.id=1`+lock, id).
		Scan(&ready, &total, &eligible, &amount, &claimed, &paid, &budget, &reserved)
	if err != nil {
		return NewYearState{}, err
	}
	now = s.Now() // never grant based on the time before waiting for locks
	state := newYearPhase(now)
	if !ready || now.Before(NewYearOpenAt()) {
		return state, nil
	}
	state.TotalCents = total
	eligible = eligible && validNewYearAmount(amount)
	switch {
	case eligible && paid:
		state.Phase, state.AmountCents = "paid", amount
	case eligible && claimed:
		state.Phase = "pending"
	case !now.Before(NewYearEndAt()):
		// Expiry only prevents a new reservation, not reading an old receipt.
	case budget > 0 && reserved == budget:
		state.Phase = "closed"
	case user == "":
		state.Phase = "login"
	case !eligible || budget > NewYearTotalCap || amount > budget-reserved:
		// Do not distinguish absent, unbound or otherwise ineligible users.
	case tx == nil:
		state.Phase = "open"
	default:
		if err = newYearUpdate(ctx, tx, `UPDATE metar_newyear_2027 SET reserved_cents=reserved_cents+?
			WHERE id=1 AND reserved_cents+?<=LEAST(usage_cents+contribution_cents+admin_cents,?)`, amount, amount, NewYearTotalCap); err != nil {
			return NewYearState{}, err
		}
		if err = newYearUpdate(ctx, tx, `UPDATE metar_newyear_2027_packet SET claimed_ms=?
			WHERE user_id=CAST(? AS UNSIGNED) AND amount_cents=? AND claimed_ms IS NULL AND paid_ms IS NULL`, now.UnixMilli(), id, amount); err != nil {
			return NewYearState{}, err
		}
		if checked := s.Now(); checked.Before(NewYearOpenAt()) || !checked.Before(NewYearEndAt()) {
			state = newYearPhase(checked)
			state.TotalCents = total
			return state, nil
		}
		if err = tx.Commit(); err != nil {
			return NewYearState{}, err
		}
		state.FirstClaim = true
		state.Phase = "pending"
	}
	return state, nil
}

func newYearUpdate(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	return nil
}

var newYearPending = `SELECT a.actor,p.user_id,p.external_id,p.amount_cents
	FROM metar_newyear_2027 a JOIN metar_newyear_2027_packet p ON p.pending=1
	WHERE a.id=1 AND ` + newYearBudgetBounds + ` AND ` + newYearPacketBounds + ` AND `

// NewYearDeliveryFor reads the same pending original as the background scan.
// Immediate delivery and the scan may race; neither one marks a packet paid.
func (s *Store) NewYearDeliveryFor(ctx context.Context, user string) (*NewYearDelivery, error) {
	if !newYearID(user) {
		return nil, ErrInvalid
	}
	var item NewYearDelivery
	err := s.DB.QueryRowContext(ctx, newYearPending+`p.user_id=CAST(? AS UNSIGNED)`, user).
		Scan(&item.Actor, &item.UserID, &item.ExternalID, &item.AmountCents)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// PendingNewYear is a read-only keyset scan, not a lease. Start with "" and
// wrap after the last page. Only a click can put a packet in this result.
func (s *Store) PendingNewYear(ctx context.Context, afterUser string, limit int) ([]NewYearDelivery, error) {
	if afterUser == "" {
		afterUser = "0"
	}
	if (afterUser != "0" && !newYearID(afterUser)) || limit < 1 || limit > 500 {
		return nil, ErrInvalid
	}
	rows, err := s.DB.QueryContext(ctx, newYearPending+`p.user_id>CAST(? AS UNSIGNED) ORDER BY p.user_id LIMIT ?`, afterUser, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []NewYearDelivery
	for rows.Next() {
		var item NewYearDelivery
		if err = rows.Scan(&item.Actor, &item.UserID, &item.ExternalID, &item.AmountCents); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// ConfirmNewYear matches the original delivery, not a later live binding.
// An acknowledgement can arrive late or repeatedly and must never re-credit.
func (s *Store) ConfirmNewYear(ctx context.Context, item NewYearDelivery) error {
	if !newYearID(item.Actor) || !newYearID(item.UserID) || !newYearID(item.ExternalID) || !validNewYearAmount(item.AmountCents) {
		return ErrInvalid
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	gate, err := lockNewYear(ctx, tx)
	if err != nil {
		return err
	}
	if item.Actor != gate.actor {
		return ErrConflict
	}
	var paid bool
	err = tx.QueryRowContext(ctx, `SELECT p.paid_ms IS NOT NULL FROM metar_newyear_2027 a
		JOIN metar_newyear_2027_packet p ON a.id=1 AND `+newYearBudgetBounds+`
		WHERE p.user_id=CAST(? AS UNSIGNED) AND p.external_id=CAST(? AS UNSIGNED) AND p.amount_cents=?
		AND `+newYearPacketBounds+` AND p.claimed_ms IS NOT NULL FOR UPDATE`,
		item.UserID, item.ExternalID, item.AmountCents).Scan(&paid)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConflict
	}
	if err != nil || paid {
		return err
	}
	if err = newYearUpdate(ctx, tx, `UPDATE metar_newyear_2027 SET paid_cents=paid_cents+?
		WHERE id=1 AND paid_cents+?<=reserved_cents`, item.AmountCents, item.AmountCents); err != nil {
		return err
	}
	if err = newYearUpdate(ctx, tx, `UPDATE metar_newyear_2027_packet SET paid_ms=?
		WHERE user_id=CAST(? AS UNSIGNED) AND amount_cents=? AND claimed_ms IS NOT NULL AND paid_ms IS NULL`, s.Now().UnixMilli(), item.UserID, item.AmountCents); err != nil {
		return err
	}
	return tx.Commit()
}
