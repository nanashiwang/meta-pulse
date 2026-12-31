package events

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"testing"
	"time"
)

func nyPacket(user, external string, usage, contribution, admin int64) NewYearRecipient {
	return NewYearRecipient{
		NewYearAllocation: NewYearAllocation{
			UserID: user, UsageCents: usage, ContributionCents: contribution,
			TotalCents: usage + contribution + admin,
		},
		ExternalID: external,
		AdminCents: admin,
	}
}

func nyRecipient(user, external string, usage, contribution int64) NewYearRecipient {
	return nyPacket(user, external, usage, contribution, 0)
}

func nyAdminRecipient(user, external string) NewYearRecipient {
	return nyPacket(user, external, 0, 0, NewYearAdminCents)
}

// These are fixed cents and counts, not weights. IDs and contribution recipients
// are synthetic; the last fourteen ordinary rows also exercise merged packets.
func nyFullBudgetRows() []NewYearRecipient {
	rows := []NewYearRecipient{nyAdminRecipient("1", "41"), nyAdminRecipient("7", "47")}
	id := 100
	for _, group := range []struct {
		cents int64
		count int
	}{
		{58, 261}, {117, 58}, {147, 62}, {205, 77}, {293, 41},
		{409, 26}, {584, 31}, {936, 7}, {2_770, 4}, {11_688, 5},
	} {
		for i := 0; i < group.count; i++ {
			var contribution int64
			if id >= 100+572-NewYearContributorLimit {
				contribution = NewYearContributionCents
			}
			rows = append(rows, nyRecipient(strconv.Itoa(id), strconv.Itoa(id+40), group.cents, contribution))
			id++
		}
	}
	return rows
}

func TestNewYearStoreWindows(t *testing.T) {
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		{NewYearFreezeAt(), "2026-12-31T00:00:00+08:00"},
		{NewYearOpenAt(), "2027-01-01T00:00:00+08:00"},
		{NewYearEndAt(), "2027-01-02T00:00:00+08:00"},
	} {
		if tc.at.Format(time.RFC3339) != tc.want {
			t.Fatal("wrong Beijing boundary", tc.at)
		}
	}
	for _, at := range []time.Time{
		NewYearFreezeAt().Add(-time.Nanosecond), NewYearFreezeAt(),
		NewYearFreezeAt().Add(12 * time.Hour), NewYearOpenAt().Add(-time.Nanosecond),
	} {
		s := &Store{Now: func() time.Time { return at.UTC() }}
		want := NewYearState{Phase: "waiting", ServerTimeMS: at.UnixMilli()}
		for _, read := range []func(context.Context, string) (NewYearState, error){s.NewYearStatus, s.ClaimNewYear} {
			for _, user := range []string{"", "2"} {
				if got, err := read(context.Background(), user); err != nil || got != want {
					t.Fatal("unexpected pre-open status", got, err)
				}
			}
		}
	}
}

