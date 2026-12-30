package connect

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

// The CI job owns a fresh database and discards it after one run. Never fall
// back to the forum DSN, a driver default address, or any existing tables.
var disposableName = regexp.MustCompile(`^([a-z][a-z0-9_]*_)?connect_test$`)

func disposableMySQL(raw string) *mysql.Config {
	slash := strings.LastIndexByte(raw, '/')
	if slash < 0 {
		return nil
	}
	name, options, hasOptions := strings.Cut(raw[slash+1:], "?")
	if len(name) > 64 || !disposableName.MatchString(name) || (hasOptions && options != "parseTime=true") {
		return nil
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil || cfg.DBName != name || cfg.Net != "tcp" || cfg.User == "" {
		return nil
	}
	peer, err := netip.ParseAddrPort(cfg.Addr)
	if err != nil || peer.Addr().String() != "127.0.0.1" || peer.Port() == 0 || !strings.HasSuffix(raw[:slash], "@tcp("+peer.String()+")") {
		return nil
	}
	cfg.Timeout = 3 * time.Second
	cfg.ReadTimeout = 10 * time.Second
	cfg.WriteTimeout = 10 * time.Second
	cfg.ParseTime = true
	cfg.Params = map[string]string{"time_zone": "'+00:00'"}
	return cfg
}

func TestConnectMySQLGuard(t *testing.T) {
	const local = "fixture@tcp(127.0.0.1:3317)/"
	for _, suffix := range []string{"connect_test", "forum_connect_test?parseTime=true"} {
		if disposableMySQL(local+suffix) == nil {
			t.Fatal("explicit local test target rejected")
		}
	}
	for _, bad := range []string{"", local, local + "forum", local + "forum_test", local + "connect_test_old", local + "other/../connect_test",
		local + "connect_test?multiStatements=true", local + "connect_test?allowAllFiles=true", local + "connect_test?parseTime=true&charset=utf8mb4",
		"fixture@/connect_test", "fixture@tcp/connect_test", "fixture@tcp(127.0.0.1)/connect_test", "fixture@tcp(127.0.0.1:0)/connect_test",
		"fixture@tcp(localhost:3306)/connect_test", "fixture@tcp(192.0.2.1:3306)/connect_test", "fixture@unix(/tmp/example)/connect_test"} {
		if disposableMySQL(bad) != nil {
			t.Error("unsafe or ambiguous test target accepted")
		}
	}
}

func mysqlOK(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	// Never echo connection details, credentials or SQL arguments in CI.
	var server *mysql.MySQLError
	if errors.As(err, &server) {
		t.Fatalf("MySQL error %d", server.Number)
	}
	t.Fatalf("MySQL operation failed (%T)", err)
}

func seed(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), query, args...)
	mysqlOK(t, err)
}

