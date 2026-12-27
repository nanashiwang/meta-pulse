package chat

import (
	"context"
	"errors"
	"fmt"
	"github.com/apache/answer/pkg/uid"
	"testing"
	"time"
)

func TestMySQLTopicVisibilityAndReceipts(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	const first = "10010000000000001"
	const second = "10010000000000002"
	short := uid.EnShortID(first)
	now := s.Now()
	s.Now = func() time.Time { now = now.Add(3 * time.Second); return now }
	_, err := s.DB.Exec("INSERT INTO question VALUES(?,1,'title',1,1),(?,4,'other',2,1)", first, second)
	must(t, err)
	share := Command{Op: "send", RoomID: LobbyID, Body: "start", QuestionID: short}
	root := run(t, s, "2", "share-001", share)
	if run(t, s, "2", "share-001", share) != root {
		t.Fatal("replay changed")
	}
	run(t, s, "3", "watch-001", Command{Op: "watch", RoomID: LobbyID, QuestionID: first})
	run(t, s, "2", "plain-001", Command{Op: "send", RoomID: LobbyID, Body: "↗ title /questions/" + short})
	run(t, s, "2", "other-001", Command{Op: "send", RoomID: LobbyID, QuestionID: second, Body: "unrelated"})
	reply := Command{Op: "send", RoomID: LobbyID, Body: "@bob solved", ReplyTo: root.Seq}
	res := run(t, s, "4", "reply-001", reply)
	reply.QuestionID = second
	if _, err = s.Execute(ctx, "4", "wrong-001", reply); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	share.RoomID = run(t, s, "2", "direct-001", Command{Op: "direct", Target: "3"}).RoomID
	if _, err = s.Execute(ctx, "2", "wrong-002", share); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	page, err := s.TopicHistory(ctx, "3", first, 0, 0, -1)
	must(t, err)
	if !page.Topic.Watching || page.Topic.Count != 2 || page.Topic.Speakers != 2 || len(page.Messages) != 2 || page.Messages[1].QuestionID != short || page.Messages[1].ReplyTo != root.Seq {
		t.Fatal(page)
	}
	older, err := s.TopicHistory(ctx, "3", short, res.Seq, 0, -1)
	must(t, err)
	if len(older.Messages) != 1 || older.Messages[0].Seq != root.Seq {
		t.Fatal(older)
	}
	counts, err := s.TopicCounts(ctx, "1", []string{short, second})
	must(t, err)
	if counts[short] != 2 || counts[second] != 1 {
		t.Fatal(counts)
	}
	if _, err = s.TopicCounts(ctx, "5", []string{first}); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	for who, kind := range map[string]string{"1": "share", "2": "reply", "3": "mention"} {
		n, err := s.TopicNotices(ctx, who)
		must(t, err)
		if n.Count != 1 || n.Items[0].Kind != kind {
			t.Fatal(who, n)
		}
	}
	run(t, s, "3", "read-0001", Command{Op: "read_topic", RoomID: LobbyID, QuestionID: first, Seq: res.Seq})
	n, err := s.TopicNotices(ctx, "3")
	must(t, err)
	if n.Count != 0 {
		t.Fatal(n)
	}
	run(t, s, "4", "recall-01", Command{Op: "recall", RoomID: LobbyID, Seq: res.Seq})
	delta, err := s.TopicHistory(ctx, "3", short, 0, 0, page.Cursor)
	must(t, err)
	if delta.Topic.Count != 1 || len(delta.Messages) != 1 || !delta.Messages[0].Removed || delta.Messages[0].Body != "" {
		t.Fatal(delta)
	}
	n, err = s.TopicNotices(ctx, "2")
	must(t, err)
	if n.Count != 0 {
		t.Fatal(n)
	}
	_, err = s.DB.Exec("UPDATE question SET `show`=0 WHERE id=?", first)
	must(t, err)
	if _, err = s.TopicHistory(ctx, "2", first, 0, 0, -1); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	counts, err = s.TopicCounts(ctx, "2", []string{short})
	must(t, err)
	if len(counts) != 0 {
		t.Fatal(counts)
	}
	n, err = s.TopicNotices(ctx, "1")
	must(t, err)
	if n.Count != 0 {
		t.Fatal(n)
	}
}
func TestMySQLTopicLegacyAttachment(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	const id = "10010000000000001"
	short := uid.EnShortID(id)
	_, err := s.DB.Exec("INSERT INTO question VALUES(?,1,'current',1,1)", id)
	must(t, err)
	run(t, s, "2", "old-0001", Command{Op: "send", RoomID: LobbyID, Body: "old message\n↗ past /questions/" + short})
	run(t, s, "3", "old-0002", Command{Op: "send", RoomID: LobbyID, Body: "next"})
	_, err = s.DB.Exec("DELETE FROM metar_chat_topic_import")
	must(t, err)
	must(t, s.Ensure(ctx))
	for range 2 {
		page, err := s.TopicHistory(ctx, "1", short, 0, 0, -1)
		must(t, err)
		if len(page.Messages) != 1 || page.Messages[0].Body != "old message" || page.Messages[0].QuestionTitle != "current" {
			t.Fatal(page)
		}
	}
}

