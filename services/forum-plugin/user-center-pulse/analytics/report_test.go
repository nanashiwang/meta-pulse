package analytics

import (
	"slices"
	"testing"
)

func TestWeeklySupply(t *testing.T) {
	for _, tt := range []struct {
		name   string
		counts []int
		repeat int
		top    Ratio
	}{
		{"empty", nil, 0, Ratio{}},
		{"one", []int{1}, 0, Ratio{1, 1}},
		{"same-day repeats", []int{2, 4}, 2, Ratio{6, 6}},
		{"exactly three", []int{2, 1, 1}, 1, Ratio{4, 4}},
		{"tie at third", []int{1, 3, 2, 5, 2}, 4, Ratio{10, 13}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			acts := []activity{
				{"outside", "2026-12-28", "question"}, {"today", "2027-01-05", "question"},
				{"reader", "2027-01-01", "read"}, {"visitor", "2027-01-04", "visit"},
				{"reply", "2026-12-29", "answer"}, {"reply", "2027-01-04", "answer"},
			}
			for i, n := range tt.counts {
				for range n {
					acts = append(acts, activity{string(rune('a' + i)), "2026-12-29", "question"})
				}
			}
			var s Summary
			ids := s.weeklySupply(acts, "2026-12-29", "2027-01-05")
			if len(ids) != len(tt.counts) || slices.Contains(ids, "reply") || s.Authors7 != len(ids) || s.RepeatAuthors7 != tt.repeat || s.Top3PostShare7 != tt.top || s.Posts7 != tt.top.Denominator || s.Answers7 != 2 || s.Answerers7 != 1 {
				t.Fatalf("wrong weekly supply: %+v, authors %v", s, ids)
			}
		})
	}
}
