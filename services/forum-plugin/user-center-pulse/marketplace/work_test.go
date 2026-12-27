package marketplace

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func sampleWork() Entry {
	return Entry{QuestionID: "12", Kind: "project", WorkType: "visual", UseCase: "content", Summary: "Illustrations in the post", Topic: "art", Relation: "self", Rights: "original", ContentConfirmed: true, ReleaseVersion: "v1.0", Changelog: "First exhibition", DiscussionID: "13"}
}
func TestWorkValidation(t *testing.T) {
	if err := (Query{Page: 1, Creator: "Alice Smith"}).Validate(false); err != nil {
		t.Fatal("Answer username with spaces rejected", err)
	}
	for _, kind := range []string{"tool", "visual", "animation", "game", "workflow", "prompt", "model_practice", "other"} {
		e := sampleWork()
		e.WorkType = kind
		if kind == "tool" || kind == "game" {
			if _, err := ValidateEntry(e, true); err == nil {
				t.Fatalf("%s missing project link", kind)
			}
			e.GitHubURL = validProject().GitHubURL
		}
		if _, err := ValidateEntry(e, true); err != nil {
			t.Fatal(kind, err)
		}
	}
	e := sampleWork()
	e.CoverURL = "/uploads/post/own.jpg"
	e.Relation = "recommendation"
	e.OriginalAuthor = "Artist"
	e.Rights = "authorized"
	e.RightsNote = "Included with written permission"
	if _, err := ValidateEntry(e, true); err != nil {
		t.Fatal(err)
	}
	for i, mutate := range []func(*Entry){
		func(e *Entry) { e.WorkType = "any" },
		func(e *Entry) { e.WorkType = "" },
		func(e *Entry) { e.Topic = "unknown" },
		func(e *Entry) { e.DiscussionID = e.QuestionID },
		func(e *Entry) { e.DiscussionID = "03" },
		func(e *Entry) { e.Kind = "idea"; e.IdeaStage = "feedback" },
		func(e *Entry) { e.ContentConfirmed = false },
		func(e *Entry) { e.RightsNote = " \n" },
		func(e *Entry) { e.OriginalAuthor = "" },
		func(e *Entry) { e.Rights = "original" },
		func(e *Entry) { e.Relation = "self" },
		func(e *Entry) { e.Rights = "" },
		func(e *Entry) { e.ReleaseVersion = "v1/2" },
		func(e *Entry) { e.Changelog = "" },
		func(e *Entry) { e.Changelog = strings.Repeat("画", 1001) },
		func(e *Entry) { e.CoverURL = "https://example.com/cover.jpg" },
	} {
		bad := e
		mutate(&bad)
		if _, err := ValidateEntry(bad, true); !errors.Is(err, ErrInvalid) {
			t.Fatal("accepted invalid work", i)
		}
	}
	e.ReleaseVersion = ""
	e.Changelog = ""
	e.Rights = ""
	e.ContentConfirmed = false
	if _, err := ValidateEntry(e, false); err != nil {
		t.Fatal("incomplete draft", err)
	}
	for _, cmd := range []Command{{Op: "follow", ID: "1", Featured: true}, {Op: "feedback", ID: "1", Feedback: "arbitrary text"}, {Op: "follow", ID: "1", Feedback: "issue"}, {Op: "unfollow", ID: "1", Entry: validProject()}, {Op: "follow", ID: "1", Version: 2}, {Op: "feedback", ID: "01"}} {
		if !errors.Is(validateActivity(cmd), ErrInvalid) {
			t.Fatal("accepted invalid activity", cmd.Op)
		}
	}
}

