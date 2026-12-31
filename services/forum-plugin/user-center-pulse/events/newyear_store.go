package events

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	NewYearUsageCap          = 163_646
	NewYearContributionCents = 2_500
	NewYearContributorLimit  = 14
	NewYearContributionCap   = NewYearContributorLimit * NewYearContributionCents
	NewYearAdminCents        = 2_027
	NewYearAdminLimit        = 2
	NewYearAdminCap          = NewYearAdminLimit * NewYearAdminCents
	NewYearTotalCap          = NewYearUsageCap + NewYearContributionCap + NewYearAdminCap
	NewYearMaxUsageCents     = 11_688
	NewYearMaxPacketCents    = NewYearMaxUsageCents + NewYearContributionCents
)

var newYearBeijing = time.FixedZone("Asia/Shanghai", 8*3600)

// NewYearFreezeAt and NewYearOpenAt start consecutive half-open windows in
// Beijing. NewYearEndAt closes new claims, not delivery of existing ones.
func NewYearFreezeAt() time.Time { return NewYearOpenAt().AddDate(0, 0, -1) }
func NewYearOpenAt() time.Time   { return time.Date(2027, 1, 1, 0, 0, 0, 0, newYearBeijing) }
func NewYearEndAt() time.Time    { return NewYearOpenAt().AddDate(0, 0, 1) }

// The singleton is the lock for publishing the roster, reserving and confirming.
// An empty gate is not a published roster. Ensure never resets its counters.
var newYearBudgetDDL = fmt.Sprintf(`CREATE TABLE IF NOT EXISTS metar_newyear_2027 (
	id TINYINT UNSIGNED PRIMARY KEY CHECK (id=1),
	actor BIGINT UNSIGNED NULL,
	frozen_ms BIGINT NULL,
	usage_cents INT UNSIGNED NOT NULL DEFAULT 0,
	contribution_cents INT UNSIGNED NOT NULL DEFAULT 0,
	admin_cents INT UNSIGNED NOT NULL DEFAULT 0,
	reserved_cents INT UNSIGNED NOT NULL DEFAULT 0,
	paid_cents INT UNSIGNED NOT NULL DEFAULT 0,
	CHECK ((actor IS NULL AND frozen_ms IS NULL AND usage_cents+contribution_cents+admin_cents=0)
		OR (actor IS NOT NULL AND actor>0 AND frozen_ms IS NOT NULL AND usage_cents+contribution_cents+admin_cents>0)),
	CHECK (usage_cents<=%d AND contribution_cents<=%d AND MOD(contribution_cents,%d)=0),
	CHECK (admin_cents<=%d AND MOD(admin_cents,%d)=0),
	CHECK (paid_cents<=reserved_cents AND reserved_cents<=usage_cents+contribution_cents+admin_cents)
) ENGINE=InnoDB`, NewYearUsageCap, NewYearContributionCap, NewYearContributionCents, NewYearAdminCap, NewYearAdminCents)

// A stamped packet is also its durable delivery record. Neither the recipient nor
// the three frozen amounts are rewritten at claim or confirmation time.
var newYearPacketDDL = fmt.Sprintf(`CREATE TABLE IF NOT EXISTS metar_newyear_2027_packet (
	user_id BIGINT UNSIGNED PRIMARY KEY CHECK (user_id>0),
	external_id BIGINT UNSIGNED NOT NULL UNIQUE CHECK (external_id>0),
	usage_cents INT UNSIGNED NOT NULL,
	contribution_cents INT UNSIGNED NOT NULL,
	admin_cents INT UNSIGNED NOT NULL DEFAULT 0,
	amount_cents INT UNSIGNED GENERATED ALWAYS AS (usage_cents+contribution_cents+admin_cents) STORED,
	claimed_ms BIGINT NULL,
	paid_ms BIGINT NULL,
	pending BOOLEAN GENERATED ALWAYS AS (claimed_ms IS NOT NULL AND paid_ms IS NULL) STORED,
	INDEX by_pending (pending,user_id),
	CONSTRAINT ny2027_packet_usage CHECK (usage_cents<=%d),
	CONSTRAINT ny2027_packet_contribution CHECK (contribution_cents IN (0,%d)),
	CONSTRAINT ny2027_packet_admin CHECK (admin_cents=0 OR (admin_cents=%d AND usage_cents=0 AND contribution_cents=0)),
	CONSTRAINT ny2027_packet_amount CHECK (usage_cents+contribution_cents+admin_cents BETWEEN 1 AND %d),
	CHECK (paid_ms IS NULL OR claimed_ms IS NOT NULL)
) ENGINE=InnoDB`, NewYearMaxUsageCents, NewYearContributionCents, NewYearAdminCents, NewYearMaxPacketCents)

