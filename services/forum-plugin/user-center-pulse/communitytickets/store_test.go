package communitytickets

import (
	"context"
	"database/sql"
	mysql "github.com/go-sql-driver/mysql"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEntitlements(t *testing.T) {
	for _, v := range []struct {
		l, c, r         int
		check           bool
		p, received, ci int
	}{{39, 19, 9, false, 0, 0, 0}, {40, 20, 10, true, 2, 1, 1}, {20, 10, 0, false, 0, 0, 0}, {120, 60, 30, true, 3, 2, 1}} {
		got := Entitlements(v.l, v.c, v.r, v.check, "2026-11-06")
		if got["participation"] != v.p || got["received"] != v.received || got["checkin"] != v.ci {
			t.Fatal(got, v)
		}
	}
	if Day(time.Date(2026, 11, 6, 16, 0, 0, 0, time.UTC)) != "2026-11-07" {
		t.Fatal("Shanghai midnight")
	}
}
func fixture(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	dsn := os.Getenv("TICKETS_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("TICKETS_INTEGRATION_DSN required")
	}
	cfg, e := mysql.ParseDSN(dsn)
	if e != nil || !strings.HasSuffix(cfg.DBName, "_tickets_test") {
		t.Fatal("requires isolated _tickets_test database")
	}
	cfg.ParseTime = true
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["time_zone"] = "'+00:00'"
	db, e := sql.Open("mysql", cfg.FormatDSN())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	for _, table := range []string{"metar_checkin_flash", "metar_ticket_config", "metar_ticket_cursor", "metar_ticket_source", "metar_ticket_day", "metar_ticket_outbox", "metar_exp_event", "user_external_login", "comment", "answer", "question", "activity", "config", "user"} {
		must(t, db, "DROP TABLE IF EXISTS `"+table+"`")
	}
	for _, q := range []string{
		"CREATE TABLE `user`(id BIGINT PRIMARY KEY,status INT,mail_status INT)",
		"CREATE TABLE user_external_login(user_id BIGINT,external_id VARCHAR(32),provider VARCHAR(32),created_at TIMESTAMP)",
		"CREATE TABLE question(id BIGINT PRIMARY KEY,user_id BIGINT,status INT,`show` INT,created_at TIMESTAMP)",
		"CREATE TABLE answer(id BIGINT PRIMARY KEY,user_id BIGINT,question_id BIGINT,status INT,created_at TIMESTAMP)",
		"CREATE TABLE comment(id BIGINT PRIMARY KEY,user_id BIGINT,question_id BIGINT,object_id BIGINT,status INT,created_at TIMESTAMP)",
		"CREATE TABLE activity(id BIGINT PRIMARY KEY,user_id BIGINT,trigger_user_id BIGINT,original_object_id BIGINT,activity_type INT,cancelled INT,created_at TIMESTAMP)",
		"CREATE TABLE config(id INT PRIMARY KEY,`key` VARCHAR(80))",
		"CREATE TABLE metar_exp_event(id BIGINT PRIMARY KEY,user_id BIGINT,kind VARCHAR(20),occurred_at BIGINT)",
		"INSERT INTO `user` VALUES(1,1,1),(2,1,1),(3,1,1),(4,10,1)",
		"INSERT INTO user_external_login VALUES(1,'101','pulse_user_center','2026-11-05'),(2,'102','pulse_user_center','2026-11-05'),(4,'104','pulse_user_center','2026-11-05')",
		"INSERT INTO config VALUES(1,'question.voted_up'),(2,'answer.voted_up'),(3,'answer.accepted')",
		"INSERT INTO question VALUES(1,1,1,1,'2026-11-06'),(2,2,1,1,'2026-11-06'),(3,1,10,1,'2026-11-06'),(4,1,1,1,'2026-11-04')",
	} {
		must(t, db, q)
	}
	now := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	s := New(db)
	s.Now = func() time.Time { return now }
	if e = s.Ensure(context.Background()); e != nil {
		t.Fatal(e)
	}
	now = now.Add(time.Hour)
	return s, &now
}
func must(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, e := db.Exec(q, args...); e != nil {
		t.Fatal(e)
	}
}
func collect(t *testing.T, s *Store) {
	t.Helper()
	if e := s.Collect(context.Background()); e != nil {
		t.Fatal(e)
	}
}
func TestMySQLTicketsOnlyCheckinDespiteInteractionsAndReplays(t *testing.T) {
	s, now := fixture(t)
	db := s.DB
	ctx := context.Background()
	for i := 1; i <= 60; i++ {
		must(t, db, "INSERT INTO comment VALUES(?,2,1,1,1,?)", i, *now)
	}
	for i := 1; i <= 120; i++ {
		must(t, db, "INSERT INTO question VALUES(?,1,1,1,?)", i+100, *now)
		must(t, db, "INSERT INTO activity VALUES(?,1,2,?,1,0,?)", i, i+100, *now)
	}
	must(t, db, "INSERT INTO metar_exp_event VALUES(1,2,'checkin',?)", now.Unix())
	collect(t, s)
	p, e := s.Progress(ctx, "2")
	if e != nil || p.Earned != 1 || p.Comments != 60 || p.Likes != 120 || !p.CheckedIn {
		t.Fatalf("progress %+v %v", p, e)
	}
	r, e := s.Progress(ctx, "1")
	if e != nil || r.Earned != 0 || r.Received != 60 {
		t.Fatalf("received %+v %v", r, e)
	}
	// Simulate cursor/HTTP response loss. Neither rerunning source ingestion nor
	// retrying acknowledgement can create a second daily entitlement.
	for i := 0; i < 2; i++ {
		must(t, db, "UPDATE metar_ticket_cursor SET last_id=0")
		collect(t, s)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- s.record(ctx, source{ID: 1, Actor: "2", Owner: "1", At: now.Unix(), PostAt: now.Add(-time.Hour).Unix(), Valid: true}, "comment", "comment", "2")
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	rows, e := s.Pending(ctx)
	if e != nil || len(rows) != 1 {
		t.Fatalf("pending %d %v", len(rows), e)
	}
	for _, r := range rows {
		if e = s.Ack(ctx, r.ID); e != nil {
			t.Fatal(e)
		}
		if e = s.Ack(ctx, r.ID); e != nil {
			t.Fatal(e)
		}
	}
	*now = now.Add(24 * time.Hour)
	// Re-liking the same object on a new day never earns again.
	for i := 1; i <= 40; i++ {
		must(t, db, "INSERT INTO activity VALUES(?,1,2,?,1,0,?)", i+200, i+100, *now)
	}
	must(t, db, "INSERT INTO metar_exp_event VALUES(2,2,'checkin',?)", now.Unix())
	collect(t, s)
	p, e = s.Progress(ctx, "2")
	if e != nil || p.Earned != 1 || p.Likes != 0 || p.Comments != 0 {
		t.Fatalf("midnight %+v %v", p, e)
	}
}
func TestMySQLTicketsInvalidSourcesAndSeparateThresholds(t *testing.T) {
	s, now := fixture(t)
	db := s.DB
	// Invalid self replies, deleted/hidden posts, prebinding posts, unbound and
	// banned actors must not create received entitlements.
	for i := 1; i <= 10; i++ {
		must(t, db, "INSERT INTO comment VALUES(?,1,1,1,1,?)", i, *now)
		must(t, db, "INSERT INTO comment VALUES(?,2,3,3,1,?)", i+10, *now)
		must(t, db, "INSERT INTO comment VALUES(?,2,4,4,1,?)", i+20, *now)
		must(t, db, "INSERT INTO comment VALUES(?,4,1,1,1,?)", i+30, *now)
	}
	collect(t, s)
	p, e := s.Progress(context.Background(), "1")
	if e != nil || p.Earned != 0 {
		t.Fatalf("invalid received %+v %v", p, e)
	}
	for i := 1; i <= 20; i++ {
		must(t, db, "INSERT INTO question VALUES(?,1,1,1,?)", i+100, *now)
		must(t, db, "INSERT INTO activity VALUES(?,1,2,?,1,0,?)", i, i+100, *now)
	}
	// Ten outgoing comments on another's older post were valid, but 20 likes +
	// ten comments must remain zero participation tickets (no mixed fractions).
	collect(t, s)
	p, e = s.Progress(context.Background(), "2")
	if e != nil || p.Earned != 0 || p.Comments != 10 {
		t.Fatalf("separate floors %+v %v", p, e)
	}
	for i := 21; i <= 40; i++ {
		must(t, db, "INSERT INTO question VALUES(?,1,1,1,?)", i+100, *now)
		must(t, db, "INSERT INTO activity VALUES(?,1,2,?,1,0,?)", i, i+100, *now)
	}
	must(t, db, "UPDATE activity SET cancelled=1 WHERE id=1")
	collect(t, s)
	p, e = s.Progress(context.Background(), "2")
	if e != nil || p.Likes != 39 || p.Earned != 0 {
		t.Fatalf("cancelled %+v %v", p, e)
	}
	// Real answers count as comments. All old receipts survive a new Store.
	for i := 1; i <= 10; i++ {
		must(t, db, "INSERT INTO answer VALUES(?,2,1,1,?)", i, *now)
	}
	collect(t, s)
	p, e = s.Progress(context.Background(), "2")
	if e != nil || p.Earned != 0 || p.Comments != 20 {
		t.Fatalf("answers %+v %v", p, e)
	}
	// A previously enqueued interaction receipt still survives the new policy.
	must(t, db, "INSERT INTO metar_ticket_outbox(user_id,external_id,earned_day,category,ordinal) VALUES(2,'102',?,'participation',1)", Day(*now))
	newer := New(db)
	newer.Now = s.Now
	if e = newer.Ensure(context.Background()); e != nil {
		t.Fatal(e)
	}
	collect(t, newer)
	rows, e := newer.Pending(context.Background())
	if e != nil || len(rows) != 1 || rows[0].Category != "participation" {
		t.Fatalf("restart %+v %v", rows, e)
	}
}

func TestMySQLTicketsRollbackAndActivationBoundary(t *testing.T) {
	s, now := fixture(t)
	db := s.DB
	ctx := context.Background()
	must(t, db, "INSERT INTO metar_exp_event VALUES(1,2,'checkin',?)", now.Add(-2*time.Hour).Unix()) // before launch
	must(t, db, "INSERT INTO metar_exp_event VALUES(2,3,'checkin',?)", now.Unix())                   // unbound
	must(t, db, "INSERT INTO metar_exp_event VALUES(3,4,'checkin',?)", now.Unix())                   // banned
	collect(t, s)
	rows, e := s.Pending(ctx)
	if e != nil || len(rows) != 0 {
		t.Fatal("unqualified checkins", rows, e)
	}
	must(t, db, "CREATE TRIGGER test_outbox_failure BEFORE INSERT ON metar_ticket_outbox FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='test interruption'")
	t.Cleanup(func() { db.Exec("DROP TRIGGER IF EXISTS test_outbox_failure") })
	must(t, db, "INSERT INTO metar_exp_event VALUES(4,2,'checkin',?)", now.Unix())
	if e = s.Collect(ctx); e == nil {
		t.Fatal("expected injected failure")
	}
	var n int
	db.QueryRow("SELECT COUNT(*) FROM metar_ticket_source").Scan(&n)
	if n != 0 {
		t.Fatal("partial source committed", n)
	}
	must(t, db, "DROP TRIGGER test_outbox_failure")
	collect(t, s)
	rows, e = s.Pending(ctx)
	if e != nil || len(rows) != 1 {
		t.Fatal("lost retry", rows, e)
	}
	if e = s.Defer(ctx, rows[0].ID); e != nil {
		t.Fatal(e)
	}
	wait, e := s.Pending(ctx)
	if e != nil || len(wait) != 0 {
		t.Fatal("retry schedule", wait, e)
	}
	*now = now.Add(2 * time.Minute)
	wait, e = s.Pending(ctx)
	if e != nil || len(wait) != 1 {
		t.Fatal("durable retry lost", wait, e)
	}
}

func TestMySQLTicketInitializationDoesNotLockAnswerWrites(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	must(t, s.DB, "INSERT INTO answer VALUES(1,2,1,1,'2026-11-05')")
	must(t, s.DB, "DELETE FROM metar_ticket_cursor WHERE stream='answer'")
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "UPDATE answer SET status=10 WHERE id=1"); e != nil {
		t.Fatal(e)
	}
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// A consistent source read sees the committed row without waiting for the
	// native writer. INSERT SELECT would wait for its exclusive row lock.
	if e = s.Ensure(bounded); e != nil {
		t.Fatalf("initialization blocked by native write: %v", e)
	}
	var cursor int
	if e = s.DB.QueryRowContext(ctx, "SELECT last_id FROM metar_ticket_cursor WHERE stream='answer'").Scan(&cursor); e != nil || cursor != 1 {
		t.Fatal("incorrect initial cursor", cursor, e)
	}
}

func TestMySQLCheckinDeliveryProgress(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	must(t, s.DB, "INSERT INTO metar_exp_event VALUES(1,2,'checkin',?)", now.Unix())
	must(t, s.DB, "INSERT INTO metar_ticket_outbox(user_id,external_id,earned_day,category,ordinal,delivered) VALUES(2,'102',?,'participation',1,1)", Day(*now))
	p, err := s.Progress(ctx, "2")
	if err != nil || p.CheckinDelivered {
		t.Fatalf("other rewards mistaken for check-in: %+v %v", p, err)
	}
	must(t, s.DB, "INSERT INTO metar_ticket_outbox(user_id,external_id,earned_day,category,ordinal,delivered) VALUES(2,'102',?,'checkin',1,0)", Day(*now))
	p, err = s.Progress(ctx, "2")
	if err != nil || p.CheckinDelivered {
		t.Fatalf("pending check-in: %+v %v", p, err)
	}
	must(t, s.DB, "UPDATE metar_ticket_outbox SET delivered=1 WHERE user_id=2 AND category='checkin'")
	p, err = s.Progress(ctx, "2")
	if err != nil || !p.CheckinDelivered {
		t.Fatalf("delivered check-in: %+v %v", p, err)
	}
}

func TestMySQLCheckinBeforeBindingIsSignedInWithoutBackfill(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	must(t, s.DB, "UPDATE user_external_login SET created_at=? WHERE user_id=2", *now)
	must(t, s.DB, "INSERT INTO metar_exp_event VALUES(1,2,'checkin',?)", now.Add(-75*time.Second).Unix())
	for _, collected := range []bool{false, true} {
		if collected {
			collect(t, s)
		}
		p, err := s.Progress(ctx, "2")
		if err != nil || !p.CheckedIn || p.CheckinIneligibleReason != "before_binding" || p.Earned != 0 || p.Delivered != 0 || p.CheckinDelivered {
			t.Fatalf("before-binding check-in: %+v %v", p, err)
		}
	}
	*now = now.Add(24 * time.Hour)
	p, err := s.Progress(ctx, "2")
	if err != nil || p.CheckedIn || p.CheckinIneligibleReason != "" {
		t.Fatalf("new day: %+v %v", p, err)
	}
	must(t, s.DB, "INSERT INTO metar_exp_event VALUES(2,2,'checkin',?)", now.Unix())
	p, err = s.Progress(ctx, "2")
	if err != nil || !p.CheckedIn || p.CheckinIneligibleReason != "" || p.Earned != 0 {
		t.Fatalf("not yet collected: %+v %v", p, err)
	}
	collect(t, s)
	p, err = s.Progress(ctx, "2")
	if err != nil || !p.CheckedIn || p.CheckinIneligibleReason != "" || p.Earned != 1 {
		t.Fatalf("next day eligibility: %+v %v", p, err)
	}
}

func TestMySQLCheckinAtBindingBoundaryAndBeforeFeatureStart(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	must(t, s.DB, "UPDATE user_external_login SET created_at=? WHERE user_id=2", *now)
	must(t, s.DB, "INSERT INTO metar_exp_event VALUES(1,2,'checkin',?)", now.Unix())
	p, err := s.Progress(ctx, "2")
	if err != nil || p.CheckinIneligibleReason != "before_binding" {
		t.Fatalf("same-second boundary: %+v %v", p, err)
	}
	must(t, s.DB, "UPDATE user_external_login SET created_at=? WHERE user_id=2", now.Add(-time.Hour))
	must(t, s.DB, "UPDATE metar_ticket_config SET started_at=?", now.Add(time.Second).Unix())
	p, err = s.Progress(ctx, "2")
	if err != nil || !p.CheckedIn || p.CheckinIneligibleReason != "before_start" {
		t.Fatalf("feature boundary: %+v %v", p, err)
	}
}

func TestScheduledCheckinEntitlements(t *testing.T) {
	for _, day := range []string{"2026-11-20", "2026-11-23", "2026-11-27", "2026-11-30"} {
		got := Entitlements(120, 60, 30, true, day)
		if got["checkin_weekly"] != 3 || got["checkin"] != 0 || got["participation"] != 3 || got["received"] != 2 {
			t.Fatal(day, got)
		}
	}
	for _, day := range []string{"2026-11-17", "2026-11-18", "2026-11-19", "2026-11-21", "2026-11-22", "invalid", "2026-02-30"} {
		if got := ScheduledCheckinTickets(day); got != 0 {
			t.Fatal(day, got)
		}
	}
	if got := Entitlements(0, 0, 0, false, "2026-11-20"); got["checkin_weekly"] != 0 {
		t.Fatal(got)
	}
	if ScheduledCheckinTickets(Day(time.Date(2026, 11, 19, 16, 0, 0, 0, time.UTC))) != 3 {
		t.Fatal("Shanghai Friday midnight")
	}
	if ScheduledCheckinTickets(Day(time.Date(2026, 11, 20, 16, 0, 0, 0, time.UTC))) != 0 {
		t.Fatal("Shanghai Saturday midnight")
	}
}

func TestMySQLWeeklyCheckinThreeReceiptsAndPartialDelivery(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	*now = time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	must(t, s.DB, "INSERT INTO metar_exp_event VALUES(1,2,'checkin',?)", now.Unix())
	for i := 0; i < 3; i++ {
		if err := s.Collect(ctx); err != nil {
			t.Fatal(err)
		}
	}
	pending, err := s.Pending(ctx)
	if err != nil || len(pending) != 3 {
		t.Fatal(pending, err)
	}
	p, err := s.Progress(ctx, "2")
	if err != nil || p.CheckinTicketTarget != 3 || p.Earned != 3 || p.CheckinDelivered {
		t.Fatal(p, err)
	}
	if err = s.Ack(ctx, pending[0].ID); err != nil {
		t.Fatal(err)
	}
	p, err = s.Progress(ctx, "2")
	if err != nil || p.CheckinDelivered || p.Delivered != 1 {
		t.Fatal(p, err)
	}
	for _, r := range pending[1:] {
		if err = s.Ack(ctx, r.ID); err != nil {
			t.Fatal(err)
		}
	}
	p, err = s.Progress(ctx, "2")
	if err != nil || !p.CheckinDelivered || p.Delivered != 3 {
		t.Fatal(p, err)
	}
	// Two acknowledged rows must not appear as a full three-ticket receipt.
	must(t, s.DB, "DELETE FROM metar_ticket_outbox WHERE id=?", pending[2].ID)
	p, err = s.Progress(ctx, "2")
	if err != nil || p.CheckinDelivered || p.Delivered != 2 {
		t.Fatal(p, err)
	}
	*now = now.AddDate(0, 0, 1)
	must(t, s.DB, "INSERT INTO metar_exp_event VALUES(2,2,'checkin',?)", now.Unix())
	if err = s.Collect(ctx); err != nil {
		t.Fatal(err)
	}
	p, err = s.Progress(ctx, "2")
	if err != nil || !p.CheckedIn || p.CheckinTicketTarget != 0 || p.Earned != 0 || p.CheckinIneligibleReason != "not_scheduled" {
		t.Fatal(p, err)
	}
}

func TestMySQLLegacyCheckinIsNotToppedUpByLaterInteraction(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	*now = time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	must(t, s.DB, "INSERT INTO metar_exp_event VALUES(1,2,'checkin',?)", now.Unix())
	must(t, s.DB, "INSERT INTO metar_ticket_source(source_key,user_id,earned_day,kind,stream,source_id) VALUES('checkin:2:checkin:1',2,?,'checkin','checkin',1)", Day(*now))
	must(t, s.DB, "INSERT INTO metar_ticket_outbox(user_id,external_id,earned_day,category,ordinal) VALUES(2,'102',?,'checkin',1)", Day(*now))
	must(t, s.DB, "INSERT INTO answer VALUES(1,2,1,1,?)", *now)
	if err := s.Collect(ctx); err != nil {
		t.Fatal(err)
	}
	pending, err := s.Pending(ctx)
	if err != nil || len(pending) != 1 || pending[0].Category != "checkin" {
		t.Fatal(pending, err)
	}
	p, err := s.Progress(ctx, "2")
	if err != nil || p.CheckinTicketTarget != 1 || p.Earned != 1 {
		t.Fatal(p, err)
	}
}
