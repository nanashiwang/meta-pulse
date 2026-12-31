package pulse_user_center

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/apache/answer-plugins/util"
	"github.com/apache/answer/plugin"
	"github.com/gin-gonic/gin"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/analytics"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/awards"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/chat"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/communitytickets"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/events"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/growth"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/i18n"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/marketplace"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/polls"
	"github.com/segmentfault/pacman/log"
)

const (
	forumLoginFlowCookie    = "meta_pulse_forum_flow"
	forumCallbackPath       = "/api/user-center/login/callback"
	forumConnectorLoginPath = "/answer/api/v1/connector/login/pulse_user_center"
	forumSSOBootstrapPath   = "/api/forum/sso/bootstrap"
	forumLocalSignUpPath    = "/users/register"
	loginFlowTTL            = 10 * time.Minute
	maxLoginQueryBytes      = 8 << 10
)

var loginTicketFields = []string{
	"user_id", "username", "display_name", "email", "avatar", "timestamp", "nonce", "signature",
}

//go:embed info.yaml
var Info embed.FS

// UserCenter is both an Answer Connector and a non-authoritative UserCenter.
// Answer owns local registration, passwords, sessions, profile and moderation;
// the Connector only binds one immutable new-api identity, while UserCenter
// contributes optional Pulse branding for bound accounts.
type UserCenter struct {
	awardMu           sync.Mutex
	awards            *awards.Store
	pollMu            sync.Mutex
	polls             *polls.Store
	ticketMu          sync.Mutex
	ticketStore       *communitytickets.Store
	ticketLoopOnce    sync.Once
	opsMu             sync.Mutex
	opsStore          *analytics.Store
	pulseDeliveryOnce sync.Once
	pulseDelivery     *pulseExperienceDelivery
	runtimeMu         sync.RWMutex
	chatMu            sync.Mutex
	chatStore         *chat.Store
	eventMu           sync.Mutex
	eventStore        *events.Store
	growthMu          sync.Mutex
	growthStore       *growth.Store
	marketMu          sync.Mutex
	marketStore       *marketplace.Store
	Config            *Config
	Client            *PulseClient
	Logins            LoginFlowStore
	Guard             BindingGuard

	newBindingGuard func(string) (BindingGuard, error)
}

func (uc *UserCenter) configSnapshot() Config {
	if uc == nil {
		return Config{}
	}
	uc.runtimeMu.RLock()
	defer uc.runtimeMu.RUnlock()
	if uc.Config == nil {
		return Config{}
	}
	return *uc.Config
}

func init() {
	plugin.Register(&UserCenter{Config: &Config{}})
}

func (uc *UserCenter) Info() plugin.Info {
	info := &util.Info{}
	info.GetInfo(Info)

	return plugin.Info{
		Name:        plugin.MakeTranslator(i18n.InfoName),
		SlugName:    info.SlugName,
		Description: plugin.MakeTranslator(i18n.InfoDescription),
		Author:      info.Author,
		Version:     info.Version,
		Link:        info.Link,
	}
}

func (uc *UserCenter) Description() plugin.UserCenterDesc {
	config := uc.configSnapshot()
	return plugin.UserCenterDesc{
		Name:        "Meta Pulse",
		DisplayName: plugin.MakeTranslator(i18n.InfoName),
		Icon:        "",
		Url:         config.newAPIBrowserURL(),

		// Answer v1.7.1 always exposes its UserCenter redirect endpoints when a
		// UserCenter plugin is enabled. Leaving these empty makes the login button
		// redirect to a non-existent parent path. Keep the optional external login
		// on the hardened Connector flow and keep registration inside Answer.
		LoginRedirectURL:  forumConnectorLoginPath,
		SignUpRedirectURL: forumLocalSignUpPath,

		RankAgentEnabled:          false,
		UserStatusAgentEnabled:    false,
		UserRoleAgentEnabled:      false,
		MustAuthEmailEnabled:      false,
		EnabledOriginalUserSystem: true,
	}
}

func (uc *UserCenter) ControlCenterItems() []plugin.ControlCenter {
	config := uc.configSnapshot()
	return []plugin.ControlCenter{
		{Name: "Meta Pulse", Label: "Meta Pulse", Url: config.newAPIBrowserURL() + "/console/pulse"},
		{Name: "Console", Label: "API Console", Url: config.newAPIBrowserURL() + "/console"},
	}
}

func (uc *UserCenter) ConnectorLogoSVG() string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none"><path d="M3 12h4l2-6 4 12 2-6h6" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>`
}

