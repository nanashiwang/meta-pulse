package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestMySQLLobbyIsolationAndModeration(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	direct := run(t, s, "2", "new-direct", Command{Op: "direct", Target: "3"})
	run(t, s, "2", "direct-msg", Command{Op: "send", RoomID: direct.RoomID, Body: "Private"})
	send := Command{Op: "send", RoomID: LobbyID, Body: "大家好 🙂"}
	result := run(t, s, "2", "lobby-send", send)
	must(t, s.Ensure(ctx))
	if result.RoomID != LobbyID || result.Seq != 1 || result != run(t, s, "2", "lobby-send", send) {
		t.Fatal(result)
	}
	if _, err := s.Execute(ctx, "2", "lobby-more", send); !errors.Is(err, ErrSlowMode) {
		t.Fatal(err)
	}
	if _, err := s.Execute(ctx, "2", "lobby-send", Command{Op: "send", RoomID: LobbyID, Body: "changed"}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	for _, user := range []string{"5", "6"} {
		if _, err := s.History(ctx, user, LobbyID, 0, 0); !errors.Is(err, ErrUnavailable) {
			t.Fatal(err)
		}
		if _, err := s.Execute(ctx, user, "no-access", send); !errors.Is(err, ErrUnavailable) {
			t.Fatal(err)
		}
	}
	for _, op := range []string{"invite", "rename", "accept", "close", "leave", "read", "transfer", "remove", "group"} {
		if _, err := s.Execute(ctx, "4", "no-management", Command{RoomID: LobbyID, Op: op, Target: "3"}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("%s: %v", op, err)
		}
	}
	var numeric string
	must(t, s.DB.QueryRow("SELECT id FROM metar_chat_room WHERE kind='lobby'").Scan(&numeric))
	for _, room := range []string{direct.RoomID, numeric} {
		if _, err := s.History(ctx, "4", room, 0, 0); !IsDenied(err) {
			t.Fatalf("numeric access %v", err)
		}
	}
	history, err := s.History(ctx, "4", LobbyID, 0, 0)
	must(t, err)
	if len(history.Messages) != 1 || history.Messages[0].Body != send.Body || len(history.Room.Members) != 0 || history.Room.ID != LobbyID || history.Speakers != 1 {
		t.Fatal(history)
	}
	summary, err := s.Summary(ctx, "3")
	must(t, err)
	if summary.Unread != 1 {
		t.Fatal("only private messages count", summary)
	}
	inbox, err := s.Inbox(ctx, "4", "")
	must(t, err)
	if inbox.Unread != 0 || len(inbox.Rooms) > 0 {
		t.Fatal(inbox)
	}
	run(t, s, "4", "report-lobby", Command{Op: "report", RoomID: LobbyID, Seq: 1, Reason: "review"})
	reports, err := s.Reports(ctx, "1", "")
	must(t, err)
	if len(reports) != 1 || reports[0].Body != send.Body {
		t.Fatal(reports)
	}
	run(t, s, "1", "moderate-lobby", Command{Op: "resolve_report", ReportID: reports[0].ID, Body: "remove", Reason: "reviewed"})
	changes, err := s.Changes(ctx, "2", LobbyID, history.Cursor)
	must(t, err)
	if len(changes.Messages) != 1 || !changes.Messages[0].Removed || changes.Messages[0].Body != "" {
		t.Fatal(changes)
	}
	_, err = s.DB.Exec("UPDATE `user` SET status=2 WHERE id=2")
	must(t, err)
	if _, err = s.Execute(ctx, "2", "lobby-send", send); !errors.Is(err, ErrUnavailable) {
		t.Fatal("banned replay", err)
	}
	if _, err = s.Changes(ctx, "2", LobbyID, changes.Cursor); !errors.Is(err, ErrUnavailable) {
		t.Fatal("banned poll", err)
	}
}

func TestMySQLLobbyConcurrencyAndHistory(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	cmd := Command{Op: "send", RoomID: LobbyID, Body: "Hi"}
	if _, err := s.Execute(ctx, "2", "too-long", Command{Op: "send", RoomID: LobbyID, Body: strings.Repeat("字", 501)}); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		go func() {
			r, e := s.Execute(ctx, "2", "shared-key", cmd)
			if e == nil && r.Seq != 1 {
				e = fmt.Errorf("duplicate %d", r.Seq)
			}
			errs <- e
		}()
	}
	for i := 0; i < 100; i++ {
		must(t, <-errs)
	}
	now := s.Now()
	s.Now = func() time.Time { return now }
	for i := 0; i < 52; i++ {
		now = now.Add(2 * time.Second)
		run(t, s, "3", fmt.Sprintf("chat-send-%d", i), cmd)
	}
	out, err := s.History(ctx, "2", LobbyID, 0, 0)
	must(t, err)
	if !out.HasMore || len(out.Messages) != 50 || out.Speakers != 2 || out.Messages[0].Seq != 4 {
		t.Fatal(out)
	}
	older, err := s.History(ctx, "4", LobbyID, 4, 0)
	must(t, err)
	if len(older.Messages) != 3 || older.HasMore {
		t.Fatal(older)
	}
	run(t, s, "2", "lobby-recall", Command{Op: "recall", RoomID: LobbyID, Seq: 1})
	delta, err := s.Changes(ctx, "4", LobbyID, out.Cursor)
	must(t, err)
	if len(delta.Messages) != 1 || !delta.Messages[0].Removed || delta.Messages[0].Body != "" {
		t.Fatal(delta)
	}
	now = now.Add(10 * time.Minute)
	idle, err := s.Changes(ctx, "4", LobbyID, delta.Cursor)
	must(t, err)
	if idle.Speakers != 0 || len(idle.Messages) != 0 || idle.Cursor != delta.Cursor {
		t.Fatal(idle)
	}
}
