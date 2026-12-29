package awards

import (
	"context"
	"errors"
	"testing"
)

func TestReviewBoardAcrossPagesAndPreviewMySQL(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	*now = date(t, "2026-11-18 12:00:00")
	p := Period{"week", "2026-11-09", "post"}
	// Page one looks complete, but the last work has no decision.
	if _, err := s.DB.Exec(`INSERT INTO metar_award_candidate(period_type,period_key,kind,subject_id,user_id,question_id,reason,created_at,status) SELECT 'week',?,'post',id,user_id,id,'',1,IF(id=120,'pending','rejected') FROM question WHERE id<=120`, p.Key); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx, "3", p, 1, true)
	if err != nil || len(list.Items) != 20 || !list.More || list.Review == nil || list.Review.Pending != 1 || list.Review.Rejected != 20 || list.Review.Authors != 1 || len(list.Review.Rows) != 21 || list.Review.Preview != "" {
		t.Fatal("incomplete board", err)
	}
	if _, err := s.Preview(ctx, "2", p, 1); !errors.Is(err, ErrForbidden) {
		t.Fatal("preview leaked", err)
	}
	pub := Command{Op: "publish", Period: p}
	if _, err := s.Execute(ctx, "3", "pending-last-page", withPreview(t, s, "3", pub), true); !errors.Is(err, ErrIncomplete) {
		t.Fatal(err)
	}
	cmd := Command{Op: "reject", Period: p, SubjectID: "120"}
	execute(t, s, "3", "reject-last-page", cmd, true)
	pub.Version = 1
	if _, err := s.Execute(ctx, "3", "legacy-no-preview", pub, true); !errors.Is(err, ErrPreview) {
		t.Fatal(err)
	}
	pub = withPreview(t, s, "3", pub)
	if _, err := s.DB.Exec("UPDATE question SET original_text='new information' WHERE id=120"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Execute(ctx, "3", "stale-review-list", pub, true); !errors.Is(err, ErrPreview) {
		t.Fatal(err)
	}
	execute(t, s, "3", "zero-winner-confirm", withPreview(t, s, "3", pub), true)
	pubList, err := s.List(ctx, "", p, 1, false)
	if err != nil || len(pubList.Items) != 0 || pubList.Review != nil || pubList.Status != "published" {
		t.Fatal("public candidate leaked", err)
	}
	admin, err := s.List(ctx, "3", p, 1, true)
	if err != nil || len(admin.Items) != 0 || admin.Review.Rejected != 21 {
		t.Fatal("admin lost review records", err)
	}
}