func (uc *UserCenter) ConnectorName() plugin.Translator {
	return plugin.MakeTranslator(i18n.ConnectorName)
}

func (uc *UserCenter) ConnectorSlugName() string { return pluginSlug }

// ConnectorSender starts a browser-bound flow before leaving the forum. The
// marker cannot replace an OAuth state (new-api's existing ticket has no state
// field), but it prevents an unsolicited callback URL from being accepted and
// is consumed atomically with the signed ticket nonce.
//
// The first hop is a same-origin bootstrap page on new-api. Its session cookie
// is currently SameSite=Strict, so a direct cross-site navigation from metarhub.com
// would omit an otherwise valid new-api session. The bootstrap commits a
// new-api document first, then navigates to /api/forum/sso/start same-origin.
func (uc *UserCenter) ConnectorSender(ctx *plugin.GinContext, _ string) string {
	if ctx == nil || ctx.Request == nil || uc == nil {
		return "/50x"
	}
	uc.runtimeMu.RLock()
	defer uc.runtimeMu.RUnlock()
	if uc.Config == nil || uc.Logins == nil {
		return "/50x"
	}
	flowID, err := randomHex(32)
	if err != nil {
		log.Errorf("create forum login flow: %v", err)
		return "/50x"
	}
	expiresAt := time.Now().Add(loginFlowTTL)
	if err := uc.Logins.Begin(ctx.Request.Context(), flowID, expiresAt); err != nil {
		log.Errorf("store forum login flow: %v", err)
		return "/50x"
	}
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     forumLoginFlowCookie,
		Value:    flowID,
		Path:     forumCallbackPath,
		MaxAge:   int(loginFlowTTL.Seconds()),
		Expires:  expiresAt,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Referrer-Policy", "no-referrer")
	return uc.Config.newAPIBrowserURL() + forumSSOBootstrapPath
}

// ConnectorReceiver verifies the fixed new-api Login Ticket, requires a
// browser-initiated flow, and returns only the stable external identity. Email
// and avatar deliberately remain empty: new-api does not prove historical
// email verification, and the local Answer profile belongs to the community.
func (uc *UserCenter) ConnectorReceiver(ctx *plugin.GinContext, _ string) (plugin.ExternalLoginUserInfo, error) {
	var empty plugin.ExternalLoginUserInfo
	if ctx == nil || ctx.Request == nil || uc == nil {
		return empty, errors.New("forum connector is not configured")
	}
	uc.runtimeMu.RLock()
	defer uc.runtimeMu.RUnlock()
	if uc.Config == nil || uc.Guard == nil || uc.Logins == nil {
		return empty, errors.New("forum connector is not configured")
	}
	flowID, err := ctx.Cookie(forumLoginFlowCookie)
	if err != nil || !validLoginFlowID(flowID) {
		return empty, errors.New("forum login flow is missing or expired")
	}
	ticket, err := loginTicketFromRequest(ctx.Request)
	if err != nil {
		return empty, errors.New("login verification failed")
	}
	secrets := []string{uc.Config.SSOHMACSecret}
	if previous := uc.Config.SSOHMACSecretPrevious; previous != "" && previous != uc.Config.SSOHMACSecret {
		secrets = append(secrets, previous)
	}
	expiresAt, err := ticket.AuthenticateWithSecrets(secrets, time.Now())
	if err != nil {
		log.Warnf("rejected forum connector callback: %v", err)
		return empty, errors.New("login verification failed")
	}
	// Expensive schema checks happen only after the callback proves both a
	// browser-started flow and a valid new-api signature. Guard failure still
	// occurs before the flow or ticket nonce is consumed.
	if err := uc.Guard.Ready(ctx.Request.Context()); err != nil {
		log.Errorf("forum binding guard unavailable: %v", err)
		return empty, errors.New("forum account binding is temporarily unavailable")
	}
	accepted, err := uc.Logins.Consume(ctx.Request.Context(), flowID, ticket.Nonce, expiresAt)
	if err != nil {
		log.Errorf("consume forum login flow: %v", err)
		return empty, errors.New("login verification temporarily unavailable")
	}
	if !accepted {
		clearLoginFlowCookie(ctx)
		return empty, errors.New("forum login flow was already used or expired")
	}
	clearLoginFlowCookie(ctx)
	displayName := ticket.DisplayName
	if displayName == "" {
		displayName = ticket.Username
	}
	return plugin.ExternalLoginUserInfo{
		ExternalID:  ticket.UserID,
		Username:    ticket.Username,
		DisplayName: displayName,
		Email:       "",
		Avatar:      "",
		MetaInfo:    "",
	}, nil
}