// NewYearRecipient is trusted offline input, not a public representation.
type NewYearRecipient struct {
	NewYearAllocation `json:"-"`
	ExternalID        string `json:"-"`
	AdminCents        int64  `json:"-"`
}

func newYearID(id string) bool {
	n, err := strconv.ParseUint(id, 10, 64)
	return err == nil && n != 0 && strconv.FormatUint(n, 10) == id
}

func validNewYearAmount(cents int64) bool {
	return cents > 0 && cents <= NewYearMaxPacketCents
}

type newYearBatch struct {
	byUser                     map[string]NewYearRecipient
	usage, contribution, admin int64
}

func validateNewYear(rows []NewYearRecipient) (newYearBatch, error) {
	// Upstream validates the complete roster and fixed tiers. Never redistribute a share.
	if len(rows) == 0 || len(rows) > NewYearUsageCap+NewYearContributorLimit+NewYearAdminLimit {
		return newYearBatch{}, ErrInvalid
	}
	// Only the final roster is frozen. Unused contributor slots never increase
	// the usage budget or authorize a replacement on replay.
	batch := newYearBatch{byUser: make(map[string]NewYearRecipient, len(rows))}
	externals := make(map[string]bool, len(rows))
	for _, r := range rows {
		_, duplicate := batch.byUser[r.UserID]
		if !newYearID(r.UserID) || !newYearID(r.ExternalID) || duplicate || externals[r.ExternalID] ||
			r.UsageCents < 0 || r.UsageCents > NewYearMaxUsageCents || r.UsageCents > NewYearUsageCap-batch.usage ||
			(r.ContributionCents != 0 && r.ContributionCents != NewYearContributionCents) ||
			r.ContributionCents > NewYearContributionCap-batch.contribution ||
			(r.AdminCents != 0 && (r.AdminCents != NewYearAdminCents || r.UsageCents != 0 || r.ContributionCents != 0)) ||
			r.AdminCents > NewYearAdminCap-batch.admin ||
			!validNewYearAmount(r.TotalCents) || r.TotalCents != r.UsageCents+r.ContributionCents+r.AdminCents {
			return newYearBatch{}, ErrInvalid
		}
		batch.usage += r.UsageCents
		batch.contribution += r.ContributionCents
		batch.admin += r.AdminCents
		batch.byUser[r.UserID] = r
		externals[r.ExternalID] = true
	}
	return batch, nil
}

// Answer TIMESTAMP reads follow the session zone. Pin only these SELECTs to
// UTC so that UTC DATETIME fixtures and TIMESTAMP columns use the same cutoff,
// without mutating the pooled connection. Compare external IDs byte-for-byte.
const newYearSelectUTC = `SELECT /*+ SET_VAR(time_zone='+00:00') */ `

// Registration and binding must both predate Beijing Dec 31 00:00.
const newYearIdentity = `
	LEFT JOIN user u ON u.id=p.user_id AND u.status=1 AND u.mail_status=1
		AND u.created_at>='1970-01-01 00:00:01' AND u.created_at<'2026-12-30 16:00:00'
	LEFT JOIN user_external_login b ON b.meta_pulse_user_id_guard=p.user_id AND b.user_id=p.user_id
		AND CAST(b.provider AS BINARY)='pulse_user_center'
		AND CAST(b.meta_pulse_external_id_guard AS BINARY)=CAST(p.external_id AS BINARY)
		AND CAST(b.external_id AS BINARY)=CAST(p.external_id AS BINARY)
		AND b.created_at>='1970-01-01 00:00:01' AND b.created_at<'2026-12-30 16:00:00'
	LEFT JOIN user_role_rel r ON r.user_id=p.user_id AND (r.role_id=2 OR p.admin_cents>0)
	LEFT JOIN metar_ops_label l ON l.user_id=p.user_id AND l.label='内部测试'`

