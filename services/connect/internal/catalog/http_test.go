package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOriginsAreFixedAndRedirectsNeverFollowed(t *testing.T) {
	blocked := backend(t)
	for _, base := range []string{"", "://missing", "file:///example", blocked + "/", blocked + "?a=b", blocked + "#ref", blocked + "/path", strings.Replace(blocked, "://", "://user@", 1), "http://host:0", "http://host:70000"} {
		if origin(base) != "" {
			t.Errorf("accepted non-origin %q", base)
		}
		fail(t, New(base, blocked, site), "list_latest", nil)
		fail(t, New(blocked, base, site), "get_model", data{"slug": "model"})
		fail(t, New(blocked, blocked, base), "list_latest", nil)
	}
	for _, base := range []string{"http://forum", "http://intel-api:8080", site, blocked} {
		if origin(base) != base {
			t.Errorf("invalid origin: %s", base)
		}
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/untrusted" {
			t.Error("followed same-origin redirect")
			return
		}
		if strings.HasPrefix(r.URL.Path, intelAPI) {
			http.Redirect(w, r, "/untrusted", 307)
		} else {
			http.Redirect(w, r, blocked+"/untrusted", 302)
		}
	}))
	defer redirect.Close()
	defs := New(redirect.URL, redirect.URL, site)
	fail(t, defs, "list_latest", nil)
	fail(t, defs, "list_models", nil)
}

func TestRejectInvalidPayloadsAndAmbiguousVisibility(t *testing.T) {
	good := `{"data":{"count":0,"list":[]}}`
	for _, body := range []string{`null`, `[]`, `{}`, `{"data":[]}`, `{"code":403,"data":{"list":[],"count":0}}`,
		`{"data":{"error":"NONPUBLIC_CANARY","count":0,"list":[]}}`, `{"data":{"count":0,"list":null}}`,
		`{"data":{"count":-1,"list":[]}}`, `{"data":{"count":1,"list":[null]}}`, `{"data":{"count":1,"list":[3]}}`,
		`{"data":{"count":"0","list":[]}}`, `{"data":{"count":1,"list":[{"id":"Q","title":"topic","show":0,"sh\u006fw":1,"status":1}]}}`,
		`{"data":{"count":0,"list":[],"list":[]}}`, good + good, good + "trailing", `{"data":{"count":0,"list":[],"x":"` + string([]byte{0xff}) + `"}}`,
		`{"data":{"count":0,"list":[],"x":` + strings.Repeat("[", 24) + `0` + strings.Repeat("]", 24) + `}}`,
		`{"data":` + page(questionRow, questionRow) + `}`,
	} {
		s := backend(t, exchange{answerAPI + "/question/page", "order=newest&page=1&page_size=1", body})
		fail(t, New(s, "", site), "list_latest", data{"page_size": 1})
	}
}

func TestRejectHTTPFailuresAndUnboundedBodies(t *testing.T) {
	for _, mode := range []string{"mime", "encoding", "status", "size", "chunked"} {
		t.Run(mode, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch mode {
				case "mime":
					w.Header().Set("Content-Type", "text/html")
				case "encoding":
					w.Header().Set("Content-Encoding", "gzip")
				case "status":
					w.WriteHeader(503)
				case "size", "chunked":
					body := `{"data":{"list":[],"count":0},"pad":"` + strings.Repeat("x", maxBody) + `"}`
					if mode == "size" {
						w.Header().Set("Content-Length", fmt.Sprint(len(body)))
					} else {
						w.(http.Flusher).Flush()
					}
					_, _ = w.Write([]byte(body))
					return
				}
				_, _ = w.Write([]byte(`{"msg":"NONPUBLIC_CANARY","data":{"list":[],"count":0}}`))
			}))
			defer s.Close()
			fail(t, New(s.URL, "", site), "list_latest", nil)
		})
	}
}

func TestCancellationAndClientTimeout(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
			t.Error("request not canceled")
		}
	}))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := find(t, New(s.URL, "", site), "list_latest").Run(ctx, "", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("missing caller deadline: %v", err)
	}
	client := newClient()
	if client.Timeout <= 0 || client.Timeout > 5*time.Second || client.Jar != nil || client.Transport.(*http.Transport).Proxy != nil {
		t.Error("unbounded or non-anonymous client")
	}
	client.Timeout = 100 * time.Millisecond
	c := catalog{forum: s.URL, site: site, client: client}
	fail(t, c.definitions(), "list_latest", nil)
}

func TestPlainTextAndPrivateContent(t *testing.T) {
	for _, s := range []string{"<script>NONPUBLIC_CANARY</script>", "&lt;iframe src='NONPUBLIC_CANARY'&gt;", "api_key=NONPUBLIC_CANARY", "Bearer NONPUBLIC_CANARY", "NONPUBLIC_CANARY@example.invalid", "<span title='NONPUBLIC_CANARY'>public</span>", "[link](https://hidden.example/NONPUBLIC_CANARY)", "p\u200bassword:NONPUBLIC_CANARY", strings.Repeat("A", 150) + " 密钥：NONPUBLIC_CANARY"} {
		got := plain(s, 180)
		if strings.Contains(got, canary) || strings.ContainsAny(got, "<>") {
			t.Error("unsafe inline text")
		}
	}
	if got := plain("论坛内容是引用", 4); got != "论坛内容…" {
		t.Errorf("bad Unicode clipping: %q", got)
	}
	if got := plain("   open  <i>source</i> ", 40); got != "open source" {
		t.Error("lost public content")
	}
}
