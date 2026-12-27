package pulse_user_center

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/creators"
)

func TestCreatorsBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	accessed := 0
	store := func(ctx context.Context) (*creators.Store, error) {
		accessed++
		return nil, errors.New("private database details")
	}
	site := func() string { return "https://forum.test" }
	registerCreatorHandlers(r.Group("/"), nil, site, store)
	registerCreatorHandlers(r.Group("/"), func(c *gin.Context) (string, error) { return "2", nil }, site, store)
	if len(r.Routes()) != 11 {
		t.Fatal(r.Routes())
	}
	for _, tc := range []struct {
		path, body, change string
		code               int
	}{
		{"library?page=2", "", "guest", 503}, {"library?creator=kelly", "", "guest", 400},
		{"profile?creator=kelly", "", "guest", 503}, {"activity?creator=a&page=2", "", "guest", 503}, {"column?column=1", "", "guest", 503},
		{"state?creator=a&column=1", "", "", 400}, {"profile?creator=a&creator=b", "", "", 400}, {"profile?creator=a&user_id=2", "", "", 400},
		{"following?kind=unknown", "", "", 400}, {"feed?page=01", "", "", 400}, {"feed?page=0", "", "", 400}, {"posts?page=10001", "", "", 400},
		{"bookmarks?username=ann", "", "", 400}, {"bookmarks?folder=-1", "", "", 400}, {"bookmarks", "", "guest", 401}, {"state?creator=a", "", "guest", 401}, {"studio", "", "guest", 401}, {"feed", "", "guest", 401},
		{"command", `{"op":"follow","creator":"ann"}`, "guest", 401}, {"command", `{"op":"follow","creator":"ann"}`, "cross", 403},
		{"command", `{"op":"follow","creator":"ann"}`, "no-key", 400}, {"command", `{"op":"follow","creator":"ann"}`, "form", 400},
		{"command", `{"op":"follow","creator":"ann"}`, "no-header", 403}, {"command?user_id=3", `{"op":"follow","creator":"ann"}`, "", 400},
		{"command", `{"op":"follow","creator":"ann","user_id":"2"}`, "", 400}, {"command", `{"op":"follow","creator":"ann","Creator":"ali"}`, "", 400},
		{"command", `{"op":"follow","creator":"ann","creator":"ali"}`, "", 400}, {"command", `{"op":"follow","creator":"ann"} {}`, "", 400},
		{"command", `{"op":"create_column","name":"test","description":"","posts":null}`, "", 400},
		{"command", `{"op":"profile","signature":"hello","background":"photo","posts":[],"badges":[],"badge_mode":"auto","version":0,"cover":[23]}`, "", 400},
		{"command", `{"op":"profile","signature":"hello","background":"lake","posts":[],"badges":[],"badge_mode":"auto","version":0,"avatar_frame":"orbit"}`, "", 503},
		{"command", `{"op":"profile","signature":"hello","background":"lake","posts":[],"badges":[],"badge_mode":"auto","version":0,"avatar_frame":"none"}`, "", 503},
		{"command", `{"op":"profile","signature":"hello","background":"lake","posts":[],"badges":[],"badge_mode":"auto","version":0,"avatar_frame":"url(other)"}`, "", 400},
		{"command", `{"op":"profile","signature":"hello","background":"lake","posts":[],"badges":[],"badge_mode":"auto","version":0,"avatar_frame":null}`, "", 400},
		{"command", `{"op":"follow","creator":"ann","avatar_frame":"orbit"}`, "", 400},
		{"command", `{"op":"profile","signature":"bad"}`, "", 400}, {"command", `{"op":"create_folder","name":"` + strings.Repeat("a", 8400) + `"}`, "", 400},
		{"command", `{"op":"follow","creator":"ann"}`, "", 503}, {"command", `{"op":"profile","signature":"hello","background":"lake","posts":[],"badges":[],"badge_mode":"auto","version":0}`, "", 503},
	} {
		method := "GET"
		if tc.body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "/metar/creators/"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", site())
		req.Header.Set("Authorization", "test")
		req.Header.Set("X-Metar-Request", "1")
		req.Header.Set("Idempotency-Key", "local-creators-request")
		switch tc.change {
		case "guest":
			req.Header.Del("Authorization")
		case "no-key":
			req.Header.Del("Idempotency-Key")
		case "cross":
			req.Header.Set("Origin", "https://other.test")
		case "no-header":
			req.Header.Del("X-Metar-Request")
		case "form":
			req.Header.Set("Content-Type", "text/plain")
		}
		before := accessed
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.code || (accessed != before) != (tc.code == 503) || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || strings.Contains(w.Body.String(), "private database") {
			t.Errorf("%s %s %d want %d", tc.path, tc.change, w.Code, tc.code)
		}
	}
}
