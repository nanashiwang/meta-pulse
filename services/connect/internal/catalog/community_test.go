package catalog

import (
	"strings"
	"testing"
)

const (
	memberRow  = `{"username":"alice","display_name":"作者","avatar":"NONPUBLIC_CANARY","email":"NONPUBLIC_CANARY"}`
	postRow    = `{"id":"Q12","title":"章节","content":"NONPUBLIC_CANARY"}`
	columnRow  = `{"id":"23","name":"Go 实践","description":"<b>知识</b>","count":1,"author":` + memberRow + `,"version":8,"subscribers":3,"posts":[` + postRow + `]}`
	profileRow = `{"username":"alice","display_name":"作者","signature":"NONPUBLIC_CANARY","badges":["NONPUBLIC_CANARY"],"columns":[` + columnRow + `],"featured":[` + postRow + `],"cover":"NONPUBLIC_CANARY","followers":5,"folders":["NONPUBLIC_CANARY"]}`
	projectRow = `{"id":"37","title":"应用","status":"published","has_published":true,"author":` + memberRow + `,"entry":{"kind":"project","work_type":"tool","topic":"build","use_case":"development","relation":"self","question_id":"Q9","summary":"公开说明","tech_stack":"Go","github_url":"https://github.com/hidden.example/hidden","demo_url":"https://hidden.example","discussion_id":"NONPUBLIC_CANARY","access_note":"NONPUBLIC_CANARY"},"published_at":1700000002,"demo_status":"available","review_note":"NONPUBLIC_CANARY"}`
)

func TestCreatorLibraryAndAuthorAreDifferentReadPaths(t *testing.T) {
	s := backend(t,
		plugin("/metar/creators/library", "page=2", `{"more":true,"items":[`+columnRow+`,`+strings.Replace(columnRow, `"count":1`, `"count":0`, 1)+`]}`),
		plugin("/metar/creators/column", "column=23", columnRow),
		plugin("/metar/creators/profile", "creator=alice", profileRow),
		plugin("/metar/creators/activity", "creator=alice&page=1", `{"items":[{"id":"Q3","title":"原帖标题","username":"alice","answer_id":"A2","created":1700000001,"avatar":"NONPUBLIC_CANARY"},{"id":"Q3","title":"NONPUBLIC_CANARY","username":"someone_else"}],"more":false}`),
	)
	defs := New(s, "", site)
	library := run(t, defs, "list_creator", data{"page": 2})
	check(t, library, data{"more": true, "page": 2, "source_url": site + "/knowledge?view=series"})
	col := only(t, library)
	check(t, col, data{"id": "23", "url": site + "/latest?column=23", "count": int64(1), "description": "知识"})
	if col["posts"] != nil {
		t.Error("library projection should not forward embedded posts")
	}
	chapters := run(t, defs, "list_creator", data{"column_id": "23"})
	check(t, chapters["column"].(data), data{"name": "Go 实践", "id": "23"})
	check(t, only(t, chapters), data{"url": site + "/questions/Q12", "title": "章节"})
	profile := run(t, defs, "list_creator", data{"username": "alice"})
	member := profile["creator"].(data)
	check(t, member, data{"url": site + "/latest?creator=alice", "username": "alice", "followers": int64(5)})
	if len(member["featured"].([]data)) != 1 || len(member["columns"].([]data)) != 1 {
		t.Error("missing public author references")
	}
	check(t, only(t, profile), data{"type": "answer", "question_id": "Q3", "answer_id": "A2", "created_at": int64(1700000001), "url": site + "/questions/Q3/A2"})
}

func TestCreatorRejectsWrongIdentityAndNonpublicReferences(t *testing.T) {
	for _, profile := range []string{strings.Replace(profileRow, "alice", "bob", 1), strings.Replace(profileRow, "\"username\"", "\"hidden\":true,\"username\"", 1), `{"username":"alice","columns":null,"featured":[]}`} {
		s := backend(t, plugin("/metar/creators/profile", "creator=alice", profile))
		fail(t, New(s, "", site), "list_creator", data{"username": "alice"})
	}
	s := backend(t, plugin("/metar/creators/column", "column=24", columnRow), plugin("/metar/creators/column", "column=23", strings.Replace(columnRow, `"title":"章节"`, `"deleted":true,"title":"NONPUBLIC_CANARY"`, 1)))
	defs := New(s, "", site)
	fail(t, defs, "list_creator", data{"column_id": "24"})
	check(t, run(t, defs, "list_creator", data{"column_id": "23"}), data{"returned": 0, "filtered": true})
}

func TestMarketplacePublishedSnapshotOnly(t *testing.T) {
	hidden := strings.Replace(projectRow, "published\"", "pending_review\"", 1)
	private := strings.Replace(projectRow, `"author"`, `"live_entry":{"summary":"NONPUBLIC_CANARY"},"author"`, 1)
	s := backend(t,
		plugin("/metar/marketplace/items", "page=2&kind=project&order=featured&q=Go&topic=build&work_type=tool&creator=alice&use_case=development&capability=github", `{"page":2,"page_size":24,"count":27,"items":[`+projectRow+`,`+hidden+`,`+private+`]}`),
		plugin("/metar/marketplace/items/37", "", `{"item":`+projectRow+`,"projects":["NONPUBLIC_CANARY"],"discussion":`+postRow+`,"counts":{"useful":2,"metadata":"NONPUBLIC_CANARY"}}`),
		plugin("/metar/marketplace/items/37", "", `{"item":`+hidden+`}`),
		plugin("/metar/marketplace/items/37", "", `{"item":`+strings.Replace(projectRow, "true", "false", 1)+`}`),
		plugin("/metar/marketplace/items/38", "", `{"item":`+projectRow+`}`),
	)
	defs := New(s, "", site)
	search := run(t, defs, "search_projects", data{"q": "Go", "work_type": "tool", "creator": "alice", "order": "featured", "use_case": "development", "topic": "build", "capability": "github", "page": 2})
	check(t, only(t, search), data{"id": "37", "question_id": "Q9", "url": site + "/marketplace/item/37", "has_github": true, "demo_available": true, "summary": "公开说明", "published_at": int64(1700000002)})
	item := run(t, defs, "get_project", data{"id": "37"})["item"].(data)
	check(t, item, data{"useful": int64(2), "question_url": site + "/questions/Q9"})
	check(t, item["discussion"].(data), data{"id": "Q12"})
	for _, id := range []string{"37", "37", "38"} {
		fail(t, defs, "get_project", data{"id": id})
	}
}

func TestScopedCreatorNeverInfersQuestionFromBadBylineOrAnswer(t *testing.T) {
	s := backend(t,
		plugin("/metar/creators/profile", "creator=alice", profileRow),
		plugin("/metar/creators/activity", "creator=alice&page=1", `{"items":[{"id":"Q1","username":"ALICE","title":"Not the selected author","created":1700000001},{"id":"Q2","username":"alice","title":"Verified","created":1700000002}],"more":false}`),
		plugin("/metar/creators/profile", "creator=alice", profileRow),
		plugin("/metar/creators/activity", "creator=alice&page=1", `{"items":[{"id":"Q1","username":"alice","title":"Ambiguous","created":1700000001,"answer_id":123}],"more":false}`))
	defs := New(s, "", site)
	check(t, only(t, run(t, defs, "list_creator", data{"username": "alice"})), data{"id": "Q2", "username": "alice"})
	fail(t, defs, "list_creator", data{"username": "alice"})
}
