package marketplace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

const publicFrom = " FROM metar_market_item m JOIN question q ON q.id=m.question_id JOIN `user` u ON u.id=m.author_id "
const visible = "m.live_json IS NOT NULL AND m.status<>'archived' AND q.user_id=m.author_id AND q.status IN (1,2) AND q.`show`=1 AND u.status=1 AND u.mail_status=1"
const publicColumns = `m.id,m.live_json,m.version,m.embed_allowed,m.demo_status,m.featured,m.created_at,m.updated_at,m.published_at,q.title,u.username,u.display_name,u.avatar,q.answer_count,q.view_count`

func publicItem(row scanner) (Item, error) {
	item, err := scanPublic(row)
	// The additional post is independently moderated. Only detail, after a
	// fresh visibility check, can expose its ID or title.
	item.Entry.DiscussionID = ""
	return item, err
}
func scanPublic(row scanner) (Item, error) {
	var item Item
	var raw string
	err := row.Scan(&item.ID, &raw, &item.Version, &item.EmbedAllowed, &item.DemoStatus, &item.Featured, &item.CreatedAt, &item.UpdatedAt, &item.PublishedAt, &item.Title, &item.Author.Username, &item.Author.Name, &item.Author.Avatar, &item.AnswerCount, &item.ViewCount)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	if err != nil {
		return item, err
	}
	err = json.Unmarshal([]byte(raw), &item.Entry)
	item.Status = "published"
	item.HasPublished = true
	return item, err
}
func escapeLike(value string) string {
	r := strings.NewReplacer("=", "==", "%", "=%", "_", "=_")
	return "%" + r.Replace(value) + "%"
}
func (s *Store) List(ctx context.Context, q Query) (Page, error) {
	return s.list(ctx, q, "")
}
func (s *Store) Following(ctx context.Context, user string, q Query) (Page, error) {
	if !validID(user) {
		return Page{}, ErrForbidden
	}
	if q.Kind == "idea" {
		return Page{}, ErrInvalid
	}
	q.Kind = "project"
	return s.list(ctx, q, user)
}
func (s *Store) snapshot(ctx context.Context) (*sql.Tx, error) {
	return s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
}
func (s *Store) list(ctx context.Context, q Query, user string) (Page, error) {
	if err := q.Validate(false); err != nil {
		return Page{}, err
	}
	tx, err := s.snapshot(ctx)
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	where := visible
	args := []any{}
	if user != "" {
		if err = active(ctx, tx, user, false); err != nil {
			return Page{}, err
		}
		where += " AND EXISTS (SELECT 1 FROM metar_market_activity a WHERE a.user_id=? AND a.item_id=m.id AND a.following=1)"
		args = append(args, user)
	}
	if q.Creator != "" {
		where += " AND u.username=? AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.relation'))='self' AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.kind'))='project'"
		args = append(args, q.Creator)
	}
	if q.WorkType != "" {
		// Explicit classifications win. Only an old play card implies a game;
		// do not guess a type from unstructured post text or a GitHub link.
		where += " AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.kind'))='project' AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.work_type')),IF(JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.display_mode'))='play','game','other'))=?"
		args = append(args, q.WorkType)
	}
	if q.Topic != "" {
		where += " AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.topic'))=?"
		args = append(args, q.Topic)
	}
	if q.Kind != "" {
		where += " AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.kind'))=?"
		args = append(args, q.Kind)
	}
	if q.UseCase != "" {
		where += " AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.use_case'))=?"
		args = append(args, q.UseCase)
	}
	if q.Capability == "demo" {
		where += " AND m.demo_status='available' AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.demo_url'))<>''"
	}
	if q.Capability == "github" {
		where += " AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.github_url'))<>''"
	}
	if q.Text != "" {
		where += " AND (q.title LIKE ? ESCAPE '=' OR JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.summary')) LIKE ? ESCAPE '=' OR JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.tech_stack')) LIKE ? ESCAPE '=')"
		p := escapeLike(q.Text)
		args = append(args, p, p, p)
	}
	out := Page{Items: []Item{}, Page: q.Page, PageSize: 24}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*)`+publicFrom+`WHERE `+where, args...).Scan(&out.Count); err != nil {
		return out, err
	}
	order := "m.published_at DESC,m.id DESC"
	if q.Order == "featured" {
		order = "m.featured DESC," + order
	}
	args = append(args, out.PageSize, (q.Page-1)*out.PageSize)
	rows, err := tx.QueryContext(ctx, `SELECT `+publicColumns+publicFrom+`WHERE `+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		v, e := publicItem(rows)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	return out, rows.Err()
}
func (s *Store) Get(ctx context.Context, id string) (Item, error) {
	if !validID(id) {
		return Item{}, ErrInvalid
	}
	return publicItem(s.DB.QueryRowContext(ctx, `SELECT `+publicColumns+publicFrom+`WHERE `+visible+` AND m.id=?`, id))
}
func (s *Store) Detail(ctx context.Context, id string) (Detail, error) {
	if !validID(id) {
		return Detail{}, ErrInvalid
	}
	tx, err := s.snapshot(ctx)
	if err != nil {
		return Detail{}, err
	}
	defer tx.Rollback()
	const getSQL = `SELECT ` + publicColumns + publicFrom + `WHERE ` + visible + ` AND m.id=?`
	item, err := scanPublic(tx.QueryRowContext(ctx, getSQL, id))
	if err != nil {
		return Detail{}, err
	}
	out := Detail{Item: item, Projects: []Item{}, Releases: []Release{}}
	if item.Entry.Kind == "project" {
		if err = loadWorkDetail(ctx, tx, &out); err != nil {
			return Detail{}, err
		}
	}
	if item.Entry.SourceIdeaID != "" {
		source, e := publicItem(tx.QueryRowContext(ctx, getSQL, item.Entry.SourceIdeaID))
		if e == nil {
			out.Source = &source
		} else if errors.Is(e, ErrNotFound) {
			out.Item.Entry.SourceIdeaID = ""
		} else {
			return out, e
		}
	}
	if item.Entry.Kind == "idea" {
		rows, e := tx.QueryContext(ctx, `SELECT `+publicColumns+publicFrom+`WHERE `+visible+` AND JSON_UNQUOTE(JSON_EXTRACT(m.live_json,'$.source_idea_id'))=? ORDER BY m.published_at DESC,m.id DESC LIMIT 50`, id)
		if e != nil {
			return out, e
		}
		defer rows.Close()
		for rows.Next() {
			v, e := publicItem(rows)
			if e != nil {
				return out, e
			}
			out.Projects = append(out.Projects, v)
		}
		if e = rows.Err(); e != nil {
			return out, e
		}
	}
	return out, nil
}
func (s *Store) PrivateList(ctx context.Context, user string, q Query, admin bool) (Page, error) {
	tx, err := s.snapshot(ctx)
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	if err := active(ctx, tx, user, admin); err != nil {
		return Page{}, err
	}
	if err := q.Validate(admin); err != nil {
		return Page{}, err
	}
	where := "1=1"
	args := []any{}
	if !admin {
		where = "m.author_id=?"
		args = append(args, user)
	}
	if q.ID != "" {
		where += " AND m.id=?"
		args = append(args, q.ID)
	}
	if q.Status != "" {
		where += " AND m.status=?"
		args = append(args, q.Status)
	}
	out := Page{Items: []Item{}, Page: q.Page, PageSize: 24}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM metar_market_item m WHERE `+where, args...).Scan(&out.Count); err != nil {
		return out, err
	}
	args = append(args, out.PageSize, (q.Page-1)*out.PageSize)
	rows, err := tx.QueryContext(ctx, `SELECT `+storedColumns+` FROM metar_market_item m WHERE `+where+` ORDER BY m.updated_at DESC,m.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return out, err
	}
	list := []stored{}
	for rows.Next() {
		v, e := scanStored(rows)
		if e != nil {
			rows.Close()
			return out, e
		}
		list = append(list, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for _, v := range list {
		item, e := s.privateItem(ctx, tx, v)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func loadWorkDetail(ctx context.Context, tx *sql.Tx, out *Detail) error {
	id := out.Item.ID
	if ref := out.Item.Entry.DiscussionID; ref != "" {
		var d Discussion
		err := tx.QueryRowContext(ctx, "SELECT q.id,q.title,q.answer_count FROM question q JOIN metar_market_item m ON m.author_id=q.user_id WHERE m.id=? AND q.id=? AND q.status IN (1,2) AND q.`show`=1", id, ref).Scan(&d.ID, &d.Title, &d.AnswerCount)
		if errors.Is(err, sql.ErrNoRows) {
			out.Item.Entry.DiscussionID = ""
		} else if err != nil {
			return err
		} else {
			out.Discussion = &d
		}
	}
	c := &out.Counts
	err := tx.QueryRowContext(ctx, "SELECT COUNT(IF(a.following,1,NULL)),COUNT(IF(a.feedback='useful',1,NULL)),COUNT(IF(a.feedback='suggestion',1,NULL)),COUNT(IF(a.feedback='issue',1,NULL)) FROM metar_market_activity a JOIN `user` u ON u.id=a.user_id WHERE a.item_id=? AND u.status=1 AND u.mail_status=1", id).Scan(&c.Followers, &c.Useful, &c.Suggestion, &c.Issue)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT release_version,changelog,published_at FROM metar_market_release WHERE item_id=? AND visible=1 ORDER BY revision DESC LIMIT 50`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r Release
		if err = rows.Scan(&r.Version, &r.Changelog, &r.PublishedAt); err != nil {
			return err
		}
		out.Releases = append(out.Releases, r)
	}
	return rows.Err()
}
