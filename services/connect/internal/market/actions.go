package market

import (
	"context"
	"slices"
	"time"
)

type actor struct {
	id    string
	admin bool
}

type submission struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	SourcePage int    `json:"source_page"`
	Revision   *int   `json:"revision"`
	Entry      entry  `json:"entry"`
}

type decision struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Action   string `json:"action"`
	Note     string `json:"note"`
}

type reaction struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Value  *int   `json:"value"`
}

func (s *Server) submit(ctx context.Context, a actor, c submission) (any, error) {
	id := questionID(c.ID)
	if id == "" || c.Revision == nil || *c.Revision < 0 || !validUsername(c.Username) {
		return nil, errInvalid
	}
	if err := c.Entry.validate(); err != nil {
		return nil, err
	}
	if c.SourcePage == 0 {
		c.SourcePage = 1
	}
	page, err := s.forum.verify(ctx, id, a.id, c.Username, c.SourcePage)
	if err != nil {
		return nil, err
	}
	err = s.store.update(id, func(r *record) error {
		if r.Revision != *c.Revision || r.Status == pending || r.Owner != "" && r.Owner != a.id {
			return errConflict
		}
		if r.Owner != "" && r.Entry.Kind != c.Entry.Kind {
			return errInvalid
		}
		if r.released(c.Entry.Version) {
			return errVersion
		}
		r.Owner, r.Username, r.SourcePage = a.id, c.Username, page
		r.Entry = c.Entry
		r.Status, r.Reviewer, r.Note = pending, "", ""
		r.Revision++
		r.UpdatedAt = time.Now().UnixMilli()
		return nil
	})
	return receipt(id, *c.Revision+1), err
}

func receipt(id string, revision int) any { return map[string]any{"id": id, "revision": revision} }

// No network dependency for taking down, withdrawing, or returning an entry.
// Only an independent moderator may publish, including after a takedown.
func (s *Server) decide(ctx context.Context, a actor, c decision) (any, error) {
	if !validID(c.ID) || c.Revision <= 0 {
		return nil, errInvalid
	}
	before := s.store.snapshot()[c.ID]
	if before == nil || before.Owner != a.id && !a.admin {
		return nil, errMissing
	}
	owner := before.Owner == a.id
	if before.Revision != c.Revision {
		return nil, errConflict
	}
	if c.Action == "return" || c.Action == "unlist" && !owner {
		if err := text(c.Note, 300, true); err != nil {
			return nil, err
		}
	} else if c.Note != "" {
		return nil, errInvalid
	}
	page := before.SourcePage
	switch c.Action {
	case "approve", "return":
		if !a.admin || owner {
			return nil, errForbidden
		}
		if before.Status != pending {
			return nil, errConflict
		}
		if c.Action == "approve" {
			var err error
			page, err = s.forum.verify(ctx, c.ID, before.Owner, before.Username, page)
			if err != nil {
				return nil, err
			}
		}
	case "withdraw":
		if !owner {
			return nil, errForbidden
		}
		if before.Status != pending {
			return nil, errConflict
		}
	case "unlist":
		if before.Live == nil {
			return nil, errConflict
		}
	default:
		return nil, errInvalid
	}
	err := s.store.update(c.ID, func(r *record) error {
		if r.Revision != c.Revision || r.Owner != before.Owner {
			return errConflict
		}
		r.Revision++
		r.UpdatedAt = time.Now().UnixMilli()
		r.Note = c.Note
		r.Reviewer = ""
		if c.Note != "" {
			r.Reviewer = a.id
		}
		switch c.Action {
		case "approve":
			live := r.Entry
			r.Live = &live
			r.Status, r.ApprovedBy, r.SourcePage = published, a.id, page
			head := release{r.Entry.Version, r.Entry.Changes, r.UpdatedAt}
			r.History = append([]release{head}, r.History[:min(len(r.History), maxHistory-1)]...)
		case "return":
			r.Status = returned
		case "withdraw":
			r.Status = offline
			if r.Live != nil {
				r.Status = published
				r.Entry = *r.Live
			}
		case "unlist":
			r.Status = offline
			r.Live, r.History, r.ApprovedBy = nil, nil, ""
		}
		return nil
	})
	return receipt(c.ID, c.Revision+1), err
}

// Use absolute values, not toggles: a repeated request cannot invert a choice.
func (s *Server) react(ctx context.Context, a actor, c reaction) (any, error) {
	if !validID(c.ID) || !slices.Contains([]string{"favorite", "follow", "rating"}, c.Action) || c.Value == nil || *c.Value < 0 || *c.Value > 5 || c.Action != "rating" && *c.Value > 1 {
		return nil, errInvalid
	}
	before := s.store.snapshot()[c.ID]
	if before == nil || before.Live == nil {
		return nil, errMissing
	}
	if err := s.forum.visible(ctx, c.ID, before); err != nil {
		return nil, err
	}
	if c.Action == "rating" && a.id == before.Owner {
		return nil, errForbidden
	}
	var result any
	err := s.store.update(c.ID, func(r *record) error {
		if r.Live != before.Live {
			return errConflict
		}
		m := r.Marks[a.id]
		switch c.Action {
		case "favorite":
			m.Favorite = *c.Value == 1
		case "follow":
			m.Follow = *c.Value == 1
		case "rating":
			m.Rating = *c.Value
		}
		if m == r.Marks[a.id] {
			result = map[string]any{"mine": m, "stats": r.totals()}
			return errUnchanged
		}
		if m == (mark{}) {
			delete(r.Marks, a.id)
		} else {
			if r.Marks == nil {
				r.Marks = map[string]mark{}
			}
			r.Marks[a.id] = m
		}
		result = map[string]any{"mine": m, "stats": r.totals()}
		return nil
	})
	return result, err
}
