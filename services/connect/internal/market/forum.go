package market

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sourceSize    = 40
	maxSourcePage = 1000
	maxForumBytes = 1 << 20
)

var usernamePattern = regexp.MustCompile(`^[\p{L}\p{N}_. -]{1,50}$`)

func validUsername(name string) bool {
	return usernamePattern.MatchString(name) && text(name, 50, false) == nil
}

// Answer 1.7.1 pkg/uid: only question IDs can be shortened. Check the
// canonical little-endian base-62 representation before using a numeric key.
func questionID(id string) string {
	if validID(id) && (len(id) >= 17 || len(id) < 4) {
		return id
	}
	if len(id) < 4 || len(id) > 10 {
		return ""
	}
	decode := func(s string) int64 {
		if strings.HasSuffix(s, "0") {
			return -1
		}
		var n int64
		for i := len(s) - 1; i >= 0; i-- {
			digit := strings.IndexByte("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", s[i])
			if digit < 0 {
				return -1
			}
			n = n*62 + int64(digit)
		}
		return n - 100
	}
	prefix, serial := decode(id[:2]), decode(id[2:])
	if prefix < 0 || prefix > 999 || serial < 0 || serial >= 10_000_000_000_000 {
		return ""
	}
	return strconv.FormatInt(10_000_000_000_000_000+prefix*10_000_000_000_000+serial, 10)
}

type forum struct {
	pages  *sync.Map // non-nil only for the duration of one directory read
	origin string
	client *http.Client
}

func newForum(origin string) forum {
	return forum{origin: origin, client: &http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{MaxConnsPerHost: 4, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second, MaxResponseHeaderBytes: 32 << 10},
	}}
}

type author struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Status   string `json:"status"`
}

type post struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Status    int     `json:"status"`
	Show      int     `json:"show"`
	Operation string  `json:"operation_type"`
	Author    *author `json:"user_info,omitempty"`
	Operator  *author `json:"operator,omitempty"`
}

type postPage struct {
	List  []post `json:"list"`
	Count int    `json:"count"`
}

// /question/info increments Answer view_count, even for an anonymous GET.
// The public newest list, unlike the active feed, identifies the original
// author. username and page are lookup hints, never proof of ownership.
func (f forum) page(ctx context.Context, username string, page int) (postPage, error) {
	if f.pages == nil {
		return f.fetch(ctx, username, page)
	}
	// A single author may have many listings on this page. Reuse only
	// within this request; never serve a cached visibility decision later.
	key := struct {
		name string
		page int
	}{username, page}
	read, _ := f.pages.LoadOrStore(key, sync.OnceValues(func() (postPage, error) { return f.fetch(ctx, username, page) }))
	return read.(func() (postPage, error))()
}

func (f forum) fetch(ctx context.Context, username string, page int) (postPage, error) {
	var empty postPage
	if !validUsername(username) || page < 1 || page > maxSourcePage {
		return empty, errInvalid
	}
	q := url.Values{"order": {"newest"}, "username": {username}, "page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(sourceSize)}}
	req, err := http.NewRequestWithContext(ctx, "GET", f.origin+"/answer/api/v1/question/page?"+q.Encode(), nil)
	if err != nil {
		return empty, errForum
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	res, err := f.client.Do(req)
	if err != nil {
		return empty, errForum
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound && page > 1 {
		return empty, nil
	}
	if res.StatusCode != http.StatusOK {
		return empty, errForum
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxForumBytes+1))
	var reply struct {
		Code int      `json:"code"`
		Data postPage `json:"data"`
	}
	if err != nil || len(raw) > maxForumBytes || json.Unmarshal(raw, &reply) != nil || reply.Code != 200 || reply.Data.List == nil || len(reply.Data.List) > sourceSize || reply.Data.Count < len(reply.Data.List) {
		return empty, errForum
	}
	return reply.Data, nil
}

func (p post) publicBy(owner, name string) bool {
	// The repository's answer-question-author patch exposes the original
	// author separately. Only a legacy "asked" event can fill a missing
	// author; an editor or a respondent is never evidence of ownership.
	a := p.Author
	if a == nil && p.Operation == "asked" {
		a = p.Operator
	}
	return p.Show == 1 && (p.Status == 1 || p.Status == 2) && questionID(p.ID) != "" &&
		a != nil && a.ID == owner && a.Status == "normal" && a.Username == name
}

type source struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (f forum) sources(ctx context.Context, owner, name string, page int) (any, error) {
	data, err := f.page(ctx, name, page)
	if err != nil {
		return nil, err
	}
	items := []source{}
	for _, p := range data.List {
		if p.publicBy(owner, name) {
			items = append(items, source{questionID(p.ID), p.Title})
		}
	}
	return map[string]any{"items": items, "more": len(items) > 0 && page < maxSourcePage && data.Count > page*sourceSize}, nil
}

// The post picker supports older pages. Check neighboring pages for movement
// as the author publishes/removes posts; never fall back to stale visibility.
func (f forum) verify(ctx context.Context, id, owner, name string, hint int) (int, error) {
	if hint < 1 || hint > maxSourcePage {
		return 0, errInvalid
	}
	pages := []int{hint}
	for i := 0; i < len(pages); i++ {
		n := pages[i]
		data, err := f.page(ctx, name, n)
		if err != nil {
			return 0, err
		}
		for _, p := range data.List {
			if questionID(p.ID) != id {
				continue
			}
			if !p.publicBy(owner, name) {
				return 0, errPost
			}
			return n, nil
		}
		if i == 0 {
			if data.Count > n*sourceSize && n < maxSourcePage {
				pages = append(pages, n+1)
			}
			if n > 1 {
				pages = append(pages, n-1)
			}
		}
	}
	return 0, errPost
}