func TestMySQLTopicSubscriptionAndSparsePages(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	const id = "10010000000000001"
	_, err := s.DB.Exec("INSERT INTO question VALUES(?,1,'thread',1,1)", id)
	must(t, err)
	now := s.Now()
	s.Now = func() time.Time { now = now.Add(3 * time.Second); return now }
	send := Command{Op: "send", RoomID: LobbyID, QuestionID: id, Body: "sharing"}
	run(t, s, "2", "first-msg", send)
	run(t, s, "3", "sub-0001", Command{Op: "watch", RoomID: LobbyID, QuestionID: id})
	notices := func() Notices { n, e := s.TopicNotices(ctx, "3"); must(t, e); return n }
	if notices().Count != 0 {
		t.Fatal("subscription included old history")
	}
	send.Body = "@bob a direct reminder"
	direct := run(t, s, "2", "topic-notice", send)
	send.Body = "normal discussion"
	send.QuestionID = ""
	run(t, s, "2", "lobby-only", send)
	send.QuestionID = id
	for i := range 51 {
		run(t, s, "2", fmt.Sprintf("topic-send-%03d", i), send)
	}
	n := notices()
	if n.Count != 1 || n.Items[0].Kind != "mention" || n.Items[0].Seq != direct.Seq || n.Items[0].Through != 54 {
		t.Fatal(n)
	}
	page, err := s.TopicHistory(ctx, "3", id, 0, 0, -1)
	must(t, err)
	if len(page.Messages) != 50 || !page.HasMore || page.Topic.Count != 53 {
		t.Fatal(len(page.Messages), page.Topic)
	}
	earlier, err := s.TopicHistory(ctx, "3", id, page.Messages[0].Seq, 0, -1)
	must(t, err)
	if len(earlier.Messages) != 3 || earlier.HasMore || earlier.Messages[2].Seq != 4 {
		t.Fatal(earlier)
	}
	run(t, s, "3", "read-all-1", Command{Op: "read_topic", RoomID: LobbyID, Seq: n.Items[0].Through})
	if notices().Count != 0 {
		t.Fatal("still unread")
	}
	run(t, s, "2", "another-msg", send)
	if n = notices(); n.Count != 1 || n.Items[0].Kind != "watch" {
		t.Fatal(n)
	}
	run(t, s, "3", "unsub-0001", Command{Op: "unwatch", RoomID: LobbyID, QuestionID: id})
	run(t, s, "2", "another-msg2", send)
	if notices().Count != 0 {
		t.Fatal("unsubscribed member notified")
	}
	inbox, err := s.Summary(ctx, "3")
	must(t, err)
	if inbox.Unread != 0 {
		t.Fatal(inbox.Unread)
	}
}
