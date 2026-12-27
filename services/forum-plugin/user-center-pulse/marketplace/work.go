package marketplace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// Only the submitter can associate an extra Answer discussion. Unlike the
// introduction, it can disappear without taking the entire work offline.
func checkDiscussion(ctx context.Context, q querier, e Entry, user string) error {
	if e.DiscussionID == "" {
		return nil
	}
	var id string
	err := q.QueryRowContext(ctx, "SELECT id FROM question WHERE id=? AND user_id=? AND status IN (1,2) AND `show`=1", e.DiscussionID, user).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalid
	}
	return err
}

// Link new local cover uploads to their actual parent post, just as Answer's
// revision lookup does for inline images. Never take over another uploader's
// file, reparent an existing attachment, or rewrite a post/revision.
func attachCover(ctx context.Context, tx *sql.Tx, user string, e, previous Entry) error {
	if e.WorkType == "" || e.CoverURL == "" || e.CoverURL == tokenFarmCover || e.CoverURL == previous.CoverURL {
		return nil
	}
	if !strings.HasPrefix(e.CoverURL, "/uploads/post/") {
		return ErrInvalid
	}
	var fileID, parent string
	err := tx.QueryRowContext(ctx, `SELECT id,object_id FROM file_record WHERE user_id=? AND status=1 AND source='user_post' AND BINARY file_path=? LIMIT 1 FOR UPDATE`, user, strings.TrimPrefix(e.CoverURL, "/uploads/")).Scan(&fileID, &parent)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalid
	}
	if err != nil || parent == e.QuestionID {
		return err
	}
	if parent != "0" {
		return ErrInvalid
	}
	_, err = tx.ExecContext(ctx, `UPDATE file_record SET object_id=? WHERE id=? AND object_id=0 AND user_id=?`, e.QuestionID, fileID, user)
	return err
}

// The item row is locked by the caller. Metadata-only reviews can keep the
// current release, but cannot edit the text of an already published version.
func newRelease(ctx context.Context, tx *sql.Tx, before stored, e Entry) (bool, error) {
	if e.ReleaseVersion == "" {
		return false, nil
	}
	if before.Live.Valid {
		var live Entry
		if err := json.Unmarshal([]byte(before.Live.String), &live); err != nil {
			return false, err
		}
		if live.ReleaseVersion == e.ReleaseVersion {
			if live.Changelog != e.Changelog {
				return false, ErrConflict
			}
			return false, nil
		}
	}
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM metar_market_release WHERE item_id=? AND visible=1 AND release_version=?)`, before.ID, e.ReleaseVersion).Scan(&exists)
	if exists {
		return false, ErrConflict
	}
	return true, err
}

func saveRelease(ctx context.Context, tx *sql.Tx, before stored, e Entry, now int64) error {
	fresh, err := newRelease(ctx, tx, before, e)
	if err != nil || !fresh {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO metar_market_release(item_id,revision,release_version,changelog,published_at) VALUES(?,?,?,?,?)`, before.ID, before.Version+1, e.ReleaseVersion, e.Changelog, now)
	return err
}

func activityOp(op string) bool { return op == "follow" || op == "unfollow" || op == "feedback" }

func validateActivity(c Command) error {
	if !validID(c.ID) || c.Version != 0 || c.Entry != (Entry{}) || c.Decision != "" || c.Reason != "" || c.DemoStatus != "" || c.EmbedAllowed || c.Featured || c.ReviewConfirmed {
		return ErrInvalid
	}
	if c.Feedback != "" && (c.Op != "feedback" || (c.Feedback != "useful" && c.Feedback != "suggestion" && c.Feedback != "issue")) {
		return ErrInvalid
	}
	return nil
}

// The public detail never contains viewer identity or an individual vote.
func interaction(ctx context.Context, q querier, user, id string, lock bool) (Interaction, error) {
	var state Interaction
	suffix := ""
	if lock {
		suffix = " FOR SHARE"
	}
	err := q.QueryRowContext(ctx, `SELECT m.author_id<>?,COALESCE(a.following,0),COALESCE(a.feedback,'')`+publicFrom+` LEFT JOIN metar_market_activity a ON a.item_id=m.id AND a.user_id=? WHERE `+visible+` AND m.id=? AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.kind'))='project'`+suffix, user, user, id).Scan(&state.CanFeedback, &state.Following, &state.Feedback)
	if errors.Is(err, sql.ErrNoRows) {
		return state, ErrNotFound
	}
	return state, err
}
func (s *Store) Activity(ctx context.Context, user, id string) (Interaction, error) {
	if !validID(id) {
		return Interaction{}, ErrInvalid
	}
	if err := active(ctx, s.DB, user, false); err != nil {
		return Interaction{}, err
	}
	return interaction(ctx, s.DB, user, id, false)
}

// Actor lock + the existing request receipt serialize desired states. No
// submission revision, publication date, private entry or reviewer is touched.
func updateActivity(ctx context.Context, tx *sql.Tx, user string, c Command, now int64) (Item, error) {
	state, err := interaction(ctx, tx, user, c.ID, true)
	if err != nil {
		return Item{}, err
	}
	switch c.Op {
	case "follow", "unfollow":
		state.Following = c.Op == "follow"
	case "feedback":
		if !state.CanFeedback {
			return Item{}, ErrForbidden
		}
		state.Feedback = c.Feedback
	}
	if !state.Following && state.Feedback == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM metar_market_activity WHERE user_id=? AND item_id=?`, user, c.ID)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO metar_market_activity(user_id,item_id,following,feedback,updated_at) VALUES(?,?,?,?,?) ON DUPLICATE KEY UPDATE following=?,feedback=?,updated_at=?`, user, c.ID, state.Following, state.Feedback, now, state.Following, state.Feedback, now)
	}
	return Item{ID: c.ID, Interaction: &state}, err
}
