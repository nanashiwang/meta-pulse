package spotlight

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/marketplace"
)

// No production configuration, no table drops. The runner owns this fresh instance.
func TestSpotlightMySQL(t *testing.T) {
	dsn := os.Getenv("SPOTLIGHT_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("requires a fresh, loopback spotlight test database")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.Net != "tcp" || !strings.HasPrefix(cfg.DBName, "metar_spotlight_test_") {
		t.Fatal("isolated database required")
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host != "127.0.0.1" || cfg.MultiStatements {
		t.Fatal("loopback only")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal("test database unavailable")
	}
	defer db.Close()
	var count int
	if err = db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()`).Scan(&count); err != nil || count != 0 {
		t.Fatal("test database must be empty")
	}
	ctx := context.Background()
	s := New(db)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.Exec(query, args...); must(err) }
	exec("CREATE TABLE `user` (id BIGINT PRIMARY KEY,username VARCHAR(50) UNIQUE,status INT,mail_status INT,display_name VARCHAR(50) DEFAULT '',avatar VARCHAR(255) DEFAULT '') ENGINE=InnoDB")
	exec("INSERT INTO `user`(id,username,status,mail_status) VALUES(1,'amy',1,1),(2,'bob',1,1),(3,'poster',1,1),(4,'inactive',1,2),(5,'blocked',9,1)")
	exec("CREATE TABLE question (id BIGINT PRIMARY KEY,user_id BIGINT,title VARCHAR(200),status INT,`show` INT,answer_count INT DEFAULT 0,view_count INT DEFAULT 0) ENGINE=InnoDB")
	must(s.Ensure(ctx))
	must(s.Ensure(ctx))
	expect := func(name string, want ...string) {
		t.Helper()
		p, e := s.Profile(ctx, name)
		must(e)
		got := []string{}
		for _, v := range p.Items {
			got = append(got, v.ID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: expected %v, got %v", name, want, got)
		}
		raw, e := json.Marshal(p)
		must(e)
		for _, field := range []string{"demo_url", "entry_json", "selection", "version", "\"ids\"", "unapproved", "private", "https://"} {
			if strings.Contains(string(raw), field) {
				t.Fatalf("public response leaked %s", field)
			}
		}
	}
	expect("amy")
	expect("unknown")
	page, err := s.Games(ctx, "1", 1)
	must(err)
	if len(page.Items) != 0 {
		t.Fatal("missing market must be empty")
	}
	if _, err = s.Save(ctx, "1", "spotlight-absent", Command{IDs: []string{"1"}}); !errors.Is(err, ErrUnavailable) {
		t.Fatal("absent catalog accepted selection", err)
	}
	for _, actor := range []string{"4", "5", "6", "01"} {
		if _, err = s.Studio(ctx, actor); !errors.Is(err, ErrForbidden) {
			t.Fatal("invalid account read", err)
		}
		if _, err = s.Save(ctx, actor, "spotlight-inactive", Command{IDs: []string{}}); !errors.Is(err, ErrForbidden) {
			t.Fatal("inactive account write", err)
		}
	}
	// Only this test fixture provisions the market, never the spotlight store.
	must(marketplace.New(db).Ensure(ctx))
	add := func(id int, e marketplace.Entry) {
		t.Helper()
		raw, err := json.Marshal(e)
		must(err)
		exec("INSERT INTO question(id,user_id,title,status,`show`) VALUES(?,3,?,1,1)", 100+id, fmt.Sprint("Title ", id))
		exec(`INSERT INTO metar_market_item(id,question_id,author_id,status,entry_json,live_json,review_note,created_at,updated_at,published_at) VALUES(?,?,3,'published','{"title":"unapproved"}',?,'private',1,1,1)`, id, id+100, string(raw))
	}
	add(1, marketplace.Entry{Kind: "project", DisplayMode: "play", DemoURL: marketplace.TokenFarmURL})
	add(2, marketplace.Entry{Kind: "project", DisplayMode: "play", DemoURL: "https://duobao.xiaolihh.top/"})
	normal := marketplace.Entry{Kind: "project", WorkType: "game", DemoURL: "https://games.example.org/", CoverURL: "/uploads/post/abc.webp"}
	add(3, normal)
	add(4, marketplace.Entry{Kind: "project", WorkType: "tool", DisplayMode: "play", DemoURL: normal.DemoURL})
	add(5, marketplace.Entry{Kind: "idea", DisplayMode: "play", DemoURL: normal.DemoURL})
	add(6, marketplace.Entry{Kind: "project", WorkType: "game"})
	add(7, normal)
	exec("UPDATE metar_market_item SET status='pending_review',live_json=NULL WHERE id=7")
	for _, bad := range []string{"4", "5", "6", "7", "99"} {
		_, err = s.Save(ctx, "1", "spotlight-invalid-"+bad, Command{IDs: []string{"3", bad}})
		if !errors.Is(err, ErrUnavailable) {
			t.Fatal("non-game accepted", bad, err)
		}
	}
	expect("amy")
	page, err = s.Games(ctx, "1", 1)
	must(err)
	if len(page.Items) != 3 || page.Next != 0 {
		t.Fatal("wrong picker", page)
	}
	first := Command{IDs: []string{"2", "3", "1"}}
	const key = "spotlight-request-A"
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := s.Save(ctx, "1", key, first)
			if e != nil || !v.OK || v.Version != 1 {
				t.Errorf("concurrent replay %v %v", v, e)
			}
		}()
	}
	wg.Wait()
	expect("amy", "2", "3", "1")
	expect("bob")
	_, err = s.Save(ctx, "2", key, Command{IDs: []string{"3"}})
	must(err)
	expect("bob", "3")
	_, err = s.Save(ctx, "1", key, Command{IDs: []string{"1"}})
	if !errors.Is(err, ErrConflict) {
		t.Fatal("same key changed selection")
	}
	_, err = s.Save(ctx, "1", "spotlight-request-B", Command{IDs: []string{"1", "2", "3"}, Version: 1})
	must(err)
	_, err = s.Save(ctx, "1", "spotlight-request-C", Command{IDs: []string{}, Version: 1})
	if !errors.Is(err, ErrConflict) {
		t.Fatal("stale version succeeded")
	}
	replay, err := s.Save(ctx, "1", key, first)
	must(err)
	if replay.Version != 1 {
		t.Fatal("did not replay original receipt")
	}
	expect("amy", "1", "2", "3")
	for _, change := range []struct{ hide, restore string }{
		{"UPDATE question SET `show`=0 WHERE id=102", "UPDATE question SET `show`=1 WHERE id=102"},
		{"UPDATE question SET status=11 WHERE id=102", "UPDATE question SET status=1 WHERE id=102"},
		{"UPDATE question SET user_id=2 WHERE id=102", "UPDATE question SET user_id=3 WHERE id=102"},
		{"UPDATE metar_market_item SET status='archived' WHERE id=2", "UPDATE metar_market_item SET status='published' WHERE id=2"},
		{"UPDATE metar_market_item SET demo_status='unavailable' WHERE id=2", "UPDATE metar_market_item SET demo_status='available' WHERE id=2"},
		{`UPDATE metar_market_item SET live_json=JSON_SET(live_json,'$.work_type','tool') WHERE id=2`, `UPDATE metar_market_item SET live_json=JSON_REMOVE(live_json,'$.work_type') WHERE id=2`},
	} {
		exec(change.hide)
		expect("amy", "1", "3")
		_, err = s.Save(ctx, "1", "spotlight-invalid-B", Command{IDs: []string{"2"}, Version: 2})
		if !errors.Is(err, ErrUnavailable) {
			t.Fatal("ineligible card saved", err)
		}
		own, e := s.Studio(ctx, "1")
		must(e)
		if len(own.Items) != 2 || len(own.IDs) != 3 || own.Version != 2 {
			t.Fatal("unavailable item not removable")
		}
		exec(change.restore)
		expect("amy", "1", "2", "3")
	}
	exec("UPDATE metar_market_item SET status='pending_review' WHERE id=3")
	expect("amy", "1", "2", "3")
	exec("UPDATE `user` SET status=9 WHERE id=3")
	expect("amy")
	exec("UPDATE `user` SET status=1 WHERE id=3")
	exec("UPDATE `user` SET mail_status=2 WHERE id=1")
	expect("amy")
	_, err = s.Save(ctx, "1", key, first)
	if !errors.Is(err, ErrForbidden) {
		t.Fatal("inactive replay")
	}
	exec("UPDATE `user` SET mail_status=1 WHERE id=1")
	exec("UPDATE question SET status=10 WHERE id=102")
	_, err = s.Save(ctx, "1", "spotlight-remove-2", Command{IDs: []string{"3", "1"}, Version: 2})
	must(err)
	exec("UPDATE question SET status=1 WHERE id=102")
	expect("amy", "3", "1")
	_, err = s.Save(ctx, "1", "spotlight-clear-all", Command{IDs: []string{}, Version: 3})
	must(err)
	expect("amy")
	for id := 8; id <= 32; id++ {
		add(id, normal)
	}
	page, err = s.Games(ctx, "2", 1)
	must(err)
	if len(page.Items) != 24 || page.Next != 2 {
		t.Fatal("picker pagination")
	}
	page, err = s.Games(ctx, "2", 2)
	must(err)
	if len(page.Items) != 4 || page.Next != 0 {
		t.Fatal("picker tail")
	}
	exec("RENAME TABLE metar_market_item TO offline_catalog")
	expect("bob")
	_, err = s.Save(ctx, "2", "spotlight-emergency", Command{IDs: []string{}, Version: 1})
	must(err)
	exec("RENAME TABLE offline_catalog TO metar_market_item")
	expect("bob")
}
