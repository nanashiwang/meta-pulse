// Package creators extends Answer profiles. Identity, author follows, bookmarks,
// badge grants and all post content remain in their original Answer tables.
package creators

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"image/jpeg"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/apache/answer/pkg/uid"
	mysql "github.com/go-sql-driver/mysql"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/growth"
)

var (
	ErrInvalid   = errors.New("invalid_request")
	ErrForbidden = errors.New("forbidden")
	ErrMissing   = errors.New("not_found")
	ErrConflict  = errors.New("conflict")
	ErrLimit     = errors.New("limit_reached")
	ErrRate      = errors.New("rate_limited")
	requestKey   = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,96}$`)
	badgeKey     = regexp.MustCompile(`^[A-Za-z0-9]{2,24}$`)
	// Colors and local re-encoded photos only, never URLs or arbitrary CSS.
	background = regexp.MustCompile(`^(forest|lake|sunset|ink|iris|photo|#[a-fA-F0-9]{6})$`)
)

const (
	PageSize    = 20
	MaxColumns  = 20
	MaxPosts    = 60
	MaxFeatured = 4
	MaxBadges   = 6
	MaxFolders  = 50
	MaxCover    = 160 << 10
	visible     = "q.status IN (1,2) AND q.`show`=1"
	member      = "u.status=1 AND u.mail_status=1"
)

type Store struct{ db *sql.DB }

func New(db *sql.DB) *Store { return &Store{db: db} }

func (s *Store) Ensure(ctx context.Context) error {
	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS metar_creator_profile (
 user_id BIGINT PRIMARY KEY, background VARCHAR(16) NOT NULL, signature VARCHAR(160) NOT NULL,
 cover MEDIUMBLOB NULL, featured JSON NOT NULL, badge_mode VARCHAR(12) NOT NULL, badges JSON NOT NULL, version BIGINT NOT NULL,
 avatar_frame VARCHAR(16) NOT NULL DEFAULT 'none'
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS metar_creator_column (
 id BIGINT PRIMARY KEY AUTO_INCREMENT, user_id BIGINT NOT NULL, name VARCHAR(60) NOT NULL,
 description VARCHAR(300) NOT NULL, version BIGINT NOT NULL, INDEX owner_list(user_id,id)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS metar_creator_post (
 column_id BIGINT NOT NULL, question_id BIGINT NOT NULL, position INT NOT NULL,
 PRIMARY KEY(column_id,question_id), UNIQUE KEY ordered_posts(column_id,position)
 ) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS metar_creator_subscription (
 user_id BIGINT NOT NULL, column_id BIGINT NOT NULL, PRIMARY KEY(user_id,column_id), INDEX subscribers(column_id)
 ) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS metar_creator_request (
 user_id BIGINT NOT NULL, request_key VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 fingerprint BINARY(32) NOT NULL, receipt JSON NOT NULL, created_at BIGINT NOT NULL,
 PRIMARY KEY(user_id,request_key), INDEX recent(user_id,created_at)
 ) ENGINE=InnoDB`,
	} {
		if _, err := s.db.ExecContext(ctx, ddl); err != nil {
			return err
		}
	}
	// CREATE IF NOT EXISTS does not upgrade the original profile schema. Both
	// router groups and other instances may discover the old table concurrently.
	var present int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns
 WHERE table_schema=DATABASE() AND table_name='metar_creator_profile' AND column_name='avatar_frame'`).Scan(&present); err != nil {
		return err
	}
	if present == 0 {
		_, err := s.db.ExecContext(ctx, `ALTER TABLE metar_creator_profile ADD COLUMN avatar_frame VARCHAR(16) NOT NULL DEFAULT 'none'`)
		var dbErr *mysql.MySQLError
		if err != nil && !(errors.As(err, &dbErr) && dbErr.Number == 1060) {
			return err
		}
	}
	return nil
}

func validFrame(value string) bool {
	switch value {
	case "none", "bamboo", "tide", "amber", "orbit":
		return true
	}
	return false
}

func ValidKey(key string) bool { return requestKey.MatchString(key) }
func id(v string) bool {
	n, err := strconv.ParseInt(v, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == v
}
func text(v string, max int) bool {
	return utf8.ValidString(v) && utf8.RuneCountInString(v) <= max && strings.IndexFunc(v, unicode.IsControl) < 0
}
func username(v string) bool {
	return v != "" && v == strings.TrimSpace(v) && text(v, 50) && !strings.ContainsAny(v, `/\?#`)
}
func validBadge(v string) bool {
	if !badgeKey.MatchString(v) {
		return false
	}
	decoded := uid.DeShortID(v)
	return id(decoded) && uid.EnShortID(decoded) == v
}
func uniqueIDs(values []string, limit int, valid func(string) bool) bool {
	if len(values) > limit {
		return false
	}
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if seen[v] || !valid(v) {
			return false
		}
		seen[v] = true
	}
	return true
}

// Command contains only targets and preferences. The actor is never decoded from JSON.
type Command struct {
	Op          string   `json:"op"`
	Creator     string   `json:"creator,omitempty"`
	Column      string   `json:"column,omitempty"`
	Name        string   `json:"name,omitempty"`
	Description string   `json:"description,omitempty"`
	Version     int64    `json:"version,omitempty"`
	Posts       []string `json:"posts,omitempty"`
	Background  string   `json:"background,omitempty"`
	// Nil preserves both existing frames and pre-upgrade request fingerprints.
	AvatarFrame *string  `json:"avatar_frame,omitempty"`
	Cover       []byte   `json:"cover,omitempty"`
	Signature   string   `json:"signature,omitempty"`
	BadgeMode   string   `json:"badge_mode,omitempty"`
	Badges      []string `json:"badges,omitempty"`
	Folder      string   `json:"folder,omitempty"`
	From        string   `json:"from,omitempty"`
	Bookmark    string   `json:"bookmark,omitempty"`
}

func (c Command) Validate() error {
	valid := false
	switch c.Op {
	case "follow", "unfollow":
		valid = username(c.Creator)
	case "subscribe", "unsubscribe":
		valid = id(c.Column)
	case "profile":
		valid = (c.AvatarFrame == nil || validFrame(*c.AvatarFrame)) &&
			background.MatchString(c.Background) && len(c.Cover) <= MaxCover &&
			(len(c.Cover) == 0 || c.Background == "photo") && text(c.Signature, 160) && c.Version >= 0 &&
			uniqueIDs(c.Posts, MaxFeatured, id) && uniqueIDs(c.Badges, MaxBadges, validBadge) &&
			((c.BadgeMode == "auto" || c.BadgeMode == "hidden") && len(c.Badges) == 0 || c.BadgeMode == "chosen" && len(c.Badges) > 0)
	case "create_column", "edit_column":
		valid = strings.TrimSpace(c.Name) != "" && text(c.Name, 60) && text(c.Description, 300) && uniqueIDs(c.Posts, MaxPosts, id) &&
			((c.Op == "create_column" && c.Column == "" && c.Version == 0) || (c.Op == "edit_column" && id(c.Column) && c.Version > 0))
	case "delete_column":
		valid = id(c.Column) && c.Version > 0
	case "create_folder", "rename_folder":
		valid = strings.TrimSpace(c.Name) != "" && text(c.Name, 50) && ((c.Op == "create_folder" && c.Folder == "") || (c.Op == "rename_folder" && id(c.Folder)))
	case "delete_folder":
		valid = id(c.Folder)
	case "move":
		valid = id(c.Bookmark) && (id(c.From) || c.From == "0") && id(c.Folder) && c.Folder != c.From
	}
	if !valid {
		return ErrInvalid
	}
	return nil
}

type Receipt struct {
	OK bool   `json:"ok"`
	ID string `json:"id,omitempty"`
}

func missing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMissing
	}
	return err
}
func active(ctx context.Context, tx *sql.Tx, user string, lock bool) error {
	if !id(user) {
		return ErrForbidden
	}
	q := "SELECT id FROM `user` WHERE id=? AND status=1 AND mail_status=1"
	if lock {
		q += " FOR UPDATE"
	}
	var result string
	err := tx.QueryRowContext(ctx, q, user).Scan(&result)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	return err
}

