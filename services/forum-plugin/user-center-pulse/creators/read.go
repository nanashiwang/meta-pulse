package creators

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"regexp"

	"github.com/apache/answer/pkg/uid"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/growth"
)

type Query struct {
	View, Creator, Column, Folder, Kind string
	Page                                int
}

func (q Query) Validate() error {
	if q.Page < 1 || q.Page > 10000 {
		return ErrInvalid
	}
	switch q.View {
	case "profile", "activity":
		if !username(q.Creator) {
			return ErrInvalid
		}
	case "column":
		if !id(q.Column) {
			return ErrInvalid
		}
	case "state":
		if !((username(q.Creator) && q.Column == "") || (id(q.Column) && q.Creator == "")) {
			return ErrInvalid
		}
	case "bookmarks":
		if q.Folder != "" && !id(q.Folder) {
			return ErrInvalid
		}
	case "following":
		if q.Kind != "authors" && q.Kind != "columns" {
			return ErrInvalid
		}
	case "feed", "studio", "posts", "library":
	default:
		return ErrInvalid
	}
	return nil
}
func (s *Store) Read(ctx context.Context, actor string, q Query) (any, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	switch q.View {
	case "profile":
		return profile(ctx, tx, q.Creator, "")
	case "activity":
		return timeline(ctx, tx, "", q.Creator, q.Page)
	case "column":
		return columnPage(ctx, tx, q.Column)
	case "library":
		return columnLibrary(ctx, tx, q.Page)
	}
	if err = active(ctx, tx, actor, false); err != nil {
		return nil, err
	}
	switch q.View {
	case "studio":
		return profile(ctx, tx, "", actor)
	case "state":
		return state(ctx, tx, actor, q)
	case "feed":
		return timeline(ctx, tx, actor, "", q.Page)
	case "following":
		return following(ctx, tx, actor, q)
	case "posts":
		return posts(ctx, tx, actor, q.Page)
	case "bookmarks":
		return bookmarks(ctx, tx, actor, q)
	}
	return nil, ErrInvalid
}

type Member struct {
	Username string `json:"username"`
	Name     string `json:"display_name"`
	Avatar   string `json:"avatar,omitempty"`
}

var avatarPath = regexp.MustCompile(`^/uploads?/[a-zA-Z0-9_/-]+[.](?i:jpe?g|webp|gif|png|avif)$`)

// Never forward the unfiltered Answer avatar object (e.g. gravatar metadata).
func (m *Member) clean() {
	var a struct {
		Type   string `json:"type"`
		Custom string `json:"custom"`
	}
	if json.Unmarshal([]byte(m.Avatar), &a) == nil && a.Type == "custom" {
		m.Avatar = a.Custom
	}
	src, err := url.Parse(m.Avatar)
	if err != nil || src.User != nil || !avatarPath.MatchString(src.Path) || !(src.Scheme == "" && src.Host == "" || src.Scheme == "https" && src.Host != "") {
		m.Avatar = ""
		return
	}
	// The shared browser avatar helper checks same origin for absolute URLs.
	src.RawQuery = ""
	src.Fragment = ""
	src.RawPath = ""
	m.Avatar = src.String()
}

type Post struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}
type Entry struct {
	Post
	Member
	AnswerID string `json:"answer_id,omitempty"`
	Created  int64  `json:"created"`
}
type Column struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     int64  `json:"version"`
	Subscribers int    `json:"subscribers"`
	Count       int    `json:"count"`
	Author      Member `json:"author"`
	Posts       []Post `json:"posts,omitempty"`
}
type Profile struct {
	Member
	Milestones   *Milestones `json:"milestones,omitempty"`
	Level        int         `json:"level"`
	Followers    int         `json:"followers"`
	Cover        []byte      `json:"cover,omitempty"`
	Background   string      `json:"background"`
	AvatarFrame  string      `json:"avatar_frame"`
	FrameAllowed bool        `json:"frame_allowed,omitempty"`
	Signature    string      `json:"signature"`
	Version      int64       `json:"version"`
	Featured     []Post      `json:"featured"`
	BadgeMode    string      `json:"badge_mode"`
	Badges       []string    `json:"badges"`
	Options      []string    `json:"options,omitempty"`
	Columns      []Column    `json:"columns"`
}
type State struct {
	Self      bool `json:"self"`
	Following bool `json:"following"`
}
type Page[T any] struct {
	Items []T  `json:"items"`
	More  bool `json:"more"`
}

