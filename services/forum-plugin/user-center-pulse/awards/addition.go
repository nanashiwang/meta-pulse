package awards

import (
	"context"
	"database/sql"
	"errors"
)

// Only undecided weekly posts in a previously published period are eligible.
// The original decisions, publication date and winner rows are immutable here.
const additionDDL = `CREATE TABLE IF NOT EXISTS metar_award_addition (
    period_key VARCHAR(10) NOT NULL, subject_id BIGINT UNSIGNED NOT NULL,
    status VARCHAR(16) NOT NULL, reason TEXT NOT NULL,
    criterion_one TINYINT NOT NULL, criterion_two TINYINT NOT NULL,
    review_hash CHAR(64) NOT NULL, confirmed_at BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY(period_key,subject_id)) ENGINE=InnoDB`

var ErrAdditionClosed = errors.New("addition_closed")
var ErrOriginalDecision = errors.New("original_decision")

func (p Period) weeklyPost() bool { return p.Type == "week" && p.Kind == "post" }

// Both monthly sync and approval take the month lock. Once a monthly review
// has started, an after-the-fact change to the weekly sources is not allowed.
func additionAllowed(ctx context.Context, tx *sql.Tx, p Period, lock bool) (bool, error) {
	if !p.weeklyPost() {
		return false, nil
	}
	month := Period{"month", p.Key[:7], "post"}
	if lock {
		status, version, err := lockPeriod(ctx, tx, month)
		if err != nil || status != "open" || version != 0 {
			return false, err
		}
	}
	var blocked bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM metar_award_period WHERE period_type='month' AND period_key=? AND kind='post' AND (status<>'open' OR version>0))
        OR EXISTS(SELECT 1 FROM metar_award_candidate WHERE period_type='month' AND period_key=? AND kind='post')
        OR EXISTS(SELECT 1 FROM metar_award_winner WHERE period_type='month' AND period_key=? AND kind='post')
        OR EXISTS(SELECT 1 FROM metar_award_addition WHERE period_key=? AND confirmed_at>0)`, month.Key, month.Key, month.Key, p.Key).Scan(&blocked)
	return !blocked, err
}

func overlayAdditions(ctx context.Context, tx *sql.Tx, p Period, items []Candidate, editing bool) error {
	byID := map[string]*Candidate{}
	for i := range items {
		c := &items[i]
		if c.Status == "pending" {
			byID[c.SubjectID] = c
		} else if editing {
			c.Locked = true
		}
	}
	if len(byID) == 0 {
		if editing {
			return ErrAdditionClosed
		}
		return nil
	}
	rows, err := tx.QueryContext(ctx, "SELECT subject_id,status,reason,criterion_one,criterion_two,review_hash,confirmed_at FROM metar_award_addition WHERE period_key=?", p.Key)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var a Candidate
		var confirmed int64
		if err := rows.Scan(&a.SubjectID, &a.Status, &a.Reason, &a.CriterionOne, &a.CriterionTwo, &a.ReviewHash, &confirmed); err != nil {
			return err
		}
		c := byID[a.SubjectID]
		if c == nil {
			return ErrOriginalDecision
		}
		if editing {
			if confirmed != 0 {
				return ErrAdditionClosed
			}
			c.Status, c.Reason, c.CriterionOne, c.CriterionTwo, c.ReviewHash = a.Status, a.Reason, a.CriterionOne, a.CriterionTwo, a.ReviewHash
		} else if confirmed != 0 {
			c.AdditionOutcome = a.Status
		}
	}
	return rows.Err()
}

// A weekly post must still have its original nomination record. Never
// synthesize nominations while reviewing historical omissions.
func additionNominated(ctx context.Context, tx *sql.Tx, c Candidate) error {
	var one int
	err := tx.QueryRowContext(ctx, "SELECT 1 FROM metar_award_nomination WHERE question_id=? AND user_id<>? LIMIT 1 FOR SHARE", c.QuestionID, c.UserID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func saveAddition(ctx context.Context, tx *sql.Tx, c Command, status, hash string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO metar_award_addition(period_key,subject_id,status,reason,criterion_one,criterion_two,review_hash)
        VALUES(?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE status=?,reason=?,criterion_one=?,criterion_two=?,review_hash=?`,
		c.Period.Key, c.SubjectID, status, c.Reason, c.CriterionOne, c.CriterionTwo, hash, status, c.Reason, c.CriterionOne, c.CriterionTwo, hash)
	return err
}

// Old awards, even revoked ones, occupy their original places. A missing or
// inconsistent original is a reconciliation issue, not a vacant slot.
func verifyOriginals(ctx context.Context, tx *sql.Tx, p Period, items []Candidate) error {
	originals := map[string]string{}
	for _, c := range items {
		if c.Locked && c.Status == "selected" {
			originals[c.SubjectID] = c.UserID
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT subject_id,user_id FROM metar_award_winner WHERE period_type='week' AND kind='post' AND period_key=? FOR SHARE`, p.Key)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, user string
		if err := rows.Scan(&id, &user); err != nil {
			return err
		}
		if originals[id] != user {
			return ErrOriginalDecision
		}
		delete(originals, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(originals) != 0 {
		return ErrOriginalDecision
	}
	return nil
}
