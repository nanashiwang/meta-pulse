package creators

import (
	"context"
	"database/sql"
)

// Milestones are a reversible projection of visible contributions, not stored
// privileges, badges, user-declared totals, or an input to any reward rule.
type Milestones struct {
	Posts       int64  `json:"posts"`
	Accepted    int64  `json:"accepted"`
	Collections int64  `json:"collections"`
	Columns     int64  `json:"columns"`
	Projects    *int64 `json:"projects,omitempty"`
}

func milestones(ctx context.Context, tx *sql.Tx, user string) *Milestones {
	var m Milestones
	// Deliberately exclude self-accepted answers and unavailable question owners.
	// One consistent read; no fan-out per post or per answer.
	query := `SELECT COUNT(*),COALESCE(SUM(GREATEST(0,q.collection_count)),0),
 (SELECT COUNT(*) FROM answer a JOIN question q ON q.accepted_answer_id=a.id AND q.id=a.question_id
 JOIN ` + "`user`" + ` u ON u.id=q.user_id WHERE a.user_id=? AND a.status=1 AND q.user_id<>a.user_id AND ` + visible + ` AND ` + member + `),
 (SELECT COUNT(*) FROM metar_creator_column c WHERE c.user_id=? AND EXISTS (
 SELECT 1 FROM metar_creator_post cp JOIN question q ON q.id=cp.question_id AND q.user_id=c.user_id WHERE cp.column_id=c.id AND ` + visible + `))
 FROM question q WHERE q.user_id=? AND ` + visible
	if err := tx.QueryRowContext(ctx, query, user, user, user).Scan(&m.Posts, &m.Collections, &m.Accepted, &m.Columns); err != nil {
		return nil
	}
	// The optional marketplace is initialized on first use; distinguish a missing
	// projection from a verified zero. Only the reviewed snapshot counts.
	var n int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM metar_market_item m JOIN question q ON q.id=m.question_id AND q.user_id=m.author_id
 WHERE m.author_id=? AND m.status<>'archived' AND m.live_json IS NOT NULL AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.kind'))='project'
 AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.relation'))='self' AND `+visible, user).Scan(&n); err == nil {
		m.Projects = &n
	}
	return &m
}
