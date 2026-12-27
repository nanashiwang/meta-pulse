package analytics

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func date(v string) time.Time {
	t, e := time.ParseInLocation("2006-01-02 15:04:05", v, Shanghai)
	if e != nil {
		panic(e)
	}
	return t
}
func TestStatutoryWorkdays(t *testing.T) {
	for d, want := range map[string]bool{"2026-01-02": false, "2026-01-04": true, "2026-02-14": true, "2026-02-23": false, "2026-02-28": true, "2026-05-09": true, "2026-09-20": true, "2026-10-07": false, "2026-10-10": true, "2026-10-11": false} {
		got, known := Workday(date(d + " 00:00:00"))
		if !known || got != want {
			t.Fatal(d, got, known)
		}
	}
	got, known := FirstWorkdays(date("2026-09-30 23:59:59"))
	want := []string{"2026-10-08", "2026-10-09", "2026-10-10", "2026-10-12", "2026-10-13", "2026-10-14", "2026-10-15"}
	if !known || !slices.Equal(got, want) {
		t.Fatal(got, known)
	}
	if Day(time.Date(2026, 10, 1, 16, 0, 0, 0, time.UTC)) != "2026-10-02" {
		t.Fatal("Shanghai midnight")
	}
}
func TestCohortMaturityDedupAndExactDay(t *testing.T) {
	start := date("2026-09-30 00:00:00")
	users := []registration{{"2", start.Unix()}, {"3", start.Unix()}}
	acts := []activity{{"2", "2026-10-07", "read"}, {"2", "2026-10-07", "question"}, {"3", "2026-10-06", "read"}, {"3", "2026-10-07", "visit"}, {"2", "2026-10-10", "read"}, {"2", "2026-10-10", "answer"}}
	daily, c := aggregate(users, acts, start, date("2026-10-16 00:00:00"), start)
	if *c[0].D7 != (Ratio{1, 2}) || c[0].D30 != nil || c[0].WorkdayActiveDays != 1 || c[0].WorkdayDistribution[0] != 1 || c[0].WorkdayDistribution[1] != 1 {
		t.Fatalf("bad cohort %+v", c[0])
	}
	if daily[7].Active != 2 || daily[7].Effective != 1 {
		t.Fatal(daily[7])
	}
	_, c = aggregate(users, acts, start, date("2026-10-07 00:00:00"), start)
	if c[0].D7 != nil || c[0].WorkdaysMature {
		t.Fatal("immature cohort")
	}
	_, c = aggregate(users, acts, start, date("2026-10-16 00:00:00"), start.AddDate(0, 0, 1))
	if c[0].D1 != nil || c[0].D7 != nil || c[0].WorkdaysMature {
		t.Fatal("missing historic observations")
	}
}

func TestCalendarData(t *testing.T) {
	years := calendarYears()
	if !slices.Equal(years, []int{2026, 2027}) {
		t.Fatalf("unexpected coverage %v", years)
	}
	years[0] = 0
	if calendarYears()[0] != 2026 {
		t.Fatal("coverage leaked shared state")
	}
	for year, cal := range calendars {
		parse := func(md string) time.Time {
			t.Helper()
			d, err := time.ParseInLocation(time.DateOnly, fmt.Sprintf("%04d-%s", year, md), Shanghai)
			if err != nil {
				t.Fatal(err)
			}
			return d
		}
		if len(cal.holidays) == 0 {
			t.Fatalf("%d has no holiday data", year)
		}
		var last time.Time
		for _, r := range cal.holidays {
			from, to := parse(r[0]), parse(r[1])
			if from.After(to) || !from.After(last) {
				t.Fatalf("%d invalid or overlapping holiday range %v", year, r)
			}
			last = to
		}
		seen := map[string]bool{}
		for _, md := range cal.makeup {
			d := parse(md)
			if seen[md] || (d.Weekday() != time.Saturday && d.Weekday() != time.Sunday) {
				t.Fatalf("%d invalid or duplicate adjusted weekend %s", year, md)
			}
			seen[md] = true
			for _, r := range cal.holidays {
				if md >= r[0] && md <= r[1] {
					t.Fatalf("%d %s marked as both holiday and workday", year, md)
				}
			}
		}
	}
}