func pageOf[T any](items []T) Page[T] {
	return Page[T]{items[:min(len(items), PageSize)], len(items) > PageSize}
}
func list[T any](ctx context.Context, tx *sql.Tx, read func(*sql.Rows, *T) error, query string, args ...any) ([]T, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []T{}
	for rows.Next() {
		var item T
		if err = read(rows, &item); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
func readPost(r *sql.Rows, p *Post) error { return r.Scan(&p.ID, &p.Title) }
func readMember(r *sql.Rows, m *Member) error {
	err := r.Scan(&m.Username, &m.Name, &m.Avatar)
	m.clean()
	return err
}

const userFields = "u.username,COALESCE(u.display_name,''),COALESCE(u.avatar,'')"
const follows = " FROM activity f JOIN config cfg ON cfg.id=f.activity_type AND cfg.`key`='user.follow' WHERE f.cancelled=0 AND f.user_id=? AND f.object_id<>f.user_id"

func profile(ctx context.Context, tx *sql.Tx, name, actor string) (Profile, error) {
	var p Profile
	var user string
	var balance int64
	var featured, badges []byte
	where, target := "u.username=?", name
	if actor != "" {
		where, target = "u.id=?", actor
	}
	err := tx.QueryRowContext(ctx, "SELECT u.id,"+userFields+`,COALESCE(g.balance,0),u.follow_count,
 COALESCE(p.background,'forest'),COALESCE(p.avatar_frame,'none'),p.cover,COALESCE(p.signature,''),COALESCE(p.version,0),COALESCE(p.featured,'[]'),COALESCE(p.badge_mode,'auto'),COALESCE(p.badges,'[]')`+
		" FROM `user` u LEFT JOIN metar_creator_profile p ON p.user_id=u.id LEFT JOIN metar_exp_account g ON g.user_id=u.id WHERE "+member+" AND "+where, target).Scan(
		&user, &p.Username, &p.Name, &p.Avatar, &balance, &p.Followers, &p.Background, &p.AvatarFrame, &p.Cover, &p.Signature, &p.Version, &featured, &p.BadgeMode, &badges)
	if err != nil {
		return p, missing(err)
	}
	p.clean()
	p.Level = growth.LevelFor(balance).Number
	allowed := growth.AppearanceAllowed("frame", p.Level)
	p.FrameAllowed = actor != "" && allowed
	if !allowed || !validFrame(p.AvatarFrame) {
		p.AvatarFrame = "none"
	}
	var selected, chosen []string
	if err = json.Unmarshal(featured, &selected); err != nil {
		return p, err
	}
	if err = json.Unmarshal(badges, &chosen); err != nil {
		return p, err
	}
	p.Featured = []Post{}
	if len(selected) > 0 {
		args := []any{user}
		for _, v := range selected {
			args = append(args, v)
		}
		items, e := list(ctx, tx, readPost, "SELECT q.id,q.title FROM question q WHERE q.user_id=? AND "+visible+" AND q.id IN ("+placeholders(len(selected))+")", args...)
		if e != nil {
			return p, e
		}
		for _, v := range selected {
			for _, item := range items {
				if item.ID == v {
					p.Featured = append(p.Featured, item)
				}
			}
		}
	}
	p.Badges = []string{}
	if actor != "" || p.BadgeMode != "hidden" {
		earned, e := list(ctx, tx, func(r *sql.Rows, v *string) error {
			var n string
			if err := r.Scan(&n); err != nil {
				return err
			}
			*v = uid.EnShortID(n)
			return nil
		},
			`SELECT b.id FROM badge_award a JOIN badge b ON b.id=a.badge_id WHERE a.user_id=? AND a.is_badge_deleted=0 AND b.status=1 GROUP BY b.id ORDER BY MAX(a.created_at) DESC,b.id`, user)
		if e != nil {
			return p, e
		}
		if actor != "" {
			p.Options = earned
		}
		if p.BadgeMode == "auto" {
			p.Badges = earned[:min(len(earned), MaxBadges)]
		}
		if p.BadgeMode == "chosen" {
			for _, v := range chosen {
				for _, k := range earned {
					if k == v {
						p.Badges = append(p.Badges, k)
						break
					}
				}
			}
		}
	}
	p.Columns, err = list(ctx, tx, readColumn, columnSelect+" WHERE "+member+" AND c.user_id=? ORDER BY c.id DESC", user)
	if err == nil && (actor != "" || p.BadgeMode != "hidden") {
		p.Milestones = milestones(ctx, tx, user)
	}
	return p, err
}

const columnSelect = `SELECT c.id,c.name,c.description,c.version,
 (SELECT COUNT(*) FROM metar_creator_subscription s JOIN ` + "`user`" + ` m ON m.id=s.user_id AND m.status=1 AND m.mail_status=1 WHERE s.column_id=c.id),
 (SELECT COUNT(*) FROM metar_creator_post cp JOIN question q ON q.id=cp.question_id WHERE cp.column_id=c.id AND q.user_id=c.user_id AND ` + visible + ")," + userFields + " FROM metar_creator_column c JOIN `user` u ON u.id=c.user_id"

func readColumn(rows *sql.Rows, c *Column) error {
	err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.Version, &c.Subscribers, &c.Count, &c.Author.Username, &c.Author.Name, &c.Author.Avatar)
	c.Author.clean()
	return err
}

// The discovery shelf never lists empty columns or the selection of a reader.
// The count and author visibility use the same snapshot as the public profile.
func columnLibrary(ctx context.Context, tx *sql.Tx, page int) (Page[Column], error) {
	query := columnSelect + " WHERE " + member + ` AND EXISTS (
 SELECT 1 FROM metar_creator_post cp JOIN question q ON q.id=cp.question_id
 WHERE cp.column_id=c.id AND q.user_id=c.user_id AND ` + visible + `)
 ORDER BY c.id DESC LIMIT ? OFFSET ?`
	rows, err := list(ctx, tx, readColumn, query, PageSize+1, (page-1)*PageSize)
	return pageOf(rows), err
}

func columnPage(ctx context.Context, tx *sql.Tx, id string) (Column, error) {
	rows, err := list(ctx, tx, readColumn, columnSelect+" WHERE c.id=? AND "+member, id)
	if err != nil {
		return Column{}, err
	}
	if len(rows) == 0 {
		return Column{}, ErrMissing
	}
	c := rows[0]
	c.Posts, err = list(ctx, tx, readPost, `SELECT q.id,q.title FROM metar_creator_column c JOIN metar_creator_post p ON p.column_id=c.id JOIN question q ON q.id=p.question_id AND q.user_id=c.user_id WHERE c.id=? AND `+visible+` ORDER BY p.position`, id)
	return c, err
}
func state(ctx context.Context, tx *sql.Tx, actor string, q Query) (State, error) {
	var out State
	var err error
	if q.Creator != "" {
		err = tx.QueryRowContext(ctx, "SELECT u.id=?,EXISTS(SELECT 1"+follows+" AND f.object_id=u.id) FROM `user` u WHERE u.username=? AND "+member, actor, actor, q.Creator).Scan(&out.Self, &out.Following)
	} else {
		err = tx.QueryRowContext(ctx, "SELECT u.id=?,EXISTS(SELECT 1 FROM metar_creator_subscription s WHERE s.user_id=? AND s.column_id=c.id) FROM metar_creator_column c JOIN `user` u ON u.id=c.user_id WHERE c.id=? AND "+member, actor, actor, q.Column).Scan(&out.Self, &out.Following)
	}
	return out, missing(err)
}
func following(ctx context.Context, tx *sql.Tx, actor string, q Query) (any, error) {
	offset := (q.Page - 1) * PageSize
	if q.Kind == "columns" {
		entries, err := list(ctx, tx, readColumn, columnSelect+" JOIN metar_creator_subscription s ON s.column_id=c.id WHERE s.user_id=? AND "+member+" ORDER BY c.id DESC LIMIT ? OFFSET ?", actor, PageSize+1, offset)
		return pageOf(entries), err
	}
	entries, err := list(ctx, tx, readMember, "SELECT "+userFields+" FROM `user` u WHERE "+member+" AND u.id IN (SELECT f.object_id"+follows+") ORDER BY u.username,u.id LIMIT ? OFFSET ?", actor, PageSize+1, offset)
	return pageOf(entries), err
}
func posts(ctx context.Context, tx *sql.Tx, actor string, page int) (Page[Post], error) {
	entries, err := list(ctx, tx, readPost, "SELECT q.id,q.title FROM question q WHERE q.user_id=? AND "+visible+" ORDER BY q.created_at DESC,q.id DESC LIMIT ? OFFSET ?", actor, PageSize+1, (page-1)*PageSize)
	return pageOf(entries), err
}

// Only the publishing author produces an event. A post found via multiple
// subscriptions or both a column and an author appears once, at publication.
func timeline(ctx context.Context, tx *sql.Tx, actor, name string, page int) (Page[Entry], error) {
	postJoin, answerJoin := "", ""
	postFilter, answerFilter := "u.username=?", "u.username=?"
	args := []any{name, name}
	if actor != "" {
		postJoin = ` JOIN (SELECT x.id FROM question x WHERE x.user_id IN (SELECT f.object_id` + follows + `)
 UNION SELECT cp.question_id FROM metar_creator_subscription s JOIN metar_creator_column c ON c.id=s.column_id
 JOIN metar_creator_post cp ON cp.column_id=c.id JOIN question x ON x.id=cp.question_id AND x.user_id=c.user_id WHERE s.user_id=?) matched ON matched.id=q.id `
		answerJoin = ` JOIN (SELECT DISTINCT f.object_id` + follows + `) followed ON followed.object_id=a.user_id `
		postFilter, answerFilter = "1=1", "1=1"
		args = []any{actor, actor, actor}
	}
	query := "SELECT q.id,q.title," + userFields + ",'' AS aid,UNIX_TIMESTAMP(q.created_at) AS published,q.id AS event_id FROM question q JOIN `user` u ON u.id=q.user_id" + postJoin + " WHERE " + postFilter + " AND " + visible + " AND " + member +
		" UNION ALL SELECT q.id,q.title," + userFields + ",CAST(a.id AS CHAR),UNIX_TIMESTAMP(a.created_at),a.id FROM answer a JOIN question q ON q.id=a.question_id JOIN `user` u ON u.id=a.user_id JOIN `user` parent ON parent.id=q.user_id" + answerJoin +
		" WHERE " + answerFilter + " AND a.status=1 AND parent.status=1 AND parent.mail_status=1 AND " + visible + " AND " + member + " ORDER BY published DESC,event_id DESC LIMIT ? OFFSET ?"
	items, err := list(ctx, tx, func(r *sql.Rows, e *Entry) error {
		var tie string
		err := r.Scan(&e.ID, &e.Title, &e.Username, &e.Name, &e.Avatar, &e.AnswerID, &e.Created, &tie)
		e.clean()
		return err
	}, query, append(args, PageSize+1, (page-1)*PageSize)...)
	return pageOf(items), err
}

type Folder struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
	Count   int    `json:"count"`
}
type Bookmark struct {
	Post
	Bookmark string `json:"bookmark"`
	Folder   string `json:"folder"`
}
type Library struct {
	Page[Bookmark]
	Folders []Folder `json:"folders"`
}

