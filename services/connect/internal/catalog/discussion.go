package catalog

import (
	"context"
	"encoding/json"
	"net/url"
)

func (r row) publicAnswer(qid string) bool {
	if parent := r.obj("question_info"); r["question_info"] != nil && (!parent.publicQuestion() || !sameID(parent.str("id"), qid)) {
		return false
	}
	return r.visible() && r["status"] == json.Number("1") && validObjectID(r.str("id")) && sameID(r.str("question_id"), qid)
}

func (c *catalog) answers(ctx context.Context, a params) (data, error) {
	// The anonymous answer query filters answer status but does not guarantee
	// that the thread is still visible. Verify it before reading children.
	qid := a.str("question_id")
	parent, err := c.question(ctx, qid)
	if err != nil {
		return nil, err
	}
	result, err := c.answer(ctx, "/answer/page", a.query("question_id", "page", "page_size", "order"))
	if err != nil {
		return nil, err
	}
	return pageResult(result, "list", "count", a.number("page"), a.number("page_size"), c.postURL(qid, ""), func(r row) (data, error) {
		if !r.publicAnswer(qid) {
			return nil, nil
		}
		id := r.str("id")
		accepted := r["accepted"] == json.Number("2")
		if !accepted && r["accepted"] != json.Number("1") {
			return nil, errData
		}
		content, ok := r["content"].(string)
		if !ok {
			return nil, errData
		}
		item := data{"type": "answer", "id": id, "answer_id": id, "question_id": qid, "url": c.postURL(qid, id), "content": plain(content, 3200)}
		// A concurrent acceptance/revocation can make the two reads disagree.
		aid := parent.str("accepted_answer_id")
		if (aid == "0" || validObjectID(aid)) && accepted == sameID(aid, id) {
			item["accepted"] = accepted
		} else {
			item["acceptance_unverified"] = true
		}
		if err := r.counts(item, "vote_count"); err != nil {
			return nil, err
		}
		if err := r.times(item, "create_time", "update_time"); err != nil {
			return nil, err
		}
		normalizeTimes(item)
		r.author(item)
		r.disclosure(item)
		return item, nil
	})
}

func (c *catalog) comments(ctx context.Context, a params) (data, error) {
	qid, aid := a.str("question_id"), a.str("answer_id")
	target := qid
	if aid == "" {
		if _, err := c.question(ctx, qid); err != nil {
			return nil, err
		}
	} else {
		// /answer/info returns both records. Validate the entire parent chain,
		// not just the requested answer ID, before looking up its comments.
		detail, err := c.answer(ctx, "/answer/info", url.Values{"id": {aid}})
		if err != nil {
			return nil, err
		}
		question, answer := detail.obj("question"), detail.obj("info")
		if !question.publicQuestion() || !sameID(question.str("id"), qid) || !answer.publicAnswer(qid) || !sameID(answer.str("id"), aid) {
			return nil, errData
		}
		target = aid
	}
	q := a.query("page", "page_size")
	q.Set("query_cond", a.str("order"))
	q.Set("object_id", target)
	// Do not request a focused comment_id: Answer may append it outside the
	// public page query, which checks status=available and object_id together.
	result, err := c.answer(ctx, "/comment/page", q)
	if err != nil {
		return nil, err
	}
	source := c.postURL(qid, aid)
	return pageResult(result, "list", "count", a.number("page"), a.number("page_size"), source, func(r row) (data, error) {
		if !r.publicOnly() || !sameID(r.str("object_id"), target) {
			return nil, nil
		}
		id := r.str("comment_id")
		body, ok := r["original_text"].(string)
		if !ok || !validObjectID(id) {
			return nil, errData
		}
		item := data{"type": "comment", "id": id, "question_id": qid, "url": source + "?commentId=" + id, "content": plain(body, 1200)}
		if aid != "" {
			item["answer_id"] = aid
		}
		if err := r.times(item, "created_at"); err != nil {
			return nil, err
		}
		if err := r.counts(item, "vote_count"); err != nil {
			return nil, err
		}
		if r["user_status"] == "normal" {
			if name := r.str("username"); validString(name, 50, userName) {
				item["author"] = name
			}
			if name := plain(r.str("user_display_name"), 80); name != "" {
				item["display_name"] = name
			}
		}
		r.disclosure(item)
		return item, nil
	})
}