func TestFourSavesTwoWorksAndLegacyHistoryMySQL(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	*now = date(t, "2026-11-18 12:00:00")
	p := Period{"week", "2026-11-09", "post"}
	if _, err := s.DB.Exec("UPDATE question SET user_id=2 WHERE id=104"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO metar_award_candidate(period_type,period_key,kind,subject_id,user_id,question_id,reason,created_at) SELECT 'week',?,'post',id,user_id,id,'',1 FROM question WHERE id<106`, p.Key); err != nil {
		t.Fatal(err)
	}
	var ver int64
	for i, id := range []string{"104", "100", "104", "100"} {
		cmd := Command{Period: p, Op: "select", SubjectID: id, Version: ver, CriterionTwo: true}
		reply := execute(t, s, "3", "repeat-selection-"+string(rune('a'+i)), cmd, true)
		if reply.Already != (i >= 2) {
			t.Fatalf("attempt %d: %+v", i, reply)
		}
		ver = reply.Version
	}
	if ver != 2 {
		t.Fatal("no-op advanced version", ver)
	}
	dup := Command{Period: p, Op: "select", SubjectID: "103", Version: ver, CriterionOne: true}
	if _, err := s.Execute(ctx, "3", "same-author-again", dup, true); !errors.Is(err, ErrDuplicateAuthor) {
		t.Fatal(err)
	}
	list, err := s.Preview(ctx, "3", p, 1)
	if err != nil || list.Review.Selected != 2 || list.Review.Pending != 4 || list.Review.Rejected != 0 {
		t.Fatal(err)
	}
	pub := Command{Op: "publish", Period: p, Preview: list.Review.Preview, Version: ver}
	if _, err := s.Execute(ctx, "3", "publish-unresolved", pub, true); !errors.Is(err, ErrIncomplete) {
		t.Fatal(err)
	}
	audit, err := s.Audit(ctx, "3", p)
	if err != nil {
		t.Fatal(err)
	}
	ops := map[string]int{}
	for _, event := range audit {
		ops[event.Operation]++
	}
	if ops["select"] != 2 || ops["unchanged"] != 2 || ops["select_failed"] != 1 || ops["publish_failed"] != 1 {
		t.Fatal(ops)
	}
	var winners int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM metar_award_winner").Scan(&winners); err != nil || winners != 0 {
		t.Fatal("partial publication", err)
	}
	if _, err := s.DB.Exec(`UPDATE metar_award_period SET status='published' WHERE period_key=?`, p.Key); err != nil {
		t.Fatal(err)
	}
	old, err := s.List(ctx, "3", p, 1, true)
	if err != nil || old.Review.Pending != 4 || old.Review.Rows[1].Status != "pending" || len(old.Items) > 0 {
		t.Fatal("legacy candidates changed", err)
	}
}

func TestOwnPostPublicationAndActorBoundPreviewMySQL(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	execute(t, s, "2", "manual-judging-01", Command{Op: "nominate", QuestionID: "100"}, false)
	if _, err := s.DB.Exec("UPDATE user_role_rel SET role_id=2 WHERE user_id=1"); err != nil {
		t.Fatal(err)
	}
	*now = date(t, "2026-11-18 12:00:00")
	p := Period{"week", "2026-11-09", "post"}
	execute(t, s, "1", "author-judging-01", Command{Period: p, Op: "select", SubjectID: "100", CriterionOne: true}, true)
	pub := withPreview(t, s, "1", Command{Period: p, Op: "publish", Version: 1})
	if _, err := s.Execute(ctx, "3", "wrong-admin-check", pub, true); !errors.Is(err, ErrPreview) {
		t.Fatal(err)
	}
	execute(t, s, "1", "author-publish-01", pub, true)
	page, err := s.List(ctx, "1", p, 1, true)
	if err != nil || page.Review.Selected != 1 || len(page.Items) != 1 || page.Items[0].Reason != "" || page.Items[0].CriterionTwo || !page.Items[0].CriterionOne || !page.Review.Rows[0].CriterionOne || page.Review.Rows[0].CriterionTwo {
		t.Fatal("wrong decisions", err)
	}
}

func TestNewResponseCannotSlipThroughEmptyPreviewMySQL(t *testing.T) {
	s, now := fixture(t)
	ctx := context.Background()
	p := Period{"week", "2026-11-09", "response"}
	at := now.UTC()
	*now = date(t, "2026-11-18 12:00:00")
	pub := withPreview(t, s, "3", Command{Period: p, Op: "publish"})
	if _, err := s.DB.Exec("INSERT INTO answer(id,user_id,question_id,status,adopted) VALUES(200,6,100,1,2)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE question SET accepted_answer_id=200 WHERE id=100"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO activity(object_id,user_id,trigger_user_id,activity_type,created_at) VALUES(200,6,1,1,?)", at); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Execute(ctx, "3", "new-response-confirm", pub, true); !errors.Is(err, ErrIncomplete) {
		t.Fatal(err)
	}
	execute(t, s, "3", "new-response-sync", Command{Period: p, Op: "sync"}, true)
	page, err := s.List(ctx, "3", p, 1, true)
	if err != nil || page.Status != "open" || page.Review.Pending != 1 {
		t.Fatal(err)
	}
}
