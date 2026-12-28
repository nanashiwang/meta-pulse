// Package mobilepush owns opt-in mobile installations, not forum sessions,
// inboxes or chat messages. Only its own tables are writable by this package.
package mobilepush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	ErrAccount        = errors.New("account unavailable")
	ErrConflict       = errors.New("conflict")
	ErrLimit          = errors.New("rate limited")
	errUnavailable    = errors.New("push unavailable")
	identifier        = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	registrationToken = regexp.MustCompile(`^[a-zA-Z0-9_:.~+/=-]+$`)
)

type Command struct {
	Op            string `json:"op"`
	Installation  string `json:"installation_id"`
	Platform      string `json:"platform"`
	Token         string `json:"token"`
	Chat          bool   `json:"chat"`
	Notifications bool   `json:"notifications"`
	QuietStart    int    `json:"quiet_start"`
	QuietEnd      int    `json:"quiet_end"`
}

func (c Command) Valid(key string) bool {
	if len(key) < 8 || len(key) > 96 || !identifier.MatchString(key) || len(c.Installation) < 16 || len(c.Installation) > 128 || !identifier.MatchString(c.Installation) {
		return false
	}
	if !(c.QuietStart == -1 && c.QuietEnd == -1) && !(c.QuietStart >= 0 && c.QuietStart < 24 && c.QuietEnd >= 0 && c.QuietEnd < 24) {
		return false
	}
	if c.Op != "register" && c.Op != "remove" {
		return false
	}
	if (c.Op == "register" || c.Platform != "") && c.Platform != "android" && c.Platform != "ios" {
		return false
	}
	if c.Op == "remove" && c.Token == "" {
		return true
	}
	return len(c.Token) >= 16 && len(c.Token) <= 4096 && registrationToken.MatchString(c.Token)
}

// Explicitly separate the two global uniqueness constraints. Neither an
// installation ID nor a push token is authority to change another actor's row.
var schema = []string{
	`CREATE TABLE IF NOT EXISTS metar_mobile_push_actor (
        user_id BIGINT UNSIGNED PRIMARY KEY
    ) ENGINE=InnoDB`,
	`CREATE TABLE IF NOT EXISTS metar_mobile_push_request (
        user_id BIGINT UNSIGNED NOT NULL, request_hash BINARY(32) NOT NULL,
        fingerprint BINARY(32) NOT NULL, registered BOOL NOT NULL, created_at BIGINT NOT NULL,
        PRIMARY KEY(user_id,request_hash), INDEX recent(user_id,created_at)
    ) ENGINE=InnoDB`,
	`CREATE TABLE IF NOT EXISTS metar_mobile_push_device (
        id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, user_id BIGINT UNSIGNED NOT NULL,
        installation BINARY(32) NOT NULL UNIQUE, platform VARCHAR(7) CHARACTER SET ascii NOT NULL,
        token_hash BINARY(32) NOT NULL UNIQUE, token_box VARBINARY(4140) NOT NULL,
        chat BOOL NOT NULL, notifications BOOL NOT NULL, quiet_start TINYINT NOT NULL,
        quiet_end TINYINT NOT NULL, expires_at BIGINT NOT NULL,
        INDEX by_user(user_id), INDEX expiry(expires_at)
    ) ENGINE=InnoDB`,
	// A stream is the Answer inbox (room_id=0) or a private room. Sequence
	// numbers are only comparable within that stream, never between rooms.
	`CREATE TABLE IF NOT EXISTS metar_mobile_push_stream (
        device_id BIGINT UNSIGNED NOT NULL, room_id BIGINT UNSIGNED NOT NULL,
        through_seq BIGINT UNSIGNED NOT NULL, attempts TINYINT UNSIGNED NOT NULL DEFAULT 0,
        retry_at BIGINT NOT NULL DEFAULT 0, PRIMARY KEY(device_id,room_id),
        FOREIGN KEY(device_id) REFERENCES metar_mobile_push_device(id) ON DELETE CASCADE
    ) ENGINE=InnoDB`,
}

type store struct {
	db  *sql.DB
	box cipher.AEAD
	now func() time.Time
}

func newStore(db *sql.DB, key []byte) (*store, error) {
	if len(key) != 32 {
		return nil, errUnavailable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errUnavailable
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, errUnavailable
	}
	return &store{db: db, box: box, now: time.Now}, nil
}

