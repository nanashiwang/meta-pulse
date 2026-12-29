package awards

import (
	"strings"
	"testing"
	"time"
)

func date(t *testing.T, value string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04:05", value, Zone)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestBeijingWeekAndNominationDeadline(t *testing.T) {
	sunday := date(t, "2026-11-15 23:59:59")
	if Week(sunday).Format("2006-01-02") != "2026-11-09" {
		t.Fatal(Week(sunday))
	}
	at, err := Weekly(sunday, "post").ReviewAt()
	if err != nil || !at.Equal(date(t, "2026-11-17 00:00:00")) {
		t.Fatalf("review must open next Tuesday at midnight: %v %v", at, err)
	}
	if !CanNominate(sunday, at.Add(-time.Second)) || CanNominate(sunday, at) {
		t.Fatal("nominations must close at the exact instant review opens")
	}
	if CanNominate(sunday, sunday.Add(-time.Second)) {
		t.Fatal("future post")
	}
	if Week(time.Date(2026, 11, 15, 16, 0, 0, 0, time.UTC)).Format("2006-01-02") != "2026-11-16" {
		t.Fatal("UTC rollover")
	}
}
func TestCrossMonthReviewWaitsForLastMondayWeek(t *testing.T) {
	p := Weekly(date(t, "2026-12-06 23:59:59"), "response")
	if p.Key != "2026-11-30" || p.Key[:7] != "2026-11" {
		t.Fatal(p)
	}
	month := Period{"month", "2026-11", "response"}
	at, err := month.ReviewAt()
	if err != nil || !at.Equal(date(t, "2026-12-08 00:00:00")) {
		t.Fatal(at, err)
	}
	weeks, _ := MonthWeeks(month)
	if len(weeks) != 5 || weeks[4] != "2026-11-30" {
		t.Fatal(weeks)
	}
	if month.Limit() != 5 || month.Amount() != 100 || p.Limit() != 10 || p.Amount() != 50 {
		t.Fatal("limits")
	}
}
func TestReviewRequiresRealPeriodsAndAnyCriterion(t *testing.T) {
	for _, p := range []Period{{"week", "2026-11-17", "post"}, {"month", "2026-13", "post"}, {"year", "2026", "response"}, {"week", "2026-11-16", "unknown"}} {
		if _, err := p.Start(); err == nil {
			t.Fatal(p)
		}
	}
	c := Command{Op: "select", Period: Period{"week", "2026-11-09", "post"}, SubjectID: "100", Reason: "实际验证", CriterionOne: true, CriterionTwo: true}
	if c.Validate() != nil {
		t.Fatal(c)
	}
	c.Reason = ""
	for _, op := range []string{"select", "reconfirm"} {
		c.Op = op
		for _, checks := range [][2]bool{{true, false}, {false, true}, {true, true}, {false, false}} {
			c.CriterionOne, c.CriterionTwo = checks[0], checks[1]
			if (c.Validate() == nil) != (checks[0] || checks[1]) {
				t.Fatalf("%s: %v", op, checks)
			}
		}
	}
	c.Op = "reject"
	if c.Validate() != nil {
		t.Fatal("empty rejection")
	}
	c.Reason = strings.Repeat("文", 2001)
	if c.Validate() == nil {
		t.Fatal("oversized reason")
	}
	c.Op = "revoke"
	c.Reason = " "
	if c.Validate() == nil {
		t.Fatal("revocation needs an explanation")
	}
	if canReview("1", c.Period, Candidate{UserID: "1"}) != nil {
		t.Fatal("own post blocked")
	}
	c.Period.Kind = "response"
	if canReview("1", c.Period, Candidate{UserID: "1"}) != ErrSelfResponse {
		t.Fatal("own answer allowed")
	}
}

func TestManualPaidAndTitleValidation(t *testing.T) {
	if (Command{Op: "title", TitleKey: "post-month"}).Validate() != nil {
		t.Fatal("valid title")
	}
	if (Command{Op: "title", TitleKey: "arbitrary-admin"}).Validate() == nil {
		t.Fatal("invalid title")
	}
	if (Command{Op: "title"}).Validate() != nil {
		t.Fatal("hide title")
	}
	cmd := Command{Op: "paid", Period: Period{"week", "2026-11-09", "post"}, SubjectID: "100"}
	if cmd.Validate() == nil {
		t.Fatal("payment note required")
	}
	cmd.Reason = "人工转账凭据"
	if cmd.Validate() != nil {
		t.Fatal("valid paid record")
	}
}

func TestSupplementOnlyAcceptsWeeklyPostDecisions(t *testing.T) {
	cmd := Command{Period: Period{"week", "2026-11-09", "post"}, Op: "select", SubjectID: "10", Addition: true, CriterionTwo: true}
	if cmd.Validate() != nil {
		t.Fatal(cmd)
	}
	for _, period := range []Period{{"week", "2026-11-09", "response"}, {"month", "2026-11", "post"}} {
		other := cmd
		other.Period = period
		if other.Validate() == nil {
			t.Fatal(other)
		}
	}
	for _, op := range []string{"nominate", "title", "reconfirm", "revoke", "sync"} {
		other := cmd
		other.Op = op
		other.Reason = "test"
		if other.Validate() == nil {
			t.Fatal(other)
		}
	}
}
