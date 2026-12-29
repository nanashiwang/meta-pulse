package catalog

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Answer's pkg/uid may shorten question and answer IDs but leave object_id,
// accepted_answer_id and plugin references in their 17-digit form. Only compare
// exact IDs or their canonical encoding, never lossy numbers or guessed prefixes.
func answerAlias(id string) string {
	if len(id) != 17 || id[0] != '1' || !numericID.MatchString(id) {
		return id
	}
	const digits = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var short strings.Builder
	for _, part := range []string{id[1:4], id[4:]} {
		n, _ := strconv.ParseInt(part, 10, 64)
		for n += 100; n > 0; n /= 62 {
			short.WriteByte(digits[n%62])
		}
	}
	return short.String()
}

func sameID(got, want string) bool {
	return validObjectID(got) && validObjectID(want) && answerAlias(got) == answerAlias(want)
}

func (c *catalog) postURL(question, answer string) string {
	path := c.site + "/questions/" + question
	if answer != "" {
		path += "/" + answer
	}
	return path
}

func (r row) publicQuestion() bool {
	return r.visible() && r["show"] == json.Number("1") && (r["status"] == json.Number("1") || r["status"] == json.Number("2"))
}

func (r row) tagNames() ([]string, error) {
	names := []string{}
	if r["tags"] == nil {
		return names, nil
	}
	tags, err := r.rows("tags", 64)
	if err != nil {
		return nil, err
	}
	for _, tag := range tags {
		slug := tag.str("slug_name")
		if tag.publicOnly() && validString(slug, 64, tagSlug) {
			names = append(names, slug)
		}
	}
	return names, nil
}

func (r row) hasTag(want string) bool {
	tags, _ := r.rows("tags", 64)
	for _, t := range tags {
		if t.publicOnly() && (strings.EqualFold(t.str("slug_name"), want) || strings.EqualFold(t.str("main_tag_slug_name"), want)) {
			return true
		}
	}
	return false
}

func (r row) disclosure(out data) {
	if v, ok := r["contains_ai_generated"].(bool); ok {
		out["contains_ai_generated"] = v
	}
}

func (c *catalog) questionItem(r row, detail bool) (data, error) {
	id, title := r.str("id"), plain(r.str("title"), 320)
	tags, err := r.tagNames()
	if err != nil || !validObjectID(id) || title == "" || !r.publicQuestion() {
		return nil, errData
	}
	item := data{"id": id, "question_id": id, "type": "question", "title": title, "url": c.postURL(id, ""), "tags": tags, "closed": r["status"] == json.Number("2"), "pinned": r["pin"] == json.Number("2")}
	if kind := r.str("metar_kind"); slices.Contains(postKinds, kind) {
		item["kind"] = kind
	}
	if raw, present := r["accepted_answer_id"]; present {
		aid, ok := raw.(string)
		if !ok || (aid != "0" && !validObjectID(aid)) {
			return nil, errData
		}
		item["solved"] = aid != "0"
		if aid != "0" {
			item["accepted_answer_id"] = aid
		}
	}
	if err := r.counts(item, "answer_count", "view_count", "vote_count"); err != nil {
		return nil, err
	}
	if detail {
		content, ok := r["content"].(string)
		if !ok {
			return nil, errData
		}
		item["content"] = plain(content, 8000)
		if err := r.times(item, "create_time", "update_time", "edit_time"); err != nil {
			return nil, err
		}
		normalizeTimes(item)
	} else {
		item["excerpt"] = plain(r.str("description"), 400)
		if err := r.times(item, "created_at", "operated_at"); err != nil {
			return nil, err
		}
	}
	r.author(item)
	r.disclosure(item)
	return item, nil
}

func normalizeTimes(item data) {
	if t, ok := item["create_time"]; ok {
		item["created_at"] = t
		delete(item, "create_time")
	}
	if t, ok := item["update_time"]; ok {
		item["updated_at"] = t
		delete(item, "update_time")
	}
	if t, ok := item["edit_time"]; ok {
		item["edited_at"] = t
		delete(item, "edit_time")
	}
}

// answer-connect-read.patch excludes direct anonymous Connect lookups from PV.
// The normal detail still needs a local show/status check, including for parents.
func (c *catalog) question(ctx context.Context, id string) (row, error) {
	q, err := c.answer(ctx, "/question/info", url.Values{"id": {id}})
	if err != nil {
		return nil, err
	}
	if !q.publicQuestion() || !sameID(q.str("id"), id) {
		return nil, errData
	}
	return q, nil
}

func (c *catalog) thread(ctx context.Context, a params) (data, error) {
	q, err := c.question(ctx, a.str("id"))
	if err != nil {
		return nil, err
	}
	item, err := c.questionItem(q, true)
	if err != nil {
		return nil, err
	}
	return data{"source_url": item["url"], "item": item}, nil
}

func (c *catalog) feed(order string) readFunc {
	return func(ctx context.Context, a params) (data, error) {
		q := a.query("page", "page_size", "tag")
		a["order"] = order
		if order == "help" {
			a["order"], a["kind"], a["unsolved"] = "newest", "help", true
			q.Set("unsolved", "1")
		}
		if order == "hot" {
			a["days"] = 90
		}
		q.Set("order", a.str("order"))
		if kind := a.str("kind"); kind != "" {
			q.Set("metar_kind", kind)
		}
		result, err := c.answer(ctx, "/question/page", q)
		if err != nil {
			return nil, err
		}
		source := c.site + "/latest"
		if tag := a.str("tag"); tag != "" {
			source = c.site + "/topic/" + url.PathEscape(tag)
		}
		web := url.Values{"order": {order}}
		if order != "help" && a["kind"] != nil {
			web.Set("kind", a.str("kind"))
		}
		return pageResult(result, "list", "count", a.number("page"), a.number("page_size"), link(source, web), func(r row) (data, error) {
			if !r.publicQuestion() {
				return nil, nil
			}
			if kind := a.str("kind"); kind != "" && kind != r.str("metar_kind") {
				return nil, nil
			}
			if tag := a.str("tag"); tag != "" && !r.hasTag(tag) {
				return nil, nil
			}
			if order == "help" && (r["status"] != json.Number("1") || r["accepted_answer_id"] != "0") {
				return nil, nil
			}
			return c.questionItem(r, false)
		})
	}
}

