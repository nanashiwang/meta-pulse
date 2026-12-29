// Package market is the reviewed Connect directory. Answer owns identity,
// publication and discussion. Entries are descriptions, never runnable tools.
package market

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	pending     = "pending"
	published   = "published"
	returned    = "returned"
	offline     = "offline"
	maxItems    = 512
	maxByOwner  = 32
	maxHistory  = 20
	maxActors   = 4096 // per listing; the file has an independent byte ceiling
	maxRevision = 1_000_000
)

var (
	errInvalid   = errors.New("invalid_request")
	errSensitive = errors.New("unsafe_text")
	errAuth      = errors.New("sign_in_required")
	errForbidden = errors.New("forbidden")
	errPost      = errors.New("post_not_public_or_not_yours")
	errMissing   = errors.New("not_found")
	errConflict  = errors.New("revision_conflict")
	errVersion   = errors.New("new_version_required")
	errLimit     = errors.New("capacity_reached")
	errForum     = errors.New("forum_unavailable")
	errStore     = errors.New("storage_unavailable")
	kinds        = []string{"mcp", "skill", "agent", "workflow"}
	permissions  = []string{"none", "read_files", "write_files", "network", "execute", "account", "billing"}
	versionLabel = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._+-]{0,31}$`)
	// No value-bearing configuration, links, or credential fields. Variables
	// should be described by name only. Never echo rejected input in an error.
	sensitive = regexp.MustCompile(`(?i)(://|\b(?:javascript|file):|-----BEGIN [A-Z ]*PRIVATE KEY|\bbearer\s+\S+|\bbasic\s+[A-Za-z0-9+/]{16,}|\bmcp_[a-z0-9_-]{16,}|\b(?:sk|rk|gh[pousr]|github_pat|xox[baprs])[-_][a-z0-9_-]{6,}|\b(?:AKIA|ASIA)[A-Z0-9]{16}|\beyJ[\w-]+\.[\w-]+\.[\w-]+|(?:authorization|cookie|passw(?:or)?d|pwd|api[ _-]?key|secret|token|credential|密钥|密码|口令|令牌)[\s"'\x60]*[:=：]\s*\S|[a-z_][a-z_0-9-]*\s*=\s*\S|[a-z0-9_+/=-]{36,})`)
)

// All user IDs are native decimal Answer IDs, never JSON numbers or short IDs.
func validID(id string) bool {
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == id
}

func text(s string, max int, multiline bool) error {
	if s == "" || strings.TrimSpace(s) != s || !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return errInvalid
	}
	for _, r := range s {
		if (unicode.IsControl(r) && !(multiline && r == '\n')) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError {
			return errInvalid
		}
	}
	if sensitive.MatchString(s) {
		return errSensitive
	}
	return nil
}

