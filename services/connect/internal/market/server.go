package market

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Identity verifies an active Answer session and its current administrator
// role. subject is the original decimal Answer user ID, never the username.
type Identity func(*http.Request) (subject string, admin bool, err error)

type Server struct {
	store    *store
	forum    forum
	site     string
	identity Identity
}

func origin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" || raw != u.Scheme+"://"+u.Host || strings.ContainsAny(u.Host, "%\\<>'\"") || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		p, err := strconv.ParseUint(port, 10, 16)
		if err != nil || p == 0 {
			return false
		}
	}
	return true
}

// New opens dir/market/state.json. Use a single writer instance per private
// data directory; two processes may not share this storage.
func New(dir, forumURL, siteURL string, identity Identity) (*Server, error) {
	forumURL, siteURL = strings.TrimSuffix(forumURL, "/"), strings.TrimSuffix(siteURL, "/")
	if strings.TrimSpace(dir) == "" || identity == nil || !origin(forumURL) || !origin(siteURL) {
		return nil, errors.New("invalid market configuration")
	}
	st, err := openStore(dir, siteURL)
	if err != nil {
		return nil, err
	}
	return &Server{store: st, forum: newForum(forumURL), site: siteURL, identity: identity}, nil
}

const prefix = "/connect/api/market/"

// Register mounts only the Connect market endpoints. The enclosing server
// owns request rate limiting, public Host validation and browser transport.
func (s *Server) Register(mux *http.ServeMux) {
	for _, name := range []string{"items", "detail", "posts", "mine", "admin", "submit", "decide", "react"} {
		mux.HandleFunc(prefix+name, func(w http.ResponseWriter, r *http.Request) { s.handle(w, r, name) })
	}
}

func respond(w http.ResponseWriter, value any, err error) {
	status := http.StatusOK
	if err != nil {
		switch err {
		case errInvalid:
			status = 400
		case errAuth:
			status = 401
		case errForbidden:
			status = 403
		case errMissing:
			status = 404
		case errConflict:
			status = 409
		case errSensitive:
			status = 422
		case errPost:
			status = 424
		case errVersion:
			status = 400
		case errLimit:
			status = 507
		default:
			status = 503
		}
		value = map[string]string{"error": err.Error()}
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	method := http.MethodGet
	if name == "submit" || name == "decide" || name == "react" {
		method = http.MethodPost
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "method_not_allowed"})
		return
	}
	origins := r.Header.Values("Origin")
	if len(origins) > 1 || len(origins) == 1 && origins[0] != s.site || method == http.MethodPost && (len(origins) != 1 || r.Header.Get("Sec-Fetch-Site") == "cross-site") {
		respond(w, nil, errForbidden)
		return
	}
	if r.URL.EscapedPath() != prefix+name || len(r.URL.RawQuery) > 1600 {
		respond(w, nil, errInvalid)
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !validQuery(name, q) {
		respond(w, nil, errInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	var a actor
	private := name != "detail" && name != "items" || q.Get("scope") != ""
	if private || name == "detail" && r.Header.Get("Authorization") != "" {
		a.id, a.admin, err = s.identity(r)
		if err != nil || !validID(a.id) {
			if private {
				respond(w, nil, errAuth)
				return
			}
			a = actor{}
		}
		if name == "admin" && !a.admin {
			respond(w, nil, errForbidden)
			return
		}
	}
	var out any
	switch name {
	case "items", "mine", "admin":
		out, err = s.list(ctx, a, name, q)
	case "detail":
		out, err = s.detail(ctx, a, q.Get("id"))
	case "posts":
		page, e := strconv.Atoi(q.Get("page"))
		if e != nil {
			err = errInvalid
		} else {
			out, err = s.forum.sources(ctx, a.id, q.Get("username"), page)
		}
	case "submit":
		var c submission
		if !decode(r, &c) {
			err = errInvalid
		} else {
			out, err = s.submit(ctx, a, c)
		}
	case "decide":
		var c decision
		if !decode(r, &c) {
			err = errInvalid
		} else {
			out, err = s.decide(ctx, a, c)
		}
	case "react":
		var c reaction
		if !decode(r, &c) {
			err = errInvalid
		} else {
			out, err = s.react(ctx, a, c)
		}
	}
	respond(w, out, err)
}

func validQuery(name string, q url.Values) bool {
	var allowed []string
	switch name {
	case "items":
		allowed = []string{"after", "q", "kind", "scope"}
	case "admin", "mine":
		allowed = []string{"after", "q", "kind", "status", "id"}
	case "detail":
		allowed = []string{"id"}
	case "posts":
		allowed = []string{"username", "page"}
	}
	for key, values := range q {
		if len(values) != 1 || !slices.Contains(allowed, key) {
			return false
		}
	}
	return true
}

const maxBody = 24 << 10

var keyName = regexp.MustCompile(`^[a-z_]{1,32}$`)

// encoding/json otherwise accepts duplicate fields and case aliases, even
// when DisallowUnknownFields is set. Reject them at every object depth.
func unique(d *json.Decoder, depth int) bool {
	if depth > 5 {
		return false
	}
	tok, err := d.Token()
	if err != nil || tok == nil {
		return false
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return depth != 0
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			k, err := d.Token()
			key, ok := k.(string)
			if err != nil || !ok || !keyName.MatchString(key) || seen[key] {
				return false
			}
			seen[key] = true
		}
		if !unique(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

func decode(r *http.Request, out any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Encoding") != "" {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(raw) > maxBody || !utf8.Valid(raw) || !unique(json.NewDecoder(bytes.NewReader(raw)), 0) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(out) == nil && d.Decode(new(any)) == io.EOF
}
