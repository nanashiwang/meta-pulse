package pulse_user_center

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/url"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/creators"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/spotlight"
)

type spotlightProvider func(context.Context) (*spotlight.Store, error)

// Register once in each Answer router group, just like registerCreators.
// Do not make profile loading or Answer startup depend on the marketplace.
func (uc *UserCenter) registerSpotlight(r *gin.RouterGroup, session func(*gin.Context) (string, error), site func() string) {
	var mu sync.Mutex
	var store *spotlight.Store
	registerSpotlightHandlers(r, session, site, func(ctx context.Context) (*spotlight.Store, error) {
		mu.Lock()
		defer mu.Unlock()
		if store != nil {
			return store, nil
		}
		g, err := uc.experienceStore(ctx)
		if err != nil {
			return nil, err
		}
		s := spotlight.New(g.DB)
		if err = s.Ensure(ctx); err != nil {
			return nil, err
		}
		store = s
		return s, nil
	})
}

func registerSpotlightHandlers(r *gin.RouterGroup, session func(*gin.Context) (string, error), site func() string, provide spotlightProvider) {
	group := r.Group("/metar/spotlight")
	routes := map[string]string{"profile": "GET"}
	if session != nil {
		routes = map[string]string{"studio": "GET", "games": "GET", "command": "POST"}
	}
	for view, method := range routes {
		group.Handle(method, "/"+view, func(c *gin.Context) {
			c.Header("Cache-Control", "private, no-store")
			c.Header("X-Content-Type-Options", "nosniff")
			c.Header("X-Robots-Tag", "noindex, nofollow")
			c.Header("Referrer-Policy", "no-referrer")
			var actor string
			if session != nil {
				if len(c.Request.Header.Values("Authorization")) != 1 || c.GetHeader("Authorization") == "" {
					communityError(c, 401, "authentication_required")
					return
				}
				id, err := session(c)
				if err != nil {
					communityIdentityError(c, err)
					return
				}
				if !canonicalCommunityID(id) {
					communityError(c, 401, "authentication_required")
					return
				}
				actor = id
			}
			q, err := url.ParseQuery(c.Request.URL.RawQuery)
			if err != nil {
				communityError(c, 400, "invalid_request")
				return
			}
			page := 1
			var cmd spotlight.Command
			switch view {
			case "profile":
				profile := creators.Query{View: "profile", Creator: q.Get("creator"), Page: 1}
				if len(q) != 1 || len(q["creator"]) != 1 || profile.Validate() != nil {
					communityError(c, 400, "invalid_request")
					return
				}
			case "games":
				if len(q) != 0 {
					page, err = strconv.Atoi(q.Get("page"))
					if err != nil || len(q) != 1 || len(q["page"]) != 1 || page < 1 || page > 1000 || strconv.Itoa(page) != q.Get("page") {
						communityError(c, 400, "invalid_request")
						return
					}
				}
			default:
				if len(q) != 0 {
					communityError(c, 400, "invalid_request")
					return
				}
			}
			key := c.GetHeader("Idempotency-Key")
			if view == "command" {
				if site == nil || !communitySameOrigin(c.Request, site()) || len(c.Request.Header.Values("X-Metar-Request")) != 1 || len(c.Request.Header.Values("Sec-Fetch-Site")) > 1 {
					communityError(c, 403, "origin_rejected")
					return
				}
				if len(c.Request.Header.Values("Idempotency-Key")) != 1 || !creators.ValidKey(key) || !decodeSpotlight(c, &cmd) {
					communityError(c, 400, "invalid_request")
					return
				}
			}
			ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
			defer cancel()
			store, err := provide(ctx)
			if err != nil {
				communityError(c, 503, "spotlight_unavailable")
				return
			}
			var result any
			switch view {
			case "profile":
				result, err = store.Profile(ctx, q.Get("creator"))
			case "studio":
				result, err = store.Studio(ctx, actor)
			case "games":
				result, err = store.Games(ctx, actor, page)
			case "command":
				result, err = store.Save(ctx, actor, key, cmd)
			}
			if err != nil {
				for cause, code := range map[error]int{spotlight.ErrInvalid: 400, spotlight.ErrForbidden: 403, spotlight.ErrConflict: 409, spotlight.ErrUnavailable: 422, spotlight.ErrRate: 429} {
					if errors.Is(err, cause) {
						communityError(c, code, cause.Error())
						return
					}
				}
				communityError(c, 503, "spotlight_unavailable")
				return
			}
			c.JSON(200, gin.H{"data": result})
		})
	}
}

func decodeSpotlight(c *gin.Context, cmd *spotlight.Command) bool {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" || len(c.Request.Header.Values("Content-Type")) != 1 {
		return false
	}
	const limit = 1024
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, limit+1))
	if err != nil || len(raw) > limit || !utf8.Valid(raw) {
		return false
	}
	fields, ok := adminJSONObject(raw)
	return ok && len(fields) == 2 && fields["ids"] != nil && fields["version"] != nil && json.Unmarshal(raw, cmd) == nil && cmd.Valid()
}
