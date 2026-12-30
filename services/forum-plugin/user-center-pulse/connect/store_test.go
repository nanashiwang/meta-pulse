package connect

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// A scripted, in-process driver keeps the production database/sql scan and
// transaction path under test without a real DSN or a module dependency.
type fixture struct {
	t             *testing.T
	inTx          bool
	checks, reads int
	inactive      bool
	admin         bool
	rows          [][]driver.Value
	err           error
	query         string
	args          []driver.NamedValue
}

func setup(t *testing.T) (*Store, *fixture) {
	t.Helper()
	f := &fixture{t: t}
	db := sql.OpenDB(f)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if f.inTx {
			t.Error("read transaction left open")
		}
		db.Close()
	})
	return New(db), f
}

func (f *fixture) Connect(context.Context) (driver.Conn, error) { return f, nil }
func (f *fixture) Driver() driver.Driver                        { return f }
func (f *fixture) Open(string) (driver.Conn, error)             { return f, nil }
func (f *fixture) Close() error                                 { return nil }
func (f *fixture) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("unexpected prepare") }
func (f *fixture) Begin() (driver.Tx, error)                    { return nil, errors.New("transaction must be read-only") }
func (f *fixture) BeginTx(_ context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if f.inTx || !opts.ReadOnly || opts.Isolation != driver.IsolationLevel(sql.LevelRepeatableRead) {
		f.t.Fatal("expected one read-only snapshot")
	}
	f.inTx = true
	return f, nil
}
func (f *fixture) Commit() error   { f.t.Fatal("unexpected commit"); return nil }
func (f *fixture) Rollback() error { f.inTx = false; return nil }
func (f *fixture) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	f.t.Fatal("unexpected write")
	return nil, nil
}

type result struct{ rows [][]driver.Value }

func (r *result) Columns() []string {
	if len(r.rows) == 0 {
		return []string{"empty"}
	}
	return make([]string, len(r.rows[0]))
}
func (r *result) Close() error { return nil }
func (r *result) Next(dest []driver.Value) error {
	if len(r.rows) == 0 {
		return io.EOF
	}
	copy(dest, r.rows[0])
	r.rows = r.rows[1:]
	return nil
}

const actor int64 = 9007199254740993
const subject = "9007199254740993"

func (f *fixture) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if len(args) == 0 || args[0].Value != actor {
		f.t.Fatal("query not scoped to exact signed account ID")
	}
	if !strings.HasPrefix(query, "SELECT ") && !strings.HasPrefix(query, "WITH ") {
		f.t.Fatal("non-read query")
	}
	for _, word := range []string{"FOR UPDATE", "FOR SHARE", "user_external_login", "metar_chat", "original_text", "parsed_text", "e_mail", "password", "SELECT *"} {
		if strings.Contains(query, word) {
			f.t.Errorf("unexpected query dependency: %s", word)
		}
	}
	if query == identitySQL || query == "SELECT u.id"+activeAccount {
		f.checks++
		if !strings.Contains(query, "u.status=1 AND u.mail_status=1") || !strings.Contains(query, "u.id=?") {
			f.t.Fatal("account check omitted")
		}
		if f.inactive {
			return &result{}, nil
		}
		if query == identitySQL {
			if !strings.Contains(query, "COUNT(*)=1") || !strings.Contains(query, "r.user_id=u.id") || !strings.Contains(query, "MAX(r.role_id),0)=2") {
				f.t.Fatal("admin must be the sole live role")
			}
			return &result{[][]driver.Value{{actor, f.admin}}}, f.err
		}
		if !f.inTx {
			f.t.Fatal("account check outside snapshot")
		}
		return &result{[][]driver.Value{{actor}}}, nil
	}
	if !f.inTx {
		f.t.Fatal("projection outside snapshot")
	}
	f.reads++
	f.query = query
	f.args = args
	return &result{f.rows}, f.err
}

func TestConnectIdentityRechecksAccountAndRole(t *testing.T) {
	s, f := setup(t)
	ctx := context.Background()
	for _, admin := range []bool{true, false} {
		f.admin = admin
		got, err := s.Identity(ctx, subject)
		if err != nil || got != (Identity{Subject: subject, Admin: admin}) {
			t.Fatalf("unexpected identity: %+v %v", got, err)
		}
	}
	f.inactive = true
	if got, err := s.Identity(ctx, subject); !errors.Is(err, ErrInactive) || got != (Identity{}) {
		t.Fatal("inactive identity returned")
	}
	f.inactive = false
	f.err = errors.New("unavailable")
	if got, err := s.Identity(ctx, subject); err == nil || got != (Identity{}) {
		t.Fatal("database error returned an identity")
	}
	if f.checks != 4 {
		t.Fatal("cached identity")
	}
}

