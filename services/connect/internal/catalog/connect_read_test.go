package catalog

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

// Exercise the real transport, including the headers net/http adds on the
// wire. Only the socket destination changes; the internal Host stays intact.
func TestConnectQuestionReadWire(t *testing.T) {
	var details atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Host != "forum" {
			t.Error("not a direct internal GET")
		}
		var body string
		if r.URL.Path == answerAPI+"/question/info" {
			details.Add(1)
			want := http.Header{"User-Agent": {"METAR-Connect/1.0"}, "Accept": {"application/json"}, "Accept-Language": {"zh-CN"}, "Accept-Encoding": {"identity"}}
			if !reflect.DeepEqual(r.Header, want) || r.RequestURI != answerAPI+"/question/info?id=Q12" || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
				t.Error("catalog detail request no longer matches the anonymous Answer read policy")
			}
			body = threadRow
		} else {
			if r.UserAgent() == "METAR-Connect/1.0" {
				t.Error("question client marker sent on unrelated request")
			}
			switch r.URL.Path {
			case answerAPI + "/answer/page", answerAPI + "/comment/page":
				body = page()
			case answerAPI + "/answer/info":
				body = `{"question":` + threadRow + `,"info":` + answerRow + `}`
			default:
				t.Errorf("unexpected path: %s", r.URL.Path)
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "example=ignored")
		fmt.Fprintf(w, `{"code":200,"data":%s}`, body)
	}))
	defer server.Close()
	client := newClient()
	defer client.CloseIdleConnections()
	client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "forum:80" {
			return nil, fmt.Errorf("unexpected destination")
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	c := &catalog{forum: "http://forum", site: site, client: client}
	defs := c.definitions()
	run(t, defs, "get_thread", data{"id": "Q12"})
	run(t, defs, "list_answers", data{"question_id": "Q12"})
	run(t, defs, "list_comments", data{"question_id": "Q12"})
	run(t, defs, "list_comments", data{"question_id": "Q12", "answer_id": "A2"})
	if n := details.Load(); n != 3 {
		t.Fatalf("got %d question reads, want 3", n)
	}
}

func TestHiddenQuestionNeverBecomesPublic(t *testing.T) {
	// Answer's anonymous detail may include an unlisted question (show=2).
	// The change to view counting must never turn it into a public result.
	hidden := strings.Replace(threadRow, `"show":1`, `"show":2`, 1)
	parent := answer("/question/info", "id=Q12", hidden)
	reply := answer("/answer/info", "id=A2", `{"question":`+hidden+`,"info":`+answerRow+`}`)
	s := backend(t, parent, parent, parent, reply)
	defs := New(s, "", site)
	fail(t, defs, "get_thread", data{"id": "Q12"})
	fail(t, defs, "list_answers", data{"question_id": "Q12"})
	fail(t, defs, "list_comments", data{"question_id": "Q12"})
	fail(t, defs, "list_comments", data{"question_id": "Q12", "answer_id": "A2"})
}
