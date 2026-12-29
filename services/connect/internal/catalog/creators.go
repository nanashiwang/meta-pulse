package catalog

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

const creatorsAPI = "/metar/creators/"

// These four public projections already join active members and visible posts
// in the forum plugin. Do not fetch account, following, studio or folder views.
func (c *catalog) creator(ctx context.Context, a params) (data, error) {
	if id := a.str("column_id"); id != "" {
		a["view"] = "column"
		result, err := c.answer(ctx, creatorsAPI+"column", url.Values{"column": {id}})
		if err != nil {
			return nil, err
		}
		if result.str("id") != id {
			return nil, errData
		}
		column, err := c.column(result, "")
		if err != nil || column == nil {
			return nil, errData
		}
		// Empty columns omit posts rather than returning an array.
		var posts []row
		if _, ok := result["posts"]; ok {
			posts, err = result.rows("posts", 60)
			if err != nil {
				return nil, err
			}
		}
		n, ok := result.number("count")
		if !ok || n != int64(len(posts)) {
			return nil, errData
		}
		items, err := projectRows(posts, c.postRef)
		if err != nil {
			return nil, err
		}
		if len(items) != len(posts) {
			delete(column, "count")
		}
		return data{"source_url": column["url"], "column": column, "items": items, "returned": len(items), "filtered": len(items) != len(posts)}, nil
	}
	if user := a.str("username"); user != "" {
		a["view"] = "creator"
		return c.profile(ctx, a, user)
	}
	a["view"] = "library"
	page, err := c.answer(ctx, creatorsAPI+"library", a.query("page"))
	if err != nil {
		return nil, err
	}
	return creatorPage(page, a.number("page"), c.site+"/knowledge?view=series", func(r row) (data, error) {
		if n, ok := r.number("count"); !ok || n < 1 {
			return nil, nil
		}
		return c.column(r, "")
	})
}

func creatorPage(page row, n int, source string, project projector) (data, error) {
	rows, err := page.rows("items", 20)
	more, ok := page["more"].(bool)
	if err != nil || !ok || !page.publicOnly() {
		return nil, errData
	}
	items, err := projectRows(rows, project)
	if err != nil {
		return nil, err
	}
	return data{"source_url": source, "items": items, "page": n, "page_size": 20, "more": more, "returned": len(items), "filtered": len(items) != len(rows)}, nil
}

func (c *catalog) profile(ctx context.Context, a params, user string) (data, error) {
	query := url.Values{"creator": {user}}
	p, err := c.answer(ctx, creatorsAPI+"profile", query)
	if err != nil {
		return nil, err
	}
	member := c.member(p, user)
	if member == nil {
		return nil, errData
	}
	if err := p.counts(member, "followers"); err != nil {
		return nil, err
	}
	columns, err := p.rows("columns", 20)
	if err != nil {
		return nil, err
	}
	member["columns"], err = projectRows(columns, func(r row) (data, error) { return c.column(r, user) })
	if err != nil {
		return nil, err
	}
	featured, err := p.rows("featured", 4)
	if err != nil {
		return nil, err
	}
	member["featured"], err = projectRows(featured, c.postRef)
	if err != nil {
		return nil, err
	}
	query.Set("page", strconv.Itoa(a.number("page")))
	activity, err := c.answer(ctx, creatorsAPI+"activity", query)
	if err != nil {
		return nil, err
	}
	out, err := creatorPage(activity, a.number("page"), member["url"].(string), func(r row) (data, error) {
		if !r.publicOnly() || r.str("username") != member["username"] {
			return nil, nil
		}
		item, err := c.postRef(r)
		if err != nil || item == nil {
			return nil, err
		}
		item["username"] = r.str("username")
		if raw, present := r["answer_id"]; present {
			aid, _ := raw.(string)
			if !validObjectID(aid) {
				return nil, errData
			}
			item["answer_id"], item["type"], item["url"] = aid, "answer", c.postURL(r.str("id"), aid)
		}
		if created, ok := r.number("created"); ok && created > 0 && created <= 253402300799 {
			item["created_at"] = created
		} else {
			return nil, errData
		}
		return item, nil
	})
	if err != nil {
		return nil, err
	}
	out["creator"] = member
	return out, nil
}

func (c *catalog) member(r row, want string) data {
	user := r.str("username")
	if !r.publicOnly() || !validString(user, 50, userName) || (want != "" && !strings.EqualFold(user, want)) {
		return nil
	}
	return data{"username": user, "display_name": plain(r.str("display_name"), 80), "url": c.site + "/latest?creator=" + url.QueryEscape(user)}
}

func (c *catalog) column(r row, want string) (data, error) {
	author := c.member(r.obj("author"), want)
	if !r.publicOnly() || author == nil {
		return nil, nil
	}
	id, name := r.str("id"), plain(r.str("name"), 160)
	if _, err := strconv.ParseInt(id, 10, 64); err != nil || !validNumberID(id) || name == "" {
		return nil, errData
	}
	item := data{"id": id, "name": name, "author": author, "description": plain(r.str("description"), 400), "url": c.site + "/latest?column=" + id}
	if err := r.counts(item, "count", "subscribers"); err != nil {
		return nil, err
	}
	return item, nil
}

func (c *catalog) postRef(r row) (data, error) {
	if !r.publicOnly() {
		return nil, nil
	}
	id, title := r.str("id"), plain(r.str("title"), 320)
	if !validObjectID(id) || title == "" {
		return nil, errData
	}
	return data{"type": "question", "id": id, "question_id": id, "title": title, "url": c.postURL(id, "")}, nil
}