func (s *Store) Execute(ctx context.Context, actor, key string, c Command) (Receipt, error) {
	if !ValidKey(key) || c.Validate() != nil {
		return Receipt{}, ErrInvalid
	}
	c.Name = strings.TrimSpace(c.Name)
	c.Signature = strings.TrimSpace(c.Signature)
	c.Description = strings.TrimSpace(c.Description)
	raw, err := json.Marshal(c)
	if err != nil {
		return Receipt{}, err
	}
	fingerprint := sha256.Sum256(raw)
	if len(c.Cover) > 0 {
		c.Cover, err = normalizeCover(c.Cover)
		if err != nil {
			return Receipt{}, err
		}
	}
	// Opposing follows may lock the two user rows in reverse order. Only a
	// deadlock victim is known to have rolled back; never retry an unknown commit.
	for try := 0; ; try++ {
		receipt, err := s.execute(ctx, actor, key, c, fingerprint)
		var dbErr *mysql.MySQLError
		if try >= 2 || !errors.As(err, &dbErr) || dbErr.Number != 1213 {
			return receipt, err
		}
	}
}
func (s *Store) execute(ctx context.Context, actor, key string, c Command, hash [32]byte) (Receipt, error) {
	var out Receipt
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	// Serialize all commands from one account, including first-ever profile edits.
	if err = active(ctx, tx, actor, true); err != nil {
		return out, err
	}
	var oldHash, receipt []byte
	err = tx.QueryRowContext(ctx, `SELECT fingerprint,receipt FROM metar_creator_request WHERE user_id=? AND request_key=?`, actor, key).Scan(&oldHash, &receipt)
	if err == nil {
		if string(oldHash) != string(hash[:]) {
			return out, ErrConflict
		}
		err = json.Unmarshal(receipt, &out)
		return out, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	now := time.Now().Unix()
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM metar_creator_request WHERE user_id=? AND created_at>?`, actor, now-60).Scan(&count); err != nil {
		return out, err
	}
	if count >= 60 {
		return out, ErrRate
	}
	switch c.Op {
	case "follow", "unfollow":
		err = follow(ctx, tx, actor, c.Creator, c.Op == "follow")
	case "profile":
		err = saveProfile(ctx, tx, actor, c)
	case "create_column", "edit_column", "delete_column":
		out.ID, err = saveColumn(ctx, tx, actor, c)
	case "subscribe", "unsubscribe":
		err = subscribe(ctx, tx, actor, c.Column, c.Op == "subscribe")
	default:
		out.ID, err = organize(ctx, tx, actor, c)
	}
	if err != nil {
		return Receipt{}, err
	}
	out.OK = true
	receipt, err = json.Marshal(out)
	if err != nil {
		return Receipt{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO metar_creator_request(user_id,request_key,fingerprint,receipt,created_at) VALUES(?,?,?,?,?)`, actor, key, hash[:], receipt, now); err != nil {
		return Receipt{}, err
	}
	if err = tx.Commit(); err != nil {
		return Receipt{}, err
	}
	return out, nil
}

