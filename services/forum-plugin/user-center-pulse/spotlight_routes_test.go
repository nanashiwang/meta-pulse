package pulse_user_center

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/spotlight"
)

func TestSpotlightRoutes(t *testing.T) {
	r := gin.New()
	accessed := 0
	provide := func(ctx context.Context) (*spotlight.Store, error) {
		accessed++
		return nil, errors.New("private SQL failure")
	}
	site := func() string { return "https://forum.test" }
	session := func(c *gin.Context) (string, error) {
		switch c.GetHeader("Authorization") {
		case "inactive":
			return "", errCommunityAccountUnavailable
		case "invalid":
			return "04", nil
		}
		return "4", nil
	}
	registerSpotlightHandlers(r.Group("/"), nil, site, provide)
	registerSpotlightHandlers(r.Group("/"), session, site, provide)
	if len(r.Routes()) != 4 {
		t.Fatal("unexpected registration count")
	}
	const save = `{"ids":["7","8"],"version":3}`
	for _, tc := range []struct {
		path, body, change string
		code               int
	}{
		{"profile?creator=Amy%20Lee", "", "guest", 503}, {"profile", "", "", 400}, {"profile?creator=amy&creator=max", "", "", 400},
		{"profile?creator=amy&user_id=7", "", "", 400}, {"profile?creator=bad%2Fname", "", "", 400}, {"profile?creator=%xy", "", "", 400},
		{"studio", "", "guest", 401}, {"studio", "", "invalid", 401}, {"studio", "", "inactive", 403}, {"studio?creator=amy", "", "", 400},
		{"studio", "", "", 503}, {"games", "", "", 503}, {"games?page=1", "", "guest", 401}, {"games?page=1&page=2", "", "", 400},
		{"games?page=0", "", "", 400}, {"games?page=1001", "", "", 400}, {"games?page=02", "", "", 400}, {"games?actor=1", "", "", 400},
		{"command", save, "guest", 401}, {"command", save, "invalid", 401}, {"command", save, "auth-twice", 401}, {"command", save, "inactive", 403},
		{"command", save, "cross", 403}, {"command", save, "origin-twice", 403}, {"command", save, "fetch", 403}, {"command", save, "marker", 403},
		{"command", save, "short", 400}, {"command", save, "key-twice", 400}, {"command", save, "mime", 400}, {"command?user_id=1", save, "", 400},
		{"command", `{"ids":["1"],"version":1,"user_id":"1"}`, "", 400},
		{"command", `{"ids":["1"],"ids":[],"version":1}`, "", 400}, {"command", `{"IDs":[],"version":0}`, "", 400},
		{"command", `{"ids":[],"version":null}`, "", 400}, {"command", `{"ids":null,"version":0}`, "", 400}, {"command", `{"ids":[1],"version":0}`, "", 400},
		{"command", `{"ids":["7","7"],"version":0}`, "", 400}, {"command", `{"ids":[],"version":-1}`, "", 400},
		{"command", `{"ids":["1","2","3","4"],"version":0}`, "", 400}, {"command", save + "{}", "", 400},
		{"command", strings.Repeat(" ", 1024) + save, "", 400}, {"command", `{"ids":[],"version":0}`, "", 503}, {"command", save, "", 503},
	} {
		method := "GET"
		if tc.body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "/metar/spotlight/"+tc.path, strings.NewReader(tc.body))
		h := req.Header
		h.Set("Content-Type", "application/json")
		h.Set("Origin", site())
		h.Set("X-Metar-Request", "1")
		h.Set("Idempotency-Key", "test-spotlight-0001")
		h.Set("Authorization", "fixture")
		switch tc.change {
		case "guest":
			h.Del("Authorization")
		case "inactive", "invalid":
			h.Set("Authorization", tc.change)
		case "auth-twice":
			h.Add("Authorization", "second")
		case "origin-twice":
			h.Add("Origin", site())
		case "cross":
			h.Set("Origin", "https://other.test")
		case "marker":
			h.Del("X-Metar-Request")
		case "fetch":
			h.Set("Sec-Fetch-Site", "cross-site")
		case "short":
			h.Set("Idempotency-Key", "short")
		case "key-twice":
			h.Add("Idempotency-Key", "test-spotlight-0002")
		case "mime":
			h.Set("Content-Type", "text/plain")
		}
		before := accessed
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		if res.Code != tc.code || (accessed > before) != (tc.code == 503) || !strings.Contains(res.Header().Get("Cache-Control"), "no-store") || strings.Contains(res.Body.String(), "private SQL") {
			t.Errorf("%s %s: %d, want %d", tc.path, tc.change, res.Code, tc.code)
		}
	}
}
