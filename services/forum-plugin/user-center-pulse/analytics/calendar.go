// Package analytics owns community operations projections, never reward facts.
package analytics

import (
	"maps"
	"slices"
	"time"
)

var Shanghai = time.FixedZone("Asia/Shanghai", 8*60*60)

// Add a year only after checking the full State Council notice. Each inclusive
// range and adjusted working weekend belongs to the specified Shanghai year.
type annualCalendar struct {
	holidays [][2]string
	makeup   []string
}

var calendars = map[int]annualCalendar{
	// 国办发明电〔2025〕7号 https://www.gov.cn/zhengce/content/202511/content_7047090.htm
	2026: {
		holidays: [][2]string{
			{"01-01", "01-03"}, {"02-15", "02-23"}, {"04-04", "04-06"}, {"05-01", "05-05"},
			{"06-19", "06-21"}, {"09-25", "09-27"}, {"10-01", "10-07"},
		},
		makeup: []string{"01-04", "02-14", "02-28", "05-09", "09-20", "10-10"},
	},
	// 国办发明电〔2026〕10号 https://www.gov.cn/zhengce/content/202611/content_7085101.htm
	2027: {
		holidays: [][2]string{
			{"01-01", "01-03"}, {"02-05", "02-13"}, {"04-03", "04-05"}, {"05-01", "05-05"},
			{"06-09", "06-09"}, {"09-15", "09-15"}, {"10-01", "10-07"},
		},
		makeup: []string{"01-31", "02-14", "05-08", "09-26", "10-09"},
	},
}

func calendarYears() []int { return slices.Sorted(maps.Keys(calendars)) }

func Day(t time.Time) string { return t.In(Shanghai).Format("2006-01-02") }
func StartDay(t time.Time) time.Time {
	t = t.In(Shanghai)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, Shanghai)
}

// Workday reports (working, covered); an unknown year is not a weekend rule.
func Workday(t time.Time) (bool, bool) {
	t = t.In(Shanghai)
	calendar, known := calendars[t.Year()]
	if !known {
		return false, false
	}
	md := t.Format("01-02")
	if slices.Contains(calendar.makeup, md) {
		return true, true
	}
	for _, r := range calendar.holidays {
		if md >= r[0] && md <= r[1] {
			return false, true
		}
	}
	return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday, true
}

// FirstWorkdays excludes registration day and never returns a partial sample.
func FirstWorkdays(registered time.Time) ([]string, bool) {
	days, _ := workdayWindow(registered)
	return days, days != nil
}

func workdayWindow(registered time.Time) (days []string, missingYear int) {
	days = make([]string, 0, 7)
	for d := StartDay(registered).AddDate(0, 0, 1); len(days) < 7; d = d.AddDate(0, 0, 1) {
		work, known := Workday(d)
		if !known {
			return nil, d.Year()
		}
		if work {
			days = append(days, Day(d))
		}
	}
	return days, 0
}