func bookmarks(ctx context.Context, tx *sql.Tx, actor string, q Query) (Library, error) {
	var out Library
	from := " FROM collection b JOIN question q ON q.id=b.object_id JOIN `user` u ON u.id=q.user_id WHERE b.user_id=? AND " + visible + " AND " + member
	folders, err := list(ctx, tx, func(r *sql.Rows, f *Folder) error { return r.Scan(&f.ID, &f.Name, &f.Default, &f.Count) },
		`SELECT g.id,g.name,g.default_group=1,COALESCE(t.n,0) FROM collection_group g LEFT JOIN (SELECT b.user_collection_group_id,COUNT(*) n`+from+` GROUP BY b.user_collection_group_id) t ON t.user_collection_group_id=g.id WHERE g.user_id=? ORDER BY g.default_group,g.id`, actor, actor)
	if err != nil {
		return out, err
	}
	out.Folders = folders
	args := []any{actor}
	if q.Folder != "" {
		found := false
		for _, f := range folders {
			if f.ID == q.Folder {
				found = true
				break
			}
		}
		if !found {
			return out, ErrMissing
		}
		from += " AND b.user_collection_group_id=?"
		args = append(args, q.Folder)
	}
	entries, err := list(ctx, tx, func(r *sql.Rows, b *Bookmark) error { return r.Scan(&b.ID, &b.Title, &b.Bookmark, &b.Folder) },
		"SELECT q.id,q.title,b.id,b.user_collection_group_id"+from+" ORDER BY b.updated_at DESC,b.id DESC LIMIT ? OFFSET ?", append(args, PageSize+1, (q.Page-1)*PageSize)...)
	out.Page = pageOf(entries)
	return out, err
}