const newYearEligible = `(u.id IS NOT NULL AND b.user_id IS NOT NULL AND l.user_id IS NULL
	AND ((p.admin_cents=0 AND r.user_id IS NULL) OR (p.admin_cents>0 AND (r.role_id <=> 2)
		AND (SELECT COUNT(*) FROM user_role_rel roles WHERE roles.user_id=p.user_id)=1)))`

type newYearGate struct {
	actor                      string
	usage, contribution, admin int64
}

func lockNewYear(ctx context.Context, tx *sql.Tx) (newYearGate, error) {
	var gate newYearGate
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(actor,0),usage_cents,contribution_cents,admin_cents
		FROM metar_newyear_2027 WHERE id=1 FOR UPDATE`).Scan(&gate.actor, &gate.usage, &gate.contribution, &gate.admin)
	return gate, err
}

// FreezeNewYear publishes the entire positive-amount roster or nothing. A retry
// can verify an already committed batch even after midnight, never create one.
func (s *Store) FreezeNewYear(ctx context.Context, actor string, rows []NewYearRecipient) error {
	if !newYearID(actor) {
		return ErrForbidden
	}
	batch, err := validateNewYear(rows)
	if err != nil {
		return err
	}
	started := s.Now()
	if started.Before(NewYearFreezeAt()) {
		return ErrClosed
	}
	// Keep the existing active administrator check and eligibility reads locked
	// until commit, including absent disqualifying role/label rows.
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	gate, err := lockNewYear(ctx, tx)
	if err != nil {
		return err
	}
	if err = active(ctx, tx, actor, true); err != nil {
		return err
	}
	if gate.actor != "0" {
		// Matching packets alone cannot prove that all three frozen pools agree.
		if gate.actor != actor || gate.usage != batch.usage || gate.contribution != batch.contribution || gate.admin != batch.admin {
			return ErrConflict
		}
		return batch.match(ctx, tx)
	}
	if !started.Before(NewYearOpenAt()) || !s.Now().Before(NewYearOpenAt()) {
		return ErrClosed
	}
	// Stage in bounded statements, then validate the *whole* set with one join.
	for len(rows) > 0 {
		n := min(500, len(rows))
		args := make([]any, 0, 5*n)
		for _, r := range rows[:n] {
			args = append(args, r.UserID, r.ExternalID, r.UsageCents, r.ContributionCents, r.AdminCents)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO metar_newyear_2027_packet
			(user_id,external_id,usage_cents,contribution_cents,admin_cents) VALUES `+strings.Repeat("(?,?,?,?,?),", n-1)+"(?,?,?,?,?)", args...)
		if err != nil {
			return err
		}
		rows = rows[n:]
	}
	var total, eligible int
	err = tx.QueryRowContext(ctx, newYearSelectUTC+`COUNT(*),COALESCE(SUM(`+newYearEligible+`),0)
		FROM metar_newyear_2027_packet p`+newYearIdentity+` FOR SHARE`).Scan(&total, &eligible)
	if err != nil {
		return err
	}
	if total != len(batch.byUser) || eligible != total {
		return ErrForbidden
	}
	now := s.Now()
	if now.Before(NewYearFreezeAt()) || !now.Before(NewYearOpenAt()) {
		return ErrClosed
	}
	err = newYearUpdate(ctx, tx, `UPDATE metar_newyear_2027 SET actor=?,frozen_ms=?,usage_cents=?,contribution_cents=?,admin_cents=? WHERE id=1`,
		actor, now.UnixMilli(), batch.usage, batch.contribution, batch.admin)
	if err != nil {
		return err
	}
	if checked := s.Now(); checked.Before(NewYearFreezeAt()) || !checked.Before(NewYearOpenAt()) {
		return ErrClosed
	}
	return tx.Commit()
}

// Compare immutable fields, not mutable claim/payment state or input order.
func (batch newYearBatch) match(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT user_id,external_id,usage_cents,contribution_cents,admin_cents,amount_cents FROM metar_newyear_2027_packet`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r NewYearRecipient
		if err = rows.Scan(&r.UserID, &r.ExternalID, &r.UsageCents, &r.ContributionCents, &r.AdminCents, &r.TotalCents); err != nil {
			return err
		}
		if batch.byUser[r.UserID] != r {
			return ErrConflict
		}
		delete(batch.byUser, r.UserID)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(batch.byUser) != 0 {
		return ErrConflict
	}
	return nil
}