func inserted(r sql.Result, err error) (string, error) {
	if err != nil {
		return "", err
	}
	n, err := r.LastInsertId()
	return strconv.FormatInt(n, 10), err
}
func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }
func ensureOwned(ctx context.Context, tx *sql.Tx, actor string, ids []string, badges bool) error {
	if len(ids) == 0 {
		return nil
	}
	q := "SELECT q.id FROM question q WHERE q.user_id=? AND " + visible + " AND q.id IN (" + placeholders(len(ids)) + ") FOR SHARE"
	if badges {
		q = `SELECT b.id FROM badge b WHERE b.id IN (` + placeholders(len(ids)) + `) AND b.status=1 AND EXISTS (SELECT 1 FROM badge_award a WHERE a.user_id=? AND a.badge_id=b.id AND a.is_badge_deleted=0) FOR SHARE`
	}
	args := make([]any, 0, len(ids)+1)
	if !badges {
		args = append(args, actor)
	}
	for _, v := range ids {
		if badges {
			v = uid.DeShortID(v)
		}
		args = append(args, v)
	}
	if badges {
		args = append(args, actor)
	}
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if n != len(ids) {
		return ErrForbidden
	}
	return nil
}

// Only a 4:1 thumbnail crosses the wire. Strip metadata, embedded previews and
// trailing bytes. Check dimensions before allocating the decoded pixel buffer.
func normalizeCover(input []byte) ([]byte, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(input))
	if err != nil || cfg.Width != 1024 || cfg.Height != 256 {
		return nil, ErrInvalid
	}
	img, err := jpeg.Decode(bytes.NewReader(input))
	if err != nil {
		return nil, ErrInvalid
	}
	var dst bytes.Buffer
	if jpeg.Encode(&dst, img, &jpeg.Options{Quality: 82}) != nil || dst.Len() > MaxCover {
		return nil, ErrInvalid
	}
	return dst.Bytes(), nil
}

func saveProfile(ctx context.Context, tx *sql.Tx, actor string, c Command) error {
	if c.AvatarFrame != nil && *c.AvatarFrame != "none" {
		var balance int64
		err := tx.QueryRowContext(ctx, "SELECT balance FROM metar_exp_account WHERE user_id=? FOR SHARE", actor).Scan(&balance)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if !growth.AppearanceAllowed("frame", growth.LevelFor(balance).Number) {
			return ErrForbidden
		}
	}
	if err := ensureOwned(ctx, tx, actor, c.Posts, false); err != nil {
		return err
	}
	if err := ensureOwned(ctx, tx, actor, c.Badges, true); err != nil {
		return err
	}
	if c.Background == "photo" && len(c.Cover) == 0 {
		if err := tx.QueryRowContext(ctx, "SELECT cover FROM metar_creator_profile WHERE user_id=? AND version=? AND background='photo' AND cover IS NOT NULL FOR UPDATE", actor, c.Version).Scan(&c.Cover); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrConflict
			}
			return err
		}
	}
	posts, _ := json.Marshal(c.Posts)
	badges, _ := json.Marshal(c.Badges)
	args := []any{c.Background, c.Signature, posts, c.BadgeMode, badges, c.Cover, c.AvatarFrame, actor}
	if c.Version == 0 {
		_, err := tx.ExecContext(ctx, `INSERT INTO metar_creator_profile(background,signature,featured,badge_mode,badges,cover,avatar_frame,user_id,version) VALUES(?,?,?,?,?,?,COALESCE(?,'none'),?,1)`, args...)
		var e *mysql.MySQLError
		if errors.As(err, &e) && e.Number == 1062 {
			return ErrConflict
		}
		return err
	}
	r, err := tx.ExecContext(ctx, `UPDATE metar_creator_profile SET background=?,signature=?,featured=?,badge_mode=?,badges=?,cover=?,avatar_frame=COALESCE(?,avatar_frame),version=version+1 WHERE user_id=? AND version=?`, append(args, c.Version)...)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	return nil
}
