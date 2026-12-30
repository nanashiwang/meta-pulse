package briefing

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// Run the actual loop on Go's simulated clock (initially 2000-01-01 08:00
// Beijing time). No wall-clock sleeps, servers, accounts or network requests.
func start(s *Server) func() {
	ctx, cancel := context.WithCancel(context.Background())
	go s.Run(ctx)
	synctest.Wait()
	return func() {
		cancel()
		synctest.Wait()
	}
}

func advance(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// synctest.Wait orders observations of completed callbacks. It does not
// order an earlier read before a later timer firing. Synchronize the test
// counters independently so a clock advance cannot race a map inspection.
func counters() map[string]*atomic.Int32 {
	return map[string]*atomic.Int32{"1001": {}, "1002": {}}
}

func TestClockWakeupRestartAndRetention(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		calls := counters()
		read := func(ctx context.Context, id string) (json.RawMessage, error) {
			calls[id].Add(1)
			if _, ok := ctx.Deadline(); !ok {
				t.Error("unbounded report read")
			}
			r := sample(time.Now())
			r["summary"] = "sensitive"
			r["daily"].([]map[string]any)[5]["effective"] = 987654
			return encode(r), nil
		}
		advance(24*time.Hour - 30*time.Second)
		s, mux := setup(t, dir, read)
		stop := start(s)
		defer func() { stop() }()
		settings(t, mux, "A", on)
		advance(29 * time.Second)
		if calls["1001"].Load() != 0 || calls["1002"].Load() != 0 {
			t.Fatal("read before 08:00")
		}
		advance(time.Second)
		if calls["1002"].Load() != 0 || calls["1001"].Load() != 1 {
			t.Fatalf("expected a background read at 08:00: %d / %d", calls["1001"].Load(), calls["1002"].Load())
		}
		got := settings(t, mux, "A", "")
		if !got.Enabled || len(got.Items) != 2 || got.Items[0].Date != "2000-01-01" || got.Items[1].Date != "1999-12-31" || got.Items[1].Effective != nil {
			t.Fatalf("wrong first briefing: %s", encode(got))
		}
		if raw := state(t, dir); strings.Contains(raw, "987654") || strings.Contains(raw, "1999-12-30") {
			t.Fatal("stored unobserved effective or older days")
		}
		serve(t, mux, request("GET", "member", ""), 403)
		if got := settings(t, mux, "B", ""); got.Enabled || len(got.Items) != 0 {
			t.Fatal("B saw A's cache")
		}
		advance(7 * time.Second)
		settings(t, mux, "B", on)
		synctest.Wait() // no tick or GET needed after opt-in
		if calls["1002"].Load() != 1 || calls["1001"].Load() != 1 {
			t.Fatalf("missing fast wakeup or repeated another subject: %d / %d", calls["1001"].Load(), calls["1002"].Load())
		}
		if got := settings(t, mux, "A", on); len(got.Items) != 2 {
			t.Fatal("idempotent opt-in lost the cache")
		}
		stop()
		s, mux = setup(t, dir, read)
		stop = start(s)
		if calls["1001"].Load() != 1 || calls["1002"].Load() != 1 || len(settings(t, mux, "A", "").Items) != 2 {
			t.Fatal("restart lost a success or reissued the read")
		}
		if got := settings(t, mux, "A", off); got.Enabled || len(got.Items) != 0 || len(settings(t, mux, "B", "").Items) != 2 {
			t.Fatal("opt-out did not isolate the cache")
		}
		stop()
		s, mux = setup(t, dir, read)
		stop = start(s)
		settings(t, mux, "A", on)
		advance(2 * time.Minute)
		if calls["1001"].Load() != 1 || len(settings(t, mux, "A", "").Items) != 0 {
			t.Fatal("off/on after restart bypassed today's success marker")
		}
		settings(t, mux, "B", off)
		if strings.Contains(state(t, dir), `"items"`) {
			t.Fatal("disabled cache survived on disk")
		}
		advance(8 * 24 * time.Hour)
		got = settings(t, mux, "A", "")
		if len(got.Items) != 7 || calls["1001"].Load() != 9 || calls["1002"].Load() != 1 || strings.Contains(state(t, dir), "1002") {
			t.Fatalf("retention or call count: %s %d / %d", encode(got), calls["1001"].Load(), calls["1002"].Load())
		}
		for n, row := range got.Items {
			if want := time.Now().UTC().Add(8*time.Hour).AddDate(0, 0, -1-n).Format(time.DateOnly); row.Date != want {
				t.Fatalf("date %d = %s, want %s", n, row.Date, want)
			}
		}
	})
}

func TestBackoffAndFailureIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		calls := counters()
		read := func(ctx context.Context, id string) (json.RawMessage, error) {
			calls[id].Add(1)
			if id == "1001" {
				switch calls[id].Load() {
				case 1:
					return encode(sample(time.Now())), errors.New("sensitive role revoked")
				case 2:
					return encode(sample(time.Now().Add(-24 * time.Hour))), nil
				case 3:
					panic("sensitive adapter failure")
				case 4:
					<-ctx.Done()
				}
			}
			return goodReport(ctx, id)
		}
		s, mux := setup(t, dir, read)
		settings(t, mux, "A", on)
		settings(t, mux, "B", on)
		stop := start(s)
		if calls["1001"].Load() != 1 || calls["1002"].Load() != 1 || len(settings(t, mux, "B", "").Items) != 2 {
			t.Fatal("one account blocked another")
		}
		settings(t, mux, "A", off)
		settings(t, mux, "A", on)
		stop()
		s, mux = setup(t, dir, read)
		defer start(s)()
		for n := 1; n <= 4; n++ {
			advance(retryDelay - time.Second)
			if calls["1001"].Load() != int32(n) || len(settings(t, mux, "A", "").Items) != 0 {
				t.Fatalf("failure %d leaked a report or retried too soon: %d", n, calls["1001"].Load())
			}
			advance(time.Second)
		}
		if calls["1001"].Load() != 5 || calls["1002"].Load() != 1 || len(settings(t, mux, "A", "").Items) != 2 {
			t.Fatalf("did not recover independently: %d", calls["1001"].Load())
		}
		state(t, dir)
	})
}

func TestCancelInFlightAndConcurrentEnable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var inFlight context.Context
		var calls atomic.Int32
		s, mux := setup(t, t.TempDir(), func(ctx context.Context, id string) (json.RawMessage, error) {
			calls.Add(1)
			inFlight = ctx
			<-release // emulate a late success even after cancellation
			return goodReport(ctx, id)
		})
		stop := start(s)
		defer stop()
		go s.Run(t.Context()) // accidental duplicate Run must not start another worker
		var wg sync.WaitGroup
		for range 16 {
			wg.Go(func() {
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, request("POST", "A", on))
				if w.Code != 200 {
					t.Errorf("concurrent enable: %d", w.Code)
				}
			})
		}
		wg.Wait()
		synctest.Wait()
		if calls.Load() != 1 || inFlight.Err() != nil {
			t.Fatal("expected a single active read")
		}
		settings(t, mux, "A", off)
		if inFlight.Err() == nil {
			t.Fatal("opt-out did not cancel read")
		}
		settings(t, mux, "A", on)
		close(release)
		synctest.Wait()
		if got := settings(t, mux, "A", ""); calls.Load() != 1 || !got.Enabled || len(got.Items) != 0 {
			t.Fatal("stale in-flight result survived opt-out and re-enable")
		}
	})
}

func TestDiscardReadAcrossMidnightAndShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		advance(16*time.Hour - time.Second)
		var calls atomic.Int32
		s, mux := setup(t, t.TempDir(), func(ctx context.Context, id string) (json.RawMessage, error) {
			calls.Add(1)
			raw, _ := goodReport(ctx, id)
			if calls.Load() == 1 {
				time.Sleep(2 * time.Second)
			} else {
				<-ctx.Done()
			}
			return raw, nil
		})
		settings(t, mux, "A", on)
		stop := start(s)
		advance(8 * time.Hour)
		if calls.Load() != 1 || len(settings(t, mux, "A", "").Items) != 0 {
			t.Fatal("cross-midnight results must not be stored")
		}
		advance(time.Second)
		stop()
		advance(24 * time.Hour)
		if calls.Load() != 2 || len(settings(t, mux, "A", "").Items) != 0 {
			t.Fatal("shutdown published a late result or scheduler did not stop")
		}
	})
}

func TestColdStartWithoutPageAndFailedRefresh(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		_, mux := setup(t, dir, goodReport)
		settings(t, mux, "A", on)
		var calls atomic.Int32
		read := func(ctx context.Context, id string) (json.RawMessage, error) {
			calls.Add(1)
			if calls.Load() == 2 {
				return encode(sample(time.Now().Add(-24 * time.Hour))), nil
			}
			return goodReport(ctx, id)
		}
		// No request and no queued wakeup on this new server.
		s, mux := setup(t, dir, read)
		stop := start(s)
		if calls.Load() != 1 || !strings.Contains(state(t, dir), "1999-12-31") {
			t.Fatal("persisted opt-in was not processed on startup")
		}
		first := settings(t, mux, "A", "")
		advance(24 * time.Hour)
		stop()
		s, mux = setup(t, dir, read)
		defer start(s)()
		if calls.Load() != 2 || string(encode(settings(t, mux, "A", ""))) != string(encode(first)) {
			t.Fatal("a failed refresh replaced the last good cache or lost its retry window")
		}
		advance(retryDelay)
		if got := settings(t, mux, "A", ""); calls.Load() != 3 || len(got.Items) != 3 || got.Items[0].Date != "2000-01-01" {
			t.Fatal("retry did not merge the two overlapping dates")
		}
	})
}
