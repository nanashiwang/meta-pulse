package events

// NewYearAllocation is a preassigned amount, not a weight. All values are
// integer hundredths. TotalCents includes any exclusive administrator share.
type NewYearAllocation struct {
	UserID            string
	UsageCents        int64
	ContributionCents int64
	TotalCents        int64
}
