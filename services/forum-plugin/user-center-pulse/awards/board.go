package awards

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// ReviewBoard is private to verified administrators. Items on Page retain the
// existing paginated details; this index is the decision list for the whole
// period, never a substitute for the published winners or their current status.
type ReviewBoard struct {
	ReviewerID string      `json:"reviewer_id"`
	CanAdd     bool        `json:"can_add,omitempty"`
	Rows       []Candidate `json:"rows"`
	Authors    int         `json:"authors"`
	Selected   int         `json:"selected"`
	Rejected   int         `json:"rejected"`
	Pending    int         `json:"pending"`
	Preview    string      `json:"preview,omitempty"`
}

func reviewBoard(ctx context.Context, tx *sql.Tx, actor string, p Period, version int64, published, preview, addition bool) (*ReviewBoard, error) {
	items, err := candidates(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	board := &ReviewBoard{Rows: items, ReviewerID: actor}
	if (published || addition) && p.weeklyPost() {
		if err := overlayAdditions(ctx, tx, p, items, addition); err != nil {
			return nil, err
		}
	}
	// Read titles for the navigation list in one trip. Never use these joins
	// to approve a winner: the current forum evidence is checked below.
	if len(items) > 0 && (!preview || addition) {
		rows, err := tx.QueryContext(ctx, "SELECT c.subject_id,q.title,COALESCE(NULLIF(u.display_name,''),u.username,'') FROM metar_award_candidate c JOIN question q ON q.id=c.question_id JOIN user u ON u.id=c.user_id WHERE c.period_type=? AND c.period_key=? AND c.kind=? AND q.status IN (1,2) AND q.`show`=1 AND u.status=1 AND u.mail_status=1", p.Type, p.Key, p.Kind)
		if err != nil {
			return nil, err
		}
		index := make(map[string]*Candidate, len(items))
		for i := range items {
			index[items[i].SubjectID] = &items[i]
		}
		for rows.Next() {
			var id, title, name string
			if err := rows.Scan(&id, &title, &name); err != nil {
				rows.Close()
				return nil, err
			}
			if item := index[id]; item != nil {
				item.Title, item.Name = title, name
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	authors := map[string]bool{}
	for i := range items {
		c := &items[i]
		authors[c.UserID] = true
		if (preview || (!published && c.Status == "selected")) && !c.Locked {
			err := checkEvidence(ctx, tx, p, c, preview)
			switch err {
			case nil:
				c.Eligible = true
			case ErrNotFound, ErrForbidden:
				c.Title, c.Name = "", ""
			default:
				return nil, err
			}
			c.NeedsReview = c.Status == "selected" && (!c.Eligible || c.ContentHash != c.ReviewHash || (!c.CriterionOne && !c.CriterionTwo))
		}
		switch {
		case c.Status == "selected" && !c.NeedsReview:
			board.Selected++
		case c.Status == "rejected":
			board.Rejected++
		default:
			board.Pending++
		}
	}
	board.Authors = len(authors)
	if published && board.Pending > 0 && p.weeklyPost() {
		if board.CanAdd, err = additionAllowed(ctx, tx, p, false); err != nil {
			return nil, err
		}
	}
	if preview {
		// This value detects a changed confirmation screen, not authority. The
		// write transaction independently rechecks actor, version and evidence.
		h := sha256.New()
		enc := json.NewEncoder(h)
		if err := enc.Encode([]any{actor, p, version, addition, items}); err != nil {
			return nil, err
		}
		for _, c := range items {
			if err := enc.Encode([]string{c.ContentHash, c.ReviewHash}); err != nil {
				return nil, err
			}
		}
		board.Preview = fmt.Sprintf("%x", h.Sum(nil))
	}
	return board, nil
}

func (b *ReviewBoard) check(p Period, actor, preview string) error {
	seen := map[string]bool{}
	for _, c := range b.Rows {
		if c.Status == "rejected" {
			continue
		}
		if c.Status != "selected" {
			return ErrIncomplete
		}
		if err := canReview(actor, p, c); err != nil {
			return err
		}
		if !c.Locked && (c.NeedsReview || !c.Eligible || (!c.CriterionOne && !c.CriterionTwo) || c.ReviewHash == "" || c.ContentHash != c.ReviewHash) {
			return ErrStaleReview
		}
		if seen[c.UserID] {
			return ErrDuplicateAuthor
		}
		seen[c.UserID] = true
		if len(seen) > p.Limit() {
			return ErrQuota
		}
	}
	if preview == "" || preview != b.Preview {
		return ErrPreview
	}
	return nil
}

func reviewDenial(err error) bool {
	switch err {
	case ErrOriginalDecision, ErrAdditionClosed, ErrConflict, ErrIncomplete, ErrClosed, ErrPreview, ErrNotReady, ErrForbidden, ErrNotFound, ErrStaleReview, ErrSelfResponse, ErrDuplicateAuthor, ErrQuota:
		return true
	}
	return false
}

func (s *Store) recordDenial(ctx context.Context, actor string, c Command, err error, now time.Time) {
	operation := c.Op + "_failed"
	if c.Addition {
		operation = "add_" + c.Op + "_fail"
	}
	id := c.SubjectID
	if c.Op == "publish" {
		id = "0"
	}
	// Separate from the rolled-back write. Failure to record this best-effort
	// diagnostic must not change a known refusal into an uncertain outcome.
	_, _ = s.DB.ExecContext(ctx, "INSERT INTO metar_award_audit(actor_id,period_type,period_key,kind,subject_id,operation,reason,created_at) VALUES(?,?,?,?,?,?,?,?)", actor, c.Period.Type, c.Period.Key, c.Period.Kind, id, operation, err.Error(), now.Unix())
}