type entry struct {
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Summary     string   `json:"summary"`
	Tags        []string `json:"tags"`
	Version     string   `json:"version"`
	Changes     string   `json:"changes,omitempty"`
	Config      string   `json:"config,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	Safety      string   `json:"safety,omitempty"`
}

func (e entry) validate() error {
	if !slices.Contains(kinds, e.Kind) || !versionLabel.MatchString(e.Version) || e.Tags == nil || len(e.Tags) > 6 || len(e.Permissions) == 0 || len(e.Permissions) > len(permissions) {
		return errInvalid
	}
	for _, field := range []struct {
		s         string
		max       int
		multiline bool
	}{
		{e.Name, 64, false}, {e.Summary, 240, false}, {e.Version, 32, false},
		{e.Changes, 400, true}, {e.Config, 1600, true}, {e.Safety, 500, true},
	} {
		if err := text(field.s, field.max, field.multiline); err != nil {
			return err
		}
	}
	for i, t := range e.Tags {
		if err := text(t, 24, false); err != nil {
			return err
		}
		if strings.ContainsAny(t, ",，") || slices.ContainsFunc(e.Tags[:i], func(prev string) bool { return strings.EqualFold(prev, t) }) {
			return errInvalid
		}
	}
	for i, p := range e.Permissions {
		if !slices.Contains(permissions, p) || slices.Contains(e.Permissions[:i], p) || p == "none" && len(e.Permissions) > 1 {
			return errInvalid
		}
	}
	return nil
}

type release struct {
	Version     string `json:"version"`
	Changes     string `json:"changes"`
	PublishedAt int64  `json:"published_at"`
}

type mark struct {
	Favorite bool `json:"favorite"`
	Follow   bool `json:"follow"`
	Rating   int  `json:"rating"`
}

// record is private storage, never an HTTP response. A new submission cannot
// mutate the live snapshot. Relations do not advance the review revision.
type record struct {
	Owner      string          `json:"owner"`
	Username   string          `json:"username"`
	SourcePage int             `json:"source_page"`
	Revision   int             `json:"revision"`
	Status     string          `json:"status"`
	UpdatedAt  int64           `json:"updated_at"`
	Entry      entry           `json:"entry"`
	Live       *entry          `json:"live,omitempty"`
	History    []release       `json:"history,omitempty"`
	ApprovedBy string          `json:"approved_by,omitempty"`
	Reviewer   string          `json:"reviewer,omitempty"`
	Note       string          `json:"note,omitempty"`
	Marks      map[string]mark `json:"marks,omitempty"`
}

func (r *record) released(version string) bool {
	return slices.ContainsFunc(r.History, func(v release) bool { return v.Version == version })
}

func (r *record) valid() bool {
	if r == nil || !validID(r.Owner) || !validUsername(r.Username) || r.SourcePage < 1 || r.SourcePage > maxSourcePage || r.Revision < 1 || r.Revision > maxRevision || r.UpdatedAt <= 0 || r.Entry.validate() != nil || len(r.Marks) > maxActors || len(r.History) > maxHistory {
		return false
	}
	if (r.Live == nil) != (len(r.History) == 0) || (r.Live == nil) != (r.ApprovedBy == "") || r.Live != nil && (!validID(r.ApprovedBy) || r.ApprovedBy == r.Owner) {
		return false
	}
	if r.Live != nil && (r.Live.validate() != nil || r.Live.Kind != r.Entry.Kind || r.Live.Version != r.History[0].Version || r.Live.Changes != r.History[0].Changes) {
		return false
	}
	if r.Reviewer != "" && (!validID(r.Reviewer) || r.Reviewer == r.Owner) || r.Note != "" && text(r.Note, 300, true) != nil {
		return false
	}
	switch r.Status {
	case pending:
		if r.Note != "" || r.Reviewer != "" || r.released(r.Entry.Version) {
			return false
		}
	case published:
		if r.Live == nil || r.Reviewer != "" || r.Note != "" || !sameEntry(r.Entry, *r.Live) {
			return false
		}
	case returned:
		if r.Reviewer == "" || r.Note == "" || r.released(r.Entry.Version) {
			return false
		}
	case offline:
		if r.Live != nil || (r.Reviewer == "") != (r.Note == "") {
			return false
		}
	default:
		return false
	}
	for i, h := range r.History {
		if h.PublishedAt <= 0 || !versionLabel.MatchString(h.Version) || text(h.Version, 32, false) != nil || text(h.Changes, 400, true) != nil || slices.ContainsFunc(r.History[:i], func(v release) bool { return v.Version == h.Version }) {
			return false
		}
	}
	for actor, m := range r.Marks {
		if !validID(actor) || m == (mark{}) || m.Rating < 0 || m.Rating > 5 || m.Rating != 0 && actor == r.Owner {
			return false
		}
	}
	return true
}

func sameEntry(a, b entry) bool {
	return a.Kind == b.Kind && a.Name == b.Name && a.Summary == b.Summary && a.Version == b.Version && a.Changes == b.Changes && a.Config == b.Config && a.Safety == b.Safety && slices.Equal(a.Tags, b.Tags) && slices.Equal(a.Permissions, b.Permissions)
}

// Stats never include individual reader identities.
type stats struct {
	Favorites int `json:"favorites"`
	Followers int `json:"followers"`
	Ratings   int `json:"ratings"`
	Stars     int `json:"stars"`
}

func (r *record) totals() (s stats) {
	for _, m := range r.Marks {
		if m.Favorite {
			s.Favorites++
		}
		if m.Follow {
			s.Followers++
		}
		if m.Rating > 0 {
			s.Ratings++
			s.Stars += m.Rating
		}
	}
	return s
}
