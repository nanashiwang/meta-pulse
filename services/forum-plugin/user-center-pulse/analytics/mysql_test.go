package analytics

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	mysql "github.com/go-sql-driver/mysql"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func fixture(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("ANALYTICS_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("ANALYTICS_INTEGRATION_DSN required")
	}
	cfg, e := mysql.ParseDSN(dsn)
	if e != nil || !strings.HasSuffix(cfg.DBName, "_analytics_test") {
		t.Fatal("dedicated _analytics_test schema required")
	}
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["time_zone"] = "'+00:00'"
	db, e := sql.Open("mysql", cfg.FormatDSN())
	must(t, e)
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(12)
	for _, n := range []string{"metar_ops_audit", "metar_ops_label", "metar_ops_member", "metar_ops_day", "metar_ops_visitor", "metar_ops_config", "user_role_rel", "answer", "question", "user"} {
		_, e = db.Exec("DROP TABLE IF EXISTS `" + n + "`")
		must(t, e)
	}
	for _, q := range []string{
		"CREATE TABLE `user`(id BIGINT PRIMARY KEY,username VARCHAR(50),display_name VARCHAR(30),status INT,mail_status INT,created_at TIMESTAMP NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",
		"CREATE TABLE user_role_rel(user_id BIGINT,role_id INT)",
		"CREATE TABLE question(id BIGINT PRIMARY KEY,user_id BIGINT,status INT,created_at TIMESTAMP NOT NULL)",
		"CREATE TABLE answer(id BIGINT PRIMARY KEY,user_id BIGINT,question_id BIGINT,status INT,created_at TIMESTAMP NOT NULL)",
		"INSERT INTO user_role_rel VALUES(1,2)",
	} {
		_, e = db.Exec(q)
		must(t, e)
	}
	s := New(db)
	s.Now = func() time.Time { return date("2026-10-01 00:00:00") }
	must(t, s.Ensure(context.Background()))
	for id := 1; id <= 7; id++ {
		reg := "2026-10-28 10:00:00"
		if id <= 2 {
			reg = "2026-10-10 10:00:00"
		}
		status, mail := 1, 1
		if id == 4 {
			mail = 2
		}
		if id == 5 {
			status = 9
		}
		_, e = db.Exec("INSERT INTO `user` VALUES(?,?,?,?,?,FROM_UNIXTIME(?))", id, fmt.Sprintf("member%d", id), fmt.Sprintf("成员%d", id), status, mail, date(reg).Unix())
		must(t, e)
	}
	s.Now = func() time.Time { return date("2026-11-05 12:00:00") }
	return s
}
func count(t *testing.T, s *Store, q string, args ...any) int {
	t.Helper()
	var n int
	must(t, s.DB.QueryRow(q, args...).Scan(&n))
	return n
}
func TestMySQLTrackIdentityReplayAndConversion(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	cookie := strings.Repeat("a", 64)
	s.Now = func() time.Time { return date("2026-10-28 09:00:00") }
	must(t, s.Track(ctx, cookie, "", Visit{Kind: "visit", Source: "example.com"}))
	s.Now = func() time.Time { return date("2026-10-28 10:01:00") }
	must(t, s.Track(ctx, cookie, "3", Visit{Kind: "visit"}))
	if count(t, s, "SELECT COUNT(*) FROM metar_ops_visitor WHERE converted_user=3") != 1 {
		t.Fatal("new registration not attributed")
	}
	s.Now = func() time.Time { return date("2026-10-28 10:01:29") }
	must(t, s.Track(ctx, cookie, "3", Visit{Kind: "read"}))
	if count(t, s, "SELECT COUNT(*) FROM metar_ops_day WHERE effective=1") != 0 {
		t.Fatal("early reading")
	}
	s.Now = func() time.Time { return date("2026-10-28 10:01:30") }
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- s.Track(ctx, cookie, "3", Visit{Kind: "read"}) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		must(t, e)
	}
	if count(t, s, "SELECT COUNT(*) FROM metar_ops_day") != 2 || count(t, s, "SELECT COUNT(*) FROM metar_ops_day WHERE effective=1") != 1 {
		t.Fatal("duplicate activity")
	}
	must(t, s.Track(ctx, strings.Repeat("b", 64), "2", Visit{Kind: "visit"}))
	if count(t, s, "SELECT COUNT(*) FROM metar_ops_visitor WHERE existing_user=1 AND converted_user IS NULL") != 1 {
		t.Fatal("existing login counted as signup")
	}
	if e := s.Track(ctx, cookie, "999", Visit{Kind: "visit"}); !errors.Is(e, ErrForbidden) {
		t.Fatal(e)
	}
	if e := s.Track(ctx, cookie, "5", Visit{Kind: "read"}); !errors.Is(e, ErrForbidden) {
		t.Fatal(e)
	}
	s.Now = func() time.Time { return date("2026-11-05 12:00:00") }
	r, e := s.Report(ctx, "1", 30)
	must(t, e)
	if r.Conversion.Rate != (Ratio{1, 1}) || r.Conversion.Matched != 1 || *r.Conversion.Median != 3600 {
		t.Fatalf("conversion %+v", r.Conversion)
	}
	if count(t, s, "SELECT COUNT(*) FROM metar_ops_visitor WHERE id=?", cookie) != 0 {
		t.Fatal("raw cookie persisted")
	}
}
func TestMySQLLabelsConcurrencyAuditAndRevocation(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	cmd := LabelCommand{"2", 0, []string{"API 用户"}}
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := s.SaveLabels(ctx, "1", "replay-key", cmd)
			if e == nil && v != 1 {
				e = fmt.Errorf("version %d", v)
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		must(t, e)
	}
	if count(t, s, "SELECT COUNT(*) FROM metar_ops_audit") != 1 || count(t, s, "SELECT version FROM metar_ops_member WHERE user_id=2") != 1 {
		t.Fatal("duplicate label changes")
	}
	if _, e := s.SaveLabels(ctx, "1", "another-key", cmd); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if _, e := s.SaveLabels(ctx, "1", "replay-key", LabelCommand{"2", 0, []string{"changed"}}); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	members, e := s.Members(ctx, "1", "member2", "API 用户", 1)
	must(t, e)
	if len(members.Items) != 1 || members.Items[0].Labels[0] != "API 用户" {
		t.Fatal(members)
	}
	if _, e = s.Members(ctx, "2", "", "", 1); !errors.Is(e, ErrForbidden) {
		t.Fatal(e)
	}
	_, e = s.DB.Exec("DELETE FROM user_role_rel WHERE user_id=1")
	must(t, e)
	if _, e = s.Report(ctx, "1", 30); !errors.Is(e, ErrForbidden) {
		t.Fatal(e)
	}
	if _, e = s.SaveLabels(ctx, "1", "replay-key", cmd); !errors.Is(e, ErrForbidden) {
		t.Fatal(e)
	}
}
func TestMySQLReportFactsMaturityAndExclusions(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	_, e := s.SaveLabels(ctx, "1", "exclude-test", LabelCommand{"6", 0, []string{"内部测试"}})
	must(t, e)
	for _, v := range []struct {
		id, uid, status int
		at              string
	}{{1, 2, 1, "2026-11-01 23:59:59"}, {2, 2, 2, "2026-11-02 00:00:00"}, {3, 2, 10, "2026-11-01 12:00:00"}, {4, 6, 1, "2026-11-02 12:00:00"}} {
		_, e = s.DB.Exec("INSERT INTO question VALUES(?,?,?,FROM_UNIXTIME(?))", v.id, v.uid, v.status, date(v.at).Unix())
		must(t, e)
	}
	for _, v := range []struct {
		id, uid, q int
		at         string
	}{{1, 2, 1, "2026-11-02 00:00:01"}, {2, 3, 1, "2026-11-02 01:00:00"}} {
		_, e = s.DB.Exec("INSERT INTO answer VALUES(?,?,?,1,FROM_UNIXTIME(?))", v.id, v.uid, v.q, date(v.at).Unix())
		must(t, e)
	}
	_, e = s.DB.Exec("INSERT INTO metar_ops_day VALUES('2026-11-04','u:3',3,1,1,31),('2026-11-03','u:4',4,1,1,31)")
	must(t, e)
	r, e := s.Report(ctx, "1", 30)
	must(t, e)
	if r.Summary.Registered != 5 || r.Summary.New7 != 0 || r.Summary.Authors7 != 1 || r.Summary.Posts7 != 2 || r.Summary.Answerers7 != 2 || r.Summary.Unanswered != 1 || r.Summary.Reply24h != (Ratio{1, 2}) || *r.Summary.FirstReplyMedian != 3601 {
		t.Fatalf("bad summary %+v", r.Summary)
	}
	for _, c := range r.Cohorts {
		if c.Date == "2026-10-28" {
			if c.Registered != 4 || *c.D7 != (Ratio{1, 4}) || c.WorkdaysMature {
				t.Fatalf("cohort %+v", c)
			}
		}
	}
	if *r.Summary.EffectiveDAU != 1 || *r.Summary.EffectiveWAU != 3 {
		t.Fatal("unique activity", r.Summary)
	}
	_, e = s.DB.Exec("UPDATE metar_ops_config SET started_at=?", date("2026-11-05 10:00:00").Unix())
	must(t, e)
	r, e = s.Report(ctx, "1", 30)
	must(t, e)
	if r.Summary.DAU != nil || r.Summary.WAU != nil || r.FirstFullDay != "2026-11-06" {
		t.Fatal("fabricated historical visits")
	}
}

