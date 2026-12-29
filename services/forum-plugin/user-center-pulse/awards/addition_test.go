package awards

import (
	"context"
	"errors"
	"testing"
)

// Start from a published list and reproduce the legacy omission without going
// through the new (strict) publishing code for the undecided rows.
func omittedPosts(t *testing.T) (*Store, Period, int64) {
	t.Helper()
	s, now := fixture(t)
	p := Period{"week", "2026-11-09", "post"}
	execute(t, s, "2", "first-nomination-1", Command{Op: "nominate", QuestionID: "100"}, false)
	*now = date(t, "2026-11-18 12:00:00")
	execute(t, s, "3", "first-review-12345", Command{Op: "select", Period: p, SubjectID: "100", CriterionOne: true}, true)
	r := execute(t, s, "3", "first-publish-1234", withPreview(t, s, "3", Command{Period: p, Op: "publish", Version: 1}), true)
	for _, q := range []string{
		"UPDATE question SET user_id=3 WHERE id=101",
		"UPDATE question SET user_id=6 WHERE id=103",
		`INSERT INTO metar_award_candidate(period_type,period_key,kind,subject_id,user_id,question_id,reason,created_at,status) SELECT 'week','2026-11-09','post',id,user_id,id,'',1950000000,IF(id=104,'rejected','pending') FROM question WHERE id BETWEEN 101 AND 104`,
		`INSERT INTO metar_award_nomination(user_id,question_id,click_day,click_week,created_at) VALUES (2,101,'2026-11-09','2026-11-09',1),(2,102,'2026-11-09','2026-11-09',2),(3,103,'2026-11-09','2026-11-09',3)`,
	} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return s, p, r.Version
}