func TestWorkdays2027Notice(t *testing.T) {
	// Weekday exceptions and adjusted weekends, independently of the ranges in calendar.go.
	off := []string{"01-01", "02-05", "02-08", "02-09", "02-10", "02-11", "02-12", "04-05", "05-03", "05-04", "05-05", "06-09", "09-15", "10-01", "10-04", "10-05", "10-06", "10-07"}
	on := []string{"01-31", "02-14", "05-08", "09-26", "10-09"}
	for d := date("2027-01-01 00:00:00"); d.Year() == 2027; d = d.AddDate(0, 0, 1) {
		md := d.Format("01-02")
		weekday := d.Weekday() >= time.Monday && d.Weekday() <= time.Friday
		want := slices.Contains(on, md) || (weekday && !slices.Contains(off, md))
		if work, known := Workday(d.UTC()); !known || work != want {
			t.Errorf("%s (Shanghai midnight) got %t/%t, want work=%t", md, work, known, want)
		}
	}
}

func TestFirstWorkdaysAcrossNewYear(t *testing.T) {
	for _, tt := range []struct {
		registered string
		want       []string
	}{
		{"2026-12-22", []string{"2026-12-23", "2026-12-24", "2026-12-25", "2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31"}},
		{"2026-12-23", []string{"2026-12-24", "2026-12-25", "2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31", "2027-01-04"}},
		{"2026-12-30", []string{"2026-12-31", "2027-01-04", "2027-01-05", "2027-01-06", "2027-01-07", "2027-01-08", "2027-01-11"}},
		{"2026-12-31", []string{"2027-01-04", "2027-01-05", "2027-01-06", "2027-01-07", "2027-01-08", "2027-01-11", "2027-01-12"}},
		{"2027-01-29", []string{"2027-01-31", "2027-02-01", "2027-02-02", "2027-02-03", "2027-02-04", "2027-02-14", "2027-02-15"}},
	} {
		got, known := FirstWorkdays(date(tt.registered + " 00:00:00").UTC())
		if !known || !slices.Equal(got, tt.want) {
			t.Errorf("registered %s: got %v, covered %v; want %v", tt.registered, got, known, tt.want)
		}
	}
}

func TestCrossYearCohortMaturityAndMissingCoverage(t *testing.T) {
	start := date("2026-12-23 00:00:00")
	users := []registration{{"2", start.Unix()}, {"3", start.Unix()}}
	acts := []activity{
		{"2", "2026-12-23", "question"}, {"2", "2026-12-24", "read"}, {"2", "2026-12-30", "answer"},
		{"2", "2027-01-04", "question"}, {"2", "2027-01-04", "answer"},
		{"3", "2027-01-01", "read"}, {"3", "2027-01-04", "visit"},
	}
	for _, today := range []string{"2026-12-31", "2027-01-04", "2027-01-05"} {
		_, cohorts := aggregate(users, acts, start, date(today+" 00:00:00"), start)
		c := cohorts[0]
		if !c.WorkdaysKnown || c.MissingCalendarYear != 0 || c.WorkdayEnd != "2027-01-04" || c.D7 == nil || *c.D7 != (Ratio{1, 2}) {
			t.Fatalf("%s coverage or D7 %+v", today, c)
		}
		if today < "2027-01-05" {
			if c.WorkdaysMature || c.WorkdayUsers != 0 || c.WorkdayDistribution != [8]int{} {
				t.Fatalf("%s partial window leaked: %+v", today, c)
			}
		} else if !c.WorkdaysMature || c.WorkdayUsers != 2 || c.WorkdayActiveDays != 3 || c.WorkdayDistribution != [8]int{1, 0, 0, 1} {
			t.Fatalf("%s mature cohort %+v", today, c)
		}
	}

	start = date("2027-12-23 00:00:00")
	if days, covered := FirstWorkdays(start); covered || days != nil {
		t.Fatalf("partial days leaked: %v", days)
	}
	if work, known := Workday(date("2028-01-03 00:00:00")); known || work {
		t.Fatal("uncovered weekday must not be classified")
	}
	_, cohorts := aggregate([]registration{{"2", start.Unix()}}, []activity{{"2", "2027-12-30", "read"}}, start, date("2028-01-24 00:00:00"), start)
	c := cohorts[0]
	if c.WorkdaysKnown || c.WorkdaysMature || c.MissingCalendarYear != 2028 || c.WorkdayEnd != "" || c.WorkdayUsers != 0 || c.WorkdayDistribution != [8]int{} {
		t.Fatalf("unknown year %+v", c)
	}
	if c.D1 == nil || c.D7 == nil || *c.D7 != (Ratio{1, 1}) || c.D30 == nil || *c.D30 != (Ratio{0, 1}) {
		t.Fatalf("calendar-day retention must stay independent: %+v", c)
	}
}
