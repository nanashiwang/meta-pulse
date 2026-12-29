package catalog

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const (
	threadRow   = `{"id":"Q12","show":1,"status":1,"title":"示例标题","accepted_answer_id":"A2","content":"说明 <b>步骤</b> [参考](https://hidden.example/path)","create_time":1700000000,"update_time":1700000100,"user_info":{"username":"bob","status":"normal","email":"NONPUBLIC_CANARY","website":"NONPUBLIC_CANARY"},"contains_ai_generated":true,"html":"NONPUBLIC_CANARY","member_actions":["NONPUBLIC_CANARY"]}`
	questionRow = `{"id":"Q12","show":1,"status":1,"title":"求助标题","description":"短摘要","metar_kind":"help","answer_count":3,"created_at":1700000000,"accepted_answer_id":"0","tags":[{"slug_name":"go","extra":"NONPUBLIC_CANARY"}],"operator":{"username":"NONPUBLIC_CANARY"}}`
	answerRow   = `{"id":"A2","question_id":"Q12","status":1,"accepted":2,"content":"解决步骤","create_time":1700000003,"html":"NONPUBLIC_CANARY","user_info":{"username":"alice","status":"normal","id":"NONPUBLIC_CANARY","avatar":"NONPUBLIC_CANARY"}}`
	commentRow  = `{"comment_id":"C3","object_id":"A2","created_at":1700000004,"user_id":"NONPUBLIC_CANARY","user_status":"normal","username":"alice","original_text":"这是回复","parsed_text":"NONPUBLIC_CANARY","reply_user_id":"NONPUBLIC_CANARY"}`
	solvedHit   = `{"object_type":"question","object":{"id":"Q12","question_id":"Q12","title":"Go help","status":"available","excerpt":"&lt;b&gt;公开&lt;/b&gt;摘要","accepted":true,"created_at":1700000001,"user_info":{"username":"alice","id":"NONPUBLIC_CANARY"},"tags":[{"slug_name":"go"}]}}`
	answerHit   = `{"object_type":"answer","object":{"id":"A2","question_id":"Q12","title":"Go help","status":"available","accepted":true,"excerpt":"answer excerpt"}}`
)

func TestForumSearchUsesRealObjectEnvelopeAndFilters(t *testing.T) {
	s := backend(t,
		answer("/search", "q=Go+%26+%E7%BC%96%E7%A8%8B&order=score&page=2&size=4&author=alice&tag=go&days=30&scope=solved", page(solvedHit, answerHit, strings.Replace(solvedHit, `true`, `false`, 1), strings.Replace(solvedHit, `available`, `deleted`, 1))),
		answer("/search", "q=Go&order=relevance&page=1&size=10", page(answerHit, strings.Replace(answerHit, `"accepted"`, `"show":0,"accepted"`, 1))),
		answer("/search", "q=Go&order=relevance&page=1&size=10&scope=title", page(solvedHit, answerHit)),
	)
	defs := New(s, "", site)
	solved := run(t, defs, "search_solved", data{"q": "Go & 编程", "page": 2.0, "page_size": json.Number("4"), "order": "score", "author": "alice", "tag": "go", "days": 30.0})
	check(t, solved, data{"filtered": true, "page": 2, "page_size": 4})
	if solved["total"] != nil {
		t.Error("unverified rows included in total")
	}
	check(t, only(t, solved), data{"id": "Q12", "question_id": "Q12", "title": "Go help", "author": "alice", "solved": true, "url": site + "/questions/Q12", "excerpt": "公开 摘要"})
	all := run(t, defs, "search_forum", data{"q": "Go"})
	check(t, only(t, all), data{"type": "answer", "answer_id": "A2", "question_id": "Q12", "accepted": true, "url": site + "/questions/Q12/A2"})
	check(t, only(t, run(t, defs, "search_forum", data{"scope": "title", "q": "Go"})), data{"type": "question"})
}