func TestNewYearStoreValidateCompleteBatch(t *testing.T) {
	if NewYearMaxUsageCents != 11_688 || NewYearMaxPacketCents != 14_188 ||
		NewYearContributorLimit != 14 || NewYearContributionCents != 2_500 ||
		NewYearAdminLimit != 2 || NewYearAdminCents != 2_027 || NewYearAdminCap != 4_054 ||
		NewYearUsageCap != 163_646 || NewYearContributionCap != 35_000 || NewYearTotalCap != 202_700 {
		t.Fatal("unexpected fixed packet or pool limits")
	}
	for _, rows := range [][]NewYearRecipient{
		{nyRecipient("2", "42", NewYearMaxUsageCents, 0)},
		{nyRecipient("3", "43", NewYearMaxUsageCents, NewYearContributionCents)},
		{nyRecipient("2", "42", 0, NewYearContributionCents)},
		{nyAdminRecipient("1", "41"), nyAdminRecipient("7", "47")},
	} {
		if _, err := validateNewYear(rows); err != nil {
			t.Fatal("valid small batch rejected", err)
		}
	}
	full := nyFullBudgetRows()
	b, err := validateNewYear(full)
	if err != nil || len(full) != 574 || len(b.byUser) != 574 ||
		b.usage != 163_646 || b.contribution != 35_000 || b.admin != 4_054 ||
		b.usage+b.contribution+b.admin != NewYearTotalCap {
		t.Fatal("full budget should be valid with independent pools", err)
	}
	// Omit the other pool(s) so that only one limit is exceeded at a time.
	admins, ordinary := full[:NewYearAdminLimit], full[NewYearAdminLimit:]
	one := nyRecipient("2", "42", 1, 0)
	badTotal := one
	badTotal.TotalCents++
	badAdminTotal := nyAdminRecipient("7", "47")
	badAdminTotal.TotalCents--
	for name, rows := range map[string][]NewYearRecipient{
		"empty":                    nil,
		"zero":                     {nyRecipient("2", "42", 0, 0)},
		"negative usage":           {nyRecipient("2", "42", -1, 2_500)},
		"negative contribution":    {nyRecipient("2", "42", 10, -1)},
		"wrong contribution":       {nyRecipient("2", "42", 0, 2_499)},
		"double contribution":      {nyRecipient("2", "42", 0, 5_000)},
		"wrong total":              {badTotal},
		"overflow":                 {nyRecipient("2", "42", math.MaxInt64, 2_500)},
		"duplicate user":           {one, nyRecipient("2", "43", 1, 0)},
		"duplicate external":       {one, nyRecipient("3", "42", 1, 0)},
		"unbound admin":            {nyAdminRecipient("7", "")},
		"duplicate admin user":     {one, nyAdminRecipient("2", "52")},
		"duplicate admin external": {one, nyAdminRecipient("7", "42")},
		"individual usage cap":     {nyRecipient("2", "42", NewYearMaxUsageCents+1, 0)},
		"merged packet cap":        {nyRecipient("2", "42", NewYearMaxUsageCents+1, 2_500)},
		"negative admin":           {nyPacket("7", "47", 10, 0, -1)},
		"wrong admin share":        {nyPacket("7", "47", 0, 0, 2_026)},
		"wrong admin total":        {badAdminTotal},
		"admin with usage":         {nyPacket("7", "47", 1, 0, NewYearAdminCents)},
		"admin with contribution":  {nyPacket("7", "47", 0, 2_500, NewYearAdminCents)},
		"usage cap":                append([]NewYearRecipient{one}, ordinary...),
		"contributor limit":        append([]NewYearRecipient{nyRecipient("2", "42", 0, 2_500)}, ordinary...),
		"admin limit":              append([]NewYearRecipient{nyAdminRecipient("10", "50")}, admins...),
		"total cap":                append(full, one),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := validateNewYear(rows); !errors.Is(err, ErrInvalid) {
				t.Fatal("malformed batch accepted", err)
			}
		})
	}
	for _, id := range []string{"", "0", "01", " 1", "1 ", "+1", "-1", "1.0", "1e1", "18446744073709551616"} {
		rows := []NewYearRecipient{
			nyRecipient(id, "42", 1, 0), nyRecipient("2", id, 1, 0),
			nyAdminRecipient(id, "47"), nyAdminRecipient("7", id),
		}
		for _, row := range rows {
			if _, err := validateNewYear([]NewYearRecipient{row}); err == nil {
				t.Error("noncanonical identity accepted")
			}
		}
	}
}

func TestNewYearStoreConfirmAmount(t *testing.T) {
	s := &Store{} // Invalid amounts must be rejected before opening a transaction.
	for _, amount := range []int64{-1, 0, NewYearMaxPacketCents + 1, NewYearTotalCap} {
		item := NewYearDelivery{Actor: "1", UserID: "2", ExternalID: "42", AmountCents: amount}
		if err := s.ConfirmNewYear(context.Background(), item); !errors.Is(err, ErrInvalid) {
			t.Fatalf("confirmation of %d: want invalid, got %v", amount, err)
		}
	}
}

func TestNewYearStoreJSON(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  string
	}{
		{NewYearState{FirstClaim: true, Phase: "pending", ServerTimeMS: 123, TotalCents: 0}, `{"phase":"pending","server_time_ms":123,"total_cents":0}`},
		{NewYearState{Phase: "paid", ServerTimeMS: 234, TotalCents: 100, AmountCents: 10}, `{"phase":"paid","server_time_ms":234,"total_cents":100,"amount_cents":10}`},
		{nyRecipient("2", "42", 1, 0), `{}`},
		{nyAdminRecipient("7", "47"), `{}`},
		{NewYearDelivery{Actor: "1", UserID: "2", ExternalID: "42", AmountCents: 1}, `{}`},
	} {
		if data, err := json.Marshal(tc.value); err != nil || string(data) != tc.want {
			t.Fatalf("unexpected public projection for %T", tc.value)
		}
	}
}