func TestMySQLFreshAuthenticatedBrowserIsNotAnonymousConversion(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	s.Now = func() time.Time { return date("2026-10-28 10:00:00") }
	cookie := strings.Repeat("d", 64)
	must(t, s.Track(ctx, cookie, "3", Visit{Kind: "visit"}))
	if count(t, s, "SELECT COUNT(*) FROM metar_ops_visitor WHERE converted_user IS NOT NULL") != 0 {
		t.Fatal("unobserved anonymous visit fabricated at signup second")
	}
	// Logging out and back in cannot turn that same browser into a prospect.
	must(t, s.Track(ctx, cookie, "", Visit{Kind: "visit"}))
	must(t, s.Track(ctx, cookie, "3", Visit{Kind: "visit"}))
	if count(t, s, "SELECT COUNT(*) FROM metar_ops_visitor WHERE existing_user=FALSE OR converted_user IS NOT NULL") != 0 {
		t.Fatal("authenticated-first browser entered conversion cohort")
	}
}

func TestMySQLCrossYearReportAndWeeklySupply(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	s.Now = func() time.Time { return date("2027-01-05 00:00:00") }
	_, err := s.SaveLabels(ctx, "1", "exclude-week", LabelCommand{"6", 0, []string{"内部测试"}})
	must(t, err)
	_, err = s.DB.Exec("UPDATE `user` SET created_at=FROM_UNIXTIME(?) WHERE id IN (3,7)", date("2026-12-23 00:00:00").Unix())
	must(t, err)
	_, err = s.DB.Exec("UPDATE `user` SET created_at=FROM_UNIXTIME(?) WHERE id=2", date("2026-01-01 00:00:00").Unix())
	must(t, err)
	for i, post := range []struct {
		user, status int
		at           string
	}{
		{2, 1, "2026-02-01 12:00:00"}, {2, 2, "2026-03-01 12:00:00"}, // outside even a 90-day query
		{4, 2, "2026-12-28 23:59:59"}, // closed, one second before the week
		{3, 10, "2026-12-24 12:00:00"}, {7, 11, "2026-12-25 10:00:00"},
		{2, 1, "2026-12-29 00:00:00"}, {2, 2, "2026-12-30 14:00:00"}, {2, 1, "2027-01-04 23:59:59"},
		{3, 1, "2027-01-04 09:00:00"}, {3, 1, "2027-01-04 10:00:00"},
		{4, 1, "2027-01-01 17:00:00"}, {7, 2, "2027-01-01 08:00:00"},
		{7, 10, "2027-01-02 10:00:00"}, {7, 11, "2027-01-03 10:00:00"},
		{1, 1, "2027-01-04 10:00:00"}, {6, 1, "2027-01-04 10:00:00"},
		{7, 1, "2027-01-05 00:00:00"}, // current partial day
	} {
		_, err = s.DB.Exec("INSERT INTO question VALUES(?,?,?,FROM_UNIXTIME(?))", i+1, post.user, post.status, date(post.at).Unix())
		must(t, err)
	}
	for _, days := range []int{7, 30, 90} {
		r, err := s.Report(ctx, "1", days)
		must(t, err)
		w := r.Summary
		if r.AsOf != "2027-01-04" || !slices.Equal(r.CalendarYears, calendarYears()) || w.Authors7 != 4 || w.Posts7 != 7 || w.FirstAuthors7 != 2 || w.RepeatAuthors7 != 2 || w.Top3PostShare7 != (Ratio{6, 7}) {
			t.Fatalf("days=%d through=%s years=%v summary=%+v", days, r.AsOf, r.CalendarYears, w)
		}
		if days > 7 {
			c := r.Cohorts[days-13] // 2026-12-23
			if c.Date != "2026-12-23" || !c.WorkdaysKnown || !c.WorkdaysMature || c.WorkdayEnd != "2027-01-04" || c.WorkdayUsers != 2 || c.WorkdayActiveDays != 1 || c.WorkdayDistribution != [8]int{1, 1} {
				t.Fatalf("year boundary %+v", c)
			}
		}
	}
	// Recompute first authors from current moderation, not a stored lifetime flag.
	_, err = s.DB.Exec("UPDATE question SET status=10 WHERE user_id=4 AND status=2")
	must(t, err)
	r, err := s.Report(ctx, "1", 7)
	must(t, err)
	if r.Summary.FirstAuthors7 != 3 || r.Summary.Posts7 != 7 {
		t.Fatalf("moderation not applied %+v", r.Summary)
	}
	s.Now = func() time.Time { return date("2027-02-01 00:00:00") }
	r, err = s.Report(ctx, "1", 30)
	must(t, err)
	if r.Summary.FirstAuthors7 != 0 || r.Summary.RepeatAuthors7 != 0 || r.Summary.Top3PostShare7 != (Ratio{}) {
		t.Fatalf("empty week %+v", r.Summary)
	}
}

