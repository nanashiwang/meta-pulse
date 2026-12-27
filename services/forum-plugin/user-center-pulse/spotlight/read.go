package spotlight

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/creators"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/marketplace"
)

// No demo URLs, author profiles, draft fields or unavailable IDs in public JSON.
type Game struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Cover string `json:"cover,omitempty"`
	Art   string `json:"art,omitempty"`
}
type Profile struct {
	Username string `json:"username"`
	Items    []Game `json:"items"`
}
type Studio struct {
	Profile
	Command
}
type Page struct {
	Items []Game `json:"items"`
	Next  int    `json:"next,omitempty"`
}

var coverPath = regexp.MustCompile(`^/uploads/post/[a-zA-Z0-9_-]{1,128}\.(?:jpg|jpeg|png|webp)$`)

// Keep marketplace's explicit-type precedence. A play card without a type is
// the legacy game format. Only approved live metadata is passed to this helper.
func game(id, title string, entry marketplace.Entry) (Game, bool) {
	play := entry.DisplayMode == "play"
	if !ValidID(id) || strings.TrimSpace(title) == "" || entry.Kind != "project" ||
		!(entry.WorkType == "game" || (entry.WorkType == "" && play)) {
		return Game{}, false
	}
	g := Game{ID: id, Title: title}
	if play && entry.DemoURL == marketplace.TokenFarmURL {
		g.Art = "farm"
	} else {
		if url, err := marketplace.SafeURL(entry.DemoURL); err != nil || url == "" {
			return Game{}, false
		}
		if play && entry.DemoURL == "https://duobao.xiaolihh.top/" {
			g.Art = "treasure"
		}
	}
	// Older play cards referenced expired uploads. Use a local illustration
	// rather than loading game hosts; a newly approved local cover wins.
	if coverPath.MatchString(entry.CoverURL) &&
		!(g.Art == "farm" && entry.CoverURL == "/uploads/post/5VW7QZSN5z7.jpg") &&
		!(g.Art == "treasure" && entry.CoverURL == "/uploads/post/5X5TF8eXJew.jpg") {
		g.Cover = entry.CoverURL
	}
	return g, true
}

func missingCatalog(err error) bool {
	var dbErr *mysql.MySQLError
	return errors.As(err, &dbErr) && dbErr.Number == 1146 && strings.Contains(dbErr.Message, "metar_market_item")
}

// As in marketplace/read.go, a revision under review does not withdraw the
// last approved version. Read it inside this transaction, not via per-item GETs.
const liveGames = "SELECT m.id,q.title,m.live_json FROM metar_market_item m JOIN question q ON q.id=m.question_id JOIN `user` u ON u.id=m.author_id " +
	"WHERE m.live_json IS NOT NULL AND m.status<>'archived' AND m.demo_status='available' AND q.user_id=m.author_id " +
	"AND q.status IN (1,2) AND q.`show`=1 AND u.status=1 AND u.mail_status=1 "

func selected(ctx context.Context, tx *sql.Tx, ids []string, lock bool) ([]Game, error) {
	items := make([]Game, 0, len(ids))
	if len(ids) == 0 {
		return items, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	query := liveGames + " AND m.id IN (" + strings.Repeat("?,", len(ids)-1) + "?)"
	if lock {
		query += " FOR SHARE"
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if missingCatalog(err) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := make(map[string]Game, len(ids))
	for rows.Next() {
		var id, title string
		var raw []byte
		if err = rows.Scan(&id, &title, &raw); err != nil {
			return nil, err
		}
		var entry marketplace.Entry
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		if item, ok := game(id, title, entry); ok {
			byID[id] = item
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if item, ok := byID[id]; ok {
			items = append(items, item)
		}
	}
	return items, nil
}

func (s *Store) Profile(ctx context.Context, name string) (Profile, error) {
	out := Profile{Items: []Game{}}
	if (creators.Query{View: "profile", Creator: name, Page: 1}).Validate() != nil {
		return out, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT u.username,s.selection FROM `user` u JOIN metar_player_spotlight s ON s.user_id=u.id WHERE u.username=? AND u.status=1 AND u.mail_status=1", name).Scan(&out.Username, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	var cmd Command
	if json.Unmarshal(raw, &cmd.IDs) != nil || !cmd.Valid() {
		return out, ErrInvalid
	}
	out.Items, err = selected(ctx, tx, cmd.IDs, false)
	return out, err
}
func (s *Store) Studio(ctx context.Context, actor string) (Studio, error) {
	out := Studio{Profile: Profile{Items: []Game{}}, Command: Command{IDs: []string{}}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	out.Username, err = account(ctx, tx, actor, false)
	if err != nil {
		return out, err
	}
	var raw []byte
	err = tx.QueryRowContext(ctx, `SELECT selection,version FROM metar_player_spotlight WHERE user_id=?`, actor).Scan(&raw, &out.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if json.Unmarshal(raw, &out.IDs) != nil || !out.Command.Valid() {
		return out, ErrInvalid
	}
	out.Items, err = selected(ctx, tx, out.IDs, false)
	return out, err
}

// The picker uses the same published catalog filters as the marketplace. It
// never asks the marketplace store to install or mutate its optional schema.
func (s *Store) Games(ctx context.Context, actor string, page int) (Page, error) {
	out := Page{Items: []Game{}}
	if page < 1 || page > 1000 {
		return out, ErrInvalid
	}
	_, err := account(ctx, s.db, actor, false)
	if err != nil {
		return out, err
	}
	rows, err := marketplace.New(s.db).List(ctx, marketplace.Query{WorkType: "game", Capability: "demo", Page: page})
	if missingCatalog(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	for _, item := range rows.Items {
		if g, ok := game(item.ID, item.Title, item.Entry); ok {
			out.Items = append(out.Items, g)
		}
	}
	if page < 1000 && page*rows.PageSize < rows.Count {
		out.Next = page + 1
	}
	return out, nil
}
