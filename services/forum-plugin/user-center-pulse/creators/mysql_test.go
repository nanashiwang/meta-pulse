package creators

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/apache/answer/pkg/uid"
	mysql "github.com/go-sql-driver/mysql"
)

// Only an empty, dedicated loopback database. Never drop an existing table.
func isolated(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("CREATORS_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("isolated local MySQL not configured")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || !strings.HasSuffix(cfg.DBName, "_creators_test") || cfg.Net != "tcp" || !strings.HasPrefix(cfg.Addr, "127.0.0.1:") {
		t.Fatal("dedicated loopback _creators_test database required")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal("database unavailable")
	}
	t.Cleanup(func() { db.Close() })
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM information_schema.tables WHERE table_schema=DATABASE()`).Scan(&count); err != nil || count != 0 {
		t.Fatal("database must be empty")
	}
	for _, q := range []string{
		"CREATE TABLE `user`(id BIGINT PRIMARY KEY,username VARCHAR(50) UNIQUE,display_name VARCHAR(40),status INT,mail_status INT,avatar VARCHAR(500),follow_count INT NOT NULL DEFAULT 0)",
		"INSERT INTO `user`(id,username,display_name,status,mail_status,avatar) VALUES(1,'amy','Amy',1,1,'{\"type\":\"custom\",\"custom\":\"/uploads/amy.jpg\",\"gravatar\":\"private\"}'),(2,'bob','Bob',1,1,''),(3,'una','Una',1,2,''),(4,'sue','Sue',9,1,''),(5,'lee','Lee',1,1,'')",
		"CREATE TABLE config(id INT PRIMARY KEY,`key` VARCHAR(40) UNIQUE)", "INSERT INTO config VALUES(72,'user.follow'),(35,'tag.follow'),(32,'question.follow')",
		"CREATE TABLE activity(id BIGINT PRIMARY KEY AUTO_INCREMENT,created_at TIMESTAMP,updated_at TIMESTAMP, cancelled_at TIMESTAMP NULL, user_id BIGINT,object_id BIGINT,original_object_id BIGINT,activity_type INT,cancelled INT,`rank` INT,has_rank INT)",
		`INSERT INTO activity(user_id,object_id,activity_type,cancelled) VALUES(2,5,35,0),(2,5,32,0)`,
		"CREATE TABLE question(id BIGINT PRIMARY KEY,title VARCHAR(200),user_id BIGINT,status INT,`show` INT,created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)",
		"INSERT INTO question(id,title,user_id,status,`show`) VALUES(11,'Visible',1,1,1),(12,'Closed',1,2,1),(13,'Hidden',1,1,0),(14,'Pending',1,11,1),(15,'By Lee',5,1,1),(16,'Suspended',4,1,1),(17,'Deleted',1,10,1)",
		`CREATE TABLE answer(id BIGINT PRIMARY KEY,question_id BIGINT,user_id BIGINT,status INT,created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`,
		`INSERT INTO answer(id,question_id,user_id,status) VALUES(101,15,1,1),(102,15,1,10),(103,13,1,1),(104,16,1,1),(105,15,1,11)`,
		`CREATE TABLE badge(id BIGINT PRIMARY KEY,status INT)`, `CREATE TABLE badge_award(user_id BIGINT,badge_id BIGINT,created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,is_badge_deleted INT DEFAULT 0)`,
		`INSERT INTO badge VALUES(10090000000000001,1),(10090000000000002,1)`, `INSERT INTO badge_award(user_id,badge_id) VALUES(1,10090000000000001),(2,10090000000000002)`,
		`CREATE TABLE metar_exp_account(user_id BIGINT PRIMARY KEY,balance BIGINT)`, `INSERT INTO metar_exp_account VALUES(1,600)`,
		`CREATE TABLE collection_group(id BIGINT PRIMARY KEY AUTO_INCREMENT,user_id BIGINT,name VARCHAR(50),default_group INT,updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`,
		`INSERT INTO collection_group(id,user_id,name,default_group) VALUES(1,2,'default',1),(2,1,'secret',2)`,
		`CREATE TABLE collection(id BIGINT PRIMARY KEY,user_id BIGINT,object_id BIGINT,user_collection_group_id BIGINT,updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`,
		`INSERT INTO collection(id,user_id,object_id,user_collection_group_id) VALUES(9,2,11,1),(10,1,15,2),(11,2,13,1),(12,2,16,1)`,
	} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Start with an already-populated pre-frame table, not a second clean install.
	for _, q := range []string{
		`CREATE TABLE metar_creator_profile(user_id BIGINT PRIMARY KEY,background VARCHAR(16) NOT NULL,signature VARCHAR(160) NOT NULL,cover MEDIUMBLOB NULL,featured JSON NOT NULL,badge_mode VARCHAR(12) NOT NULL,badges JSON NOT NULL,version BIGINT NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		"INSERT INTO `user`(id,username,display_name,status,mail_status,avatar) VALUES(7,'ivy','Ivy',1,1,'/uploads/avatar/ivy.jpg')",
		`INSERT INTO metar_exp_account VALUES(7,1750)`,
		`INSERT INTO metar_creator_profile(user_id,background,signature,featured,badge_mode,badges,version) VALUES(7,'iris','existing','[]','auto','[]',9)`,
	} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s := New(db)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if e := New(db).Ensure(t.Context()); e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	if err = s.Ensure(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestCreatorsMySQL(t *testing.T) {
	s := isolated(t)
	testMilestones(t, s)
	testAvatarFrames(t, s)
	ctx := t.Context()
	counter := 0
	run := func(actor string, c Command, want error) Receipt {
		t.Helper()
		counter++
		v, e := s.Execute(ctx, actor, fmt.Sprintf("creators-command-%d", counter), c)
		if !errors.Is(e, want) || (e == nil) != v.OK {
			t.Fatalf("%s got %+v %v want %v", c.Op, v, e, want)
		}
		return v
	}
	read := func(actor string, q Query) any {
		t.Helper()
		if q.Page == 0 {
			q.Page = 1
		}
		v, e := s.Read(ctx, actor, q)
		if e != nil {
			t.Fatal(q, e)
		}
		return v
	}
	exec := func(q string) {
		t.Helper()
		if _, e := s.db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	assertInt := func(q string, want int) {
		t.Helper()
		var v int
		if e := s.db.QueryRow(q).Scan(&v); e != nil || v != want {
			t.Fatalf("%s: %d %v", q, v, e)
		}
	}
	for _, actor := range []string{"", "3", "4", "999"} {
		if _, e := s.Read(ctx, actor, Query{View: "bookmarks", Page: 1}); !errors.Is(e, ErrForbidden) {
			t.Fatal("unauthorized read", e)
		}
	}
	cmd := Command{Op: "follow", Creator: "amy"}
	run("1", cmd, ErrForbidden)
	run("3", cmd, ErrForbidden)
	run("2", Command{Op: "follow", Creator: "sue"}, ErrMissing)
	if v := read("2", Query{View: "feed"}).(Page[Entry]); len(v.Items) != 0 {
		t.Fatal("unrelated activities", v)
	}
	concurrent(t, s, cmd)
	assertInt("SELECT COUNT(*) FROM metar_creator_request WHERE user_id=2", 8)
	// Reuse a pre-existing, non-default native follow activity without duplicating it.
	exec("INSERT INTO activity(user_id,object_id,original_object_id,activity_type,cancelled) VALUES(5,1,1,72,0)")
	exec("UPDATE `user` SET follow_count=follow_count+1 WHERE id=1")
	run("5", cmd, nil)
	assertInt("SELECT follow_count FROM `user` WHERE id=1", 2)
	run("5", Command{Op: "unfollow", Creator: "amy"}, nil)

	assertInt("SELECT follow_count FROM `user` WHERE id=1", 1)
	assertInt("SELECT COUNT(*) FROM activity WHERE activity_type=72 AND cancelled=0 AND original_object_id=1", 1)
	if v := read("2", Query{View: "state", Creator: "amy"}).(State); v.Self || !v.Following {
		t.Fatal(v)
	}
	if v := read("2", Query{View: "following", Kind: "authors"}).(Page[Member]); len(v.Items) != 1 || v.Items[0].Username != "amy" {
		t.Fatal(v)
	}
	if v := read("2", Query{View: "feed"}).(Page[Entry]); len(v.Items) != 3 || v.Items[0].AnswerID != "101" {
		t.Fatal(v)
	}
	badge := uid.EnShortID("10090000000000001")
	profile := Command{Op: "profile", Background: "#8076ab", Signature: "Hello", BadgeMode: "chosen", Badges: []string{badge}, Posts: []string{"12", "11"}}
	run("1", profile, nil)
	run("1", profile, ErrConflict)
	profile.Version = 1
	profile.Badges = []string{uid.EnShortID("10090000000000002")}
	run("1", profile, ErrForbidden)
	profile.Badges = []string{badge}
	profile.Posts = []string{"15"}
	run("1", profile, ErrForbidden)
	card := read("", Query{View: "profile", Creator: "amy"}).(Profile)
	raw, _ := json.Marshal(card)
	if card.AvatarFrame != "none" || card.FrameAllowed || card.Level != 2 || card.Followers != 1 || len(card.Featured) != 2 || card.Featured[0].ID != "12" || len(card.Badges) != 1 || card.Badges[0] != badge || card.Options != nil || strings.Contains(string(raw), "private") || strings.Contains(string(raw), "secret") {
		t.Fatal(card)
	}
	if v := read("1", Query{View: "studio"}).(Profile); len(v.Options) != 1 {
		t.Fatal(v)
	}
	if v := read("1", Query{View: "posts"}).(Page[Post]); len(v.Items) != 2 {
		t.Fatal(v)
	}
	photo := Command{Op: "profile", Background: "photo", Cover: coverFixture(t, 1024), BadgeMode: "hidden", Version: 1}
	run("1", photo, nil)
	photo.Version++
	photo.Cover = nil
	photo.Signature = "keep image"
	run("1", photo, nil)
	updated := read("", Query{View: "profile", Creator: "amy"}).(Profile)
	if len(updated.Cover) == 0 || bytes.Contains(updated.Cover, []byte("untrusted-trailer")) || updated.Signature != "keep image" || len(updated.Badges) != 0 || updated.Milestones != nil {
		t.Fatal("saved image, signature or hidden badges incorrect")
	}
	if own := read("1", Query{View: "studio"}).(Profile); own.Milestones == nil || own.Milestones.Posts != 2 || len(own.Badges) != 0 {
		t.Fatal("studio must retain milestones even with a hidden public wall")
	}
	profile.Version = updated.Version
	profile.Posts = []string{"12", "11"}
	run("1", profile, nil)
	if v := read("1", Query{View: "studio"}).(Profile); len(v.Cover) != 0 || len(v.Options) != 1 {
		t.Fatal("image not removed or choices hidden")
	}
	create := Command{Op: "create_column", Name: "Series", Posts: []string{"12", "11"}}
	r, e := s.Execute(ctx, "1", "creator-create-column", create)
	if e != nil {
		t.Fatal(e)
	}
	col := r.ID
	if shelf := read("", Query{View: "library"}).(Page[Column]); len(shelf.Items) != 1 || shelf.Items[0].ID != col || shelf.Items[0].Count != 2 || shelf.Items[0].Author.Username != "amy" {
		t.Fatal("missing published column", shelf)
	}
	if shown := read("", Query{View: "profile", Creator: "amy"}).(Profile); shown.Milestones == nil || shown.Milestones.Columns != 1 {
		t.Fatal("public nonempty column not counted")
	}
	if v, e := s.Execute(ctx, "1", "creator-create-column", create); e != nil || v != r {
		t.Fatal(v, e)
	}
	if _, e = s.Execute(ctx, "1", "creator-create-column", cmd); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	edit := Command{Op: "edit_column", Column: col, Version: 1, Name: "Revised", Posts: []string{"13"}}
	run("2", edit, ErrMissing)
	run("1", edit, ErrForbidden)
	if v := read("", Query{View: "column", Column: col}).(Column); len(v.Posts) != 2 || v.Posts[0].ID != "12" || v.Name != "Series" {
		t.Fatal(v)
	}
	edit.Posts = []string{"11", "12"}
	run("1", edit, nil)
	run("1", edit, ErrConflict)
	sub := Command{Op: "subscribe", Column: col}
	run("1", sub, ErrForbidden)
	run("2", sub, nil)
	run("2", sub, nil)
	if v := read("2", Query{View: "feed"}).(Page[Entry]); len(v.Items) != 3 {
		t.Fatal(v)
	}
	if v := read("2", Query{View: "following", Kind: "columns"}).(Page[Column]); len(v.Items) != 1 || v.Items[0].Subscribers != 1 {
		t.Fatal(v)
	}
	if v := read("2", Query{View: "state", Column: col}).(State); !v.Following {
		t.Fatal(v)
	}
	run("2", Command{Op: "unfollow", Creator: "amy"}, nil)
	assertInt("SELECT follow_count FROM `user` WHERE id=1", 0)
	if v := read("2", Query{View: "feed"}).(Page[Entry]); len(v.Items) != 2 {
		t.Fatal(v)
	}
	run("2", Command{Op: "unsubscribe", Column: col}, nil)
	if v := read("2", Query{View: "feed"}).(Page[Entry]); len(v.Items) != 0 {
		t.Fatal(v)
	}
	run("2", sub, nil)
	run("2", cmd, nil)
	assertInt("SELECT COUNT(*) FROM activity WHERE activity_type=72 AND user_id=2", 1)
	library := read("2", Query{View: "bookmarks"}).(Library)
	if len(library.Folders) != 1 || len(library.Items) != 1 || library.Folders[0].Count != 1 {
		t.Fatal(library)
	}
	folder := run("2", Command{Op: "create_folder", Name: "Mine"}, nil).ID
	run("2", Command{Op: "rename_folder", Folder: folder, Name: "Later"}, nil)
	run("2", Command{Op: "delete_folder", Folder: "1"}, ErrForbidden)
	run("2", Command{Op: "delete_folder", Folder: "2"}, ErrMissing)
	run("2", Command{Op: "move", Folder: "2", Bookmark: "9", From: "1"}, ErrMissing)
	run("2", Command{Op: "move", Folder: folder, Bookmark: "10", From: "2"}, ErrConflict)
	move := Command{Op: "move", Folder: folder, Bookmark: "9", From: "1"}
	run("2", move, nil)
	run("2", move, ErrConflict)
	if _, e := s.Read(ctx, "1", Query{View: "bookmarks", Folder: folder, Page: 1}); !errors.Is(e, ErrMissing) {
		t.Fatal("private folder leaked", e)
	}
	if v := read("2", Query{View: "bookmarks", Folder: folder}).(Library); len(v.Items) != 1 || v.Folders[1].Name != "Later" {
		t.Fatal(v)
	}
	run("2", Command{Op: "delete_folder", Folder: folder}, nil)
	assertInt("SELECT user_collection_group_id FROM collection WHERE id=9", 1)
	exec("UPDATE question SET `show`=0 WHERE id=11")
	exec("UPDATE badge_award SET is_badge_deleted=1")
	exec("UPDATE question SET user_id=5 WHERE id=12")
	card = read("", Query{View: "profile", Creator: "amy"}).(Profile)
	if card.Milestones == nil || card.Milestones.Columns != 0 || len(card.Featured) != 0 || len(card.Badges) != 0 || len(card.Columns) != 1 || card.Columns[0].Count != 0 {
		t.Fatal(card)
	}
	if v := read("", Query{View: "activity", Creator: "amy"}).(Page[Entry]); len(v.Items) != 1 || v.Items[0].AnswerID != "101" {
		t.Fatal(v)
	}
	if shelf := read("", Query{View: "library"}).(Page[Column]); len(shelf.Items) != 0 {
		t.Fatal("withdrawn posts should remove their column from discovery")
	}
	if v := read("", Query{View: "column", Column: col}).(Column); len(v.Posts) != 0 {
		t.Fatal(v)
	}
	for i := 0; i < 24; i++ {
		exec(fmt.Sprintf("INSERT INTO question(id,title,user_id,status,`show`) VALUES(%d,'Page',1,1,1)", 300+i))
	}
	if v := read("2", Query{View: "feed"}).(Page[Entry]); len(v.Items) != 20 || !v.More {
		t.Fatal(v)
	}
	if v := read("2", Query{View: "feed", Page: 2}).(Page[Entry]); len(v.Items) != 5 || v.More {
		t.Fatal(v)
	}
	run("1", Command{Op: "delete_column", Column: col, Version: 2}, nil)
	assertInt("SELECT COUNT(*) FROM metar_creator_subscription", 0)
	assertInt("SELECT COUNT(*) FROM metar_creator_post", 0)
	for i := 0; i < 58; i++ {
		run("5", Command{Op: "follow", Creator: "bob"}, nil)
	}
	run("5", Command{Op: "follow", Creator: "bob"}, ErrRate)
	exec("UPDATE `user` SET status=9 WHERE id=1")
	if _, e = s.Read(ctx, "", Query{View: "profile", Creator: "amy", Page: 1}); !errors.Is(e, ErrMissing) {
		t.Fatal(e)
	}
	if v := read("2", Query{View: "feed"}).(Page[Entry]); len(v.Items) != 0 {
		t.Fatal(v)
	}
}
func concurrent(t *testing.T, s *Store, c Command) {
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for i := 0; i < 32; i++ {
		wg.Go(func() {
			if _, e := s.Execute(ctx, "2", fmt.Sprintf("creator-thread-%03d", i%8), c); e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
}

func testAvatarFrames(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	profile := func(mine bool) Profile {
		t.Helper()
		q := Query{View: "profile", Creator: "ivy", Page: 1}
		actor := ""
		if mine {
			q = Query{View: "studio", Page: 1}
			actor = "7"
		}
		v, err := s.Read(ctx, actor, q)
		if err != nil {
			t.Fatal(err)
		}
		return v.(Profile)
	}
	before := profile(true)
	if before.Version != 9 || before.Background != "iris" || before.Signature != "existing" || before.AvatarFrame != "none" || !before.FrameAllowed {
		t.Fatal("legacy profile not preserved", before)
	}
	frame := "bamboo"
	cmd := Command{Op: "profile", Background: before.Background, Signature: before.Signature, BadgeMode: "auto", AvatarFrame: &frame, Version: 9}
	execute := func(key string, want error) {
		t.Helper()
		_, err := s.Execute(ctx, "7", "frame-fixture-"+key, cmd)
		if !errors.Is(err, want) {
			t.Fatalf("%s: %v want %v", key, err, want)
		}
	}
	execute("pick", nil)
	execute("pick", nil)
	frame = "orbit"
	execute("pick", ErrConflict)
	execute("stale", ErrConflict)
	if p := profile(false); p.AvatarFrame != "bamboo" || p.FrameAllowed || p.Version != 10 || p.Avatar != "/uploads/avatar/ivy.jpg" {
		t.Fatal("public projection", p)
	}
	// A tab with the old JS can edit its signature without resetting a frame.
	cmd.AvatarFrame = nil
	cmd.Version = 10
	cmd.Signature = "updated"
	execute("legacy", nil)
	if p := profile(true); p.AvatarFrame != "bamboo" || p.Signature != "updated" || p.Version != 11 {
		t.Fatal("old client erased frame", p)
	}
	if _, err := s.db.Exec(`UPDATE metar_exp_account SET balance=600 WHERE user_id=7`); err != nil {
		t.Fatal(err)
	}
	if p := profile(false); p.AvatarFrame != "none" {
		t.Fatal("downgrade leaked a frame")
	}
	cmd.Version = 11
	cmd.AvatarFrame = &frame
	execute("locked", ErrForbidden)
	frame = "none"
	execute("remove", nil)
	if _, err := s.db.Exec(`UPDATE metar_exp_account SET balance=1750 WHERE user_id=7`); err != nil {
		t.Fatal(err)
	}
	if p := profile(true); p.AvatarFrame != "none" || p.Version != 12 || !p.FrameAllowed {
		t.Fatal("explicit removal lost", p)
	}
	var avatar string
	if err := s.db.QueryRow("SELECT avatar FROM `user` WHERE id=7").Scan(&avatar); err != nil || avatar != "/uploads/avatar/ivy.jpg" {
		t.Fatal("native avatar changed", err)
	}
}
