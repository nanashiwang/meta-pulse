package pulse_user_center

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/mobilepush"
)

// Answer can rebuild its router. The optional worker belongs to the process,
// not to a particular router, chat store, login, or request.
var mobilePushService = sync.OnceValue(func() *mobilepush.Service {
	return mobilepush.Start(context.Background())
})

func (uc *UserCenter) registerMobilePush(r *gin.RouterGroup, session func(*gin.Context) (string, error), siteURL func() string) {
	if r == nil {
		return
	}
	h := mobilePushHandler(mobilePushService(), session, siteURL)
	r.GET("/metar/mobile/push", h)
	r.POST("/metar/mobile/push", h)
}

type mobilePushBackend interface {
	Enabled(context.Context, string) (bool, error)
	Apply(context.Context, string, string, mobilepush.Command) (bool, error)
}

func mobilePushHandler(backend mobilePushBackend, session func(*gin.Context) (string, error), siteURL func() string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Robots-Tag", "noindex, nofollow")
		r := c.Request
		if len(r.Header.Values("Authorization")) != 1 || r.Header.Get("Authorization") == "" {
			communityError(c, 401, "authentication_required")
			return
		}
		user, err := session(c)
		if err != nil {
			communityIdentityError(c, err)
			return
		}
		if !canonicalCommunityID(user) || r.URL.RawQuery != "" || r.URL.ForceQuery {
			communityError(c, 400, "invalid_request")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		var result bool
		field := "enabled"
		if r.Method == http.MethodGet {
			result, err = backend.Enabled(ctx, user)
		} else {
			if len(r.Header.Values("X-Metar-Request")) != 1 || !communitySameOrigin(r, siteURL()) {
				communityError(c, 403, "origin_rejected")
				return
			}
			cmd, ok := mobilePushJSON(r)
			key := r.Header.Get("Idempotency-Key")
			if !ok || len(r.Header.Values("Idempotency-Key")) != 1 || !cmd.Valid(key) {
				communityError(c, 400, "invalid_request")
				return
			}
			field = "registered"
			result, err = backend.Apply(ctx, user, key, cmd)
		}
		// Never attach request bytes, credentials, driver/provider errors or
		// binding errors to Gin's error log or to the public response.
		switch {
		case err == nil:
			c.JSON(200, gin.H{"data": gin.H{field: result}})
		case errors.Is(err, mobilepush.ErrAccount):
			communityError(c, 403, "account_unavailable")
		case errors.Is(err, mobilepush.ErrConflict):
			communityError(c, 409, "conflict")
		case errors.Is(err, mobilepush.ErrLimit):
			c.Header("Retry-After", "60")
			communityError(c, 429, "rate_limited")
		default:
			communityError(c, 503, "push_unavailable")
		}
	}
}

func mobilePushJSON(r *http.Request) (mobilepush.Command, bool) {
	cmd := mobilepush.Command{Chat: true, Notifications: true, QuietStart: -1, QuietEnd: -1}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 || r.ContentLength > 8192 {
		return cmd, false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 8193))
	if err != nil || len(raw) > 8192 {
		return cmd, false
	}
	// Reject duplicate, case-aliased, null, unknown and client identity fields.
	fields, ok := adminJSONObject(raw)
	if !ok || (fields["quiet_start"] == nil) != (fields["quiet_end"] == nil) {
		return cmd, false
	}
	for name := range fields {
		switch name {
		case "op", "installation_id", "platform", "token", "chat", "notifications", "quiet_start", "quiet_end":
		default:
			return cmd, false
		}
	}
	if json.Unmarshal(raw, &cmd) != nil {
		return cmd, false
	}
	return cmd, true
}
