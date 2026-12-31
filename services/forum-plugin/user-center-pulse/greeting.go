package pulse_user_center

import (
	"context"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/events"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/rewarddelivery"
	"github.com/segmentfault/pacman/log"
)

// Deliberately independent of the sealed event and its private input.
func greetingEnabled() bool { return os.Getenv("METAR_COMMUNITY_GREETING_2027") == "1" }

func (uc *UserCenter) greetingHandler(session func(*gin.Context) (string, error), site func() string, participate bool) gin.HandlerFunc {
	return uc.packetHandler(session, site, participate, greetingEnabled, func(ctx context.Context, s *events.Store, user string) (any, error) {
		return greetingParticipation(ctx, s, user, participate, uc.syncRewardReceipt)
	})
}

func greetingParticipation(ctx context.Context, s *events.Store, user string, participate bool, sync newYearSync) (events.GreetingState, error) {
	state, err := s.Greeting(ctx, user, participate)
	if err != nil || state.First == nil {
		return state, err
	}
	attempt, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if deliverGreeting(attempt, s, *state.First, sync) == nil {
		if current, e := s.Greeting(ctx, user, false); e == nil {
			return current, nil
		}
	}
	// A durable entry exists even when the browser goes away or the first handoff fails.
	return state, nil
}

func deliverGreeting(ctx context.Context, s *events.Store, item events.NewYearDelivery, sync newYearSync) error {
	if item.AmountCents != events.GreetingCents || item.Actor != item.UserID {
		return events.ErrInvalid
	}
	return deliverPacket(ctx, rewarddelivery.Greeting2027, item, sync, s.ConfirmGreeting)
}

// The regular recovery path outlives the visible campaign. Disabling new
// participation or restarting after the deadline cannot lose prior entries.
func (uc *UserCenter) greetingLoop() {
	var after string
	var warn time.Time
	for {
		now := time.Now()
		if now.Before(events.GreetingOpens()) {
			time.Sleep(min(time.Until(events.GreetingOpens()), time.Minute))
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		s, err := uc.communityEventStore(ctx)
		delay := 3 * time.Second
		if err == nil {
			start := after == ""
			var count int
			count, err = syncPacketBatch(ctx, s, &after, uc.syncRewardReceipt, s.PendingGreetings, deliverGreeting)
			if err == nil && start && count == 0 && (!greetingEnabled() || now.After(events.GreetingCloses().Add(time.Minute))) {
				cancel()
				return
			}
			if after != "" {
				delay = 250 * time.Millisecond
			}
		}
		cancel()
		if err != nil && !now.Before(warn) {
			log.Warn("community greeting confirmation deferred")
			warn = now.Add(time.Minute)
		}
		time.Sleep(delay)
	}
}
