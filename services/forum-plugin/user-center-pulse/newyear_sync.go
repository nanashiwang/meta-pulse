package pulse_user_center

import (
	"context"
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/events"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/rewarddelivery"
	"github.com/segmentfault/pacman/log"
)

func publishNewYear(ctx context.Context, s *events.Store, path string) error {
	data, err := readNewYearInput(path)
	if err != nil {
		return err
	}
	rows, err := parseNewYear(data, s.Now())
	if err != nil {
		return err
	}
	actor := os.Getenv(newYearActorEnv)
	if !canonicalCommunityID(actor) {
		return events.ErrInvalid
	}
	for _, r := range rows {
		if r.UserID == actor && r.AdminCents != events.NewYearAdminCents {
			return events.ErrForbidden
		}
	}
	// The Store checks the live administrator role inside the freeze transaction.
	return s.FreezeNewYear(ctx, actor, rows)
}

type newYearSync func(context.Context, uint64, uint64, uint64, string, int64, int64) (giftSettlement, bool, error)

// A committed receipt is the only source of the recipient and amount.
// A timeout leaves it pending. Both paths project the same immutable order.
func deliverNewYear(ctx context.Context, s *events.Store, item events.NewYearDelivery, sync newYearSync) error {
	return deliverPacket(ctx, rewarddelivery.NewYear2027, item, sync, s.ConfirmNewYear)
}

func deliverPacket(ctx context.Context, round uint64, item events.NewYearDelivery, sync newYearSync, confirm func(context.Context, events.NewYearDelivery) error) error {
	user, err := strconv.ParseUint(item.UserID, 10, 64)
	if err != nil || user == 0 {
		return events.ErrInvalid
	}
	actor, err := strconv.ParseUint(item.Actor, 10, 64)
	if err != nil || actor == 0 || !canonicalCommunityID(item.ExternalID) || item.AmountCents < 1 || item.AmountCents > events.NewYearMaxPacketCents {
		return events.ErrInvalid
	}
	paid, valid, err := sync(ctx, round, user, actor, item.ExternalID, item.AmountCents, 0)
	if err != nil {
		return err
	}
	if !valid {
		return events.ErrForbidden
	}
	if paid.Flash {
		return confirm(ctx, item)
	}
	return nil
}

func syncNewYearBatch(ctx context.Context, s *events.Store, after *string, sync newYearSync) (int, error) {
	return syncPacketBatch(ctx, s, after, sync, s.PendingNewYear, deliverNewYear)
}

func syncPacketBatch(ctx context.Context, s *events.Store, after *string, sync newYearSync,
	pending func(context.Context, string, int) ([]events.NewYearDelivery, error),
	deliver func(context.Context, *events.Store, events.NewYearDelivery, newYearSync) error) (int, error) {
	const pageSize = 32
	work, err := pending(ctx, *after, pageSize)
	if err != nil {
		return 0, err
	}
	var first error
	for _, item := range work {
		if ctx.Err() != nil {
			return len(work), ctx.Err()
		}
		*after = item.UserID
		if err = deliver(ctx, s, item, sync); err != nil && first == nil {
			first = err
		}
	}
	if len(work) < pageSize {
		*after = ""
	}
	return len(work), first
}

// Independent of browser visits and the regular gift/award loops. Restarting
// during the freeze window verifies the same file; a late startup can only
// reconcile packets already claimed, never publish or claim on anyone's behalf.
func (uc *UserCenter) newYearLoop(path string) {
	var after string
	var nextWarning time.Time
	frozen := false
	for {
		now := time.Now()
		if now.Before(events.NewYearFreezeAt()) {
			time.Sleep(min(events.NewYearFreezeAt().Sub(now), time.Minute))
			continue
		}
		if frozen && now.Before(events.NewYearOpenAt()) {
			time.Sleep(min(events.NewYearOpenAt().Sub(now), time.Minute))
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		s, err := uc.communityEventStore(ctx)
		delay := 2 * time.Second
		if err == nil {
			if now.Before(events.NewYearOpenAt()) {
				err = publishNewYear(ctx, s, path)
				frozen = err == nil
				if errors.Is(err, os.ErrNotExist) {
					err = nil
				}
			} else {
				fromStart := after == ""
				var n int
				n, err = syncNewYearBatch(ctx, s, &after, uc.syncRewardReceipt)
				if err == nil && fromStart && n == 0 && now.After(events.NewYearEndAt().Add(time.Minute)) {
					cancel()
					return
				}
				if after != "" {
					delay = 250 * time.Millisecond
				}
			}
		}
		cancel()
		if err != nil && !now.Before(nextWarning) {
			log.Warn("new year packet processing deferred; no partial batch or unconfirmed credit is displayed")
			nextWarning = now.Add(time.Minute)
		}
		time.Sleep(delay)
	}
}
