// Package personal owns the narrow Answer read boundary. Browser authorization is
// checked once at Answer, never stored or supplied to an external MCP client.
package personal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

var ErrUnavailable = errors.New("community access unavailable")

type Bridge struct {
	base, key string
	client    *http.Client
}

func NewBridge(forum, key string) *Bridge {
	return &Bridge{base: forum + "/answer/api/v1/metar/connect/", key: key, client: &http.Client{Timeout: 6 * time.Second,
		Transport:     &http.Transport{MaxConnsPerHost: 12, MaxIdleConnsPerHost: 6, IdleConnTimeout: 30 * time.Second, MaxResponseHeaderBytes: 32 << 10},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (b *Bridge) Enabled() bool {
	if len(b.key) < 32 || len(b.key) > 512 {
		return false
	}
	for _, r := range b.key {
		if r < '!' || r > '~' || r == ',' {
			return false
		}
	}
	return true
}

func (b *Bridge) fetch(req *http.Request, out any) error {
	req.Header.Set("Accept", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ErrUnavailable
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &envelope) != nil || len(envelope.Data) == 0 || string(envelope.Data) == "null" || json.Unmarshal(envelope.Data, out) != nil {
		return ErrUnavailable
	}
	return nil
}

// Identity is called only for same-site web actions, never on an MCP request.
func (b *Bridge) Identity(r *http.Request) (string, bool, error) {
	h := r.Header.Values("Authorization")
	if len(h) != 1 || strings.HasPrefix(h[0], "Bearer mcp_") || !strings.HasPrefix(h[0], "Bearer ") || len(h[0]) > 8192 || strings.ContainsAny(h[0][7:], " ,\t\r\n") || len(h[0]) == 7 {
		return "", false, ErrUnavailable
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, b.base+"identity", nil)
	if err != nil {
		return "", false, ErrUnavailable
	}
	req.Header.Set("Authorization", h[0])
	var who struct {
		Subject string `json:"subject"`
		Admin   bool   `json:"admin"`
	}
	if b.fetch(req, &who) != nil {
		return "", false, ErrUnavailable
	}
	if id, err := strconv.ParseInt(who.Subject, 10, 64); err != nil || id <= 0 || strconv.FormatInt(id, 10) != who.Subject {
		return "", false, ErrUnavailable
	}
	return who.Subject, who.Admin, nil
}
func (b *Bridge) Subject(r *http.Request) (string, error) {
	id, _, err := b.Identity(r)
	return id, err
}

func (b *Bridge) read(ctx context.Context, subject, view string, page int, out any) error {
	if subject == "" || !b.Enabled() {
		return ErrUnavailable
	}
	body, _ := json.Marshal(map[string]any{"subject": subject, "view": view, "page": page})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.base+"read", bytes.NewReader(body))
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("X-Connect-Bridge", b.key)
	req.Header.Set("Content-Type", "application/json")
	return b.fetch(req, out)
}

// Admin is a distinct, uncached Answer read. Account availability alone is insufficient.
func (b *Bridge) Admin(ctx context.Context, subject string) bool {
	var who struct {
		Subject string `json:"subject"`
		Admin   bool   `json:"admin"`
	}
	return subject != "" && b.read(ctx, subject, "admin_role", 1, &who) == nil && who.Subject == subject && who.Admin
}

func (b *Bridge) AdminSubject(r *http.Request) (string, error) {
	id, admin, err := b.Identity(r)
	if err != nil || !admin {
		return "", ErrUnavailable
	}
	return id, nil
}

func (b *Bridge) Active(ctx context.Context, subject string) bool {
	var state struct {
		Active bool `json:"active"`
	}
	return b.read(ctx, subject, "active", 1, &state) == nil && state.Active
}

func (b *Bridge) Tools() []tool.Definition {
	var tools []tool.Definition
	for _, v := range []struct {
		view, scope, description string
		paged                    bool
	}{
		{"profile", "profile.read", "我的社区公开名片 · My community profile", false},
		{"posts", "profile.read", "我发布的公开帖子 · My published posts", true},
		{"answers", "profile.read", "我的公开回答 · My public answers", true},
		{"growth", "profile.read", "我的社区成长进度 · My community progress", false},
		{"events", "profile.read", "本人已报名的活动和时间 · My registered community events", true},
		{"week", "profile.read", "我的社区周报 · My community activity this week", false},
		{"bookmarks", "library.read", "我的收藏 · My saved public posts", true},
		{"following", "library.read", "我关注的创作者 · Creators I follow", true},
		{"notifications", "inbox.read", "我的社区提醒摘要，不含聊天 · My community notifications, excluding chat", true},
	} {
		props := map[string]any{}
		if v.paged {
			props["page"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 100}
		}
		tools = append(tools, tool.Definition{Name: "my_" + v.view, Description: v.description, Scope: v.scope,
			Schema: map[string]any{"type": "object", "properties": props, "additionalProperties": false},
			Run: func(ctx context.Context, subject string, args tool.Args) (any, error) {
				page := 1
				if n, ok := args["page"].(float64); ok {
					page = int(n)
				}
				var result json.RawMessage
				if err := b.read(ctx, subject, v.view, page, &result); err != nil {
					return nil, err
				}
				return result, nil
			}})
	}
	return tools
}

// Briefing never exposes raw rows directly to a client. The forum projection
// rechecks the administrator; only a validated aggregate can leave the service.
func (b *Bridge) Briefing(ctx context.Context, id string) (json.RawMessage, error) {
	var data json.RawMessage
	if err := b.read(ctx, id, "daily_briefing", 1, &data); err != nil {
		return nil, err
	}
	return data, nil
}
