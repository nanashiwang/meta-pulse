package main

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/nanashiwang/meta-pulse/internal/job"
	"github.com/nanashiwang/meta-pulse/internal/ports"
)

// A filename is only a scheduling hint. The regular inbox reader must still
// validate the receipt, and all existing worker gates and outbox leases apply.
func hasPacketHint(dir string) bool {
	return hasEventHint(dir, true)
}

func hasEventHint(dir string, includeSealed bool) bool {
	files, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	prefix := strconv.FormatUint(ports.NewYear2027Round, 10) + "-"
	greeting := strconv.FormatUint(ports.Greeting2027Round, 10) + "-"
	for _, f := range files {
		tail, ok := strings.CutPrefix(f.Name(), greeting)
		if !ok && includeSealed {
			tail, ok = strings.CutPrefix(f.Name(), prefix)
		}
		if !ok || !f.Type().IsRegular() {
			continue
		}
		// Match only the canonical positive decimal ID accepted by importGift.
		user, ok := strings.CutSuffix(tail, ".json")
		if !ok || user == "" || user[0] == '0' {
			continue
		}
		if _, err := strconv.ParseUint(user, 10, 64); err == nil {
			return true
		}
	}
	return false
}

// The three serial stages normally sleep between batches. While a claimed
// packet is present, coalesce hints instead of waiting three full intervals.
// No additional database polling when the private inbox has no such receipt.
func attachPacketHints(ctx context.Context, tasks []job.Task, dir string) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.FixedZone("Asia/Shanghai", 8*3600))
	watchPacketHints(ctx, tasks, dir, start)
}

func watchPacketHints(ctx context.Context, tasks []job.Task, dir string, start time.Time) {
	sealedEnd := start.Add(24*time.Hour + time.Minute)
	end := start.Add(7*24*time.Hour + time.Minute)
	if !time.Now().Before(end) {
		return
	}
	var signals []chan struct{}
	for i := range tasks {
		switch tasks[i].Name {
		case "limited_gift_inbox", "limited_gift_delivery", "settlement":
			signal := make(chan struct{}, 1)
			tasks[i].Wake = signal
			signals = append(signals, signal)
		}
	}
	go func() {
		timer := time.NewTimer(time.Until(start))
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			if !time.Now().Before(end) {
				return
			}
			if hasEventHint(dir, time.Now().Before(sealedEnd)) {
				for _, ch := range signals {
					select {
					case ch <- struct{}{}:
					default:
					}
				}
			}
			timer.Reset(time.Second)
		}
	}()
}
