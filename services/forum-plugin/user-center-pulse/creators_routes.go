package pulse_user_center

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/creators"
)

type creatorStoreProvider func(context.Context) (*creators.Store, error)

// Keep registration lazy: a schema failure must not block Answer startup or
// native navigation. Use the same Answer pool as the public Growth projection.
func (uc *UserCenter) registerCreators(r *gin.RouterGroup, session func(*gin.Context) (string, error), site func() string) {
	var mu sync.Mutex
	var store *creators.Store
	provide := func(ctx context.Context) (*creators.Store, error) {
		mu.Lock()
		defer mu.Unlock()
		if store != nil {
			return store, nil
		}
		g, err := uc.experienceStore(ctx)
		if err != nil {
			return nil, err
		}
		s := creators.New(g.DB)
		if err = s.Ensure(ctx); err != nil {
			return nil, err
		}
		store = s
		return s, nil
	}
	registerCreatorHandlers(r, session, site, provide)
}
func registerCreatorHandlers(r *gin.RouterGroup, session func(*gin.Context) (string, error), site func() string, provide creatorStoreProvider) {
	group := r.Group("/metar/creators")
	views := map[string]string{"profile": "creator", "activity": "creator page", "column": "column", "library": "page"}
	if session != nil {
		views = map[string]string{"studio": "", "posts": "page", "state": "creator column", "following": "kind page", "feed": "page", "bookmarks": "page folder", "command": ""}
	}
	for view, params := range views {
		allowed := strings.Fields(params)
		method := "GET"
		if view == "command" {
			method = "POST"
		}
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
			values, err := url.ParseQuery(c.Request.URL.RawQuery)
			if err != nil {
				communityError(c, 400, "invalid_request")
				return
			}
			for key, v := range values {
				if len(v) != 1 || v[0] == "" || !slices.Contains(allowed, key) {
					communityError(c, 400, "invalid_request")
					return
				}
			}
			q := creators.Query{View: view, Creator: values.Get("creator"), Column: values.Get("column"), Folder: values.Get("folder"), Kind: values.Get("kind"), Page: 1}
			if values.Has("page") {
				q.Page, err = strconv.Atoi(values.Get("page"))
				if err != nil || strconv.Itoa(q.Page) != values.Get("page") {
					communityError(c, 400, "invalid_request")
					return
				}
			}
			var cmd creators.Command
			if view == "command" {
				if site == nil || !communitySameOrigin(c.Request, site()) || len(c.Request.Header.Values("X-Metar-Request")) != 1 {
					communityError(c, 403, "origin_rejected")
					return
				}
				if len(c.Request.Header.Values("Idempotency-Key")) != 1 || !creators.ValidKey(c.GetHeader("Idempotency-Key")) || !decodeCreatorCommand(c, &cmd) {
					communityError(c, 400, "invalid_request")
					return
				}
			} else if q.Validate() != nil {
				communityError(c, 400, "invalid_request")
				return
			}
			ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
			defer cancel()
			store, err := provide(ctx)
			if err != nil {
				communityError(c, 503, "creators_unavailable")
				return
			}
			var result any
			if view == "command" {
				result, err = store.Execute(ctx, actor, c.GetHeader("Idempotency-Key"), cmd)
			} else {
				result, err = store.Read(ctx, actor, q)
			}
			if err != nil {
				for cause, status := range map[error]int{creators.ErrInvalid: 400, creators.ErrForbidden: 403, creators.ErrMissing: 404, creators.ErrConflict: 409, creators.ErrLimit: 422, creators.ErrRate: 429} {
					if errors.Is(err, cause) {
						communityError(c, status, cause.Error())
						return
					}
				}
				communityError(c, 503, "creators_unavailable")
				return
			}
			c.JSON(200, gin.H{"data": result})
		})
	}
}

// Exact field sets also prevent encoding/json's case-insensitive key matching
// from treating two spellings as conflicting instructions.
var creatorFields = map[string]string{
	"follow": "creator", "unfollow": "creator", "subscribe": "column", "unsubscribe": "column",
	"profile":       "background signature badge_mode badges posts version",
	"create_column": "name description posts", "edit_column": "column name description posts version", "delete_column": "column version",
	"create_folder": "name", "rename_folder": "folder name", "delete_folder": "folder", "move": "bookmark from folder",
}

func decodeCreatorCommand(c *gin.Context, cmd *creators.Command) bool {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" || len(c.Request.Header.Values("Content-Type")) != 1 {
		return false
	}
	const maxBytes = 8192 + 4*((creators.MaxCover+2)/3)
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxBytes+1))
	if err != nil || len(raw) > maxBytes || !utf8.Valid(raw) {
		return false
	}
	fields, ok := adminJSONObject(raw)
	if !ok || json.Unmarshal(raw, cmd) != nil {
		return false
	}
	required, ok := creatorFields[cmd.Op]
	if !ok || fields["op"] == nil {
		return false
	}
	if cmd.Op == "profile" && fields["avatar_frame"] != nil {
		required += " avatar_frame"
	}
	if cmd.Op == "profile" && fields["cover"] != nil {
		if len(cmd.Cover) == 0 || fields["cover"][0] != '"' {
			return false
		}
		required += " cover"
	} else if len(raw) > 8192 {
		return false
	}
	names := strings.Fields(required)
	if len(fields) != 1+len(names) {
		return false
	}
	for _, key := range names {
		if fields[key] == nil {
			return false
		}
	}
	return cmd.Validate() == nil
}
