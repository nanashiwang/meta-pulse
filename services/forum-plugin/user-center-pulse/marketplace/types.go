// Package marketplace extends Answer posts with reviewed project metadata.
// Answer remains the only identity, body and interaction source of truth.
package marketplace

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalid   = errors.New("invalid_request")
	ErrConflict  = errors.New("conflict")
	ErrForbidden = errors.New("forbidden")
	ErrNotFound  = errors.New("not_found")
	ErrLimit     = errors.New("rate_limited")
)

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,96}$`)
var githubSegment = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
var hostPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$`)
var numericHostTail = regexp.MustCompile(`^(?:[0-9]+|0x[0-9a-f]+)$`)

// Entry contains only discovery/run metadata; post bodies stay in Answer.
type Entry struct {
	// Keep optional fields absent from legacy serialized commands: their
	// normalized JSON is also the fingerprint of an outstanding receipt.
	WorkType         string `json:"work_type,omitempty"`
	Topic            string `json:"topic,omitempty"`
	ReleaseVersion   string `json:"release_version,omitempty"`
	Changelog        string `json:"changelog,omitempty"`
	Rights           string `json:"rights,omitempty"`
	RightsNote       string `json:"rights_note,omitempty"`
	ContentConfirmed bool   `json:"content_confirmed,omitempty"`
	DiscussionID     string `json:"discussion_id,omitempty"`
	DisplayMode      string `json:"display_mode,omitempty"`
	CoverURL         string `json:"cover_url,omitempty"`
	QuestionID       string `json:"question_id"`
	Kind             string `json:"kind"`
	Summary          string `json:"summary"`
	UseCase          string `json:"use_case"`
	GitHubURL        string `json:"github_url"`
	DemoURL          string `json:"demo_url"`
	Relation         string `json:"relation"`
	OriginalAuthor   string `json:"original_author"`
	License          string `json:"license"`
	TechStack        string `json:"tech_stack"`
	Pricing          string `json:"pricing"`
	DataNote         string `json:"data_note"`
	AccessNote       string `json:"access_note"`
	EmbedRequested   bool   `json:"embed_requested"`
	SourceIdeaID     string `json:"source_idea_id"`
	IdeaStage        string `json:"idea_stage"`
}

type Author struct {
	Username string `json:"username"`
	Name     string `json:"display_name"`
	Avatar   string `json:"avatar"`
}

type Item struct {
	LiveEntry    *Entry       `json:"live_entry,omitempty"`  // private review and maintenance only
	Interaction  *Interaction `json:"interaction,omitempty"` // private command receipt only
	ID           string       `json:"id"`
	Entry        Entry        `json:"entry"`
	Title        string       `json:"title"`
	Author       Author       `json:"author"`
	AnswerCount  int          `json:"answer_count"`
	ViewCount    int          `json:"view_count"`
	Status       string       `json:"status"`
	Version      int64        `json:"version"`
	ReviewNote   string       `json:"review_note,omitempty"`
	EmbedAllowed bool         `json:"embed_allowed"`
	DemoStatus   string       `json:"demo_status"`
	Featured     bool         `json:"featured"`
	HasPublished bool         `json:"has_published"`
	CreatedAt    int64        `json:"created_at"`
	UpdatedAt    int64        `json:"updated_at"`
	PublishedAt  int64        `json:"published_at"`
}

type Release struct {
	Version     string `json:"version"`
	Changelog   string `json:"changelog"`
	PublishedAt int64  `json:"published_at"`
}

type Discussion struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	AnswerCount int    `json:"answer_count"`
}

type Interaction struct {
	Following   bool   `json:"following"`
	Feedback    string `json:"feedback"`
	CanFeedback bool   `json:"can_feedback"`
}

type Counts struct {
	Followers  int `json:"followers"`
	Useful     int `json:"useful"`
	Suggestion int `json:"suggestion"`
	Issue      int `json:"issue"`
}

type Detail struct {
	Releases   []Release   `json:"releases"`
	Discussion *Discussion `json:"discussion,omitempty"`
	Counts     Counts      `json:"counts"`
	Item       Item        `json:"item"`
	Source     *Item       `json:"source,omitempty"`
	Projects   []Item      `json:"projects"`
}

type Command struct {
	ReviewConfirmed bool   `json:"review_confirmed,omitempty"`
	Feedback        string `json:"feedback,omitempty"`
	Op              string `json:"op"`
	ID              string `json:"id"`
	Version         int64  `json:"version"`
	Entry           Entry  `json:"entry"`
	Decision        string `json:"decision"`
	Reason          string `json:"reason"`
	EmbedAllowed    bool   `json:"embed_allowed"`
	DemoStatus      string `json:"demo_status"`
	Featured        bool   `json:"featured"`
}

