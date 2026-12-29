package personal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOptionalGamesFailClosedAndDropProviderFields(t *testing.T) {
	var paired atomic.Bool
	answer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !paired.Load() {
			w.WriteHeader(403)
			return
		}
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		if in["subject"] != "101" || in["view"] != "game_identity" {
			t.Error("bad binding lookup")
		}
		w.Write([]byte(`{"data":{"account":"202"}}`))
	}))
	defer answer.Close()
	bridge := NewBridge(answer.URL, strings.Repeat("a", 32))
	if v, err := bridge.Games("", ""); err != nil || len(v) > 0 {
		t.Fatal("enabled by default")
	}
	for _, bad := range []string{"http://example.invalid/read", "https://example.invalid/read", "https://example.invalid/read?q=1"} {
		if _, err := bridge.Games(bad, t.TempDir()); err == nil {
			t.Fatal("enabled without private trust material")
		}
	}
	var calls atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		if in["subject"] != "101" || in["account"] != "202" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Connect-Bridge") != "" {
			t.Error("wrong identity or credential disclosure")
		}
		if in["view"] == "farm" {
			w.Write([]byte(`{"plots":[{"slot":1,"tier":0,"status":"idle"}],"idle":1,"other":"hidden"}`))
			return
		}
		w.Write([]byte(`{"owned_unique":1,"items":[{"code":"FX-00001-00","quantity":1,"owner":"hidden"}],"page":1,"other":"hidden"}`))
	}))
	defer provider.Close()
	tools := bridge.gameTools(provider.Client(), provider.URL)
	if _, err := tools[0].Run(context.Background(), "101", nil); err == nil || calls.Load() != 0 {
		t.Fatal("unpaired read")
	}
	paired.Store(true)
	for _, d := range tools {
		data, err := d.Run(context.Background(), "101", nil)
		raw, _ := json.Marshal(data)
		if err != nil || strings.Contains(string(raw), "hidden") || d.Scope != "games.read" {
			t.Fatal("projection failure")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("provider not called")
	}
	for _, v := range []string{`{}`, `{"plots":[{"slot":1,"status":"invalid"}]}`, `{"plots":[{"slot":1,"status":"idle"}],"ready":1}`} {
		if _, err := gameResult([]byte(v), "farm", 1); err == nil {
			t.Error("invalid progress")
		}
	}
}