func TestWeeklySupplementKeepsOriginalDecisionsAndRewardsMySQL(t *testing.T) {
	s, p, ver := omittedPosts(t)
	ctx := context.Background()
	admin, err := s.List(ctx, "3", p, 1, true)
	if err != nil || !admin.Review.CanAdd || admin.Review.Pending != 3 || len(admin.Items) != 1 {
		t.Fatal("missing review entry", err)
	}
	if _, err := s.Addition(ctx, "2", p, 1, false); !errors.Is(err, ErrForbidden) {
		t.Fatal("non-admin", err)
	}
	var originalTime, originalWin int64
	if err := s.DB.QueryRow("SELECT published_at FROM metar_award_period WHERE period_key=?", p.Key).Scan(&originalTime); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT created_at FROM metar_award_winner WHERE period_key=?", p.Key).Scan(&originalWin); err != nil {
		t.Fatal(err)
	}
	work, err := s.Addition(ctx, "3", p, 1, false)
	if err != nil || work.Status != "supplement" || len(work.Items) != 5 || !work.Items[0].Locked || !work.Items[4].Locked {
		t.Fatal("bad supplement board", err)
	}
	for id, want := range map[string]error{"100": ErrOriginalDecision, "104": ErrOriginalDecision, "102": ErrDuplicateAuthor} {
		cmd := Command{Period: p, Op: "select", Addition: true, SubjectID: id, Version: ver, CriterionTwo: true}
		if _, err := s.Execute(ctx, "3", "supplement-block-"+id, cmd, true); !errors.Is(err, want) {
			t.Fatal(id, err)
		}
	}
	preview := func() Command {
		t.Helper()
		list, err := s.Addition(ctx, "3", p, 1, true)
		if err != nil || list.Version != ver {
			t.Fatal(err)
		}
		return Command{Op: "publish", Period: p, Addition: true, Preview: list.Review.Preview, Version: ver}
	}
	if _, err := s.Execute(ctx, "3", "supplement-incomplete", preview(), true); !errors.Is(err, ErrIncomplete) {
		t.Fatal(err)
	}
	for _, id := range []string{"101", "102", "103"} {
		cmd := Command{Op: "select", Period: p, SubjectID: id, Addition: true, Version: ver, CriterionTwo: true}
		if id == "102" {
			cmd.Op = "reject"
			cmd.CriterionTwo = false
		}
		ver = execute(t, s, "3", "supplement-review-"+id, cmd, true).Version
	}
	pub, err := s.List(ctx, "", p, 1, false)
	if err != nil || pub.Review != nil || len(pub.Items) != 1 {
		t.Fatal("staged results became public", err)
	}
	cmd := preview()
	if _, err := s.DB.Exec("UPDATE question SET original_text='revised' WHERE id=101"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Execute(ctx, "3", "supplement-edited", cmd, true); !errors.Is(err, ErrStaleReview) {
		t.Fatal(err)
	}
	ver = execute(t, s, "3", "supplement-refresh", Command{Op: "select", Period: p, SubjectID: "101", Addition: true, Version: ver, CriterionTwo: true}, true).Version
	cmd = preview()
	r := execute(t, s, "3", "supplement-publish", cmd, true)
	if again := execute(t, s, "3", "supplement-publish", cmd, true); again != r {
		t.Fatal("different replay")
	}
	cmd.Version = r.Version
	if _, err := s.Execute(ctx, "3", "supplement-second", cmd, true); !errors.Is(err, ErrAdditionClosed) {
		t.Fatal("second publication allowed", err)
	}
	if _, err := s.Addition(ctx, "3", p, 1, false); !errors.Is(err, ErrAdditionClosed) {
		t.Fatal(err)
	}
	original, err := s.List(ctx, "3", p, 1, true)
	if err != nil || original.Status != "published" || original.Review.CanAdd || original.Review.Pending != 3 || original.Review.Rows[1].AdditionOutcome != "selected" || original.Review.Rows[2].AdditionOutcome != "rejected" || len(original.Items) != 3 {
		t.Fatal("incorrect history", err)
	}
	var oldTime, oldWin int64
	var originalCount int
	if err := s.DB.QueryRow(`SELECT p.published_at,w.created_at,(SELECT COUNT(*) FROM metar_award_candidate WHERE status='pending') FROM metar_award_period p JOIN metar_award_winner w USING(period_type,period_key,kind) WHERE p.period_key=? AND w.subject_id=100`, p.Key).Scan(&oldTime, &oldWin, &originalCount); err != nil || oldTime != originalTime || oldWin != originalWin || originalCount != 3 {
		t.Fatal("original changed", err)
	}
	pub, err = s.List(ctx, "", p, 1, false)
	if err != nil || pub.Review != nil || len(pub.Items) != 3 {
		t.Fatal("public list", err)
	}
	for _, w := range pub.Items {
		if w.SubjectID != "100" && (w.CriterionOne || !w.CriterionTwo) {
			t.Fatal("incorrect supplement criteria")
		}
		if w.Amount != 50 || w.RewardStatus != "manual_pending" || len(w.Recommendations) > 0 {
			t.Fatal("unexpected benefit or personal data exposed")
		}
	}
}

func TestSupplementBlockedByMonthlyStartMySQL(t *testing.T) {
	s, p, ver := omittedPosts(t)
	ctx := context.Background()
	if _, err := s.DB.Exec(`INSERT INTO metar_award_period(period_type,period_key,kind,status,version) VALUES('month','2026-11','post','open',1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Addition(ctx, "3", p, 1, false); !errors.Is(err, ErrAdditionClosed) {
		t.Fatal("monthly sources changed", err)
	}
	if _, err := s.Execute(ctx, "3", "review-after-month", Command{Op: "reject", Period: p, SubjectID: "101", Version: ver, Addition: true}, true); !errors.Is(err, ErrAdditionClosed) {
		t.Fatal(err)
	}
	a, err := s.List(ctx, "3", p, 1, true)
	if err != nil || a.Review.CanAdd || a.Review.Pending != 3 {
		t.Fatal(err)
	}
}
