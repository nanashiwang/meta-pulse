// Package spotlight stores an opt-in ordered list of marketplace references.
// It never connects to a game or treats a recommendation as an achievement.
package spotlight

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/creators"
)

const MaxGames = 3
const maxVersion = 1<<53 - 1

var (
	ErrInvalid     = errors.New("invalid_request")
	ErrForbidden   = errors.New("forbidden")
	ErrConflict    = errors.New("conflict")
	ErrUnavailable = errors.New("game_unavailable")
	ErrRate        = errors.New("rate_limited")
)

type Store struct{ db *sql.DB }

func New(db *sql.DB) *Store { return &Store{db: db} }

// No foreign keys into optional marketplace tables. Missing catalog data must
// neither provision the market nor prevent a user from clearing the shelf.
func (s *Store) Ensure(ctx context.Context) error {
	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS metar_player_spotlight (
            user_id BIGINT PRIMARY KEY, selection JSON NOT NULL, version BIGINT NOT NULL
        ) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS metar_spotlight_request (
            user_id BIGINT NOT NULL, request_key VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
            fingerprint BINARY(32) NOT NULL, version BIGINT NOT NULL, created_at BIGINT NOT NULL,
            PRIMARY KEY(user_id,request_key), INDEX recent(user_id,created_at)
        ) ENGINE=InnoDB`,
	} {
		if _, err := s.db.ExecContext(ctx, ddl); err != nil {
			return err
		}
	}
	return nil
}

type Command struct {
	IDs     []string `json:"ids"`
	Version int64    `json:"version"`
}
type Receipt struct {
	OK      bool  `json:"ok"`
	Version int64 `json:"version"`
}

func ValidID(id string) bool {
	n, err := strconv.ParseUint(id, 10, 64)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == id
}
func (c Command) Valid() bool {
	if c.Version < 0 || c.Version >= maxVersion || c.IDs == nil || len(c.IDs) > MaxGames {
		return false
	}
	seen := make(map[string]bool, MaxGames)
	for _, id := range c.IDs {
		if !ValidID(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

type accountReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func account(ctx context.Context, tx accountReader, actor string, lock bool) (string, error) {
	if !ValidID(actor) {
		return "", ErrForbidden
	}
	q := "SELECT username FROM `user` WHERE id=? AND status=1 AND mail_status=1"
	if lock {
		q += " FOR UPDATE"
	}
	var name string
	err := tx.QueryRowContext(ctx, q, actor).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrForbidden
	}
	return name, err
}

func (s *Store) Save(ctx context.Context, actor, key string, cmd Command) (Receipt, error) {
	var out Receipt
	if !cmd.Valid() || !creators.ValidKey(key) {
		return out, ErrInvalid
	}
	body, err := json.Marshal(cmd)
	if err != nil {
		return out, err
	}
	hash := sha256.Sum256(body)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	// Serialize even the first save on the real account. Re-check eligibility
	// before replay; an old receipt never rewrites or republishes a selection.
	if _, err = account(ctx, tx, actor, true); err != nil {
		return out, err
	}
	var oldHash []byte
	var version int64
	err = tx.QueryRowContext(ctx, `SELECT fingerprint,version FROM metar_spotlight_request WHERE user_id=? AND request_key=?`, actor, key).Scan(&oldHash, &version)
	if err == nil {
		if !bytes.Equal(oldHash, hash[:]) {
			return out, ErrConflict
		}
		return Receipt{OK: true, Version: version}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `SELECT version FROM metar_player_spotlight WHERE user_id=? FOR UPDATE`, actor).Scan(&version)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	if version != cmd.Version {
		return out, ErrConflict
	}
	now := time.Now().Unix()
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM metar_spotlight_request WHERE user_id=? AND created_at>?`, actor, now-60).Scan(&count); err != nil {
		return out, err
	}
	if count >= 30 {
		return out, ErrRate
	}
	games, err := selected(ctx, tx, cmd.IDs, true)
	if err != nil {
		return out, err
	}
	if len(games) != len(cmd.IDs) {
		return out, ErrUnavailable
	}
	ids, err := json.Marshal(cmd.IDs)
	if err != nil {
		return out, err
	}
	version++
	if _, err = tx.ExecContext(ctx, `INSERT INTO metar_player_spotlight(user_id,selection,version) VALUES(?,?,?)
        ON DUPLICATE KEY UPDATE selection=?,version=?`, actor, ids, version, ids, version); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO metar_spotlight_request(user_id,request_key,fingerprint,version,created_at) VALUES(?,?,?,?,?)`, actor, key, hash[:], version, now); err != nil {
		return out, err
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	return Receipt{OK: true, Version: version}, nil
}
