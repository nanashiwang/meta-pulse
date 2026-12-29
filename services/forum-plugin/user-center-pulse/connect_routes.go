package pulse_user_center

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/connect"
)

type connectReader interface {
	Identity(context.Context, string) (connect.Identity, error)
	Read(context.Context, connect.Query) (any, error)
}

type connectProvider func() (connectReader, error)

// Only reuse the Answer pool constructor (two connections), not the live SSO
// pool, binding guard checks, schema installers or background collectors.
var connectForum = sync.OnceValues(func() (connectReader, error) {
	g, err := NewMySQLBindingGuard(os.Getenv("FORUM_BINDING_GUARD_DSN"))
	if err != nil {
		return nil, errors.New("connect database unavailable")
	}
	return connect.New(g.(*mysqlBindingGuard).db), nil
})

// Only called on Answer's MustAuthAndAccountAvailable group. The type check in
// answerSessionValueUserID precedes any access to the native cache record. A login
// issued via the admin's switch-account connector cannot grant personal access.
func connectSession(c *gin.Context) (string, error) {
	value, _ := c.Get("ctxUuidKey")
	id, err := answerSessionValueUserID(value)
	if err != nil {
		return "", err
	}
	if !connectPersonalLogin(reflect.ValueOf(value).Elem()) {
		return "", errCommunityUnauthenticated
	}
	return id, nil
}

// ExternalID is only a veto for the delegated connector in admin_switch.go;
// it is never used as the subject, and a local login needs no binding.
func connectPersonalLogin(cache reflect.Value) bool {
	external := cache.FieldByName("ExternalID")
	return external.Kind() == reflect.String && !strings.HasPrefix(external.String(), "admin-switch:")
}

// Both calls originate at the fixed internal http://forum destination. Never
// take ClientIP / forwarded headers as evidence of a trusted transport.
func connectDirect(c *gin.Context) bool {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Robots-Tag", "noindex, nofollow")
	c.Header("Set-Cookie", "") // do not relay Answer's sliding visit cookie
	r := c.Request
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	ip := peer.Addr().Unmap()
	if err != nil || (!ip.IsPrivate() && !ip.IsLoopback()) || (r.Host != "forum" && r.Host != "forum:80") {
		return false
	}
	for name := range r.Header {
		name = strings.ToLower(name)
		switch name {
		case "origin", "referer", "cookie", "forwarded", "x-real-ip", "proxy-authorization":
			return false
		}
		if strings.HasPrefix(name, "sec-fetch-") || strings.HasPrefix(name, "x-forwarded-") {
			return false
		}
	}
	return true
}

func connectIdentity(session func(*gin.Context) (string, error), open connectProvider) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !connectDirect(c) {
			communityError(c, http.StatusForbidden, "forbidden")
			return
		}
		r := c.Request
		if r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength != 0 ||
			len(r.TransferEncoding) != 0 || len(r.Header.Values("X-Connect-Bridge")) != 0 {
			communityError(c, http.StatusBadRequest, "invalid_request")
			return
		}
		h := r.Header.Values("Authorization")
		if len(h) != 1 || !strings.HasPrefix(h[0], "Bearer ") || len(h[0]) > 8192 || !connectToken(h[0][7:]) {
			communityError(c, http.StatusUnauthorized, "authentication_required")
			return
		}
		id, err := session(c)
		if err != nil {
			communityIdentityError(c, err)
			return
		}
		if !canonicalCommunityID(id) {
			communityError(c, http.StatusUnauthorized, "authentication_required")
			return
		}
		connectRespond(c, open, func(ctx context.Context, reader connectReader) (any, error) {
			return reader.Identity(ctx, id)
		})
	}
}

func connectToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '!' || s[i] > '~' || s[i] == ',' {
			return false
		}
	}
	return true
}

