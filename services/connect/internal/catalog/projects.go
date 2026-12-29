package catalog

import (
	"context"
	"net/url"
	"slices"
	"strings"
)

const projectsAPI = "/metar/marketplace/items"

func (c *catalog) projects(ctx context.Context, a params) (data, error) {
	query := a.query("q", "page", "order", "kind", "use_case", "work_type", "topic", "capability", "creator")
	result, err := c.answer(ctx, projectsAPI, query)
	if err != nil {
		return nil, err
	}
	return pageResult(result, "items", "count", a.number("page"), 24, link(c.site+"/marketplace", query), func(r row) (data, error) {
		return c.projectItem(r, a)
	})
}

func (c *catalog) project(ctx context.Context, a params) (data, error) {
	id := a.str("id")
	result, err := c.answer(ctx, projectsAPI+"/"+id, nil)
	if err != nil {
		return nil, err
	}
	r := result.obj("item")
	if !result.publicOnly() || r.str("id") != id {
		return nil, errData
	}
	item, err := c.projectItem(r, a)
	if err != nil || item == nil {
		return nil, errData
	}
	if counts := result.obj("counts"); counts.publicOnly() {
		if err := counts.counts(item, "followers", "useful", "suggestion", "issue"); err != nil {
			return nil, err
		}
	}
	// Independent linked discussions are moderated separately; only use the
	// checked detail projection, never the entry's unchecked discussion_id.
	if ref := result.obj("discussion"); ref != nil {
		if post, err := c.postRef(ref); err != nil {
			return nil, err
		} else if post != nil {
			item["discussion"] = post
		}
	}
	return data{"source_url": item["url"], "item": item}, nil
}

// The public plugin returns the reviewed live snapshot as entry, NOT live_entry.
// That latter key belongs to private maintenance views which can contain a draft.
func (c *catalog) projectItem(r row, a params) (data, error) {
	if !r.visible() || r["status"] != "published" || r["has_published"] != true || r["live_entry"] != nil || r["interaction"] != nil {
		return nil, nil
	}
	e := r.obj("entry")
	if e == nil {
		return nil, errData
	}
	if !e.publicOnly() {
		return nil, nil
	}
	kind, work, topic, use := e.str("kind"), e.str("work_type"), e.str("topic"), e.str("use_case")
	if kind != "project" && kind != "idea" {
		return nil, errData
	}
	if work == "" && kind == "project" {
		work = "other"
		if e["display_mode"] == "play" {
			work = "game"
		}
	}
	if (work != "" && !slices.Contains(workTypes, work)) || (topic != "" && !slices.Contains(topics, topic)) || (use != "" && !slices.Contains(useCases, use)) {
		return nil, errData
	}
	for key, value := range map[string]string{"kind": kind, "topic": topic, "use_case": use, "work_type": work} {
		if a[key] != nil && a[key] != value {
			return nil, nil
		}
	}
	creator := a.str("creator")
	author := c.member(r.obj("author"), creator)
	if author == nil || (creator != "" && e["relation"] != "self") {
		return nil, nil
	}
	id, qid := r.str("id"), e.str("question_id")
	title := plain(r.str("title"), 320)
	if title == "" || !validNumberID(id) || !validObjectID(qid) {
		return nil, errData
	}
	// Link only to METAR, not to user-supplied GitHub, demo, embed or image
	// destinations. A repository link by itself is not proof of an open license.
	github := strings.HasPrefix(e.str("github_url"), "https://github.com/")
	demo := r["demo_status"] == "available" && strings.HasPrefix(e.str("demo_url"), "https://")
	if (a["capability"] == "demo" && !demo) || (a["capability"] == "github" && !github) {
		return nil, nil
	}
	item := data{"id": id, "title": title, "kind": kind, "summary": plain(e.str("summary"), 600),
		"author": author, "url": c.site + "/marketplace/item/" + url.PathEscape(id), "question_id": qid, "question_url": c.postURL(qid, ""),
		"has_github": github, "demo_available": demo, "featured": r["featured"] == true}
	if work != "" {
		item["work_type"] = work
	}
	if topic != "" {
		item["topic"] = topic
	}
	if use != "" {
		item["use_case"] = use
	}
	for _, key := range []string{"tech_stack", "license", "release_version"} {
		if v := plain(e.str(key), 140); v != "" {
			item[key] = v
		}
	}
	if v := e.str("pricing"); v == "free" || v == "freemium" || v == "paid" {
		item["pricing"] = v
	}
	if v := e.str("relation"); v == "self" || v == "recommendation" {
		item["relation"] = v
	}
	if err := r.counts(item, "answer_count", "view_count"); err != nil {
		return nil, err
	}
	if err := r.times(item, "published_at"); err != nil {
		return nil, err
	}
	return item, nil
}
