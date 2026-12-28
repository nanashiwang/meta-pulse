package mobilepush

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/chat"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Never default to a forum DSN. An empty disposable loopback database, even
// when the production plugin is configured on the same host, is mandatory.
func fixture(t *testing.T) *store {
	t.Helper()
	dsn := os.Getenv("MOBILE_PUSH_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a fresh local metar_mobile_push_test schema")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.Net != "tcp" || cfg.DBName != "metar_mobile_push_test" {
		t.Fatal("expected dedicated mobile push schema")
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host != "127.0.0.1" {
		t.Fatal("expected loopback fixture")
	}
	db, err := pool(dsn)
	if err != nil {
		t.Fatal("fixture connection invalid")
	}
	t.Cleanup(func() { db.Close() })
	var tables int
	must(t, db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()`).Scan(&tables))
	if tables != 0 {
		t.Fatal("expected empty local fixture")
	}
	for _, q := range []string{
		`CREATE TABLE user (id BIGINT PRIMARY KEY,status INT,mail_status INT,username VARCHAR(40),display_name VARCHAR(40),avatar TEXT)`,
		`INSERT INTO user (id,status,mail_status) VALUES (1,1,1),(2,1,1),(3,1,1),(4,2,1),(5,1,2)`,
		`CREATE TABLE notification (id BIGINT AUTO_INCREMENT PRIMARY KEY, user_id BIGINT NOT NULL, type INT DEFAULT 1,
           status INT DEFAULT 1, is_read INT DEFAULT 1, created_at TIMESTAMP NOT NULL, content TEXT, INDEX (user_id))`,
	} {
		_, err = db.Exec(q)
		must(t, err)
	}
	key := make([]byte, 32)
	_, err = rand.Read(key)
	must(t, err)
	s, err := newStore(db, key)
	must(t, err)
	must(t, s.ensure(t.Context()))
	must(t, s.ensure(t.Context()))
	return s
}

func TestMobilePushMySQL(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	clock := time.Date(2026, 12, 28, 3, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	svc := &Service{}
	svc.store.Store(s)
	svc.ready.Store(true)
	run := func(query string, args ...any) { t.Helper(); _, err := s.db.Exec(query, args...); must(t, err) }
	count := func(query string) int { t.Helper(); var n int; must(t, s.db.QueryRow(query).Scan(&n)); return n }
	const reply = `{"notification_action":"notification.action.reply_to_you","object_info":{"title":"fixture text not for push"}}`
	insertInbox := func(content any) {
		t.Helper()
		run(`INSERT INTO notification(user_id,created_at,content) VALUES(2,FROM_UNIXTIME(?),?)`, clock.Unix(), content)
	}
	notice := func() { insertInbox(reply) }
	apply := func(actor, key string, c Command) {
		t.Helper()
		result, err := svc.Apply(ctx, actor, key, c)
		must(t, err)
		if result != (c.Op == "register") {
			t.Fatal("bad receipt")
		}
	}
	batch := func(want int) []delivery {
		t.Helper()
		var sent []delivery
		_, err := s.batch(ctx, func(_ context.Context, d delivery) outcome { sent = append(sent, d); return outcome{} })
		must(t, err)
		if len(sent) != want {
			t.Fatalf("got %d sends, want %d", len(sent), want)
		}
		return sent
	}
	c := Command{Op: "register", Installation: "test_installation_01", Platform: "android", Token: "synthetic-device-token:01", QuietStart: -1, QuietEnd: -1, Chat: true, Notifications: true}
	remove := Command{Op: "remove", Installation: c.Installation, QuietStart: -1, QuietEnd: -1}
	notice() // predates consent and the first chat request
	for _, actor := range []string{"0", "02", "4", "5", "7"} {
		if _, err := svc.Apply(ctx, actor, "actor-checked", c); !errors.Is(err, ErrAccount) {
			t.Fatal("inactive or invalid actor")
		}
	}
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		go func() { _, err := svc.Apply(ctx, "2", "first-register", c); errs <- err }()
	}
	for i := 0; i < 100; i++ {
		must(t, <-errs)
	}
	if count(`SELECT COUNT(*) FROM metar_mobile_push_request`) != 1 || count(`SELECT COUNT(*) FROM metar_mobile_push_device`) != 1 {
		t.Fatal("duplicate registrations")
	}
	batch(0)
	var ciphertext []byte
	must(t, s.db.QueryRow(`SELECT token_box FROM metar_mobile_push_device`).Scan(&ciphertext))
	if bytes.Contains(ciphertext, []byte(c.Token)) {
		t.Fatal("unencrypted registration")
	}
	if _, err := s.box.Open(nil, nil, ciphertext, tokenAAD(3, c.Platform, digest([]byte(c.Installation)))); err == nil {
		t.Fatal("ciphertext transferable to another user")
	}
	other := c
	other.Token += "-new"
	if _, err := svc.Apply(ctx, "2", "first-register", other); !errors.Is(err, ErrConflict) {
		t.Fatal("mismatched replay allowed")
	}
	if _, err := svc.Apply(ctx, "3", "other-account", other); !errors.Is(err, ErrConflict) {
		t.Fatal("installation takeover")
	}
	other = c
	other.Installation += "-new"
	if _, err := svc.Apply(ctx, "3", "other-account", other); !errors.Is(err, ErrConflict) {
		t.Fatal("token takeover")
	}
	apply("3", "remove-other", remove)
	if count(`SELECT COUNT(*) FROM metar_mobile_push_device`) != 1 {
		t.Fatal("cross-account removal")
	}
	// Native read/deleted/achievement rows and another user's inbox never qualify.
	for _, row := range []string{"2,2,1,1", "2,1,10,1", "2,1,1,2", "3,1,1,1"} {
		run(`INSERT INTO notification(user_id,type,status,is_read,created_at,content) VALUES(`+row+`,FROM_UNIXTIME(?),?)`, clock.Unix(), reply)
	}
	batch(0)
	notice()
	notice()
	items, err := s.pending(ctx, inboxSource)
	must(t, err)
	if len(items) != 1 || items[0].seq != 7 || items[0].room != 0 {
		t.Fatal("native inbox coalescing")
	}
	run("UPDATE user SET status=2 WHERE id=2")
	if _, err = svc.Enabled(ctx, "2"); !errors.Is(err, ErrAccount) {
		t.Fatal("stale session")
	}
	if _, err = svc.Apply(ctx, "2", "first-register", c); !errors.Is(err, ErrAccount) {
		t.Fatal("blocked replay")
	}
	if d, err := s.claim(ctx, inboxSource, items[0]); err != nil || d != nil {
		t.Fatal("stale account push")
	}
	run("UPDATE user SET status=1 WHERE id=2")
	var delivered atomic.Int32
	for i := 0; i < 12; i++ {
		go func() {
			d, err := s.claim(ctx, inboxSource, items[0])
			if d != nil {
				delivered.Add(1)
			}
			errs <- err
		}()
	}
	for i := 0; i < 12; i++ {
		must(t, <-errs)
	}
	if delivered.Load() != 1 {
		t.Fatal("duplicate claim")
	}
	batch(0)
	if count(`SELECT is_read FROM notification WHERE id=7`) != 1 {
		t.Fatal("mutated Answer read state")
	}

	// Eligibility uses only the stored top-level action. Mixed batches must
	// still select the actionable item when the newest inbox row is a vote.
	const vote = `{"notification_action":"notification.action.up_voted_answer"}`
	// Acceptance also has a separate achievement path, not a second push.
	run(`INSERT INTO notification(user_id,type,created_at,content) VALUES(2,2,FROM_UNIXTIME(?),?)`, clock.Unix(), `{"notification_action":"notification.action.accept_answer"}`)
	batch(0)
	for _, action := range []string{"reply_to_you", "comment_question", "comment_answer", "mention_you", "answer_the_question", "accept_answer"} {
		insertInbox(`{"object_info":{"title":"fixture"}, "notification_action" : "notification.action.` + action + `"}`)
		expected := count(`SELECT MAX(id) FROM notification`)
		insertInbox(vote)
		if got := batch(1)[0]; got.room != 0 || got.seq != int64(expected) {
			t.Fatalf("wrong inbox hint for %s", action)
		}
		batch(0)
	}
	for _, action := range []string{"up_voted_question", "up_voted_comment", "down_voted_answer", "down_voted_question", "update_question", "update_answer", "invited_you_to_answer", "earned_badge", "future_action", "REPLY_TO_YOU", "mention_you "} {
		insertInbox(`{"notification_action":"notification.action.` + action + `"}`)
	}
	for _, content := range []any{
		nil, "", `legacy non-JSON`, `{"notification_action":"notification.action.reply_to_you"`,
		`null`, `{}`, `{"notification_action":null}`, `{"notification_action":1}`,
		`{"notification_action":["notification.action.mention_you"]}`,
		`{"object_info":{"notification_action":"notification.action.accept_answer"}}`,
		`{"notification_kind":"notification.action.comment_answer"}`,
		`{"notification_action":"notification.action.up_voted_answer","title":"notification.action.reply_to_you"}`,
	} {
		insertInbox(content)
	}
	batch(0)
	notice()
	items, err = s.pending(ctx, inboxSource)
	must(t, err)
	if len(items) != 1 {
		t.Fatal("malformed inbox row blocked a valid alert")
	}
	run(`UPDATE notification SET content=? WHERE id=?`, vote, items[0].seq)
	if d, err := s.claim(ctx, inboxSource, items[0]); err != nil || d != nil {
		t.Fatal("action was not rechecked at claim")
	}
	batch(0)

	chats := chat.New(s.db)
	chats.Now = s.now
	must(t, chats.Ensure(ctx))
	serial := 0
	execute := func(actor string, cmd chat.Command) chat.Result {
		t.Helper()
		serial++
		r, err := chats.Execute(ctx, actor, fmt.Sprintf("chat-test-%d", serial), cmd)
		must(t, err)
		return r
	}
	message := func(actor, room string) {
		t.Helper()
		execute(actor, chat.Command{Op: "send", RoomID: room, Body: "unpublished fixture"})
	}
	room := execute("1", chat.Command{Op: "direct", Target: "2"}).RoomID
	message("1", chat.LobbyID)
	message("2", room)
	batch(0)
	message("1", room)
	items, err = s.pending(ctx, chatSource)
	must(t, err)
	if len(items) != 1 || strconv.FormatInt(items[0].room, 10) != room {
		t.Fatal("missing private tail")
	}
	execute("2", chat.Command{Op: "read", RoomID: room, Seq: 2})
	if d, err := s.claim(ctx, chatSource, items[0]); err != nil || d != nil {
		t.Fatal("chat read during queue")
	}
	message("1", room)
	execute("1", chat.Command{Op: "recall", RoomID: room, Seq: 3})
	batch(0)
	message("1", room)
	run("INSERT INTO metar_chat_block(user_id,target_id) VALUES(1,2)")
	batch(0)
	run("DELETE FROM metar_chat_block WHERE user_id=1")
	run("INSERT INTO metar_chat_block(user_id,target_id) VALUES(2,1)")
	batch(0)
	run("DELETE FROM metar_chat_block WHERE user_id=2")
	group := execute("1", chat.Command{Op: "group", Title: "fixture", Members: []string{"2"}}).RoomID
	message("1", group)
	got := batch(1)[0]
	if got.seq != 4 || strconv.FormatInt(got.room, 10) != room || got.token != c.Token {
		t.Fatal("wrong chat target")
	}
	execute("2", chat.Command{Op: "accept", RoomID: group})
	batch(0)
	message("1", group)
	batch(1)
	message("1", group)
	execute("1", chat.Command{Op: "remove", RoomID: group, Target: "2"})
	batch(0)

	// Rotate without replaying a tail. A late invalid-token result for the old
	// credential must not be able to delete its replacement.
	rotated := c
	rotated.Token += "-rotated"
	apply("2", "rotate-token", rotated)
	must(t, s.finish(ctx, &got, outcome{invalidToken: true}))
	batch(0)
	message("1", room)
	notice()
	for _, d := range batch(2) {
		if d.token != rotated.Token {
			t.Fatal("stale registration")
		}
	}
	prefs := rotated
	prefs.Chat = false
	apply("2", "disable-chat", prefs)
	message("1", room)
	notice()
	if d := batch(1)[0]; d.room != 0 {
		t.Fatal("disabled chat")
	}
	prefs.Chat = true
	prefs.Notifications = false
	apply("2", "disable-inbox", prefs)
	notice()
	batch(0)
	message("1", room)
	if d := batch(1)[0]; d.room == 0 {
		t.Fatal("disabled inbox")
	}
	prefs.Notifications = true
	prefs.QuietStart = 22
	prefs.QuietEnd = 8
	apply("2", "enable-quiet", prefs)
	batch(0)
	clock = time.Date(2026, 12, 28, 23, 59, 0, 0, time.UTC) // 07:59 in China
	message("1", room)
	notice()
	batch(0)
	notice()
	clock = clock.Add(time.Minute)
	batch(0) // delayed from quiet time
	notice()
	batch(1)
	notice()
	clock = clock.Add(maxAge + time.Second)
	batch(0)
	notice()
	_, err = s.batch(ctx, func(context.Context, delivery) outcome { return outcome{retryAfter: time.Minute, unavailable: true} })
	if !errors.Is(err, errUnavailable) {
		t.Fatal("outage not isolated")
	}
	batch(0)
	clock = clock.Add(time.Minute)
	if d := batch(1)[0]; d.attempt != 2 {
		t.Fatal("retry not fenced")
	}
	batch(0)
	svc.ready.Store(false)
	apply("2", "logout-while-offline", remove)
	apply("2", "first-register", c) // old receipt cannot resurrect the token
	if count(`SELECT COUNT(*) FROM metar_mobile_push_device`) != 0 || count(`SELECT COUNT(*) FROM metar_mobile_push_stream`) != 0 {
		t.Fatal("incomplete logout")
	}
	svc.ready.Store(true)
	apply("2", "again-opt-in", c)
	batch(0)
	notice()
	_, err = s.batch(ctx, func(context.Context, delivery) outcome { return outcome{invalidToken: true} })
	must(t, err)
	if count(`SELECT COUNT(*) FROM metar_mobile_push_device`) != 0 {
		t.Fatal("invalid token retained")
	}
	apply("2", "again-opt-in-2", c)
	clock = clock.Add(deviceLifetime)
	notice()
	batch(0)
	if count(`SELECT COUNT(*) FROM metar_mobile_push_device`) != 0 {
		t.Fatal("expired registration retained")
	}

	// The unsigned device table and signed Answer IDs must not lose the low
	// bit on adjacent IDs (including the remove path).
	run("INSERT INTO user(id,status,mail_status) VALUES (9007199254740992,1,1),(9007199254740993,1,1)")
	apply("9007199254740992", "large-register", c)
	apply("9007199254740993", "large-revoke", remove)
	if count(`SELECT COUNT(*) FROM metar_mobile_push_device`) != 1 {
		t.Fatal("ownership rounded across adjacent IDs")
	}
	apply("9007199254740992", "large-revoke", remove)

	// Multi-device consent, isolated corruption and bounded actor capacity.
	// No enrollment can silently evict a different installation.
	for i := 0; i < 8; i++ {
		device := c
		device.Installation += strconv.Itoa(i)
		device.Token += strconv.Itoa(i)
		apply("2", fmt.Sprintf("many-device-%d", i), device)
	}
	if _, err = svc.Apply(ctx, "2", "full-capacity", c); !errors.Is(err, ErrLimit) {
		t.Fatal("device cap not enforced")
	}
	run(`UPDATE metar_mobile_push_device SET token_box='corrupted' WHERE user_id=2 ORDER BY id LIMIT 1`)
	notice()
	healthy := 0
	_, err = s.batch(ctx, func(_ context.Context, d delivery) outcome { healthy++; return outcome{} })
	if !errors.Is(err, errSealedDevice) || healthy != 7 {
		t.Fatal("damaged device blocked other deliveries")
	}
	batch(0)
	for i := 0; i < 8; i++ {
		unset := remove
		unset.Installation += strconv.Itoa(i)
		apply("2", fmt.Sprintf("many-remove-%d", i), unset)
	}
	for i := 0; i < 20; i++ {
		apply("1", fmt.Sprintf("rate-register-%d", i), c)
	}
	if _, err = svc.Apply(ctx, "1", "rate-overflow", c); !errors.Is(err, ErrLimit) {
		t.Fatal("rate limit not enforced")
	}
	apply("1", "rate-remove", remove)
	clock = clock.Add(time.Minute)

	// Exercise process initialization and rotation without opening any HTTP
	// connection. No service or device credential comes from the environment.
	dir := t.TempDir()
	cfg := config{project: "test-project", accessFile: filepath.Join(dir, "identity"), boxFile: filepath.Join(dir, "at-rest")}
	key := make([]byte, 32)
	_, err = rand.Read(key)
	must(t, err)
	must(t, os.WriteFile(cfg.boxFile, key, 0600))
	svc = new(Service)
	client := fcmClient()
	var access string
	calls := 0
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer "+access {
			t.Fatal("stale service identity")
		}
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})
	if _, err = svc.cycle(ctx, s.db, cfg, client); err == nil {
		t.Fatal("missing service identity accepted")
	}
	svc.store.Load().now = s.now
	svc.ready.Store(true)
	apply("2", "again-opt-in-3", c)
	for i := 0; i < 2; i++ {
		access = fmt.Sprintf("synthetic-identity-%d", i)
		must(t, os.WriteFile(cfg.accessFile, []byte(access), 0600))
		notice()
		_, err = svc.cycle(ctx, s.db, cfg, client)
		must(t, err)
	}
	if calls != 2 {
		t.Fatal("identity rotation skipped")
	}
}
