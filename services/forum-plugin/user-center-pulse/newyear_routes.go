package pulse_user_center

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/events"
)

const newYearMemberPath = "/metar/events/newyear"
const newYearPublicPath = newYearMemberPath + "-public"
const greetingMemberPath = newYearMemberPath + "-community"
const greetingPublicPath = greetingMemberPath + "-public"

func (uc *UserCenter) newYearHandler(session func(*gin.Context) (string, error), site func() string, claim bool) gin.HandlerFunc {
	return uc.packetHandler(session, site, claim, func() bool { return newYearInputPath() != "" }, func(ctx context.Context, s *events.Store, user string) (any, error) {
		if claim {
			return claimAndDeliverNewYear(ctx, s, user, uc.syncRewardReceipt)
		}
		return s.NewYearStatus(ctx, user)
	})
}

// Shared boundary for the public event view and the member's own participation.
func (uc *UserCenter) packetHandler(session func(*gin.Context) (string, error), site func() string, claim bool, enabled func() bool, load func(context.Context, *events.Store, string) (any, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Robots-Tag", "noindex, nofollow")
		if !enabled() {
			c.Status(http.StatusNotFound)
			return
		}
		if c.Request.URL.RawQuery != "" || c.Request.URL.ForceQuery {
			communityError(c, http.StatusBadRequest, "invalid_request")
			return
		}
		var user string
		if session != nil {
			if len(c.Request.Header.Values("Authorization")) != 1 || c.GetHeader("Authorization") == "" {
				communityError(c, http.StatusUnauthorized, "authentication_required")
				return
			}
			var err error
			user, err = session(c)
			if err != nil || !canonicalCommunityID(user) {
				communityError(c, http.StatusUnauthorized, "authentication_required")
				return
			}
		}
		if claim {
			var body struct{}
			if user == "" || !communitySameOrigin(c.Request, site()) || c.GetHeader("X-Metar-Request") != "1" || !chatJSON(c, &body) {
				communityError(c, http.StatusBadRequest, "invalid_request")
				return
			}
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
		defer cancel()
		s, err := uc.communityEventStore(ctx)
		if err != nil {
			communityError(c, http.StatusServiceUnavailable, "unavailable")
			return
		}
		state, err := load(ctx, s, user)
		if err != nil {
			communityError(c, http.StatusServiceUnavailable, "unavailable")
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 200, "data": state})
	}
}

func claimAndDeliverNewYear(ctx context.Context, s *events.Store, user string, sync newYearSync) (events.NewYearState, error) {
	state, err := s.ClaimNewYear(ctx, user)
	if err != nil || !state.FirstClaim {
		return state, err
	}
	// The claim already committed. Start delivery without waiting for the next
	// poll. A failed handoff must never unwind the original claim or repick.
	attempt, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	item, err := s.NewYearDeliveryFor(attempt, user)
	if err == nil && item != nil {
		err = deliverNewYear(attempt, s, *item, sync)
	}
	if err == nil {
		if latest, e := s.NewYearStatus(ctx, user); e == nil {
			return latest, nil
		}
	}
	return state, nil
}
