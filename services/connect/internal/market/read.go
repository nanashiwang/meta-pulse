package market

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
)

const pageSize = 12

// This type never embeds the private storage model. In particular there is
// no way to serialize a returned update or a moderator note on a public read.
type item struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	Entry       entry     `json:"entry"`
	PublishedAt int64     `json:"published_at"`
	Stats       stats     `json:"stats"`
	History     []release `json:"history,omitempty"`
	Mine        *mark     `json:"mine,omitempty"`
	Owner       bool      `json:"owner,omitempty"`
}

type privateItem struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	Entry      entry  `json:"entry"`
	Revision   int    `json:"revision"`
	Status     string `json:"status"`
	UpdatedAt  int64  `json:"updated_at"`
	SourcePage int    `json:"source_page"`
	Note       string `json:"note,omitempty"`
	Live       *entry `json:"live,omitempty"`
	Owner      bool   `json:"owner"`
	Stats      stats  `json:"stats"`
}

func project(id string, r *record) item {
	return item{ID: id, Username: r.Username, Entry: *r.Live, PublishedAt: r.History[0].PublishedAt, Stats: r.totals()}
}

func (f forum) visible(ctx context.Context, id string, r *record) error {
	_, err := f.verify(ctx, id, r.Owner, r.Username, r.SourcePage)
	if errors.Is(err, errPost) {
		return errMissing
	}
	return err
}

func (s *Server) detail(ctx context.Context, a actor, id string) (any, error) {
	if !validID(id) {
		return nil, errInvalid
	}
	r := s.store.snapshot()[id]
	if r == nil || r.Live == nil {
		return nil, errMissing
	}
	if err := s.forum.visible(ctx, id, r); err != nil {
		return nil, err
	}
	// Takedowns can proceed while Answer is slow. Check the snapshot again.
	current := s.store.snapshot()[id]
	if current == nil || current.Live != r.Live {
		return nil, errMissing
	}
	out := project(id, current)
	out.History = current.History
	if a.id != "" {
		m := current.Marks[a.id]
		out.Mine = &m
		out.Owner = current.Owner == a.id
	}
	return out, nil
}

func matches(e entry, username, kind string, terms []string) bool {
	if kind != "" && e.Kind != kind {
		return false
	}
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{e.Kind, e.Name, e.Summary, username, e.Version, strings.Join(e.Tags, " "), strings.Join(e.Permissions, " ")}, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

type candidate struct {
	id string
	r  *record
	at int64
}

func (s *Server) candidates(a actor, view string, q url.Values) ([]candidate, error) {
	kind, query, scope, status, id, after := q.Get("kind"), q.Get("q"), q.Get("scope"), q.Get("status"), q.Get("id"), q.Get("after")
	if kind != "" && !slices.Contains(kinds, kind) || query != "" && text(query, 80, false) != nil || !slices.Contains([]string{"", "favorite", "follow"}, scope) ||
		!slices.Contains([]string{"", pending, published, returned, offline, "live"}, status) || id != "" && !validID(id) || after != "" && !validID(after) {
		return nil, errInvalid
	}
	private := view != "items"
	terms := strings.Fields(strings.ToLower(query))
	var candidates []candidate
	for key, r := range s.store.snapshot() {
		if id != "" && key != id {
			continue
		}
		e, at := r.Entry, r.UpdatedAt
		if private {
			if view == "mine" && r.Owner != a.id || status == "live" && r.Live == nil || status != "" && status != "live" && status != r.Status {
				continue
			}
		} else {
			if r.Live == nil {
				continue
			}
			m := r.Marks[a.id]
			if scope == "follow" && !m.Follow || scope == "favorite" && !m.Favorite {
				continue
			}
			e, at = *r.Live, r.History[0].PublishedAt
		}
		if matches(e, r.Username, kind, terms) {
			candidates = append(candidates, candidate{key, r, at})
		}
	}
	slices.SortFunc(candidates, func(x, y candidate) int {
		if x.at != y.at {
			return cmp.Compare(y.at, x.at)
		}
		return cmp.Compare(y.id, x.id)
	})
	if private && after != "" {
		i := slices.IndexFunc(candidates, func(c candidate) bool { return c.id == after })
		if i < 0 {
			return nil, errConflict
		}
		candidates = candidates[i+1:]
	}
	return candidates, nil
}

func (s *Server) list(ctx context.Context, a actor, view string, q url.Values) (any, error) {
	if view == "items" {
		return s.directory(ctx, a, q)
	}
	candidates, err := s.candidates(a, view, q)
	if err != nil {
		return nil, err
	}
	id := q.Get("id")
	if id != "" && len(candidates) == 0 {
		return nil, errMissing
	}
	out := make([]privateItem, 0, pageSize)
	next := ""
	for i, c := range candidates {
		if i == pageSize {
			next = out[i-1].ID
			break
		}
		r := c.r
		out = append(out, privateItem{ID: c.id, Username: r.Username, Entry: r.Entry, Revision: r.Revision, Status: r.Status, UpdatedAt: r.UpdatedAt, SourcePage: r.SourcePage, Note: r.Note, Live: r.Live, Owner: r.Owner == a.id, Stats: r.totals()})
	}
	return map[string]any{"items": out, "next": next}, nil
}

type publicPage struct {
	Items []item `json:"items"`
	Next  string `json:"next"`
}

// Bound concurrent work and check visibility before emitting rows or a next
// cursor. Never expose a total computed from unverified or hidden posts.
func (s *Server) directory(ctx context.Context, a actor, q url.Values) (*publicPage, error) {
	candidates, err := s.candidates(a, "items", q)
	if err != nil {
		return nil, err
	}
	source := s.forum
	source.pages = &sync.Map{}
	// A cursor cannot establish the existence of a now-hidden listing.
	if after := q.Get("after"); after != "" {
		i := slices.IndexFunc(candidates, func(c candidate) bool { return c.id == after })
		if i < 0 {
			return nil, errConflict
		}
		if err := source.visible(ctx, after, candidates[i].r); err != nil {
			if err == errMissing {
				return nil, errConflict
			}
			return nil, err
		}
		candidates = candidates[i+1:]
	}
	visible := make([]candidate, 0, pageSize+1)
	for len(candidates) > 0 && len(visible) <= pageSize {
		n := min(len(candidates), pageSize+1-len(visible))
		batch := candidates[:n]
		candidates = candidates[n:]
		issues := make([]error, n)
		var wg sync.WaitGroup
		for i, c := range batch {
			wg.Add(1)
			go func() { defer wg.Done(); issues[i] = source.visible(ctx, c.id, c.r) }()
		}
		wg.Wait()
		for i, err := range issues {
			if err == nil {
				visible = append(visible, batch[i])
			} else if err != errMissing {
				return nil, errForum
			}
		}
	}
	now := s.store.snapshot()
	out := make([]item, 0, pageSize)
	next := ""
	for _, c := range visible {
		r := now[c.id]
		if r == nil || r.Live != c.r.Live {
			continue
		}
		if len(out) == pageSize {
			next = out[pageSize-1].ID
			break
		}
		// Configuration and permissions belong to the detail view only.
		card := project(c.id, r)
		card.Entry = entry{Kind: r.Live.Kind, Name: r.Live.Name, Summary: r.Live.Summary, Tags: r.Live.Tags, Version: r.Live.Version}
		if q.Get("scope") == "follow" {
			card.Entry.Changes = r.Live.Changes
		}
		out = append(out, card)
	}
	return &publicPage{Items: out, Next: next}, nil
}
