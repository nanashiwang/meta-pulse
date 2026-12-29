package connect

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/analytics"
)

func TestInternalBriefingDeniedBeforeAnalytics(t *testing.T) {
	s, f := setup(t)
	if v, err := s.Read(t.Context(), Query{subject, "daily_briefing", 1}); v != nil || !errors.Is(err, ErrInactive) || f.reads != 0 || f.checks != 1 {
		t.Fatal("non-admin reached report")
	}
	if (Query{subject, "daily_briefing", 2}).Valid() {
		t.Fatal("unexpected paging")
	}
	report := analytics.Report{AsOf: "2026-12-29", FirstFullDay: "2026-12-27", Daily: []analytics.Daily{{Date: "2026-12-29", Observed: true, Effective: 3, Visitors: 777}}}
	raw, _ := json.Marshal(briefingProjection(report))
	if strings.Contains(string(raw), "777") || strings.Contains(string(raw), "summary") || !strings.Contains(string(raw), `"effective":3`) {
		t.Fatal("invalid daily projection")
	}
}
