package connect

import (
	"context"

	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/analytics"
)

// Internal scheduler only. Do not call operationsStore.Ensure or its collection
// hooks. The existing read queries define eligibility and observation windows.
func (s *Store) briefing(ctx context.Context, subject string) (any, error) {
	allowed := func() bool {
		who, err := s.Identity(ctx, subject)
		return err == nil && who.Subject == subject && who.Admin
	}
	if !allowed() {
		return nil, ErrInactive
	}
	report, err := analytics.New(s.db).Report(ctx, subject, 7)
	if err != nil {
		return nil, err
	}
	if !allowed() {
		return nil, ErrInactive
	}
	return briefingProjection(report), nil
}

func briefingProjection(report analytics.Report) any {
	// No cohort rows, user histories, roles, labels, identifiers or addresses.
	type day struct {
		Date       string `json:"date"`
		Observed   bool   `json:"observed"`
		Registered int    `json:"registered"`
		Effective  int    `json:"effective"`
		Authors    int    `json:"authors"`
		Posts      int    `json:"posts"`
		Answers    int    `json:"answers"`
	}
	daily := make([]day, 0, len(report.Daily))
	for _, v := range report.Daily {
		daily = append(daily, day{v.Date, v.Observed, v.Registered, v.Effective, v.Authors, v.Posts, v.Answers})
	}
	return map[string]any{"as_of": report.AsOf, "first_full_day": report.FirstFullDay, "daily": daily}
}
