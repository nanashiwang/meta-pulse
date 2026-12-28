package chat

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestMySQLMemberClosureRequest(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	cmd := Command{Op: "request_closure", Reason: "anonymize"}
	for _, bad := range []Command{{Op: cmd.Op, Reason: cmd.Reason, Target: "4"}, {Op: cmd.Op, Reason: cmd.Reason, Body: "free text"}, {Op: cmd.Op, Reason: "unknown"}} {
		if _, err := s.Execute(ctx, "2", "invalid-closure", bad); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	a := run(t, s, "2", "member-closure", cmd)
	if a.RoomID == "" || a.Seq != 1 || run(t, s, "2", "member-closure", cmd) != a {
		t.Fatal(a)
	}
	if _, e := s.Execute(ctx, "2", "repeat-closure", cmd); !errors.Is(e, ErrLimit) {
		t.Fatal(e)
	}
	r, e := s.History(ctx, "1", a.RoomID, 0, 0)
	must(t, e)
	if r.Room.Kind != "direct" || len(r.Messages) != 1 || !strings.Contains(r.Messages[0].Body, "匿名保留") {
		t.Fatal(r)
	}
	if _, e = s.History(ctx, "4", a.RoomID, 0, 0); !IsDenied(e) {
		t.Fatal(e)
	}
	must(t, active(ctx, s.DB, "2"))
	run(t, s, "1", "block-third", Command{Op: "block", Target: "3"})
	if _, e = s.Execute(ctx, "3", "no-reviewer", cmd); !errors.Is(e, ErrForbidden) {
		t.Fatal(e)
	}
}