func TestQuestionListsTagsAndGuidelines(t *testing.T) {
	closed := strings.Replace(questionRow, `"status":1`, `"status":2`, 1)
	other := strings.Replace(questionRow, `"help"`, `"tutorial"`, 1)
	noticeRow := strings.Replace(strings.Replace(questionRow, `"go"`, `"announcement"`, 1), `"show"`, `"pin":2,"show"`, 1)
	s := backend(t,
		answer("/question/page", "order=newest&page=1&page_size=10&metar_kind=help&unsolved=1&tag=go", page(questionRow, closed, other, strings.Replace(questionRow, `"0"`, `"A2"`, 1), strings.Replace(questionRow, `"0"`, `null`, 1))),
		answer("/question/page", "order=newest&page=1&page_size=20&metar_kind=help", page(closed, other, strings.Replace(questionRow, `"show":1`, `"show":0`, 1))),
		answer("/question/page", "order=hot&page=3&page_size=10", `{"count":31,"list":[`+questionRow+`]}`),
		answer("/tags/page", "query_cond=name&page=1&page_size=10", page(`{"slug_name":"ai","display_name":"AI","description":"介绍","original_text":"NONPUBLIC_CANARY","question_count":5}`, `{"status":10,"slug_name":"bad"}`)),
		answer("/question/page", "order=newest&page=1&page_size=1&tag=announcement", page(noticeRow)),
		answer("/question/page", "order=newest&page=1&page_size=1&tag=announcement", page(strings.Replace(noticeRow, `"pin":2`, `"pin":1`, 1))),
		answer("/question/page", "order=newest&page=1&page_size=1&tag=announcement", page(strings.Replace(noticeRow, "announcement", "other", 1))),
	)
	defs := New(s, "", site)
	open := run(t, defs, "list_open_help", data{"tag": "go"})
	check(t, only(t, open), data{"answer_count": int64(3), "kind": "help", "solved": false, "closed": false, "tags": []string{"go"}, "created_at": int64(1700000000)})
	check(t, only(t, run(t, defs, "list_latest", data{"page_size": 20, "kind": "help"})), data{"closed": true})
	hot := run(t, defs, "list_popular", data{"page": 3})
	check(t, hot, data{"total": int64(31), "more": true, "source_url": site + "/latest?order=hot"})
	if hot["filters"].(data)["days"] != 90 {
		t.Error("missing public hot window")
	}
	check(t, only(t, run(t, defs, "list_tags", data{"order": "name"})), data{"slug": "ai", "question_count": int64(5), "url": site + "/topic/ai"})
	guide := run(t, defs, "get_guidelines", nil)
	if guide["source_url"] != site+"/guidelines" || len(guide["rules_summary"].([]string)) != 4 || !only(t, guide)["pinned"].(bool) {
		t.Error("guidelines must distinguish static summary from pinned announcement")
	}
	for range 2 {
		check(t, run(t, defs, "get_guidelines", nil), data{"returned": 0})
	}
}

