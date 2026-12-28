package mobilepush

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Only a private mount is read. The access file is a short-lived OAuth 2.0
// bearer for firebase.messaging, refreshed atomically by the workload identity
// provider, NOT an API key, service-account JSON or a long-lived signing key.
// The separate at-rest file is exactly 32 random bytes, stable across restarts.
type config struct {
	project, accessFile, boxFile string
}

type Service struct {
	store atomic.Pointer[store]
	ready atomic.Bool
}

// Start runs once from the authenticated plugin hook. A disabled service does
// not open a pool, read a secret, migrate tables or launch a worker. Even when
// enabled, no disk, SQL or provider I/O is on the forum startup path.
func Start(ctx context.Context) *Service {
	service := new(Service)
	if os.Getenv("METAR_MOBILE_PUSH_ENABLED") != "1" {
		return service
	}
	cfg := config{
		project:    os.Getenv("METAR_MOBILE_PUSH_PROJECT"),
		accessFile: os.Getenv("METAR_MOBILE_PUSH_ACCESS_FILE"),
		boxFile:    os.Getenv("METAR_MOBILE_PUSH_KEY_FILE"),
	}
	if !projectID.MatchString(cfg.project) || !filepath.IsAbs(cfg.accessFile) || !filepath.IsAbs(cfg.boxFile) || filepath.Clean(cfg.accessFile) == filepath.Clean(cfg.boxFile) {
		log.Print("mobile push disabled: incomplete private configuration")
		return service
	}
	db, err := pool(os.Getenv("FORUM_BINDING_GUARD_DSN"))
	if err != nil {
		log.Print("mobile push disabled: invalid database configuration")
		return service
	}
	go service.run(ctx, db, cfg)
	return service
}

func pool(dsn string) (*sql.DB, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.DBName == "" || cfg.TLSConfig == "skip-verify" || cfg.TLSConfig == "preferred" {
		return nil, errUnavailable
	}
	cfg.MultiStatements = false
	cfg.Timeout = 2 * time.Second
	cfg.ReadTimeout = 3 * time.Second
	cfg.WriteTimeout = 3 * time.Second
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, errUnavailable
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

func (s *Service) Enabled(ctx context.Context, user string) (bool, error) {
	st := s.store.Load()
	if st == nil || !s.ready.Load() {
		return false, nil
	}
	if _, err := checkActor(ctx, st.db, user); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) Apply(ctx context.Context, user, key string, cmd Command) (bool, error) {
	st := s.store.Load()
	if st == nil {
		return false, errUnavailable
	}
	// An identity/provider outage must not stop a logout or an identical replay.
	return st.apply(ctx, user, key, cmd, s.ready.Load())
}

func privateFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errUnavailable
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errUnavailable
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errUnavailable
	}
	return b, nil
}

var bearer = regexp.MustCompile(`^[a-zA-Z0-9._~+/-]+=*$`)

func (s *Service) cycle(ctx context.Context, db *sql.DB, cfg config, client *http.Client) (wait time.Duration, err error) {
	// Plugin workers do not have Gin's recovery middleware. Fail closed and
	// back off without printing a panic, provider response or underlying error.
	defer func() {
		if recover() != nil {
			err = errUnavailable
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	st := s.store.Load()
	if st == nil {
		key, err := privateFile(cfg.boxFile, 32)
		if err != nil {
			return 0, err
		}
		st, err = newStore(db, key)
		clear(key)
		if err != nil {
			return 0, err
		}
		if err = st.ensure(ctx); err != nil {
			return 0, err
		}
		s.store.Store(st)
	}
	raw, err := privateFile(cfg.accessFile, 8192)
	if err != nil {
		return 0, err
	}
	access := bytes.TrimSpace(raw)
	if len(access) < 16 || !bearer.Match(access) {
		return 0, errUnavailable
	}
	return st.batch(ctx, fcmSender(client, cfg.project, string(access)))
}

func (s *Service) run(ctx context.Context, db *sql.DB, cfg config) {
	defer db.Close()
	client := fcmClient()
	defer client.CloseIdleConnections()
	const poll = 10 * time.Second
	var backoff time.Duration
	for ctx.Err() == nil {
		wait, err := s.cycle(ctx, db, cfg, client)
		s.ready.Store(err == nil)
		if err != nil {
			if backoff == 0 {
				log.Print("mobile push paused; will retry")
			}
			backoff = min(max(2*backoff, 15*time.Second), 5*time.Minute)
			wait = max(wait, backoff)
		} else {
			backoff = 0
			wait = poll
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