func TestConnectClosedQuerySet(t *testing.T) {
	s, f := setup(t)
	for _, bad := range []string{"", "0", "-1", "+42", " 42", "042", "42 ", "9223372036854775808", "Me", "u1", "1.0"} {
		if _, err := s.Identity(context.Background(), bad); err == nil {
			t.Error("accepted bad identity")
		}
		if _, err := s.Read(context.Background(), Query{bad, "active", 1}); err == nil {
			t.Error("accepted bad subject")
		}
	}
	for _, bad := range []string{"", "chat", "messages", "admin", "bindings", "Profile", "profile ", "followers", "inbox", "settings", "ledger", "event", "roster", "events/members"} {
		if _, err := s.Read(context.Background(), Query{subject, bad, 1}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if f.checks != 0 || f.reads != 0 {
		t.Fatal("invalid input reached DB")
	}
	f.inactive = true
	views := []string{"active", "profile", "posts", "answers", "bookmarks", "following", "notifications", "growth", "week", "events"}
	for _, view := range views {
		paged := view != "active" && view != "profile" && view != "growth" && view != "week"
		for _, n := range []int{-1, 0, 1, 2, 100, 101} {
			q := Query{subject, view, n}
			if q.Valid() != (n == 1 || paged && n > 1 && n <= 100) {
				t.Errorf("invalid page contract %s/%d", view, n)
			}
		}
		if data, err := s.Read(context.Background(), Query{subject, view, 1}); !errors.Is(err, ErrInactive) || data != nil || f.inTx {
			t.Errorf("%s failed to deny unavailable user", view)
		}
	}
	if f.checks != len(views) || f.reads != 0 {
		t.Fatal("did not stop at the live account check")
	}
}

func TestConnectProjectionFieldsAndOwnership(t *testing.T) {
	for _, tc := range []struct {
		view       string
		row        []driver.Value
		want       string
		predicates []string
	}{
		{"active", nil, `{"active":true}`, nil},
		{"profile", []driver.Value{"alice", "Alice", int64(3)}, `{"username":"alice","display_name":"Alice","rank":3}`, []string{"u.id=?", "u.status=1", "u.mail_status=1"}},
		{"growth", []driver.Value{int64(600)}, `{"experience":600,"level":2,"level_name":"活跃成员","next_level_at":1750}`, []string{"FROM metar_exp_account WHERE user_id=?"}},
		{"posts", []driver.Value{int64(11), "Public", int64(300)}, `{"question_id":"11","title":"Public","created_at":300}`, []string{"q.user_id=?", visible, "q.created_at DESC,q.id DESC"}},
		{"answers", []driver.Value{int64(11), "Public", int64(300), int64(22), true}, `{"question_id":"11","title":"Public","created_at":300,"answer_id":"22","accepted":true}`, []string{"a.user_id=?", "a.status=1", "q.id=a.question_id", author, visible}},
		{"bookmarks", []driver.Value{int64(11), "Public", int64(300)}, `{"question_id":"11","title":"Public","created_at":300}`, []string{"b.user_id=?", "q.id=b.object_id", author, visible}},
		{"following", []driver.Value{"bob", "Bob"}, `{"username":"bob","display_name":"Bob"}`, []string{"f.user_id=?", "user.follow", "cancelled=0", "u.status=1", "u.mail_status=1"}},
		{"events", []driver.Value{"Go meetup", int64(100), int64(200), "cancelled"}, `{"title":"Go meetup","starts_at":100,"ends_at":200,"status":"cancelled"}`, []string{"SELECT e.title,e.starts_at,e.ends_at,e.status", "FROM metar_event_member m JOIN metar_event e ON e.id=m.event_id", "m.user_id=?", "m.joined=1", "CAST(e.status AS BINARY) IN ('published','cancelled')", "ORDER BY e.starts_at DESC,e.id DESC"}},
		{"notifications", []driver.Value{int64(11), "Public", int64(300), "reply_to_you", true}, `{"question_id":"11","title":"Public","created_at":300,"kind":"reply_to_you","unread":true}`, []string{"n.user_id=?", "n.type=1", "n.status=1", "JSON_VALID(n.content)", "c.status=1", "a.status=1", "parent.status=1", "parent.question_id=c.question_id", "i.target_type='comment'", author, visible}},
	} {
		t.Run(tc.view, func(t *testing.T) {
			s, f := setup(t)
			if tc.row != nil {
				f.rows = [][]driver.Value{tc.row}
			}
			got, err := s.Read(context.Background(), Query{subject, tc.view, 1})
			if err != nil || f.inTx || f.checks != 1 {
				t.Fatalf("failed read: %v", err)
			}
			if tc.view == "active" && f.reads != 0 {
				t.Fatal("active fetched additional data")
			}
			for _, part := range tc.predicates {
				if !strings.Contains(f.query, part) {
					t.Errorf("expected predicate %q", part)
				}
			}
			want := tc.want
			if tc.view != "active" && tc.view != "profile" && tc.view != "growth" {
				if !strings.HasSuffix(f.query, " LIMIT ? OFFSET ?") || len(f.args) != 3 || f.args[1].Value != int64(21) || f.args[2].Value != int64(0) {
					t.Fatal("unbounded list")
				}
				want = `{"page":1,"items":[` + want + `],"more":false}`
			}
			raw, err := json.Marshal(got)
			if err != nil || string(raw) != want {
				t.Fatalf("unexpected projection %s", raw)
			}
		})
	}
}

func TestConnectPaginationGrowthAndReadFailures(t *testing.T) {
	s, f := setup(t)
	ctx := context.Background()
	q := Query{subject, "posts", 2}
	got, err := s.Read(ctx, q)
	if err != nil || got.(page[post]).Items == nil || f.args[2].Value != int64(20) {
		t.Fatal("empty page or offset")
	}
	for n := 0; n < 21; n++ {
		f.rows = append(f.rows, []driver.Value{int64(n + 1), fmt.Sprintf("post %d", n), int64(90)})
	}
	got, err = s.Read(ctx, q)
	if err != nil || !got.(page[post]).More || len(got.(page[post]).Items) != 20 {
		t.Fatal("pagination sentinel was lost or leaked")
	}
	f.rows[1][2] = "bad timestamp"
	if got, err = s.Read(ctx, q); err == nil || len(got.(page[post]).Items) != 0 {
		t.Fatal("partial result on scan failure")
	}
	q = Query{subject, "growth", 1}
	for _, rows := range [][][]driver.Value{nil, {{int64(-5)}}} {
		f.rows = rows
		got, err = s.Read(ctx, q)
		if err != nil || got.(experience).Experience != 0 || got.(experience).Level != 0 {
			t.Fatal("missing or negative experience")
		}
	}
	f.err = errors.New("storage unavailable")
	if _, err = s.Read(ctx, q); err == nil {
		t.Fatal("database error turned into empty growth")
	}
	f.inactive = true
	if data, err := s.Read(ctx, q); data != nil || !errors.Is(err, ErrInactive) {
		t.Fatal("stale data after account loss")
	}
}

func TestConnectWeekUsesShanghaiPublicationWindow(t *testing.T) {
	s, f := setup(t)
	ctx := context.Background()
	f.rows = [][]driver.Value{{int64(4), int64(3), int64(2)}}
	got, err := s.Read(ctx, Query{subject, "week", 1})
	if err != nil || got.(week).Accepted != 2 || f.checks != 1 || !strings.Contains(f.query, myPosts) || !strings.Contains(f.query, myAnswers) {
		t.Fatal("weekly summary lost account/content scope")
	}
	monday := time.Date(2026, 12, 27, 16, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		now   time.Time
		start string
		since int64
	}{
		{monday.Add(-time.Second), "2026-12-21", monday.AddDate(0, 0, -7).Unix()},
		{monday, "2026-12-28", monday.Unix()},
		{monday.AddDate(0, 0, 5), "2026-12-28", monday.Unix()},
	} {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
		if err != nil {
			t.Fatal(err)
		}
		w, err := thisWeek(ctx, tx, actor, tc.now)
		tx.Rollback()
		if err != nil || w != (week{tc.start, 4, 3, 2}) {
			t.Fatalf("week boundary: %+v", w)
		}
		for i, want := range []int64{actor, tc.since, tc.now.Unix(), actor, tc.since, tc.now.Unix()} {
			if f.args[i].Value != want {
				t.Fatal("incorrect weekly scope")
			}
		}
	}
}

func TestConnectEventStates(t *testing.T) {
	s, f := setup(t)
	ctx := t.Context()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	f.rows = [][]driver.Value{
		{"Later", int64(101), int64(120), "published"},
		{"Starting", int64(100), int64(110), "published"},
		{"Just ended", int64(90), int64(100), "published"},
		{"Cancelled", int64(80), int64(90), "cancelled"},
	}
	got, err := list(ctx, tx, actor, 100, eventsSQL, scanEvent(100))
	want := []event{{"Later", 101, 120, "upcoming"}, {"Starting", 100, 110, "ongoing"}, {"Just ended", 90, 100, "ended"}, {"Cancelled", 80, 90, "cancelled"}}
	if err != nil || got.More || got.Page != 100 || !slices.Equal(got.Items, want) || f.args[2].Value != int64(1980) {
		t.Fatalf("unexpected events: %+v %v", got, err)
	}
	for _, field := range []string{"body", "location", "joined_at", "registered_count", "capacity", "deadline", "username", "display_name", ".*"} {
		if strings.Contains(f.query, field) {
			t.Errorf("events read unnecessary field %q", field)
		}
	}
	f.rows[1][3] = "draft"
	if got, err = list(ctx, tx, actor, 1, eventsSQL, scanEvent(100)); err == nil || len(got.Items) != 0 {
		t.Fatal("unexpected state returned a partial page")
	}
}

func TestAdminRoleProjection(t *testing.T) {
	s, f := setup(t)
	q := Query{subject, "admin_role", 1}
	if (Query{subject, "admin_role", 2}).Valid() {
		t.Fatal("admin role is not paged")
	}
	for _, admin := range []bool{false, true, false} {
		f.admin = admin
		v, err := s.Read(t.Context(), q)
		if admin {
			if v != (Identity{subject, true}) || err != nil {
				t.Fatal("live forum administrator was not recognized")
			}
		} else if v != nil || !errors.Is(err, ErrInactive) {
			t.Fatal("non-admin approved")
		}
	}
	f.admin = true
	f.inactive = true
	if v, err := s.Read(t.Context(), q); v != nil || err == nil {
		t.Fatal("inactive administrator")
	}
}
