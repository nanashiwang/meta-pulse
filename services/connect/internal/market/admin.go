package market

import (
	"context"
	"slices"
	"strings"
)

// Review is an intentionally narrow administrator projection. Do not include
// drafts, configuration, contributor identities or moderation notes in MCP.
type Review struct {
	ID          string `json:"id"`
	Revision    int    `json:"revision"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Kind        string `json:"kind"`
	Pending     bool   `json:"pending"`
	LiveName    string `json:"live_name,omitempty"`
	LiveVersion string `json:"live_version,omitempty"`
	Own         bool   `json:"own"`
}

func (s *Server) Reviews(actorID string) []Review {
	out := []Review{}
	for id, r := range s.store.snapshot() {
		if r.Status != pending && r.Live == nil {
			continue
		}
		row := Review{ID: id, Revision: r.Revision, Name: r.Entry.Name, Version: r.Entry.Version, Kind: r.Entry.Kind, Pending: r.Status == pending, Own: r.Owner == actorID}
		if r.Live != nil {
			row.LiveVersion = r.Live.Version
			row.LiveName = r.Live.Name
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b Review) int {
		if a.Pending != b.Pending {
			if a.Pending {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// Moderate only handles restrictive, explicitly reviewed actions. Publication
// remains in the original market UI and retains its original post checks.
func (s *Server) Moderate(ctx context.Context, admin, id string, revision int, action, note string) bool {
	if (action != "return" && action != "unlist") || !validID(admin) || ctx.Err() != nil {
		return false
	}
	r := s.store.snapshot()[id]
	if r == nil || r.Owner == admin {
		return false
	}
	_, err := s.decide(ctx, actor{id: admin, admin: true}, decision{ID: id, Revision: revision, Action: action, Note: note})
	return err == nil
}