func TestMySQLWorkReviewDiscoveryAndHistory(t *testing.T) {
	ctx := context.Background()
	s := fixture(t)
	sql := func(q string) {
		t.Helper()
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	sql("INSERT INTO file_record(id,user_id,file_path,object_id,source,status) VALUES(1,2,'post/own.jpg',0,'user_post',1),(2,3,'post/other.jpg',0,'user_post',1),(3,2,'post/bound.jpg',15,'user_post',1)")
	e := sampleWork()
	e.DiscussionID = "14"
	if _, err := s.Execute(ctx, "2", "other-discussion", Command{Op: "submit", Entry: e}, false); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	e.DiscussionID = "13"
	for _, name := range []string{"other", "bound", "absent"} {
		e.CoverURL = "/uploads/post/" + name + ".jpg"
		if _, err := s.Execute(ctx, "2", "bad-cover", Command{Op: "submit", Entry: e}, false); !errors.Is(err, ErrInvalid) {
			t.Fatal(name, err)
		}
	}
	e.CoverURL = "/uploads/post/own.jpg"
	item := mustCommand(t, s, "2", "upload", Command{Op: "submit", Entry: e}, false)
	var parent string
	if err := s.DB.QueryRow("SELECT object_id FROM file_record WHERE id=1").Scan(&parent); err != nil || parent != "12" {
		t.Fatal("unlinked original upload", parent, err)
	}
	review := Command{Op: "review", Decision: "publish", Reason: "Reviewed", ID: item.ID, Version: item.Version, DemoStatus: "available"}
	if _, err := s.Execute(ctx, "1", "no-review", review, true); !errors.Is(err, ErrInvalid) {
		t.Fatal("missing content review", err)
	}
	review.ReviewConfirmed = true
	sql("UPDATE question SET `show`=0 WHERE id=13")
	if _, err := s.Execute(ctx, "1", "hidden", review, true); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	sql("UPDATE question SET `show`=1 WHERE id=13")
	// Failing the audit after the release insert must roll back all publish effects.
	sql("CREATE TRIGGER fail_review BEFORE INSERT ON metar_market_audit FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='test rollback'")
	if _, err := s.Execute(ctx, "1", "publish-once", review, true); err == nil {
		t.Fatal("expected rollback")
	}
	sql("DROP TRIGGER fail_review")
	if _, err := s.Detail(ctx, item.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	item = mustCommand(t, s, "1", "publish-once", review, true)
	var reviewed string
	if err := s.DB.QueryRow(`SELECT JSON_UNQUOTE(JSON_EXTRACT(after_json,'$.review_confirmed')) FROM metar_market_audit WHERE item_id=? AND op='review'`, item.ID).Scan(&reviewed); err != nil || reviewed != "true" {
		t.Fatal("missing private content audit", err)
	}
	mustCommand(t, s, "1", "publish-once", review, true)
	if err := s.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	check := func(version string, n int) Detail {
		t.Helper()
		d, err := New(s.DB).Detail(ctx, item.ID)
		if err != nil || len(d.Releases) != n || d.Releases[0].Version != version || d.Item.Entry.ReleaseVersion != version || d.Item.LiveEntry != nil || d.Item.ReviewNote != "" {
			t.Fatal("history", d, err)
		}
		return d
	}
	if d := check("v1.0", 1); d.Discussion == nil || d.Discussion.ID != "13" {
		t.Fatal("missing linked post")
	}
	sql("UPDATE question SET `show`=0 WHERE id=13")
	if d := check("v1.0", 1); d.Discussion != nil || d.Item.Entry.DiscussionID != "" {
		t.Fatal("leaked hidden discussion")
	}
	sql("UPDATE question SET `show`=1 WHERE id=13")
	filter := func(creator, topic, kind string, want int) {
		t.Helper()
		page, err := s.List(ctx, Query{Page: 1, Creator: creator, Topic: topic, WorkType: kind})
		if err != nil || page.Count != want || len(page.Items) != want {
			t.Fatalf("filter %s/%s/%s got %d (%v)", creator, topic, kind, page.Count, err)
		}
	}
	filter("alice", "art", "visual", 1)
	filter("bob", "", "", 0)
	rec := e
	rec.QuestionID = "15"
	rec.Relation = "recommendation"
	rec.OriginalAuthor = "Someone else"
	rec.Rights = "authorized"
	rec.RightsNote = "With permission"
	rec.CoverURL = ""
	publish(t, s, mustCommand(t, s, "2", "recommend", Command{Op: "submit", Entry: rec}, false))
	filter("alice", "art", "visual", 1)
	filter("", "art", "visual", 2)
	e.Changelog = "Changed in place"
	submit := func(k string, entry Entry) Item {
		return mustCommand(t, s, "2", k, Command{Op: "submit", ID: item.ID, Version: item.Version, Entry: entry}, false)
	}
	if _, err := s.Execute(ctx, "2", "overwrite", Command{Op: "submit", ID: item.ID, Version: item.Version, Entry: e}, false); !errors.Is(err, ErrConflict) {
		t.Fatal("log overwritten", err)
	}
	e.ReleaseVersion = "2.0"
	e.Topic = "build"
	e.WorkType = "workflow"
	e.CoverURL = ""
	e.Changelog = "Unreviewed notes"
	item = submit("update", e)
	if d := check("v1.0", 1); d.Item.Entry.CoverURL == "" || item.LiveEntry == nil || item.LiveEntry.ReleaseVersion != "v1.0" {
		t.Fatal("wrong snapshot")
	}
	filter("alice", "build", "workflow", 0)
	filter("alice", "art", "visual", 1)
	item = mustCommand(t, s, "1", "return", Command{Op: "review", Decision: "changes", ID: item.ID, Version: item.Version, Reason: "Fix notes"}, true)
	item = mustCommand(t, s, "1", "status", Command{Op: "review", Decision: "availability", ID: item.ID, Version: item.Version, Reason: "Status only", DemoStatus: "unavailable"}, true)
	if item.ReviewNote != "Fix notes" {
		t.Fatal("lost return reason")
	}
	check("v1.0", 1)
	e.Changelog = "New workflow"
	item = publish(t, s, submit("revise", e))
	check("2.0", 2)
	filter("alice", "build", "workflow", 1)
	e.Summary = "Only metadata changed"
	item = publish(t, s, submit("metadata", e))
	check("2.0", 2)
	item = mustCommand(t, s, "2", "withdraw", Command{Op: "archive", ID: item.ID, Version: item.Version}, false)
	filter("alice", "", "", 0)
	item = publish(t, s, submit("relist", e))
	check("2.0", 1)
}

func TestMySQLWorkActivityIsolationAndReplay(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	i := publish(t, s, mustCommand(t, s, "2", "create", Command{Op: "submit", Entry: sampleWork()}, false))
	follow := Command{Op: "follow", ID: i.ID}
	feedback := Command{Op: "feedback", ID: i.ID, Feedback: "issue"}
	for _, user := range []string{"2", "4", "5"} {
		if _, err := s.Execute(ctx, user, "unauthorized", feedback, false); !errors.Is(err, ErrForbidden) {
			t.Fatal(user, err)
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for n := 0; n < 100; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			cmd := follow
			if n%2 == 0 {
				cmd = feedback
			}
			receipt, err := s.Execute(ctx, "3", cmd.Op, cmd, false)
			if err == nil && (receipt.Interaction == nil || receipt.Entry != (Entry{}) || receipt.ReviewNote != "") {
				err = fmt.Errorf("leaking receipt")
			}
			errs <- err
		}(n)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Execute(ctx, "3", "follow", feedback, false); !errors.Is(err, ErrConflict) {
		t.Fatal("idempotency", err)
	}
	state, err := New(s.DB).Activity(ctx, "3", i.ID)
	if err != nil || !state.Following || state.Feedback != "issue" {
		t.Fatal(state, err)
	}
	check := func(want Counts) {
		t.Helper()
		d, err := s.Detail(ctx, i.ID)
		if err != nil || d.Counts != want || d.Item.Interaction != nil || d.Item.Version != i.Version {
			t.Fatal("count or version", d.Counts, d.Item.Version, err)
		}
	}
	check(Counts{Followers: 1, Issue: 1})
	for _, user := range []string{"2", "3"} {
		page, err := s.Following(ctx, user, Query{Page: 1, Creator: "alice", Topic: "art"})
		if err != nil || (page.Count == 1) != (user == "3") {
			t.Fatal(user, page.Count, err)
		}
	}
	if page, err := s.PrivateList(ctx, "3", Query{Page: 1, ID: i.ID}, false); err != nil || page.Count != 0 {
		t.Fatal("editing another author's work")
	}
	if _, err = s.DB.Exec("UPDATE `user` SET status=2 WHERE id=3"); err != nil {
		t.Fatal(err)
	}
	check(Counts{})
	if _, err := s.Execute(ctx, "3", "follow", follow, false); !errors.Is(err, ErrForbidden) {
		t.Fatal("inactive receipt", err)
	}
	if _, err = s.DB.Exec("UPDATE `user` SET status=1 WHERE id=3"); err != nil {
		t.Fatal(err)
	}
	feedback.Feedback = "useful"
	mustCommand(t, s, "3", "replace", feedback, false)
	check(Counts{Followers: 1, Useful: 1})
	mustCommand(t, s, "3", "stop", Command{Op: "unfollow", ID: i.ID}, false)
	mustCommand(t, s, "3", "follow", follow, false)
	check(Counts{Useful: 1})
	feedback.Feedback = ""
	mustCommand(t, s, "3", "undo", feedback, false)
	check(Counts{})
	mustCommand(t, s, "3", "again", follow, false)
	if _, err = s.DB.Exec("UPDATE question SET `show`=0 WHERE id=12"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Execute(ctx, "3", "hidden", follow, false); !errors.Is(err, ErrNotFound) {
		t.Fatal("hidden follow", err)
	}
	if page, err := s.Following(ctx, "3", Query{Page: 1}); err != nil || page.Count != 0 {
		t.Fatal("private visibility", err)
	}
}

func TestMySQLWorkLegacyMigrationAndMissingPost(t *testing.T) {
	ctx := context.Background()
	s := fixture(t)
	legacy := validProject()
	legacy.DisplayMode = "play"
	legacy.CoverURL = tokenFarmCover
	legacy.DemoURL = TokenFarmURL
	item := publish(t, s, mustCommand(t, s, "2", "legacy", Command{Op: "submit", Entry: legacy}, false))
	list, err := s.List(ctx, Query{Creator: "alice", WorkType: "game", Page: 1})
	if err != nil || list.Count != 1 || list.Items[0].Entry.Rights != "" {
		t.Fatal("invalid legacy projection", list.Count, err)
	}
	work := sampleWork()
	item = mustCommand(t, s, "2", "type-work", Command{Op: "submit", ID: item.ID, Version: item.Version, Entry: work}, false)
	if d, err := s.Detail(ctx, item.ID); err != nil || len(d.Releases) != 0 || d.Item.Entry.DisplayMode != "play" {
		t.Fatal("backfilled or exposed unreviewed work", err)
	}
	item = publish(t, s, item)
	if _, err := s.Execute(ctx, "2", "remove-rights", Command{Op: "submit", ID: item.ID, Version: item.Version, Entry: legacy}, false); !errors.Is(err, ErrInvalid) {
		t.Fatal("typed listing downgraded", err)
	}
	if _, err := s.DB.Exec(`DELETE FROM question WHERE id=12`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Detail(ctx, item.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("deleted work publicly visible", err)
	}
	if p, err := s.PrivateList(ctx, "1", Query{Page: 1}, true); err != nil || p.Count != 1 || p.Items[0].Author.Username != "alice" {
		t.Fatal("queue unavailable", err)
	}
	mustCommand(t, s, "1", "moderate", Command{Op: "review", Decision: "archive", Reason: "Post removed", ID: item.ID, Version: item.Version}, true)
}
