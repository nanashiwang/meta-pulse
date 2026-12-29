package briefing

import (
	"context"
	"time"
)

// Contemporary Beijing civil time, including in images without zoneinfo.
var beijing = time.FixedZone("UTC+8", 8*60*60)

const (
	retryDelay  = 15 * time.Minute
	readTimeout = 10 * time.Second
)

func morning(now time.Time) time.Time {
	y, m, d := now.In(beijing).Date()
	return time.Date(y, m, d, 8, 0, 0, 0, beijing)
}

// Run checks on startup, on opt-in and at minute boundaries until canceled.
// A single worker bounds report load, including when multiple admins opt in.
func (s *Server) Run(ctx context.Context) {
	if !s.runner.TryLock() {
		return
	}
	defer s.runner.Unlock()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-s.wake:
		}
		if ctx.Err() != nil {
			return
		}
		s.scan(ctx)
		now := time.Now()
		timer.Reset(now.Truncate(time.Minute).Add(time.Minute).Sub(now))
	}
}

func (s *Server) scan(ctx context.Context) {
	s.mu.Lock()
	now := time.Now()
	s.store.prune(now.Unix())
	accounts := s.store.accounts // immutable snapshot; recheck before reserving
	s.mu.Unlock()
	if now.Before(morning(now)) {
		return
	}
	for id, a := range accounts {
		if ctx.Err() != nil {
			return
		}
		if a.Enabled && a.Next <= now.Unix() {
			s.generate(ctx, id)
		}
	}
}

func (s *Server) generate(parent context.Context, id string) {
	s.mu.Lock()
	now := time.Now()
	today := morning(now)
	a := s.store.accounts[id]
	if !a.Enabled || a.Next > now.Unix() || now.Before(today) || parent.Err() != nil {
		s.mu.Unlock()
		return
	}
	// Persist the retry floor *before* reading. Failures, restarts and rapid
	// off/on cycles cannot drive the upstream in a tight loop. A broken store
	// never causes a read whose result we already know we cannot save.
	a.Next = now.Add(retryDelay).Unix()
	if s.store.put(id, a) != nil {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(parent, readTimeout)
	s.reading, s.cancel = id, cancel
	s.mu.Unlock()

	fresh := s.fetch(ctx, id, today)

	s.mu.Lock()
	defer s.mu.Unlock()
	defer cancel()
	s.reading, s.cancel = "", nil
	// Opt-out cancels this exact read even if the subject has already opted
	// back in. Neither late results nor reads spanning midnight can publish.
	if ctx.Err() != nil || fresh == nil || !s.store.accounts[id].Enabled || !today.Equal(morning(time.Now())) {
		return
	}
	a.Next = today.AddDate(0, 0, 1).Unix()
	a.Items = merge(fresh, a.Items)
	// A failed atomic replacement leaves the old items and retry floor intact.
	_ = s.store.put(id, a)
}

func (s *Server) fetch(ctx context.Context, id string, today time.Time) (items []item) {
	// Contain adapter failures without logging errors, panics or raw reports.
	defer func() {
		if recover() != nil {
			items = nil
		}
	}()
	if ctx.Err() != nil {
		return nil
	}
	raw, err := s.read(ctx, id)
	if err != nil || ctx.Err() != nil {
		return nil
	}
	return project(raw, today)
}
