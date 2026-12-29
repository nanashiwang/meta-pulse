package briefing

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestStoreRejectsInvalidConfigurationAndState(t *testing.T) {
	dir := t.TempDir()
	if _, err := New(" ", identity, goodReport); err == nil {
		t.Fatal("accepted empty directory")
	}
	if _, err := New(dir, nil, goodReport); err == nil {
		t.Fatal("accepted missing identity")
	}
	if _, err := New(dir, identity, nil); err == nil {
		t.Fatal("accepted missing report reader")
	}
	s, _ := setup(t, dir, goodReport)
	file := s.store.file
	if _, err := New(file, identity, goodReport); err == nil {
		t.Fatal("accepted file as a data directory")
	}
	today := morning(time.Now())
	row := item{Date: today.AddDate(0, 0, -1).Format(time.DateOnly)}
	next := today.AddDate(0, 0, 1).Unix()
	with := func(a account) string {
		return string(encode(snapshot{1, map[string]account{"1001": a}}))
	}
	for _, raw := range []string{
		`{`, `{"schema":2,"accounts":{}}`, `{"schema":1,"accounts":null}`,
		`{"schema":1,"accounts":{},"secret":"sensitive"}`,
		`{"schema":1,"accounts":{},"accounts":{}}`,
		`{"schema":1,"accounts":{"01":{"enabled":true,"next":0}}}`,
		with(account{Next: next, Items: []item{row}}),
		with(account{Enabled: true, Next: next + 1}),
		with(account{Enabled: true, Items: []item{row}}),
		with(account{Enabled: true, Next: next, Items: []item{row, row}}),
		with(account{Enabled: true, Next: next, Items: []item{{Date: "not-a-date"}}}),
		with(account{Enabled: true, Next: next, Items: []item{{Date: row.Date, Posts: -1}}}),
		strings.Repeat("x", maxFileSize+1),
	} {
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir, identity, goodReport); err == nil {
			t.Fatalf("loaded invalid state: %.100s", raw)
		}
		if got, err := os.ReadFile(file); err != nil || string(got) != raw {
			t.Fatal("invalid state was silently reset or overwritten")
		}
	}
}

func TestSnapshotLimitsAndAtomicPublish(t *testing.T) {
	dir := t.TempDir()
	s, mux := setup(t, dir, goodReport)
	first := s.store.current
	next := maps.Clone(s.store.accounts)
	for i := 1; i <= maxAccounts; i++ {
		next[strconv.Itoa(i)] = account{Enabled: true}
	}
	if err := s.store.commit(next); err != nil {
		t.Fatal(err)
	}
	if os.SameFile(first, s.store.current) {
		t.Fatal("overwrote the previous file in place")
	}
	before := state(t, dir)
	serve(t, mux, request("POST", "A", on), 503)
	if state(t, dir) != before || settings(t, mux, "A", "").Enabled {
		t.Fatal("failed update changed memory or disk")
	}
	entries, err := os.ReadDir(s.store.dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatal("unexpected state or temporary files")
	}
	if runtime.GOOS != "windows" {
		if s.store.current.Mode().Perm()&0077 != 0 || s.store.root.Mode().Perm()&0077 != 0 {
			t.Fatal("store is not private")
		}
		if err := os.Chmod(s.store.file, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir, identity, goodReport); err == nil {
			t.Fatal("opened a public state file")
		}
	}
}

func TestReplacedStateCannotReceiveLateWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "briefing", "state.json")
		const replacement = `{"schema":1,"accounts":{}}`
		calls := 0
		s, mux := setup(t, dir, func(ctx context.Context, id string) (json.RawMessage, error) {
			calls++
			if err := os.WriteFile(file, []byte(replacement), 0600); err != nil {
				t.Error(err)
			}
			return goodReport(ctx, id)
		})
		settings(t, mux, "A", on)
		defer start(s)()
		advance(2 * retryDelay)
		if calls != 1 || len(s.store.accounts["1001"].Items) != 0 || state(t, dir) != replacement {
			t.Fatal("overwrote replaced state, published a failed write or kept reading")
		}
		serve(t, mux, request("GET", "A", ""), 503)
		serve(t, mux, request("POST", "A", off), 503)
	})
}

func TestRefuseLinkedState(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "briefing")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(dir, "other.json")
	if err := os.WriteFile(real, []byte(`{"schema":1,"accounts":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(root, "state.json")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := New(dir, identity, goodReport); err == nil {
		t.Fatal("opened linked state")
	}
}