func TestThreadAnswersAndBothCommentParents(t *testing.T) {
	parent := answer("/question/info", "id=Q12", threadRow)
	reply := `{"info":` + answerRow + `,"question":` + threadRow + `}`
	s := backend(t, parent, parent,
		answer("/answer/page", "question_id=Q12&order=default&page=1&page_size=10", page(answerRow, strings.Replace(answerRow, "Q12", "Q9", 1), strings.Replace(answerRow, `"status":1`, `"status":11`, 1))),
		answer("/answer/info", "id=A2", reply),
		answer("/comment/page", "object_id=A2&query_cond=vote&page=1&page_size=10", page(commentRow, strings.Replace(commentRow, "A2", "Q12", 1), strings.Replace(commentRow, `"object_id"`, `"is_private":true,"object_id"`, 1))),
		parent, answer("/comment/page", "object_id=Q12&query_cond=created_at&page=1&page_size=10", page(strings.Replace(commentRow, "A2", "Q12", 1))),
		parent, answer("/answer/page", "question_id=Q12&order=vote&page=1&page_size=10", page(strings.Replace(answerRow, "A2", "A5", 1))),
	)
	defs := New(s, "", site)
	thread := run(t, defs, "get_thread", data{"id": "Q12"})["item"].(data)
	check(t, thread, data{"id": "Q12", "solved": true, "accepted_answer_id": "A2", "content": "说明 步骤 参考", "author": "bob", "created_at": int64(1700000000), "updated_at": int64(1700000100), "contains_ai_generated": true})
	a := only(t, run(t, defs, "list_answers", data{"question_id": "Q12"}))
	check(t, a, data{"accepted": true, "content": "解决步骤", "url": site + "/questions/Q12/A2", "author": "alice"})
	replyComment := only(t, run(t, defs, "list_comments", data{"question_id": "Q12", "answer_id": "A2", "order": "vote"}))
	check(t, replyComment, data{"id": "C3", "type": "comment", "answer_id": "A2", "url": site + "/questions/Q12/A2?commentId=C3", "content": "这是回复"})
	check(t, only(t, run(t, defs, "list_comments", data{"question_id": "Q12"})), data{"url": site + "/questions/Q12?commentId=C3"})
	stale := only(t, run(t, defs, "list_answers", data{"question_id": "Q12", "order": "vote"}))
	if stale["accepted"] != nil || stale["acceptance_unverified"] != true {
		t.Error("conflicting acceptance must be unknown")
	}
}

func TestShortQuestionAndNumericCommentIDs(t *testing.T) {
	const long = "10010000000000001"
	const short = "D1D1"
	if !sameID(short, long) || sameID("d1d1", long) || sameID(short, "10020000000000001") {
		t.Fatal("bad Answer ID equivalence")
	}
	s := backend(t, answer("/question/info", "id="+short, strings.Replace(threadRow, "Q12", short, 1)), answer("/comment/page", "object_id="+short+"&page=1&page_size=10&query_cond=created_at", page(strings.Replace(commentRow, "A2", long, 1))))
	check(t, only(t, run(t, New(s, "", site), "list_comments", data{"question_id": short})), data{"question_id": short})
}

func TestFailClosedParents(t *testing.T) {
	for _, q := range []string{`{"id":"Q12","status":1}`, `{"id":"Q12","show":1}`, `{"id":"Q12","status":1,"show":"1"}`,
		`{"id":"Q12","status":1,"show":1,"hidden":true}`, `{"id":"Q12","status":11,"show":1}`, `{"id":"Q13","status":1,"show":1}`} {
		s := backend(t, answer("/question/info", "id=Q12", q))
		fail(t, New(s, "", site), "list_answers", data{"question_id": "Q12"})
	}
	for _, a := range []string{strings.Replace(answerRow, "Q12", "Q13", 1), strings.Replace(answerRow, "A2", "A3", 1), strings.Replace(answerRow, `"status":1`, `"status":10`, 1)} {
		s := backend(t, answer("/answer/info", "id=A2", `{"info":`+a+`,"question":`+threadRow+`}`))
		fail(t, New(s, "", site), "list_comments", data{"question_id": "Q12", "answer_id": "A2"})
	}
	s := backend(t, answer("/answer/info", "id=A2", `{"info":`+answerRow+`,"question":`+strings.Replace(threadRow, `"show":1`, `"show":0`, 1)+`}`))
	fail(t, New(s, "", site), "list_comments", data{"question_id": "Q12", "answer_id": "A2"})
}

func TestConcurrentAnonymousCalls(t *testing.T) {
	steps := make([]exchange, 12)
	for i := range steps {
		steps[i] = answer("/question/page", "order=newest&page=1&page_size=10", page())
	}
	d := find(t, New(backend(t, steps...), "", site), "list_latest")
	ch := make(chan error, len(steps))
	input := data{"page": 1.0}
	for range steps {
		go func() { _, err := d.Run(context.Background(), canary, input); ch <- err }()
	}
	for range steps {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	if len(input) != 1 || input["page"] != 1.0 {
		t.Error("mutated caller arguments")
	}
}
