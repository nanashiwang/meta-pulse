package personal

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

const lifetime = 48 * time.Hour

// A hand-off is not an Answer draft or a post. Only the signed-in author can
// import it into this device's existing native draft store, then review and post.
type Draft struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Title    string    `json:"title"`
	Body     string    `json:"body"`
	Question string    `json:"question_id"`
	Created  time.Time `json:"created_at"`
}

type record struct {
	Owner string `json:"owner"`
	Draft
}

type Drafts struct {
	mu   sync.Mutex
	file string
	rows []record
	now  func() time.Time
}

func NewDrafts(dir string) (*Drafts, error) {
	// Isolate expired/temporary drafts from the market backup. Nothing in this
	// directory should survive a site transfer or be republished as content.
	dir = filepath.Join(dir, "drafts")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	d := &Drafts{file: filepath.Join(dir, "handoffs.json"), now: time.Now}
	root, err := os.Lstat(dir)
	if err != nil || !root.IsDir() || (runtime.GOOS != "windows" && root.Mode().Perm()&0077 != 0) {
		return nil, ErrUnavailable
	}
	info, err := os.Lstat(d.file)
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 96<<20 || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return nil, ErrUnavailable
	}
	data, err := os.ReadFile(d.file)
	if err != nil || json.Unmarshal(data, &d.rows) != nil || len(d.rows) > 1000 {
		return nil, ErrUnavailable
	}
	if err := d.Cleanup(); err != nil {
		return nil, err
	}
	return d, nil
}

// Only replace in-memory state after the durable rename succeeds. Single writer.
func (d *Drafts) save(rows []record) error {
	f, err := os.CreateTemp(filepath.Dir(d.file), ".handoff-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	err = enc.Encode(rows)
	if err == nil {
		err = f.Sync()
	}
	written, statErr := f.Stat()
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		info, pathErr := os.Lstat(f.Name())
		if statErr != nil || pathErr != nil || !info.Mode().IsRegular() || !os.SameFile(written, info) {
			return ErrUnavailable
		}
		err = os.Rename(f.Name(), d.file)
	}
	if err == nil {
		d.rows = rows
	}
	return err
}
func (d *Drafts) filter(removed func(record) bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	rows := slices.DeleteFunc(slices.Clone(d.rows), func(r record) bool { return !r.Created.Add(lifetime).After(now) || removed(r) })
	if len(rows) == len(d.rows) {
		return nil
	}
	return d.save(rows)
}
func (d *Drafts) Cleanup() error { return d.filter(func(record) bool { return false }) }

var questionID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
var sensitive = regexp.MustCompile(`(?i)(?:\bmcp_[a-z0-9_-]{20,}|\beyJ[\w-]+\.[\w-]+\.[\w-]+|(?:密码|密钥|口令|令牌|验证码|私钥)\s*[:=：]\s*\S|-----BEGIN [A-Z ]*PRIVATE KEY|\b(?:sk|ghp|gho|github_pat)[-_][a-z0-9_-]{12,}|\b(?:authorization|passw(?:or)?d|api[-_]?key|secret|cookie|access[-_]?token)[\s"']*[:=]\s*\S|\bbearer\s+\S{8,})`)

func (d *Drafts) stage(ctx context.Context, owner string, a tool.Args) (any, error) {
	v := func(key string) string { x, _ := a[key].(string); return strings.TrimSpace(x) }
	kind, title, body, q := v("kind"), v("title"), v("body"), v("question_id")
	if owner == "" || body == "" || len(body) > 16384 || strings.ContainsAny(title, "\n\r") || len([]rune(title)) > 120 || sensitive.MatchString(title+"\n"+body) || strings.ContainsRune(body+title, 0) ||
		!(kind == "question" && title != "" && q == "" || kind == "answer" && title == "" && questionID.MatchString(q)) {
		return nil, ErrUnavailable
	}
	if err := d.Cleanup(); err != nil {
		return nil, ErrUnavailable
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	receipt := func(r record) map[string]any {
		return map[string]any{"id": r.ID, "status": "awaiting_author_review", "expires_at": r.Created.Add(lifetime)}
	}
	count := 0
	for _, r := range d.rows {
		if r.Owner != owner {
			continue
		}
		if r.Title == title && r.Body == body && r.Kind == kind && r.Question == q {
			return receipt(r), nil
		}
		count++
	}
	if count >= 20 || len(d.rows) >= 1000 || ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	r := record{Owner: owner, Draft: Draft{ID: rand.Text(), Kind: kind, Title: title, Body: body, Question: q, Created: d.now().UTC()}}
	if err := d.save(append(slices.Clip(d.rows), r)); err != nil {
		return nil, ErrUnavailable
	}
	return receipt(r), nil
}
func (d *Drafts) Tool() tool.Definition {
	return tool.Definition{Name: "prepare_draft", Scope: "draft.write", Description: "仅交给作者复核，不发布。提问须有标题，回答须有原帖编号。禁止提交凭据或隐私；48 小时后过期。 Hand off for review only; never publishes.",
		Schema: map[string]any{"type": "object", "additionalProperties": false, "required": []string{"kind", "body"}, "properties": map[string]any{
			"kind":        map[string]any{"type": "string", "enum": []string{"question", "answer"}},
			"title":       map[string]any{"type": "string", "minLength": 1, "maxLength": 120},
			"body":        map[string]any{"type": "string", "minLength": 1, "maxLength": 12000},
			"question_id": map[string]any{"type": "string", "pattern": questionID.String()},
		}}, Run: d.stage}
}
func (d *Drafts) Register(mux *http.ServeMux, identity func(*http.Request) (string, error)) {
	mux.HandleFunc("GET /connect/api/drafts", func(w http.ResponseWriter, r *http.Request) {
		id, err := identity(r)
		if err != nil || id == "" {
			http.Error(w, "sign in required", 401)
			return
		}
		rows := []Draft{}
		d.mu.Lock()
		now := d.now()
		for _, v := range d.rows {
			if v.Owner == id && v.Created.Add(lifetime).After(now) {
				rows = append(rows, v.Draft)
			}
		}
		d.mu.Unlock()
		slices.Reverse(rows)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"items": rows})
	})
	mux.HandleFunc("POST /connect/api/drafts/discard", func(w http.ResponseWriter, r *http.Request) {
		id, err := identity(r)
		if err != nil || id == "" {
			http.Error(w, "sign in required", 401)
			return
		}
		var input struct {
			ID string `json:"id"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		dec.DisallowUnknownFields()
		if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || input.ID == "" {
			http.Error(w, "invalid draft", 400)
			return
		}
		if d.filter(func(v record) bool { return v.Owner == id && v.ID == input.ID }) != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true}`)
	})
}