func (c *catalog) search(ctx context.Context, a params) (data, error) {
	q := a.query("q", "order", "author", "tag", "days")
	scope := a.str("scope")
	if scope != "all" {
		q.Set("scope", scope)
	}
	source := link(c.site+"/search", q)
	q.Set("page", strconv.Itoa(a.number("page")))
	q.Set("size", strconv.Itoa(a.number("page_size")))
	result, err := c.answer(ctx, "/search", q)
	if err != nil {
		return nil, err
	}
	return pageResult(result, "list", "count", a.number("page"), a.number("page_size"), source, func(hit row) (data, error) {
		// SearchObject has no show flag. The patched anonymous query filters
		// question.show and both statuses before pagination, including answers.
		r, kind := hit.obj("object"), hit.str("object_type")
		if r == nil || (kind != "question" && kind != "answer") {
			return nil, errData
		}
		if !hit.publicOnly() || !r.visible() || (r["status"] != "available" && !(kind == "question" && r["status"] == "closed")) {
			return nil, nil
		}
		accepted, ok := r["accepted"].(bool)
		if !ok {
			return nil, errData
		}
		if (scope != "all" && (scope == "answer") != (kind == "answer")) || (scope == "solved" && !accepted) {
			return nil, nil
		}
		if name := a.str("author"); name != "" && !strings.EqualFold(r.obj("user_info").str("username"), name) {
			return nil, nil
		}
		tags, err := r.tagNames()
		if err != nil {
			return nil, err
		}
		// The patched search joins the exact tag slug, unlike the question
		// feed which can also return synonyms. Don't broaden either filter.
		if tag := a.str("tag"); tag != "" && !slices.ContainsFunc(tags, func(s string) bool { return strings.EqualFold(s, tag) }) {
			return nil, nil
		}
		id, qid := r.str("id"), r.str("question_id")
		title := plain(r.str("title"), 320)
		if !validObjectID(id) || !validObjectID(qid) || title == "" || (kind == "question") != sameID(id, qid) {
			return nil, errData
		}
		item := data{"type": kind, "id": id, "question_id": qid, "title": title, "excerpt": plain(r.str("excerpt"), 400), "tags": tags}
		aid := ""
		if kind == "answer" {
			aid = id
			item["answer_id"], item["accepted"] = aid, accepted
		} else {
			item["solved"], item["closed"] = accepted, r["status"] == "closed"
			if err := r.counts(item, "answer_count"); err != nil {
				return nil, err
			}
		}
		item["url"] = c.postURL(qid, aid)
		if err := r.counts(item, "vote_count"); err != nil {
			return nil, err
		}
		if err := r.times(item, "created_at"); err != nil {
			return nil, err
		}
		r.author(item)
		return item, nil
	})
}

func (c *catalog) tags(ctx context.Context, a params) (data, error) {
	q := a.query("page", "page_size")
	q.Set("query_cond", a.str("order"))
	result, err := c.answer(ctx, "/tags/page", q)
	if err != nil {
		return nil, err
	}
	return pageResult(result, "list", "count", a.number("page"), a.number("page_size"), c.site+"/topics?view=tags", func(r row) (data, error) {
		if !r.publicOnly() {
			return nil, nil
		}
		slug := r.str("slug_name")
		if !validString(slug, 64, tagSlug) {
			return nil, errData
		}
		item := data{"slug": slug, "name": plain(r.str("display_name"), 80), "description": plain(r.str("description"), 300), "url": c.site + "/topic/" + url.PathEscape(slug)}
		if err := r.counts(item, "question_count", "follow_count"); err != nil {
			return nil, err
		}
		if err := r.times(item, "created_at", "updated_at"); err != nil {
			return nil, err
		}
		return item, nil
	})
}

// The rules page is a static production/src/app.js view (guidelinesPage),
// not an Answer endpoint. Keep the summary separate from live announcements.
func (c *catalog) guidelines(ctx context.Context, a params) (data, error) {
	a["tag"], a["pinned"], a["order"], a["page"], a["page_size"] = "announcement", true, "newest", 1, 1
	result, err := c.answer(ctx, "/question/page", a.query("tag", "order", "page", "page_size"))
	if err != nil {
		return nil, err
	}
	out, err := pageResult(result, "list", "count", 1, 1, c.site+"/guidelines", func(r row) (data, error) {
		tags, err := r.tagNames()
		if err != nil {
			return nil, err
		}
		if !r.publicQuestion() || r["pin"] != json.Number("2") || !slices.Contains(tags, "announcement") {
			return nil, nil
		}
		return c.questionItem(r, false)
	})
	if err != nil {
		return nil, err
	}
	delete(out, "total")
	delete(out, "more")
	out["rules_summary"] = []string{
		"描述目标、环境、尝试和实际结果，勿公开凭据、支付信息、完整请求或个人隐私。",
		"发帖、回答和点赞不自动产生权益。",
		"社区身份和 API 身份分离，绑定可选且一对一，禁止静默换绑或转移身份。",
		"结果不确定时先查原记录，避免重复操作。",
	}
	out["announcement_source_url"] = c.site + "/topic/announcement"
	return out, nil
}
