// Package connect provides narrow, read-only views of one Answer account. It
// neither issues sessions nor resolves external account bindings.
package connect

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/growth"
)

var ErrInactive = errors.New("account unavailable")

// The subject is the decimal Answer user.id, as in public user_info.id. Only
// content IDs (not authors) use Answer's optional short-ID conversion. Bind a
// signed BIGINT, not a floating-point comparison against an arbitrary string.
func subjectID(subject string) (int64, bool) {
	id, err := strconv.ParseInt(subject, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == subject
}

type Identity struct {
	Subject string `json:"subject"`
	Admin   bool   `json:"admin"`
}

type Query struct {
	Subject string `json:"subject"`
	View    string `json:"view"`
	Page    int    `json:"page"`
}

func (q Query) Valid() bool {
	if _, ok := subjectID(q.Subject); !ok {
		return false
	}
	switch q.View {
	case "admin_role", "active", "profile", "growth", "week", "daily_briefing":
		return q.Page == 1
	case "posts", "answers", "bookmarks", "following", "notifications", "events":
		return q.Page >= 1 && q.Page <= maxPage
	default:
		return false
	}
}

type Store struct{ db *sql.DB }

func New(db *sql.DB) *Store { return &Store{db: db} }

const activeAccount = " FROM `user` u WHERE u.id=? AND u.status=1 AND u.mail_status=1"

// Do not trust a cached role or infer admin from a single row of an ambiguous
// role relation. This SELECT observes account and role at the same instant.
const identitySQL = `SELECT u.id, (SELECT COUNT(*)=1 AND COALESCE(MAX(r.role_id),0)=2
    FROM user_role_rel r WHERE r.user_id=u.id)` + activeAccount

func (s *Store) Identity(ctx context.Context, subject string) (Identity, error) {
	id, ok := subjectID(subject)
	if !ok {
		return Identity{}, ErrInactive
	}
	var who Identity
	err := s.db.QueryRowContext(ctx, identitySQL, id).Scan(&who.Subject, &who.Admin)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && who.Subject != subject) {
		return Identity{}, ErrInactive
	}
	if err != nil {
		return Identity{}, err
	}
	return who, nil
}

func (s *Store) Read(ctx context.Context, q Query) (any, error) {
	if !q.Valid() {
		return nil, errors.New("invalid connect query")
	}
	if q.View == "admin_role" {
		who, err := s.Identity(ctx, q.Subject)
		if err != nil || !who.Admin || who.Subject != q.Subject {
			return nil, ErrInactive
		}
		return who, nil
	}
	if q.View == "daily_briefing" {
		return s.briefing(ctx, q.Subject)
	}
	// The account check and all visibility/ownership predicates must see the
	// same snapshot. No write transactions, schema initialization or locks.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, _ := subjectID(q.Subject)
	var current int64
	err = tx.QueryRowContext(ctx, "SELECT u.id"+activeAccount, id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && current != id) {
		return nil, ErrInactive
	}
	if err != nil {
		return nil, err
	}
	switch q.View {
	case "active":
		return struct {
			Active bool `json:"active"`
		}{true}, nil
	case "profile":
		var p profile
		err = tx.QueryRowContext(ctx, "SELECT u.username,u.display_name,u.`rank`"+activeAccount, id).Scan(&p.Username, &p.DisplayName, &p.Rank)
		return p, err
	case "growth":
		return progress(ctx, tx, id)
	case "week":
		return thisWeek(ctx, tx, id, time.Now())
	case "posts":
		return list(ctx, tx, id, q.Page, postsSQL, scanPost)
	case "answers":
		return list(ctx, tx, id, q.Page, answersSQL, func(r *sql.Rows, a *answer) error {
			return r.Scan(&a.QuestionID, &a.Title, &a.CreatedAt, &a.AnswerID, &a.Accepted)
		})
	case "bookmarks":
		return list(ctx, tx, id, q.Page, bookmarksSQL, scanPost)
	case "following":
		return list(ctx, tx, id, q.Page, followingSQL, func(r *sql.Rows, m *member) error {
			return r.Scan(&m.Username, &m.DisplayName)
		})
	case "events":
		return list(ctx, tx, id, q.Page, eventsSQL, scanEvent(time.Now().Unix()))
	case "notifications":
		return list(ctx, tx, id, q.Page, notificationsSQL, func(r *sql.Rows, n *notification) error {
			return r.Scan(&n.QuestionID, &n.Title, &n.CreatedAt, &n.Kind, &n.Unread)
		})
	}
	return nil, errors.New("unsupported connect view")
}

type member struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

type profile struct {
	member
	Rank int `json:"rank"`
}

type experience struct {
	Experience int64  `json:"experience"`
	Level      int    `json:"level"`
	LevelName  string `json:"level_name"`
	Next       *int64 `json:"next_level_at,omitempty"`
}

// growth.Summary materializes missing accounts. Here a missing account is the
// zero level; a missing table or query failure is not a successful zero.
func progress(ctx context.Context, tx *sql.Tx, id int64) (experience, error) {
	var total int64
	err := tx.QueryRowContext(ctx, `SELECT balance FROM metar_exp_account WHERE user_id=?`, id).Scan(&total)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return experience{}, err
	}
	total = max(total, 0)
	level := growth.LevelFor(total)
	out := experience{Experience: total, Level: level.Number, LevelName: level.Name}
	if next := level.Number + 1; next < len(growth.Levels) {
		threshold := growth.Levels[next].Minimum
		out.Next = &threshold
	}
	return out, nil
}