type Query struct {
	Creator    string
	Topic      string
	WorkType   string
	ID         string
	Kind       string
	Text       string
	UseCase    string
	Capability string
	Order      string
	Status     string
	Page       int
}
type Page struct {
	Items    []Item `json:"items"`
	Count    int    `json:"count"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

func validID(value string) bool {
	id, err := strconv.ParseUint(value, 10, 64)
	return err == nil && id > 0 && strconv.FormatUint(id, 10) == value
}
func ValidStatus(v string) bool {
	return v == "draft" || v == "pending_review" || v == "published" || v == "changes_requested" || v == "archived"
}
func validUseCase(v string) bool {
	return v == "productivity" || v == "content" || v == "development" || v == "education" || v == "experiment" || v == "other"
}

// Answer permits interior spaces in usernames. Names are exact values, not LIKE patterns.
var creatorPattern = regexp.MustCompile(`^[\p{L}\p{N}_. -]{1,50}$`)
var releasePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,39}$`)

func validWorkType(v string) bool {
	switch v {
	case "tool", "visual", "animation", "game", "workflow", "prompt", "model_practice", "other":
		return true
	}
	return false
}
func validTopic(v string) bool {
	switch v {
	case "build", "art", "play", "automation", "learning", "research":
		return true
	}
	return false
}
func validStage(v string) bool {
	return v == "feedback" || v == "building" || v == "launched" || v == "paused"
}