func connectEqual(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

func (uc *UserCenter) connectBridgeKey() string {
	key := os.Getenv("CONNECT_BRIDGE_KEY")
	if !usableConfigSecret(key) || !connectToken(key) {
		return ""
	}
	cfg := uc.configSnapshot()
	for _, other := range []string{cfg.SSOHMACSecret, cfg.SSOHMACSecretPrevious, cfg.PulseHMACSecret,
		cfg.CommunityBFFHMACSecret, cfg.AdminHMACSecret, os.Getenv("METAR_INTEL_ADMIN_HMAC_SECRET")} {
		if connectEqual(key, strings.TrimSpace(other)) {
			return ""
		}
	}
	for name := range adminSettingsSecretNames {
		if connectEqual(key, strings.TrimSpace(os.Getenv(name))) {
			return ""
		}
	}
	return key
}

// This route intentionally does not run Answer's user middleware. A browser
// session is neither a bridge credential nor an override for the subject.
func (uc *UserCenter) connectRead(open connectProvider) gin.HandlerFunc {
	return func(c *gin.Context) {
		r := c.Request
		if !connectDirect(c) || len(r.Header.Values("Authorization")) != 0 {
			communityError(c, http.StatusForbidden, "forbidden")
			return
		}
		key := uc.connectBridgeKey()
		if key == "" {
			communityError(c, http.StatusServiceUnavailable, "connect_unavailable")
			return
		}
		h := r.Header.Values("X-Connect-Bridge")
		if len(h) != 1 || !connectEqual(h[0], key) {
			communityError(c, http.StatusUnauthorized, "authentication_required")
			return
		}
		q, ok := connectQuery(r)
		if !ok {
			communityError(c, http.StatusBadRequest, "invalid_request")
			return
		}
		if q.View == connectGameIdentityView {
			uc.connectGameIdentity(c, q.Subject)
			return
		}
		connectRespond(c, open, func(ctx context.Context, reader connectReader) (any, error) {
			return reader.Read(ctx, q)
		})
	}
}

func connectQuery(r *http.Request) (q connect.Query, ok bool) {
	const limit = 1024
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 ||
		len(r.Header.Values("Content-Encoding")) != 0 || r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength > limit {
		return q, false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil || len(raw) > limit || !utf8.Valid(raw) {
		return q, false
	}
	// Reject duplicate, extra, case-folded and null fields and trailing JSON.
	fields, ok := adminJSONObject(raw)
	if !ok || len(fields) != 3 || fields["subject"] == nil || fields["view"] == nil ||
		fields["page"] == nil || json.Unmarshal(raw, &q) != nil {
		return q, false
	}
	if q.View == connectGameIdentityView {
		// Use the same canonical Answer subject and page-1 validation as
		// active, without adding a binding view to connect.Query.Valid.
		check := q
		check.View = "active"
		return q, check.Valid()
	}
	return q, q.Valid()
}

// Bridge-only, never a general projection or an MCP tool. Connect owns the
// separate games.read consent and must keep this account on the server.
const connectGameIdentityView = "game_identity"

func (uc *UserCenter) connectGameIdentity(c *gin.Context, subject string) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	account, err := uc.connectGameAccount(ctx, subject)
	switch {
	case errors.Is(err, errCommunityAccountUnavailable), errors.Is(err, errCommunityBindingRequired):
		communityError(c, http.StatusForbidden, "account_unavailable")
	case err != nil || ctx.Err() != nil || !canonicalCommunityID(account):
		communityError(c, http.StatusServiceUnavailable, "connect_unavailable")
	default:
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"account": account}})
	}
}

func (uc *UserCenter) connectGameAccount(ctx context.Context, subject string) (string, error) {
	// Pin the live guard across its read so a config reload cannot close it.
	// CommunityIdentity checks Ready (including both unique indexes and all
	// immutable-binding triggers), activation and uniqueness on every call.
	uc.runtimeMu.RLock()
	defer uc.runtimeMu.RUnlock()
	reader, ok := uc.Guard.(communityIdentityReader)
	if !ok {
		return "", errors.New("connect binding guard unavailable")
	}
	return reader.CommunityIdentity(ctx, subject)
}

func connectRespond(c *gin.Context, open connectProvider, read func(context.Context, connectReader) (any, error)) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	var data any
	reader, err := open()
	if err == nil && reader != nil {
		data, err = read(ctx, reader)
	}
	switch {
	case errors.Is(err, connect.ErrInactive):
		communityError(c, http.StatusForbidden, "account_unavailable")
	case err != nil || data == nil || ctx.Err() != nil:
		communityError(c, http.StatusServiceUnavailable, "connect_unavailable")
	default:
		c.JSON(http.StatusOK, gin.H{"data": data})
	}
}
