// Command connect hosts the community's optional, single-replica MCP service.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/briefing"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/catalog"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/consent"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/market"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/personal"
	"github.com/nanashiwang/meta-pulse/services/connect/internal/server"
)

func setting(key, fallback string) string {
	if s := os.Getenv(key); s != "" {
		return s
	}
	return fallback
}
func upstream(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && s == u.Scheme+"://"+u.Host
}
func handler(ctx context.Context) (http.Handler, error) {
	origin := strings.TrimSuffix(setting("CONNECT_ORIGIN", "https://metarhub.com"), "/")
	forum := setting("CONNECT_FORUM", "http://forum")
	intel := setting("CONNECT_INTEL", "http://intel-api:8090")
	if !upstream(forum) || !upstream(intel) || !upstream(origin) || !strings.HasPrefix(origin, "https://") {
		return nil, errors.New("invalid upstream configuration")
	}
	dir := setting("CONNECT_DATA_DIR", "/var/lib/metar-connect")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	bridge := personal.NewBridge(forum, os.Getenv("CONNECT_BRIDGE_KEY"))
	if os.Getenv("CONNECT_BRIDGE_KEY") != "" && os.Getenv("CONNECT_BRIDGE_KEY") == os.Getenv("CONNECT_SUMMARY_KEY") {
		return nil, errors.New("separate service credentials required")
	}
	adminFlag := os.Getenv("CONNECT_ADMIN_ENABLED")
	if adminFlag != "" && adminFlag != "false" && (adminFlag != "true" || !bridge.Enabled()) {
		return nil, errors.New("invalid administrator configuration")
	}
	cfg := server.Web{Lifetime: ctx, ControlDir: dir, Origin: origin, BehindGateway: os.Getenv("CONNECT_BEHIND_GATEWAY") == "true", Tools: catalog.New(forum, intel, origin), Identity: bridge.Identity}
	marketServer, err := market.New(dir, forum, origin, bridge.Identity)
	if err != nil {
		return nil, err
	}
	cfg.Tools = append(cfg.Tools, catalog.Extras(forum, intel, origin)...)
	cfg.Tools = append(cfg.Tools, marketServer.Tool())
	cfg.Register = marketServer.Register
	if bridge.Enabled() {
		games, err := bridge.Games(os.Getenv("CONNECT_GAMES_PROVIDER"), os.Getenv("CONNECT_GAMES_CERT_DIR"))
		if err != nil {
			return nil, err
		}
		cfg.Tools = append(cfg.Tools, games...)
		oauth, err := consent.NewWithGames(origin, dir, bridge.Subject, len(games) != 0)
		if err != nil {
			return nil, err
		}
		drafts, err := personal.NewDrafts(dir)
		if err != nil {
			return nil, err
		}
		brief, err := briefing.New(dir, bridge.Identity, bridge.Briefing)
		if err != nil {
			return nil, err
		}
		if adminFlag == "true" {
			management, err := consent.NewAdmin(origin, dir, bridge.AdminSubject, bridge.Admin)
			if err != nil {
				return nil, err
			}
			cfg.Admin = &server.Management{OAuth: management, Members: oauth, Market: marketServer, Report: brief.Recent}
		}
		go brief.Run(ctx)
		cfg.Tools = append(cfg.Tools, bridge.Tools()...)
		cfg.Tools = append(cfg.Tools, drafts.Tool())
		cfg.Member = oauth
		cfg.Active = bridge.Active
		cfg.Register = func(mux *http.ServeMux) {
			marketServer.Register(mux)
			oauth.Register(mux)
			drafts.Register(mux, bridge.Subject)
			brief.Register(mux)
		}
		go func() {
			t := time.NewTicker(10 * time.Minute)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					if drafts.Cleanup() != nil {
						log.Print("draft cleanup failed")
					}
				}
			}
		}()
	} else if os.Getenv("CONNECT_BRIDGE_KEY") != "" {
		return nil, errors.New("invalid membership configuration")
	}
	cfg.Summarize, err = server.NewSummary(os.Getenv("CONNECT_SUMMARY_URL"), os.Getenv("CONNECT_SUMMARY_MODEL"), os.Getenv("CONNECT_SUMMARY_KEY"))
	if err != nil {
		return nil, err
	}
	return server.New(cfg)
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	h, err := handler(ctx)
	if err != nil {
		log.Fatal("Connect could not start: check site settings and private storage")
	}
	srv := &http.Server{Addr: setting("CONNECT_ADDR", ":8092"), Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 32 << 10}
	go func() {
		<-ctx.Done()
		stop, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		srv.Shutdown(stop)
	}()
	log.Println("METAR Connect ready")
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("Connect listener failed")
	}
}