// No network fetching or credential-bearing URL is needed for catalog links.
// Literal/local destinations and METAR's own origin cannot become embeds.
func SafeURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if len(value) > 512 || strings.ContainsAny(value, "\\\r\n\t ") {
		return "", ErrInvalid
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return "", ErrInvalid
	}
	host := strings.ToLower(u.Hostname())
	if u.Port() != "" && u.Port() != "443" {
		return "", ErrInvalid
	}
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") || !hostPattern.MatchString(host) || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return "", ErrInvalid
	}
	// Browsers also interpret shortened and hexadecimal IPv4 addresses.
	if numericHostTail.MatchString(host[strings.LastIndex(host, ".")+1:]) {
		return "", ErrInvalid
	}
	for _, suffix := range []string{"localhost", ".localhost", ".local", ".internal", ".lan", ".test", ".invalid", ".home.arpa"} {
		if host == suffix || strings.HasSuffix(host, suffix) {
			return "", ErrInvalid
		}
	}
	if host == "metarhub.com" || strings.HasSuffix(host, ".metarhub.com") || host == "metar.uk" || strings.HasSuffix(host, ".metar.uk") {
		return "", ErrInvalid
	}
	u.Host = host
	return u.String(), nil
}
func GitHubURL(raw string) (string, error) {
	value, err := SafeURL(raw)
	if err != nil || value == "" {
		return value, err
	}
	u, _ := url.Parse(value)
	if u.Host != "github.com" && u.Host != "www.github.com" {
		return "", ErrInvalid
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || !githubSegment.MatchString(parts[0]) || !githubSegment.MatchString(parts[1]) || parts[0] == "." || parts[0] == ".." {
		return "", ErrInvalid
	}
	repo := strings.TrimSuffix(parts[1], ".git")
	if repo == "" || repo == "." || repo == ".." {
		return "", ErrInvalid
	}
	return "https://github.com/" + parts[0] + "/" + repo, nil
}

const TokenFarmURL = "https://metarhub.com/games/token-farm/"
const tokenFarmCover = "https://metarhub.com/games/token-farm/token-farm-4x3.jpg"

var uploadCover = regexp.MustCompile(`^/(uploads|upload|answer/api/v1/file)/[a-zA-Z0-9_/-]+[.](png|jpe?g|webp)$`)

func normalizeCover(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || value == tokenFarmCover {
		return value, nil
	}
	value = strings.TrimPrefix(value, "https://metarhub.com")
	if len(value) > 512 || !uploadCover.MatchString(value) {
		return "", ErrInvalid
	}
	return value, nil
}
func ValidateEntry(v Entry, submitting bool) (Entry, error) {
	v.QuestionID = strings.TrimSpace(v.QuestionID)
	if !validID(v.QuestionID) || (v.Kind != "project" && v.Kind != "idea") {
		return Entry{}, ErrInvalid
	}
	fields := []struct {
		p   *string
		max int
	}{{&v.Summary, 280}, {&v.OriginalAuthor, 120}, {&v.License, 64}, {&v.TechStack, 255}, {&v.DataNote, 500}, {&v.AccessNote, 300}, {&v.RightsNote, 300}, {&v.ReleaseVersion, 40}, {&v.Changelog, 1000}}
	for _, f := range fields {
		*f.p = strings.TrimSpace(*f.p)
		if !utf8.ValidString(*f.p) || utf8.RuneCountInString(*f.p) > f.max {
			return Entry{}, ErrInvalid
		}
	}
	if !validUseCase(v.UseCase) || (submitting && utf8.RuneCountInString(v.Summary) < 5) {
		return Entry{}, ErrInvalid
	}
	var err error
	v.GitHubURL, err = GitHubURL(v.GitHubURL)
	if err != nil {
		return Entry{}, err
	}
	v.DemoURL = strings.TrimSpace(v.DemoURL)
	if v.DisplayMode == "intro" {
		v.DisplayMode = ""
	}
	if v.DisplayMode != "" && (v.DisplayMode != "play" || v.Kind != "project" || v.EmbedRequested) {
		return Entry{}, ErrInvalid
	}
	v.CoverURL, err = normalizeCover(v.CoverURL)
	if err != nil || (v.DisplayMode == "" && v.WorkType == "" && v.CoverURL != "") ||
		(v.DisplayMode == "play" && submitting && (v.CoverURL == "" || v.DemoURL == "")) ||
		(v.WorkType != "" && v.CoverURL == tokenFarmCover && (v.DisplayMode != "play" || v.DemoURL != TokenFarmURL)) {
		return Entry{}, ErrInvalid
	}
	if !(v.DisplayMode == "play" && v.DemoURL == TokenFarmURL) {
		v.DemoURL, err = SafeURL(v.DemoURL)
	}
	if err != nil {
		return Entry{}, err
	}
	if v.Relation != "self" && v.Relation != "recommendation" {
		return Entry{}, ErrInvalid
	}
	if v.Relation == "recommendation" && submitting && v.OriginalAuthor == "" {
		return Entry{}, ErrInvalid
	}
	if v.SourceIdeaID != "" && (!validID(v.SourceIdeaID) || v.Kind != "project") {
		return Entry{}, ErrInvalid
	}
	if err := validateWork(v, submitting); err != nil {
		return Entry{}, err
	}
	if v.Kind == "project" {
		// Text and media may live entirely in the Answer post. The old link
		// contract still applies to untyped projects and runnable tools/games.
		if submitting && (v.WorkType == "" || v.WorkType == "tool" || v.WorkType == "game") && v.GitHubURL == "" && v.DemoURL == "" {
			return Entry{}, ErrInvalid
		}
		if v.Pricing != "" && v.Pricing != "free" && v.Pricing != "freemium" && v.Pricing != "paid" {
			return Entry{}, ErrInvalid
		}
		if v.DemoURL != "" && submitting && (v.Pricing == "" || v.DataNote == "" || v.AccessNote == "") {
			return Entry{}, ErrInvalid
		}
		if v.EmbedRequested && v.DemoURL == "" {
			return Entry{}, ErrInvalid
		}
		v.IdeaStage = ""
	} else {
		if !validStage(v.IdeaStage) || v.GitHubURL != "" || v.DemoURL != "" || v.EmbedRequested || v.Pricing != "" {
			return Entry{}, ErrInvalid
		}
	}
	return v, nil
}
func validateWork(e Entry, submit bool) error {
	if e.WorkType == "" {
		if e.Topic != "" || e.ReleaseVersion != "" || e.Changelog != "" || e.DiscussionID != "" || e.Rights != "" || e.RightsNote != "" || e.ContentConfirmed {
			return ErrInvalid
		}
		return nil
	}
	if e.Kind != "project" || !validWorkType(e.WorkType) || (e.Topic != "" && !validTopic(e.Topic)) ||
		(e.DiscussionID != "" && (!validID(e.DiscussionID) || e.DiscussionID == e.QuestionID)) ||
		(e.ReleaseVersion != "" && !releasePattern.MatchString(e.ReleaseVersion)) {
		return ErrInvalid
	}
	if e.Rights != "" && !((e.Rights == "original" && e.Relation == "self") || (e.Rights == "authorized" && e.Relation == "recommendation")) {
		return ErrInvalid
	}
	if submit && (e.Rights == "" || !e.ContentConfirmed || (e.Rights == "authorized" && e.RightsNote == "") || e.ReleaseVersion == "" || e.Changelog == "") {
		return ErrInvalid
	}
	return nil
}

func (q Query) Validate(admin bool) error {
	if (q.Creator != "" && (strings.TrimSpace(q.Creator) != q.Creator || !creatorPattern.MatchString(q.Creator))) ||
		(q.ID != "" && !validID(q.ID)) || (q.WorkType != "" && !validWorkType(q.WorkType)) ||
		(q.Topic != "" && !validTopic(q.Topic)) || (q.Kind == "idea" && (q.WorkType != "" || q.Topic != "" || q.Creator != "")) {
		return ErrInvalid
	}
	if q.Page < 1 || q.Page > 1000 || utf8.RuneCountInString(q.Text) > 80 ||
		(q.Kind != "" && q.Kind != "project" && q.Kind != "idea") || (q.UseCase != "" && !validUseCase(q.UseCase)) ||
		(q.Capability != "" && q.Capability != "demo" && q.Capability != "github") ||
		(q.Order != "" && q.Order != "newest" && q.Order != "featured") || (q.Status != "" && (!admin || !ValidStatus(q.Status))) {
		return ErrInvalid
	}
	return nil
}
