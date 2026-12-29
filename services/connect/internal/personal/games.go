package personal

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

// The optional provider is site-managed, not a client-supplied destination.
// It is independent of the public game gateway. Mutual TLS uses a dedicated
// private CA, not the OS trust store or a shared secret in a request header.
func (b *Bridge) Games(endpoint, certDir string) ([]tool.Definition, error) {
	if endpoint == "" && certDir == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if !b.Enabled() || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path == "" || certDir == "" {
		return nil, ErrUnavailable
	}
	ca, err := os.ReadFile(filepath.Join(certDir, "provider-ca.pem"))
	if err != nil {
		return nil, ErrUnavailable
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, ErrUnavailable
	}
	cert, err := tls.LoadX509KeyPair(filepath.Join(certDir, "client.pem"), filepath.Join(certDir, "client-key.pem"))
	if err != nil {
		return nil, ErrUnavailable
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}, DisableCompression: true, MaxConnsPerHost: 6, MaxResponseHeaderBytes: 16 << 10, IdleConnTimeout: 30 * time.Second}
	client := &http.Client{Timeout: 5 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return b.gameTools(client, endpoint), nil
}

type progress struct {
	Plots []struct {
		Slot   int    `json:"slot"`
		Tier   int    `json:"tier"`
		Status string `json:"status"`
		Ends   int64  `json:"ends_at,omitempty"`
	} `json:"plots"`
	Idle     int `json:"idle"`
	Ready    int `json:"ready"`
	Training int `json:"training"`
}
type collection struct {
	Owned int `json:"owned_unique"`
	Items []struct {
		Code     string `json:"code"`
		Quantity int    `json:"quantity"`
	} `json:"items"`
	Page int  `json:"page"`
	More bool `json:"more"`
}

var publicCode = regexp.MustCompile(`^(FX-[0-9]{5,6}|NO\.[0-9]{2}-[0-9]{2}-[0-9]{2,3})-(0[0-9]|1[0-2])$`)

func gameResult(raw []byte, view string, page int) (any, error) {
	// Discard all extra fields, including internal identities or diagnostics.
	if view == "farm" {
		var p progress
		if json.Unmarshal(raw, &p) != nil || len(p.Plots) == 0 || len(p.Plots) > 64 {
			return nil, ErrUnavailable
		}
		totals := map[string]int{}
		seen := map[int]bool{}
		for _, plot := range p.Plots {
			if plot.Slot < 1 || plot.Slot > 64 || seen[plot.Slot] || plot.Tier < 0 || plot.Tier > 3 || plot.Ends < 0 || plot.Ends > 253402300799 {
				return nil, ErrUnavailable
			}
			switch plot.Status {
			case "idle", "ready", "training":
			default:
				return nil, ErrUnavailable
			}
			seen[plot.Slot] = true
			totals[plot.Status]++
		}
		if totals["idle"] != p.Idle || totals["ready"] != p.Ready || totals["training"] != p.Training {
			return nil, ErrUnavailable
		}
		return p, nil
	}
	var c collection
	if view != "album" || json.Unmarshal(raw, &c) != nil || c.Page != page || c.Items == nil || len(c.Items) > 20 || c.Owned < len(c.Items) {
		return nil, ErrUnavailable
	}
	for _, card := range c.Items {
		if !publicCode.MatchString(card.Code) || card.Quantity < 1 {
			return nil, ErrUnavailable
		}
	}
	return c, nil
}
func (b *Bridge) gameTools(client *http.Client, endpoint string) []tool.Definition {
	var tools []tool.Definition
	for _, v := range []struct{ view, description string }{{"farm", "仅查看本人农场机位和训练进度。时间为 Unix 秒，不执行游戏操作。"}, {"album", "仅查看本人卡牌图鉴的已拥有编号和数量，按页返回。"}} {
		props := tool.Args{}
		if v.view == "album" {
			props["page"] = tool.Args{"type": "integer", "minimum": 1, "maximum": 100}
		}
		tools = append(tools, tool.Definition{Name: "my_" + v.view, Description: v.description, Scope: "games.read", Schema: tool.Args{"type": "object", "properties": props, "additionalProperties": false}, Run: func(ctx context.Context, id string, args tool.Args) (any, error) {
			page := 1
			if n, ok := args["page"].(float64); ok {
				page = int(n)
			}
			var pair struct {
				Account string `json:"account"`
			}
			if !questionID.MatchString(id) || b.read(ctx, id, "game_identity", 1, &pair) != nil || !questionID.MatchString(pair.Account) {
				return nil, ErrUnavailable
			}
			body, _ := json.Marshal(tool.Args{"subject": id, "account": pair.Account, "view": v.view, "page": page})
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
			if err != nil {
				return nil, ErrUnavailable
			}
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err != nil {
				return nil, ErrUnavailable
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return nil, ErrUnavailable
			}
			raw, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
			if err != nil || len(raw) > 65536 {
				return nil, ErrUnavailable
			}
			return gameResult(raw, v.view, page)
		}})
	}
	return tools
}