func validLoginFlowID(value string) bool {
	if len(value) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && hex.EncodeToString(decoded) == value && !strings.ContainsAny(value, "\r\n")
}

func clearLoginFlowCookie(ctx *gin.Context) {
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     forumLoginFlowCookie,
		Value:    "",
		Path:     forumCallbackPath,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func loginTicketFromRequest(request *http.Request) (*LoginTicket, error) {
	if request == nil || request.URL == nil || request.Method != http.MethodGet || len(request.URL.RawQuery) > maxLoginQueryBytes {
		return nil, errors.New("invalid login callback request")
	}
	query, err := url.ParseQuery(request.URL.RawQuery)
	if err != nil || len(query) != len(loginTicketFields) {
		return nil, errors.New("invalid login callback query")
	}
	for _, field := range loginTicketFields {
		if len(query[field]) != 1 {
			return nil, fmt.Errorf("login callback field %s must occur exactly once", field)
		}
	}
	rawTimestamp := query.Get("timestamp")
	timestamp, err := strconv.ParseInt(rawTimestamp, 10, 64)
	if err != nil || timestamp <= 0 || strconv.FormatInt(timestamp, 10) != rawTimestamp {
		return nil, errors.New("invalid timestamp in login ticket")
	}
	return &LoginTicket{
		UserID:      query.Get("user_id"),
		Username:    query.Get("username"),
		DisplayName: query.Get("display_name"),
		Email:       query.Get("email"),
		Avatar:      query.Get("avatar"),
		Timestamp:   timestamp,
		Nonce:       query.Get("nonce"),
		Signature:   query.Get("signature"),
	}, nil
}

func randomHex(size int) (string, error) {
	if size <= 0 {
		return "", errors.New("invalid random value size")
	}
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

// The old UserCenter SSO callbacks are disabled. The edge rewrites the fixed
// new-api callback to the Connector receiver so users can keep local accounts.
func (uc *UserCenter) LoginCallback(*plugin.GinContext) (*plugin.UserCenterBasicUserInfo, error) {
	return nil, errors.New("user-center login is disabled; use the Meta API connector")
}

func (uc *UserCenter) SignUpCallback(*plugin.GinContext) (*plugin.UserCenterBasicUserInfo, error) {
	return nil, errors.New("user-center sign-up is disabled; use local registration")
}

func (uc *UserCenter) UserInfo(externalID string) (*plugin.UserCenterBasicUserInfo, error) {
	return &plugin.UserCenterBasicUserInfo{ExternalID: externalID, Status: plugin.UserStatusAvailable}, nil
}

// Local Answer status remains authoritative; Description disables this agent.
func (uc *UserCenter) UserStatus(string) plugin.UserStatus { return plugin.UserStatusAvailable }

func (uc *UserCenter) UserList(externalIDs []string) ([]*plugin.UserCenterBasicUserInfo, error) {
	users := make([]*plugin.UserCenterBasicUserInfo, 0, len(externalIDs))
	for _, externalID := range externalIDs {
		users = append(users, &plugin.UserCenterBasicUserInfo{ExternalID: externalID, Status: plugin.UserStatusAvailable})
	}
	return users, nil
}

// Empty redirects preserve Answer's local profile/password settings.
func (uc *UserCenter) UserSettings(string) (*plugin.SettingInfo, error) {
	return &plugin.SettingInfo{}, nil
}

// Consumption contribution badges are retired. Answer owns community EXP.
func (uc *UserCenter) PersonalBranding(externalID string) []*plugin.PersonalBranding {
	return nil
}

func (uc *UserCenter) AfterLogin(externalID, _ string) {
	log.Debugf("pulse-bound forum user %s logged in", externalID)
}

func (uc *UserCenter) RegisterUnAuthRouter(r *gin.RouterGroup) {
	r.GET(newYearPublicPath, uc.newYearHandler(nil, plugin.SiteURL, false))
	r.GET(greetingPublicPath, uc.greetingHandler(nil, plugin.SiteURL, false))
	uc.registerCreators(r, nil, plugin.SiteURL)
	uc.registerSpotlight(r, nil, plugin.SiteURL)
	uc.registerTaxonomyOrder(r, false)
	uc.registerShareStatistics(r, plugin.SiteURL)
	uc.registerPublicExperience(r)
	uc.registerAwards(r, nil, false, plugin.SiteURL)
	uc.registerPolls(r, nil, plugin.SiteURL)
	uc.registerMarketplacePublic(r)
	uc.registerOperations(r, nil, false)
	r.GET("/metar/ads", uc.homeAds("list", plugin.SiteURL))
	r.GET("/metar/ads/:id", uc.homeAds("image", plugin.SiteURL))
	r.GET("/metar/events", uc.eventHandler("list", nil, false, plugin.SiteURL))
	r.POST("/metar/connect/read", uc.connectRead(connectForum))
}
func (uc *UserCenter) RegisterAuthUserRouter(r *gin.RouterGroup) {
	r.GET("/metar/connect/identity", connectIdentity(connectSession, connectForum))
	uc.registerCreators(r, answerSessionUserID, plugin.SiteURL)
	uc.registerSpotlight(r, answerSessionUserID, plugin.SiteURL)
	uc.registerCommunityRoutes(r, answerSessionUserID, plugin.SiteURL)
	uc.registerPolls(r, answerSessionUserID, plugin.SiteURL)
	uc.startCommunityTickets()
	uc.registerOperations(r, answerSessionUserID, false)
	uc.registerExperience(r, answerSessionUserID, false, plugin.SiteURL)
	uc.registerChat(r, answerSessionUserID, false, plugin.SiteURL)
	uc.registerMobilePush(r, answerSessionUserID, plugin.SiteURL)
	uc.registerAwards(r, answerSessionUserID, false, plugin.SiteURL)
	uc.registerEvents(r, answerSessionUserID, false, plugin.SiteURL)
	r.GET(newYearMemberPath, uc.newYearHandler(answerSessionUserID, plugin.SiteURL, false))
	r.GET(greetingMemberPath, uc.greetingHandler(answerSessionUserID, plugin.SiteURL, false))
	r.POST(newYearMemberPath, uc.newYearHandler(answerSessionUserID, plugin.SiteURL, true))
	r.POST(greetingMemberPath, uc.greetingHandler(answerSessionUserID, plugin.SiteURL, true))
	uc.registerImageImport(r, answerSessionUserID, plugin.SiteURL)
	uc.registerMarketplaceUser(r, answerSessionUserID, plugin.SiteURL)
}

func (uc *UserCenter) RegisterAuthAdminRouter(r *gin.RouterGroup) {
	uc.registerTaxonomyOrder(r, true)
	uc.registerAccountSwitch(r, answerAdminSessionUserID, plugin.SiteURL)
	r.GET("/metar/ads", uc.homeAds("manage", plugin.SiteURL))
	r.GET("/metar/ads/:id/preview", uc.homeAds("preview", plugin.SiteURL))
	r.PUT("/metar/ads/:id", uc.homeAds("update", plugin.SiteURL))
	r.POST("/metar/ads", uc.homeAds("create", plugin.SiteURL))
	r.DELETE("/metar/ads/:id", uc.homeAds("delete", plugin.SiteURL))
	uc.registerPublishing(r, answerAdminSessionUserID, plugin.SiteURL)
	uc.registerAdminTicketGrant(r, answerAdminSessionUserID, plugin.SiteURL)
	uc.registerAdminUserBindings(r, answerAdminSessionUserID, plugin.SiteURL)
	uc.registerAdminSettingsRoutes(r, answerAdminSessionUserID, plugin.SiteURL)
	uc.registerOperations(r, answerAdminSessionUserID, true)
	uc.registerExperience(r, answerAdminSessionUserID, true, plugin.SiteURL)
	uc.registerChat(r, answerAdminSessionUserID, true, plugin.SiteURL)
	uc.registerAwards(r, answerAdminSessionUserID, true, plugin.SiteURL)
	uc.registerEvents(r, answerAdminSessionUserID, true, plugin.SiteURL)
	uc.registerMarketplaceAdmin(r, answerAdminSessionUserID, plugin.SiteURL)
	uc.registerIntelAdmin(r, answerAdminSessionUserID, plugin.SiteURL)
	r.GET("/pulse/health", func(ctx *gin.Context) {
		config := uc.configSnapshot()
		ctx.JSON(http.StatusOK, gin.H{"pulse_base_url": config.PulseBaseURL})
	})
}

// formatContribution is display-only fixed-point formatting.
func formatContribution(milli int64) string { return strconv.FormatInt(milli/1000, 10) }