func connectMySQL(t *testing.T) *Store {
	t.Helper()
	raw := os.Getenv("CONNECT_INTEGRATION_DSN")
	if raw == "" {
		t.Skip("CONNECT_INTEGRATION_DSN not set; isolated MySQL 8 required")
	}
	cfg := disposableMySQL(raw)
	if cfg == nil {
		t.Fatal("requires explicit tcp(127.0.0.1:port) and a dedicated *_connect_test database")
	}
	connector, err := mysql.NewConnector(cfg)
	mysqlOK(t, err)
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	var name, version string
	var objects int
	mysqlOK(t, db.QueryRowContext(t.Context(), `SELECT DATABASE(),VERSION(),
        (SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE())+
        (SELECT COUNT(*) FROM information_schema.routines WHERE routine_schema=DATABASE())+
        (SELECT COUNT(*) FROM information_schema.events WHERE event_schema=DATABASE())`).Scan(&name, &version, &objects))
	if name != cfg.DBName || !strings.HasPrefix(version, "8.") || objects != 0 {
		t.Fatal("a fresh, empty MySQL 8 database is required")
	}

	// All tables must be newly created before the first row is inserted. No
	// DROP, TRUNCATE, IF NOT EXISTS, or production initialization routines.
	for _, ddl := range []string{
		"`user` (id BIGINT PRIMARY KEY,username VARCHAR(50),display_name VARCHAR(30),`rank` INT,status INT,mail_status INT,private_note VARCHAR(24) DEFAULT 'PRIVATE')",
		`user_role_rel (user_id BIGINT,role_id INT)`,
		"question (id BIGINT PRIMARY KEY,user_id BIGINT,title VARCHAR(150),status INT,`show` INT,accepted_answer_id BIGINT,created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,view_count INT DEFAULT 0)",
		`answer (id BIGINT PRIMARY KEY,user_id BIGINT,question_id BIGINT,status INT,created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`comment (id BIGINT PRIMARY KEY,user_id BIGINT,question_id BIGINT,object_id BIGINT,status INT)`,
		`collection (id BIGINT PRIMARY KEY,user_id BIGINT,object_id BIGINT,updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,user_collection_group_id BIGINT DEFAULT 42)`,
		"config (id INT PRIMARY KEY,`key` VARCHAR(40))",
		`activity (user_id BIGINT,object_id BIGINT,activity_type INT,cancelled INT)`,
		`notification (id BIGINT PRIMARY KEY,user_id BIGINT,object_id BIGINT,created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,is_read INT,type INT,status INT,content TEXT NOT NULL)`,
		`metar_exp_account (user_id BIGINT PRIMARY KEY,balance BIGINT NOT NULL)`,
	} {
		seed(t, db, "CREATE TABLE "+ddl+" ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci")
	}
	return New(db)
}

func seedConnect(t *testing.T, db *sql.DB, monday int64) {
	t.Helper()
	seed(t, db, "INSERT INTO `user`(id,username,display_name,`rank`,status,mail_status) VALUES "+`
        (1,'alice','Alice',7,1,1),(2,'bob','Bob',4,1,1),(3,'blocked','PRIVATE',0,9,1),
        (4,'pending','PRIVATE',0,1,2),(5,'deleted','PRIVATE',0,10,1),(6,'six','Six',0,1,1),(7,'seven','Seven',0,1,1),
        (9007199254740992,'lower','Lower',0,1,1),(9007199254740993,'upper','Upper',0,1,1)`)
	seed(t, db, `INSERT INTO user_role_rel VALUES(1,2),(2,1),(6,2),(6,1),(9007199254740992,2)`)
	seed(t, db, `INSERT INTO metar_exp_account VALUES (1,600),(2,90000)`)
	seed(t, db, `INSERT INTO config VALUES(72,'user.follow'),(73,'tag.follow')`)
	seed(t, db, `INSERT INTO activity VALUES(1,2,72,0),(1,2,72,0),(1,1,72,0),(1,3,72,0),(1,4,72,0),(1,5,72,0),(1,6,72,1),(1,7,73,0),(2,1,72,0)`)
	seed(t, db, "INSERT INTO question(id,user_id,title,status,`show`,accepted_answer_id,created_at) VALUES "+`
        (11,1,'Open',1,1,0,FROM_UNIXTIME(?)),(12,1,'Closed',2,1,0,FROM_UNIXTIME(?)),
        (13,1,'PRIVATE hidden',1,0,0,FROM_UNIXTIME(?)),(14,1,'PRIVATE pending',11,1,0,FROM_UNIXTIME(?)),
        (15,1,'PRIVATE deleted',10,1,0,FROM_UNIXTIME(?)),(16,1,'Last week',1,1,111,FROM_UNIXTIME(?)),
        (21,2,'Public',1,1,101,FROM_UNIXTIME(?)),(31,3,'PRIVATE blocked',1,1,0,FROM_UNIXTIME(?)),
        (41,4,'PRIVATE inactive',1,1,0,FROM_UNIXTIME(?)),(51,5,'PRIVATE gone',1,1,0,FROM_UNIXTIME(?))`,
		monday, monday, monday, monday, monday, monday-1, monday, monday, monday, monday)
	seed(t, db, `INSERT INTO answer VALUES
        (101,1,21,1,FROM_UNIXTIME(?)),(102,1,12,1,FROM_UNIXTIME(?)),(103,1,21,10,FROM_UNIXTIME(?)),
        (104,1,21,11,FROM_UNIXTIME(?)),(111,1,16,1,FROM_UNIXTIME(?)),(201,2,11,1,FROM_UNIXTIME(?)),
        (301,3,21,1,FROM_UNIXTIME(?))`, monday, monday, monday, monday, monday-1, monday, monday)
	seed(t, db, `INSERT INTO answer SELECT 400+id,1,id,1,created_at FROM question WHERE id IN (13,14,15,31,41,51)`)
	seed(t, db, `INSERT INTO collection(id,user_id,object_id,updated_at) SELECT id,1,id,created_at FROM question WHERE id IN (12,13,14,15,21,31,41,51)`)
	seed(t, db, `INSERT INTO collection(id,user_id,object_id,updated_at) VALUES(90,2,11,FROM_UNIXTIME(?))`, monday)
	seed(t, db, `INSERT INTO comment VALUES
        (501,2,21,101,1),(502,2,11,11,1),(503,2,21,103,1),(504,2,21,104,1),(505,2,21,21,10),
        (506,2,21,21,11),(507,2,11,101,1),(508,2,13,13,1),(509,3,21,21,1),(510,2,21,301,1)`)
	// First four are Alice's eligible items. Every other row exercises a
	// separate recipient, visibility, ancestry, state, type or JSON filter.
	for i, n := range []struct {
		target      int
		kind, event string
	}{
		{12, "question", "up_voted_question"}, {101, "answer", "accept_answer"}, {501, "comment", "reply_to_you"}, {502, "comment", "comment_question"},
		{13, "question", "up_voted_question"}, {14, "question", "update_question"}, {15, "question", "invited_you_to_answer"}, {31, "question", "update_question"},
		{103, "answer", "accept_answer"}, {104, "answer", "answer_the_question"}, {301, "answer", "up_voted_answer"}, {413, "answer", "update_answer"},
		{503, "comment", "reply_to_you"}, {504, "comment", "reply_to_you"}, {505, "comment", "reply_to_you"}, {506, "comment", "reply_to_you"},
		{507, "comment", "reply_to_you"}, {508, "comment", "reply_to_you"}, {509, "comment", "reply_to_you"}, {510, "comment", "reply_to_you"},
		{11, "question", "chat"}, {11, "question", "UP_VOTED_QUESTION"}, {11, "Question", "up_voted_question"}, {11, "question", "accept_answer"},
		{11, "group", "up_voted_question"}, {11, "question", "your_question_was_deleted"}, {99, "question", "update_question"},
	} {
		insertNotice(t, db, i+1, 1, n.target, n.kind, n.event, monday)
	}
	insertNotice(t, db, 50, 2, 21, "question", "up_voted_question", monday)
	for id := 51; id <= 53; id++ {
		insertNotice(t, db, id, 1, 11, "question", "up_voted_question", monday)
	}
	seed(t, db, `UPDATE notification SET is_read=2 WHERE id=1`)
	seed(t, db, `UPDATE notification SET status=10 WHERE id=51`)
	seed(t, db, `UPDATE notification SET type=2 WHERE id=52`)
	seed(t, db, `UPDATE notification SET is_read=0 WHERE id=53`)
	seed(t, db, `INSERT INTO notification VALUES(54,1,11,FROM_UNIXTIME(?),1,1,1,'{malformed')`, monday)
}

func insertNotice(t *testing.T, db *sql.DB, id, owner, target int, kind, event string, at int64) {
	t.Helper()
	content := fmt.Sprintf(`{"notification_action":"notification.action.%s","object_info":{"object_type":"%s","object_id":"%d","title":"PRIVATE stale"},"user_info":{"display_name":"PRIVATE actor"}}`, event, kind, target)
	seed(t, db, `INSERT INTO notification VALUES(?,?,?,FROM_UNIXTIME(?),1,1,1,?)`, id, owner, target, at, content)
}

func expectMySQL(t *testing.T, s *Store, who, view string, number int, want any) {
	t.Helper()
	got, err := s.Read(t.Context(), Query{who, view, number})
	mysqlOK(t, err)
	actual, err := json.Marshal(got)
	mysqlOK(t, err)
	expected, err := json.Marshal(want)
	mysqlOK(t, err)
	if strings.Contains(string(actual), "PRIVATE") {
		t.Fatalf("%s returned nonpublic or stale fields", view)
	}
	if string(actual) != string(expected) {
		t.Fatalf("subject %s %s page %d: got %s, want %s", who, view, number, actual, expected)
	}
}

func weekAt(t *testing.T, db *sql.DB, now time.Time, want week) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	mysqlOK(t, err)
	defer tx.Rollback()
	got, err := thisWeek(ctx, tx, 1, now)
	mysqlOK(t, err)
	if got != want {
		t.Fatalf("weekly projection: got %+v, want %+v", got, want)
	}
}

func TestMySQLConnect(t *testing.T) {
	s := connectMySQL(t)
	db := s.db
	// Generate second-resolution TIMESTAMPs around the current Shanghai
	// Monday, independent of the host's and the MySQL server's time zones.
	local := time.Now().In(time.FixedZone("CST", 8*3600))
	for local.Weekday() != time.Monday {
		local = local.AddDate(0, 0, -1)
	}
	boundary := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	day := boundary.Format(time.DateOnly)
	at := boundary.Unix()
	seedConnect(t, db, at)
	open := post{"11", "Open", at}
	closed := post{"12", "Closed", at}
	other := post{"21", "Public", at}
	previous := post{"16", "Last week", at - 1}
	direct := notification{open, "comment_question", true}
	like := notification{closed, "up_voted_question", false}
	accepted := notification{other, "accept_answer", true}
	reply := notification{other, "reply_to_you", true}
	ownAnswer := answer{closed, "102", false}
	oldAnswer := answer{previous, "111", true}

	t.Run("live_account_role_and_exact_subject", func(t *testing.T) {
		for _, who := range []Identity{{"1", true}, {"2", false}, {"6", false}, {"7", false}, {"9007199254740992", true}, {"9007199254740993", false}} {
			got, err := s.Identity(t.Context(), who.Subject)
			mysqlOK(t, err)
			if got != who {
				t.Fatalf("identity got %+v want %+v", got, who)
			}
		}
		expectMySQL(t, s, "1", "admin_role", 1, Identity{"1", true})
		for _, member := range []string{"2", "6", "7", "9007199254740993"} {
			if v, err := s.Read(t.Context(), Query{member, "admin_role", 1}); v != nil || !errors.Is(err, ErrInactive) {
				t.Fatal("non-admin role projection")
			}
		}
		expectMySQL(t, s, "9007199254740993", "profile", 1, profile{member{"upper", "Upper"}, 0})
		seed(t, db, `UPDATE user_role_rel SET role_id=1 WHERE user_id=1`)
		got, err := s.Identity(t.Context(), "1")
		mysqlOK(t, err)
		if v, e := s.Read(t.Context(), Query{"1", "admin_role", 1}); v != nil || !errors.Is(e, ErrInactive) {
			t.Fatal("demotion not enforced")
		}
		if got.Admin {
			t.Fatal("demoted user retained admin")
		}
		expectMySQL(t, s, "6", "active", 1, map[string]bool{"active": true})
		seed(t, db, "UPDATE `user` SET status=9 WHERE id=6")
		for _, who := range []string{"3", "4", "5", "6", "999"} {
			if id, err := s.Identity(t.Context(), who); !errors.Is(err, ErrInactive) || id != (Identity{}) {
				t.Fatal("inactive or missing identity accepted")
			}
			for _, view := range []string{"active", "profile", "posts", "answers", "bookmarks", "following", "notifications", "growth", "week", "events"} {
				if v, err := s.Read(t.Context(), Query{who, view, 1}); !errors.Is(err, ErrInactive) || v != nil {
					t.Fatalf("unavailable user reached %s", view)
				}
			}
		}
		seed(t, db, "UPDATE `user` SET status=1 WHERE id=6")
	})
	t.Run("personal_ownership_and_visibility", func(t *testing.T) {
		expectMySQL(t, s, "1", "profile", 1, profile{member{"alice", "Alice"}, 7})
		expectMySQL(t, s, "1", "posts", 1, page[post]{1, []post{closed, open, previous}, false})
		expectMySQL(t, s, "2", "posts", 1, page[post]{1, []post{other}, false})
		expectMySQL(t, s, "1", "answers", 1, page[answer]{1, []answer{ownAnswer, {other, "101", true}, oldAnswer}, false})
		expectMySQL(t, s, "2", "answers", 1, page[answer]{1, []answer{{open, "201", false}}, false})
		expectMySQL(t, s, "1", "bookmarks", 1, page[post]{1, []post{other, closed}, false})
		expectMySQL(t, s, "2", "bookmarks", 1, page[post]{1, []post{open}, false})
		expectMySQL(t, s, "1", "following", 1, page[member]{1, []member{{"bob", "Bob"}}, false})
		expectMySQL(t, s, "2", "following", 1, page[member]{1, []member{{"alice", "Alice"}}, false})
		threshold := int64(1750)
		expectMySQL(t, s, "1", "growth", 1, experience{600, 2, "活跃成员", &threshold})
		expectMySQL(t, s, "2", "growth", 1, experience{90000, 8, "社区同行者", nil})
		threshold = 150
		expectMySQL(t, s, "7", "growth", 1, experience{0, 0, "新朋友", &threshold})
		var n int
		mysqlOK(t, db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM metar_exp_account WHERE user_id=7`).Scan(&n))
		if n != 0 {
			t.Fatal("read created a growth account")
		}
	})
	t.Run("registered_events_only", func(t *testing.T) {
		// Supply only the event columns needed by the projection. No event
		// tables, roster or installer are needed, even for this MySQL test.
		const fixtureSQL = `WITH metar_event(id,title,starts_at,ends_at,status) AS (
            SELECT 1,'Closed',10,20,'published'
            UNION ALL SELECT 2,'Now',20,30,'published'
            UNION ALL SELECT 3,'Cancelled',20,30,'cancelled'
            UNION ALL SELECT 4,'Later',30,40,'published'
            UNION ALL SELECT 5,'Withdrawn',40,50,'published'
            UNION ALL SELECT 6,'Other',50,60,'published'
            UNION ALL SELECT 7,'Draft',60,70,'draft'
            UNION ALL SELECT 8,'Unknown',70,80,'PUBLISHED'
        ), metar_event_member(event_id,user_id,joined) AS (
            SELECT 1,1,1 UNION ALL SELECT 2,1,1 UNION ALL SELECT 3,1,1 UNION ALL SELECT 4,1,1
            UNION ALL SELECT 5,1,0 UNION ALL SELECT 5,2,1 UNION ALL SELECT 6,2,1
            UNION ALL SELECT 7,1,1 UNION ALL SELECT 8,1,1 UNION ALL SELECT 9,1,1
        ) `
		tx, err := db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
		mysqlOK(t, err)
		defer tx.Rollback()
		for _, tc := range []struct {
			id   int64
			want []event
		}{
			{1, []event{{"Later", 30, 40, "upcoming"}, {"Cancelled", 20, 30, "cancelled"}, {"Now", 20, 30, "ongoing"}, {"Closed", 10, 20, "ended"}}},
			{2, []event{{"Other", 50, 60, "upcoming"}, {"Withdrawn", 40, 50, "upcoming"}}},
			{7, []event{}},
		} {
			got, err := list(t.Context(), tx, tc.id, 1, fixtureSQL+eventsSQL, scanEvent(20))
			mysqlOK(t, err)
			if got.More || got.Items == nil || !slices.Equal(got.Items, tc.want) {
				t.Fatalf("unexpected registrations for %d: %+v", tc.id, got)
			}
		}
	})
	t.Run("inbox_filters_live_targets_without_marking_read", func(t *testing.T) {
		for range 2 {
			expectMySQL(t, s, "1", "notifications", 1, page[notification]{1, []notification{direct, reply, accepted, like}, false})
		}
		expectMySQL(t, s, "2", "notifications", 1, page[notification]{1, []notification{{other, "up_voted_question", true}}, false})
		var n int
		mysqlOK(t, db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM notification WHERE id IN(2,3,4) AND is_read=1`).Scan(&n))
		if n != 3 {
			t.Fatal("inbox read changed the unread state")
		}
	})
	t.Run("shanghai_week_includes_only_visible_publications", func(t *testing.T) {
		expectMySQL(t, s, "1", "week", 1, week{day, 2, 2, 1})
		expectMySQL(t, s, "2", "week", 1, week{day, 1, 1, 0})
		expectMySQL(t, s, "7", "week", 1, week{day, 0, 0, 0})
		weekAt(t, db, boundary.Add(-time.Second), week{boundary.AddDate(0, 0, -7).Format(time.DateOnly), 1, 1, 1})
		weekAt(t, db, boundary, week{day, 2, 2, 1})
	})
	t.Run("filtered_before_stable_pagination", func(t *testing.T) {
		// The newest row is hidden. All publication times tie so the ID must
		// be the secondary ordering key for both the first and second pages.
		for n := 701; n <= 722; n++ {
			seed(t, db, "INSERT INTO question(id,user_id,title,status,`show`,accepted_answer_id,created_at) VALUES(?,7,'Page',1,?,0,FROM_UNIXTIME(?))", n, n != 722, at)
			seed(t, db, `INSERT INTO collection(id,user_id,object_id,updated_at) VALUES(?,7,?,FROM_UNIXTIME(?))`, n, n, at)
			insertNotice(t, db, n, 7, n, "question", "up_voted_question", at)
		}
		for num := 1; num <= 3; num++ {
			posts := []post{}
			notices := []notification{}
			for n := 721 - (num-1)*20; n >= 701 && n > 721-num*20; n-- {
				item := post{strconv.Itoa(n), "Page", at}
				posts = append(posts, item)
				notices = append(notices, notification{item, "up_voted_question", true})
			}
			for _, view := range []string{"posts", "bookmarks"} {
				expectMySQL(t, s, "7", view, num, page[post]{num, posts, num == 1})
			}
			expectMySQL(t, s, "7", "notifications", num, page[notification]{num, notices, num == 1})
		}
	})
	t.Run("live_parent_and_author_changes", func(t *testing.T) {
		// A comment on a removed answer must vanish even if the question
		// remains visible. A restored item uses the live title, not its snapshot.
		seed(t, db, `UPDATE answer SET status=10 WHERE id=101`)
		expectMySQL(t, s, "1", "notifications", 1, page[notification]{1, []notification{direct, like}, false})
		expectMySQL(t, s, "1", "week", 1, week{day, 2, 1, 0})
		seed(t, db, `UPDATE answer SET status=1 WHERE id=101`)
		seed(t, db, `UPDATE question SET title='Renamed' WHERE id=21`)
		renamed := post{"21", "Renamed", at}
		expectMySQL(t, s, "1", "notifications", 1, page[notification]{1, []notification{direct, {renamed, "reply_to_you", true}, {renamed, "accept_answer", true}, like}, false})
		expectMySQL(t, s, "1", "bookmarks", 1, page[post]{1, []post{renamed, closed}, false})
		for _, change := range []string{
			"UPDATE question SET `show`=0 WHERE id=21",
			"UPDATE question SET `show`=1,status=10 WHERE id=21",
			"UPDATE question SET status=11 WHERE id=21",
		} {
			seed(t, db, change)
			expectMySQL(t, s, "1", "answers", 1, page[answer]{1, []answer{ownAnswer, oldAnswer}, false})
			expectMySQL(t, s, "1", "bookmarks", 1, page[post]{1, []post{closed}, false})
			expectMySQL(t, s, "1", "notifications", 1, page[notification]{1, []notification{direct, like}, false})
			expectMySQL(t, s, "1", "week", 1, week{day, 2, 1, 0})
			expectMySQL(t, s, "2", "week", 1, week{day, 0, 1, 0})
		}
		seed(t, db, `UPDATE question SET status=1 WHERE id=21`)
		seed(t, db, "UPDATE `user` SET mail_status=2 WHERE id=2")
		expectMySQL(t, s, "1", "following", 1, page[member]{1, []member{}, false})
		expectMySQL(t, s, "1", "answers", 1, page[answer]{1, []answer{ownAnswer, oldAnswer}, false})
		expectMySQL(t, s, "1", "bookmarks", 1, page[post]{1, []post{closed}, false})
		expectMySQL(t, s, "1", "notifications", 1, page[notification]{1, []notification{like}, false})
		expectMySQL(t, s, "1", "week", 1, week{day, 2, 1, 0})
		var views int
		mysqlOK(t, db.QueryRowContext(t.Context(), `SELECT SUM(view_count) FROM question`).Scan(&views))
		if views != 0 {
			t.Fatal("projection increased page views")
		}
	})
}
