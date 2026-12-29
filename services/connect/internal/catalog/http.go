package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	answerAPI = "/answer/api/v1"
	intelAPI  = "/v1/public"
	maxBody   = 2 << 20
)

func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		raw != u.Scheme+"://"+u.Host || strings.ContainsAny(u.Host, "\\%<>\"'") || strings.HasSuffix(u.Host, ":") {
		return ""
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return ""
		}
	}
	return raw
}

func newClient() *http.Client {
	// No environment proxy, browser cookie jar, default transport hooks or
	// implicit decompression. Reject redirects even within a trusted origin.
	return &http.Client{
		Transport: &http.Transport{
			DialContext:        (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			DisableCompression: true, TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 3 * time.Second,
			MaxResponseHeaderBytes: 32 << 10, MaxConnsPerHost: 12, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second,
		},
		Timeout:       4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (c *catalog) get(ctx context.Context, base, path string, q url.Values) (row, error) {
	if base == "" {
		return nil, errRead
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return nil, errRead
	}
	req.URL.RawQuery = q.Encode()
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "zh-CN")
	req.Header.Set("Accept-Encoding", "identity")
	// Identify only this read to the patched Answer controller. This normal
	// client identifier grants no access and never suffices on a proxied read.
	if base == c.forum && path == answerAPI+"/question/info" {
		req.Header.Set("User-Agent", "METAR-Connect/1.0")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, readError(ctx)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errRead
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || resp.ContentLength > maxBody ||
		(resp.Header.Get("Content-Encoding") != "" && resp.Header.Get("Content-Encoding") != "identity") {
		return nil, errData
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, readError(ctx)
	}
	if len(b) > maxBody || !utf8.Valid(b) {
		return nil, errData
	}
	root, err := decode(b)
	if err != nil || !root.visible() || root["error"] != nil {
		return nil, errData
	}
	return root, nil
}

// Do not return a URL, response body, decoder or transport error to the model.
func readError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errRead
}

func (c *catalog) answer(ctx context.Context, path string, q url.Values) (row, error) {
	root, err := c.get(ctx, c.forum, answerAPI+path, q)
	if err != nil {
		return nil, err
	}
	// Native Answer uses code=200; public METAR plugins only wrap in data.
	if code, ok := root["code"]; !root.publicOnly() || (ok && code != json.Number("200")) {
		return nil, errData
	}
	result, ok := root["data"].(row)
	if !ok || result["error"] != nil || !result.visible() {
		return nil, errData
	}
	return result, nil
}

// Use exact wire keys, preserve integer precision, and reject ambiguous objects
// (including escaped duplicates) rather than accepting last-key-wins visibility.
func decode(b []byte) (row, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	remaining := 65000
	var value func(int) (any, error)
	value = func(depth int) (any, error) {
		remaining--
		if depth > 20 || remaining < 0 {
			return nil, errData
		}
		t, err := dec.Token()
		if err != nil {
			return nil, errData
		}
		switch t {
		case json.Delim('{'):
			obj := row{}
			for dec.More() {
				key, err := dec.Token()
				name, ok := key.(string)
				if !ok || err != nil {
					return nil, errData
				}
				if _, exists := obj[name]; exists {
					return nil, errData
				}
				obj[name], err = value(depth + 1)
				if err != nil {
					return nil, err
				}
			}
			if close, err := dec.Token(); err != nil || close != json.Delim('}') {
				return nil, errData
			}
			return obj, nil
		case json.Delim('['):
			arr := []any{}
			for dec.More() {
				v, err := value(depth + 1)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			if close, err := dec.Token(); err != nil || close != json.Delim(']') {
				return nil, errData
			}
			return arr, nil
		default:
			return t, nil
		}
	}
	v, err := value(0)
	root, ok := v.(row)
	if err != nil || !ok {
		return nil, errData
	}
	if _, err = dec.Token(); err != io.EOF {
		return nil, errData
	}
	return root, nil
}
