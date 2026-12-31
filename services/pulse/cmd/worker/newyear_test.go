package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/nanashiwang/meta-pulse/internal/job"
	"github.com/nanashiwang/meta-pulse/internal/ports"
	"github.com/nanashiwang/meta-pulse/internal/service"
)

func TestNewYearHintRequiresFinalNameAndNormalImport(t *testing.T) {
	dir := t.TempDir()
	prefix := fmt.Sprintf("%d-", ports.NewYear2027Round)
	for _, name := range []string{
		".temp", "1-3.json", prefix + "4.tmp", prefix + ".json", prefix + "0.json",
		prefix + "03.json", prefix + "+3.json", prefix + "3-copy.json", prefix + "18446744073709551616.json",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if hasPacketHint(dir) {
		t.Fatal("premature hint")
	}
	file := filepath.Join(dir, fmt.Sprintf("%d-3.json", ports.NewYear2027Round))
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if !hasPacketHint(dir) {
		t.Fatal("missing hint")
	}
	capture := &capturedGift{}
	if err := importGift(context.Background(), dir, filepath.Base(file), capture); err == nil || capture.n != 0 {
		t.Fatal("filename was treated as a receipt")
	}
	for i, cents := range []int64{1, 2_027, 2_558, 14_188} {
		data := fmt.Sprintf(`{"round":%d,"actor":1,"user":3,"forum":2,"flash":%d,"tickets":0}`, ports.NewYear2027Round, cents)
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := importGift(context.Background(), dir, filepath.Base(file), capture); err != nil || capture.n != i+1 || capture.v.Round != ports.NewYear2027Round || capture.v.Flash != cents || capture.v.Tickets != 0 {
			t.Fatalf("wrong packet import for %d cents: %v", cents, err)
		}
	}
}

func TestNewYearRejectsTicketsWithoutBlockingOrdinaryGift(t *testing.T) {
	dir := t.TempDir()
	write := func(round uint64, flash, tickets int64) {
		t.Helper()
		data, err := json.Marshal(struct {
			ports.GiftOrder
			User uint64 `json:"user"`
		}{ports.GiftOrder{Round: round, Actor: 1, Forum: 2, Flash: flash, Tickets: tickets}, 3})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d-3.json", round)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ flash, tickets int64 }{
		{0, 1}, {2_558, 1}, {14_188, 1}, {14_189, 0},
	} {
		write(3, tc.flash, tc.tickets)
		write(ports.NewYear2027Round, tc.flash, tc.tickets)
		capture := &capturedGift{}
		cursor := ""
		err := importGifts(context.Background(), dir, &cursor, capture)
		if err != errInvalidGiftReceipt || capture.n != 1 || capture.v.Round != 3 || capture.v.Tickets != tc.tickets || capture.v.Flash != tc.flash {
			t.Fatalf("invalid packet accepted or ordinary gift lost: %d cents, %d tickets", tc.flash, tc.tickets)
		}
	}
}

func TestNewYearHintsWakeOnlyDeliveryStagesDuringWindow(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, fmt.Sprintf("%d-3.json", ports.NewYear2027Round))
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	tasks := []job.Task{
		{Name: "limited_gift_inbox"}, {Name: "limited_gift_delivery"}, {Name: "settlement"},
		{Name: "limited_gift_usage"}, {Name: "reconciliation"}, {Name: "period_close"},
		{Name: "operations"}, {Name: "content_ingest"}, {Name: "dependencies"},
	}
	watchPacketHints(ctx, tasks, dir, time.Now().Add(-169*time.Hour))
	for _, task := range tasks {
		if task.Wake != nil {
			t.Fatal("expired window changed scheduling", task.Name)
		}
	}
	watchPacketHints(ctx, tasks, dir, time.Now().Add(-time.Hour))
	for _, task := range tasks[3:] {
		if task.Wake != nil {
			t.Fatal("unrelated task subscribed", task.Name)
		}
	}
	for _, task := range tasks[:3] {
		select {
		case <-task.Wake:
		case <-ctx.Done():
			t.Fatal("missing delivery hint", task.Name)
		}
	}
}

func TestNewYearRecoverySkipsLeasedAndMalformedOrders(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const round = ports.NewYear2027Round
	rows := sqlmock.NewRows([]string{"round_id", "user_id", "forum_user", "actor", "flash", "tickets"}).
		AddRow(round, 3, 13, 1, 2_027, 0).
		AddRow(round, 4, 14, 1, ports.NewYearMaxPacketCents, 1).
		AddRow(round, 5, 15, 1, ports.NewYearMaxPacketCents+1, 0)
	mock.ExpectQuery("SELECT .* FROM pulse_gift_order WHERE done=0").WillReturnRows(rows)
	mock.ExpectExec("UPDATE pulse_gift_order SET retry_at").WithArgs(round, 3).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("UPDATE pulse_gift_order SET retry_at").WithArgs(round, 4).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE pulse_gift_order SET retry_at").WithArgs(round, 5).WillReturnResult(sqlmock.NewResult(0, 1))
	// Neither the order leased elsewhere nor an old malformed order may reach issuance.
	if err := deliverGifts(context.Background(), nil, db); err != errInvalidGiftReceipt {
		t.Fatal("expected invalid receipt on recovery")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("unexpected recovery operations")
	}
}

func TestNewYearGreetingHintIndependentWindow(t *testing.T) {
	dir := t.TempDir()
	put := func(round uint64) {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d-7.json", round)), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(ports.NewYear2027Round)
	if hasEventHint(dir, false) {
		t.Fatal("expired roster sped up worker")
	}
	put(ports.Greeting2027Round)
	if !hasEventHint(dir, false) {
		t.Fatal("weeklong event not observed")
	}
}

type greetingTestGranter struct {
	*service.CommunityTicketService
	calls int
}

func (g *greetingTestGranter) GrantGiftFlash(_ context.Context, user, round uint64, amount int64) (service.CheckinFlashResult, error) {
	g.calls++
	if user != 42 || round != ports.Greeting2027Round || amount != 2027 {
		return service.CheckinFlashResult{}, fmt.Errorf("wrong gift")
	}
	return service.CheckinFlashResult{GrantID: "fixture"}, nil
}

func TestGreetingRecoveryReadsCompleteOrder(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const round = ports.Greeting2027Round
	rows := sqlmock.NewRows([]string{"round_id", "user_id", "forum_user", "actor", "flash", "tickets"}).
		AddRow(round, 42, 2, 2, 2027, 0).AddRow(round, 43, 3, 2, 2027, 0)
	mock.ExpectQuery("SELECT round_id,user_id,forum_user,actor,flash,tickets FROM pulse_gift_order").WillReturnRows(rows)
	mock.ExpectExec("UPDATE pulse_gift_order SET retry_at").WithArgs(round, 42).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO pulse_gift_delivery").WithArgs(round, 42, "fixture").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE pulse_gift_order SET done").WithArgs(round, 42).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE pulse_gift_order SET retry_at").WithArgs(round, 43).WillReturnResult(sqlmock.NewResult(0, 1))
	g := &greetingTestGranter{}
	if err := deliverGifts(context.Background(), g, db); err != errInvalidGiftReceipt || g.calls != 1 {
		t.Fatal(err, g.calls)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