func TestMySQLFirstAuthorsBatchAndFailure(t *testing.T) {
	s := fixture(t)
	_, err := s.DB.Exec("INSERT INTO question VALUES(1,2,1,FROM_UNIXTIME(?)),(2,502,2,FROM_UNIXTIME(?))", s.Now().Unix(), s.Now().Unix())
	must(t, err)
	_, err = s.DB.Exec("INSERT INTO `user` (id,status,mail_status,created_at) "+
		"WITH RECURSIVE ids AS (SELECT 8 AS id UNION ALL SELECT id+1 FROM ids WHERE id<502) "+
		"SELECT id,1,1,FROM_UNIXTIME(?) FROM ids", s.Now().Unix())
	must(t, err)
	var ids []string
	for i := 1; i <= 502; i++ { // Includes the administrator and a prior author in each batch.
		ids = append(ids, fmt.Sprint(i))
	}
	week := date("2026-11-06 00:00:00")
	got, err := s.firstAuthors(context.Background(), ids, week)
	must(t, err)
	if got != 499 {
		t.Fatalf("more than one batch of authors: got %d", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = s.firstAuthors(ctx, ids, week); !errors.Is(err, context.Canceled) {
		t.Fatalf("history lookup failed silently: %v", err)
	}
}

func TestMySQLHelpMigrationAndCoverage(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := s.DB.Exec(q, args...)
		must(t, err)
	}
	exec("INSERT INTO question VALUES(1,2,1,FROM_UNIXTIME(?))", date("2026-11-01 11:00:00").Unix())
	report := func() *HelpHealth {
		t.Helper()
		r, err := s.Report(ctx, "1", 30)
		must(t, err)
		if r.Summary.Unanswered != 1 || r.Summary.Reply24h != (Ratio{0, 1}) || r.Summary.Posts7 != 1 || len(r.Cohorts) != 30 {
			t.Fatalf("optional projection changed site-wide report %+v", r.Summary)
		}
		return r.Summary.Help
	}
	if report() != nil {
		t.Fatal("legacy schema cannot report help")
	}
	exec("ALTER TABLE question ADD COLUMN metar_kind VARCHAR(16) NOT NULL DEFAULT 'help'")
	if report() != nil {
		t.Fatal("missing visibility must not be interpreted as public")
	}
	exec("ALTER TABLE question ADD COLUMN `show` INT NOT NULL DEFAULT 1")
	if report() != nil {
		t.Fatal("missing acceptance must not be interpreted as unsolved")
	}
	exec("ALTER TABLE question ADD COLUMN accepted_answer_id BIGINT NOT NULL DEFAULT 0")
	exec("UPDATE question SET metar_kind=''")
	if report() != nil {
		t.Fatal("unclassified legacy data must not fabricate a zero backlog")
	}
	exec("UPDATE question SET metar_kind='help',`show`=2")
	if report() != nil {
		t.Fatal("hidden help cannot establish public coverage")
	}
	exec("UPDATE question SET metar_kind='discussion',`show`=1")
	if h := report(); h == nil || h.Unsolved != 0 || h.Reply24h != (Ratio{}) || h.FirstReplyMedian != nil {
		t.Fatalf("classified site without help samples: %+v", h)
	}
	exec("UPDATE question SET metar_kind='help',status=2")
	if h := report(); h == nil || h.Unsolved != 0 || h.Reply24h != (Ratio{0, 1}) || h.FirstReplyMedian != nil {
		t.Fatalf("closed help with no replies: %+v", h)
	}
	exec("ALTER TABLE question DROP COLUMN metar_kind")
	if report() != nil {
		t.Fatal("schema rollback left stale help data")
	}
}

func TestMySQLPublicHelpHealth(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	_, err := s.SaveLabels(ctx, "1", "help-exclude", LabelCommand{"6", 0, []string{"内部测试"}})
	must(t, err)
	_, err = s.DB.Exec("ALTER TABLE question ADD COLUMN metar_kind VARCHAR(16) NOT NULL DEFAULT '', ADD COLUMN `show` INT NOT NULL DEFAULT 1, ADD COLUMN accepted_answer_id BIGINT NOT NULL DEFAULT 0")
	must(t, err)
	// Today is Nov 5, so the response cohort is [Oct 28, Nov 4), Shanghai time.
	for _, v := range []struct {
		id, author, status, show, accepted int
		kind, at                           string
	}{
		{1, 2, 1, 1, 0, "help", "2026-10-28 00:00:00"}, // replied, not yet solved
		{2, 3, 1, 1, 6, "help", "2026-11-01 00:00:00"}, // accepted
		{3, 7, 2, 1, 0, "help", "2026-11-01 03:00:00"}, // closed
		{4, 3, 1, 1, 0, "help", "2026-11-03 23:59:59"},
		{5, 2, 1, 2, 0, "help", "2026-11-01 00:00:00"}, // hidden; old series is unchanged
		{6, 2, 1, 1, 0, "discussion", "2026-11-01 00:00:00"},
		{7, 2, 1, 1, 0, "", "2026-11-01 00:00:00"},
		{8, 1, 1, 1, 0, "help", "2026-11-01 00:00:00"}, // administrator
		{9, 6, 1, 1, 0, "help", "2026-11-01 00:00:00"}, // internal test
		{10, 2, 10, 1, 0, "help", "2026-11-01 00:00:00"},
		{11, 2, 11, 1, 0, "help", "2026-11-01 00:00:00"},
		{12, 2, 1, 1, 0, "help", "2026-10-27 23:59:59"},
		{13, 2, 1, 1, 0, "help", "2026-11-04 00:00:00"},
		{14, 2, 1, 1, 0, "help", "2026-11-05 08:00:00"},
	} {
		_, err = s.DB.Exec("INSERT INTO question VALUES(?,?,?,FROM_UNIXTIME(?),?,?,?)", v.id, v.author, v.status, date(v.at).Unix(), v.kind, v.show, v.accepted)
		must(t, err)
	}
	for i, v := range []struct {
		author, question, status int
		at                       string
	}{
		{2, 1, 1, "2026-10-28 00:01:00"}, // self
		{3, 1, 1, "2026-10-27 23:59:59"}, // before publication
		{3, 1, 10, "2026-10-28 00:02:00"},
		{1, 1, 1, "2026-10-28 01:00:00"}, // administrator's help counts
		{3, 1, 1, "2026-10-28 02:00:00"}, // second reply
		{2, 2, 1, "2026-11-02 00:00:00"}, // exactly 24h
		{2, 3, 1, "2026-11-02 03:00:01"}, // late, still contributes to median
		{2, 4, 1, "2026-11-05 00:00:00"}, // outside the completed days
		{3, 6, 1, "2026-11-01 00:01:40"},
		{3, 7, 1, "2026-11-01 00:03:20"},
	} {
		_, err = s.DB.Exec("INSERT INTO answer VALUES(?,?,?,?,FROM_UNIXTIME(?))", i+1, v.author, v.question, v.status, date(v.at).Unix())
		must(t, err)
	}
	for _, days := range []int{7, 30, 90} {
		r, err := s.Report(ctx, "1", days)
		must(t, err)
		w, h := r.Summary, r.Summary.Help
		if w.Unanswered != 4 || w.Reply24h != (Ratio{4, 7}) || w.FirstReplyMedian == nil || *w.FirstReplyMedian != 3600 {
			t.Fatalf("site-wide series changed: %+v", w)
		}
		if h == nil || h.Unsolved != 5 || h.Reply24h != (Ratio{2, 4}) || h.FirstReplyMedian == nil || *h.FirstReplyMedian != 86400 {
			t.Fatalf("help series for %d days: %+v", days, h)
		}
	}
	for _, accepted := range []int{4, 0} {
		_, err = s.DB.Exec("UPDATE question SET accepted_answer_id=? WHERE id=1", accepted)
		must(t, err)
		r, err := s.Report(ctx, "1", 7)
		must(t, err)
		want := 5
		if accepted != 0 {
			want--
		}
		if h := r.Summary.Help; h == nil || h.Unsolved != want || h.Reply24h != (Ratio{2, 4}) {
			t.Fatalf("acceptance %d must only change backlog: %+v", accepted, h)
		}
	}
}
