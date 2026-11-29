package events

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

const maxGiftMinutes = 30 * 24 * 60

type GiftTiming struct {
	ID      string `json:"id"`
	End     int64  `json:"expected_end"`
	Minutes int64  `json:"minutes,omitempty"`
}

func lockGiftGate(ctx context.Context, tx *sql.Tx) error {
	var id int
	return tx.QueryRowContext(ctx, "SELECT id FROM metar_gift_gate WHERE id=1 FOR UPDATE").Scan(&id)
}

func (s *Store) changeGiftTiming(ctx context.Context, tx *sql.Tx, actor, op string, v GiftTiming) error {
	n, err := strconv.ParseUint(v.ID, 10, 64)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != v.ID || v.End <= 0 {
		return ErrInvalid
	}
	if (op == "gift_extend" && (v.Minutes < 1 || v.Minutes > maxGiftMinutes)) || (op == "gift_stop" && v.Minutes != 0) {
		return ErrInvalid
	}
	// Share the round gate with creation, then the round row with claims.
	if err = lockGiftGate(ctx, tx); err != nil {
		return err
	}
	var start, end int64
	err = tx.QueryRowContext(ctx, "SELECT starts,ends FROM metar_gift_round WHERE id=? FOR UPDATE", v.ID).Scan(&start, &end)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrClosed
	}
	if err != nil {
		return err
	}
	now := s.Now().Unix()
	if now >= end || now < start {
		return ErrClosed
	}
	if end != v.End {
		return ErrConflict
	}
	next := now
	if op == "gift_extend" {
		next = end + v.Minutes*60
		if next-start > maxGiftMinutes*60 {
			return ErrInvalid
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE metar_gift_round SET ends=? WHERE id=?", next, v.ID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO metar_gift_timing_audit(round_id,actor,operation,previous_end,new_end,changed_at) VALUES(?,?,?,?,?,?)", v.ID, actor, op, end, next, now)
	return err
}
