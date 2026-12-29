package connect

import (
	"context"
	"database/sql"
	"time"

	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/growth"
)

const (
	pageSize = 20
	maxPage  = 100
)

type page[T any] struct {
	Page  int  `json:"page"`
	Items []T  `json:"items"`
	More  bool `json:"more"`
}

func list[T any](ctx context.Context, tx *sql.Tx, id int64, number int, query string, scan func(*sql.Rows, *T) error) (page[T], error) {
	rows, err := tx.QueryContext(ctx, query+" LIMIT ? OFFSET ?", id, pageSize+1, (number-1)*pageSize)
	if err != nil {
		return page[T]{}, err
	}
	defer rows.Close()
	out := page[T]{Page: number, Items: make([]T, 0, pageSize)}
	for rows.Next() {
		var item T
		if err := scan(rows, &item); err != nil {
			return page[T]{}, err
		}
		if len(out.Items) == pageSize {
			out.More = number < maxPage
		} else {
			out.Items = append(out.Items, item)
		}
	}
	if err := rows.Err(); err != nil {
		return page[T]{}, err
	}
	return out, nil
}

// Return links' source IDs as strings and the current public title, never full
// Answer entities, bodies, private collection names or stale notification text.
type post struct {
	QuestionID string `json:"question_id"`
	Title      string `json:"title"`
	CreatedAt  int64  `json:"created_at"`
}

type answer struct {
	post
	AnswerID string `json:"answer_id"`
	Accepted bool   `json:"accepted"`
}

func scanPost(r *sql.Rows, p *post) error {
	return r.Scan(&p.QuestionID, &p.Title, &p.CreatedAt)
}

// Match creators' public timeline: closed is still public; hidden, pending,
// deleted or unavailable authors are not. Never use the last editor as owner.
const (
	visible   = "q.status IN (1,2) AND q.`show`=1"
	author    = " JOIN `user` u ON u.id=q.user_id AND u.status=1 AND u.mail_status=1 "
	myPosts   = " FROM question q WHERE q.user_id=? AND " + visible
	myAnswers = ` FROM answer a JOIN question q ON q.id=a.question_id` + author +
		`WHERE a.user_id=? AND a.status=1 AND ` + visible
	postsSQL   = `SELECT q.id,q.title,UNIX_TIMESTAMP(q.created_at)` + myPosts + ` ORDER BY q.created_at DESC,q.id DESC`
	answersSQL = `SELECT q.id,q.title,UNIX_TIMESTAMP(a.created_at),a.id,a.id=q.accepted_answer_id` + myAnswers +
		` ORDER BY a.created_at DESC,a.id DESC`
	bookmarksSQL = `SELECT q.id,q.title,UNIX_TIMESTAMP(q.created_at)
        FROM collection b JOIN question q ON q.id=b.object_id` + author +
		`WHERE b.user_id=? AND ` + visible + ` ORDER BY b.updated_at DESC,b.id DESC`
	followingSQL = "SELECT u.username,u.display_name FROM `user` u WHERE u.status=1 AND u.mail_status=1" +
		" AND u.id IN (SELECT f.object_id FROM activity f JOIN config cfg ON cfg.id=f.activity_type AND cfg.`key`='user.follow'" +
		" WHERE f.user_id=? AND f.cancelled=0 AND f.object_id<>f.user_id) ORDER BY u.username,u.id"
)

type week struct {
	Start    string `json:"week_start"`
	Posts    int64  `json:"posts"`
	Answers  int64  `json:"answers"`
	Accepted int64  `json:"accepted_answers"`
}

// A profile-scope summary must not aggregate inbox, library or chat activity.
// Count currently visible publications since Monday 00:00 in Shanghai, not
// lifetime counters or all activity over a rolling seven days.
const weekSQL = `SELECT (SELECT COUNT(*)` + myPosts +
	` AND q.created_at>=FROM_UNIXTIME(?) AND q.created_at<=FROM_UNIXTIME(?)),
    COUNT(*),COALESCE(SUM(a.id=q.accepted_answer_id),0)` + myAnswers +
	` AND a.created_at>=FROM_UNIXTIME(?) AND a.created_at<=FROM_UNIXTIME(?)`

func thisWeek(ctx context.Context, tx *sql.Tx, id int64, now time.Time) (week, error) {
	local := now.In(growth.Zone)
	days := (int(local.Weekday()) + 6) % 7
	start := time.Date(local.Year(), local.Month(), local.Day()-days, 0, 0, 0, 0, growth.Zone)
	out := week{Start: growth.Day(start)}
	err := tx.QueryRowContext(ctx, weekSQL, id, start.Unix(), now.Unix(), id, start.Unix(), now.Unix()).Scan(&out.Posts, &out.Answers, &out.Accepted)
	return out, err
}