func (s *store) ensure(ctx context.Context) error {
	for _, q := range schema {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func digest(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

func tokenAAD(user int64, platform string, installation []byte) []byte {
	return append([]byte("metar-mobile-v1:"+strconv.FormatInt(user, 10)+":"+platform+":"), installation...)
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Bind the canonical numeric value for every SQL predicate. In particular,
// adjacent snowflake IDs must remain distinct beyond floating point precision.
func checkActor(ctx context.Context, q queryer, user string) (int64, error) {
	id, err := strconv.ParseInt(user, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != user {
		return 0, ErrAccount
	}
	var found int
	err = q.QueryRowContext(ctx, "SELECT 1 FROM `user` WHERE id=? AND status=1 AND mail_status=1", id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrAccount
	}
	return id, err
}

func mysqlError(err error, number uint16) bool {
	var driverErr *mysql.MySQLError
	return errors.As(err, &driverErr) && driverErr.Number == number
}

func (s *store) apply(ctx context.Context, actor, key string, c Command, enabled bool) (bool, error) {
	if !c.Valid(key) {
		return false, ErrConflict
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return false, errUnavailable
	}
	fingerprint, request := digest(raw), digest([]byte(key))
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	user, err := checkActor(ctx, tx, actor)
	if err != nil {
		return false, err
	}
	// Serialize new registrations, rate checks and replays without locking
	// Answer's user table or any chat rows.
	if _, err = tx.ExecContext(ctx, `INSERT INTO metar_mobile_push_actor(user_id) VALUES(?) ON DUPLICATE KEY UPDATE user_id=user_id`, user); err != nil {
		return false, err
	}
	var same, registered bool
	err = tx.QueryRowContext(ctx, `SELECT fingerprint=?,registered FROM metar_mobile_push_request WHERE user_id=? AND request_hash=?`, fingerprint, user, request).Scan(&same, &registered)
	if err == nil {
		if !same {
			return false, ErrConflict
		}
		return registered, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	registered = c.Op == "register"
	if registered && !enabled {
		return false, errUnavailable
	}
	now := s.now().Unix()
	var minute, day int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(IF(created_at>?,1,NULL)),COUNT(*) FROM metar_mobile_push_request WHERE user_id=? AND created_at>?`, now-60, user, now-86400).Scan(&minute, &day); err != nil {
		return false, err
	}
	// Reserve headroom for logout even if a rotating client reached its cap.
	if minute >= 40 || day >= 240 || (registered && (minute >= 20 || day >= 120)) {
		return false, ErrLimit
	}
	installation := digest([]byte(c.Installation))
	if registered {
		err = s.register(ctx, tx, user, installation, c, now)
	} else {
		// Deliberately indistinguishable from removing a nonexistent device.
		_, err = tx.ExecContext(ctx, `DELETE FROM metar_mobile_push_device WHERE user_id=? AND installation=?`, user, installation)
	}
	if mysqlError(err, 1062) {
		return false, ErrConflict
	}
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO metar_mobile_push_request(user_id,request_hash,fingerprint,registered,created_at) VALUES(?,?,?,?,?)`, user, request, fingerprint, registered, now); err != nil {
		return false, err
	}
	return registered, tx.Commit()
}

const deviceLifetime = 30 * 24 * time.Hour

func (s *store) register(ctx context.Context, tx *sql.Tx, user int64, installation []byte, c Command, now int64) error {
	var id, expiry int64
	var owner int64
	var platform string
	var chat, notices bool
	var start, end int
	err := tx.QueryRowContext(ctx, `SELECT id,user_id,platform,chat,notifications,quiet_start,quiet_end,expires_at FROM metar_mobile_push_device WHERE installation=? FOR UPDATE`, installation).Scan(&id, &owner, &platform, &chat, &notices, &start, &end, &expiry)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if id != 0 && (owner != user || platform != c.Platform) {
		return ErrConflict
	}
	box := s.box.Seal(nil, nil, []byte(c.Token), tokenAAD(user, c.Platform, installation))
	hash, expires := digest([]byte(c.Token)), now+int64(deviceLifetime/time.Second)
	if id == 0 {
		var devices int
		if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM metar_mobile_push_device WHERE user_id=? AND expires_at>?`, user, now).Scan(&devices); err != nil {
			return err
		}
		if devices >= 8 {
			return ErrLimit
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO metar_mobile_push_device(user_id,installation,platform,token_hash,token_box,chat,notifications,quiet_start,quiet_end,expires_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, user, installation, c.Platform, hash, box, c.Chat, c.Notifications, c.QuietStart, c.QuietEnd, expires)
		if err != nil {
			return err
		}
		id, err = result.LastInsertId()
		if err != nil {
			return err
		}
	} else {
		if _, err = tx.ExecContext(ctx, `UPDATE metar_mobile_push_device SET token_hash=?,token_box=?,chat=?,notifications=?,quiet_start=?,quiet_end=?,expires_at=? WHERE id=? AND user_id=?`, hash, box, c.Chat, c.Notifications, c.QuietStart, c.QuietEnd, expires, id, user); err != nil {
			return err
		}
		// A token refresh must not reset watermarks or redeliver old events.
		if expiry > now && chat == c.Chat && notices == c.Notifications && start == c.QuietStart && end == c.QuietEnd {
			return nil
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM metar_mobile_push_stream WHERE device_id=?`, id); err != nil {
			return err
		}
	}
	// Snapshot existing tails, not wall time (both sources have second
	// precision). New opt-ins, including re-enabling, never drain a backlog.
	if c.Notifications {
		if _, err = tx.ExecContext(ctx, `INSERT INTO metar_mobile_push_stream(device_id,room_id,through_seq) SELECT ?,0,COALESCE(MAX(id),0) FROM notification`, id); err != nil {
			return err
		}
	}
	if c.Chat {
		_, err = tx.ExecContext(ctx, `INSERT INTO metar_mobile_push_stream(device_id,room_id,through_seq)
            SELECT ?,r.id,r.seq FROM metar_chat_member m JOIN metar_chat_room r ON r.id=m.room_id
            WHERE m.user_id=? AND m.state='active' AND r.kind IN ('direct','group') AND r.closed=0`, id, user)
		// Chat initializes lazily. Never bootstrap its schema from push.
		if err != nil && !mysqlError(err, 1146) {
			return err
		}
	}
	return nil
}
