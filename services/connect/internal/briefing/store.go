package briefing

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const (
	maxAccounts = 256
	maxFileSize = 512 << 10
)

var errStore = errors.New("briefing storage unavailable")

// Next is the earliest permitted read, in Unix seconds. On opt-out the items
// disappear immediately. Only an unexpired retry/daily guard may remain.
type account struct {
	Enabled bool   `json:"enabled"`
	Next    int64  `json:"next"`
	Items   []item `json:"items,omitempty"`
}

type snapshot struct {
	Schema   int                `json:"schema"`
	Accounts map[string]account `json:"accounts"`
}

// The server mutex serializes writes. Published maps and slices are immutable.
type store struct {
	dir, file     string
	root, current os.FileInfo
	accounts      map[string]account
}

func private(info os.FileInfo) bool {
	// Windows installations must supply a private inherited service ACL.
	return runtime.GOOS == "windows" || info.Mode().Perm()&0077 == 0
}

func openStore(base string) (*store, error) {
	base, err := filepath.Abs(base)
	if err != nil || os.MkdirAll(base, 0700) != nil {
		return nil, errStore
	}
	if info, err := os.Lstat(base); err != nil || !info.IsDir() {
		return nil, errStore
	}
	st := &store{dir: filepath.Join(base, "briefing")}
	if os.MkdirAll(st.dir, 0700) != nil {
		return nil, errStore
	}
	st.root, err = os.Lstat(st.dir)
	if err != nil || !st.root.IsDir() || !private(st.root) {
		return nil, errStore
	}
	st.file = filepath.Join(st.dir, "state.json")
	st.current, err = os.Lstat(st.file)
	if errors.Is(err, os.ErrNotExist) {
		if err := st.commit(map[string]account{}); err != nil {
			return nil, err
		}
		return st, nil
	}
	if err != nil || !st.current.Mode().IsRegular() || !private(st.current) || st.current.Size() > maxFileSize {
		return nil, errStore
	}
	f, err := os.Open(st.file)
	if err != nil {
		return nil, errStore
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(opened, st.current) {
		return nil, errStore
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	var data snapshot
	if err != nil || len(raw) > maxFileSize || json.Unmarshal(raw, &data) != nil || data.Schema != 1 || data.Accounts == nil || len(data.Accounts) > maxAccounts {
		return nil, errStore
	}
	// Reject unknown fields, duplicate keys and non-canonical hand-edited
	// state rather than silently normalizing or republishing it.
	canonical, err := json.Marshal(data)
	if err != nil || !bytes.Equal(raw, canonical) {
		return nil, errStore
	}
	today := morning(time.Now())
	for id, a := range data.Accounts {
		if !validSubject(id) || !a.valid(today) {
			return nil, errStore
		}
	}
	st.accounts = data.Accounts
	return st, nil
}

func (a account) valid(today time.Time) bool {
	if a.Next < 0 || a.Next > today.AddDate(0, 0, 1).Unix() || len(a.Items) > historyLimit ||
		(!a.Enabled && (a.Next == 0 || len(a.Items) != 0)) {
		return false
	}
	before := today.Format(time.DateOnly)
	for n, row := range a.Items {
		day, err := time.ParseInLocation(time.DateOnly, row.Date, beijing)
		if err != nil || row.Date >= before || !row.validCounts() {
			return false
		}
		// A published yesterday must block this subject through today's run.
		if n == 0 && a.Next < morning(day).AddDate(0, 0, 2).Unix() {
			return false
		}
		before = row.Date
	}
	return true
}

func (st *store) unchanged() bool {
	dir, err := os.Lstat(st.dir)
	if err != nil || !dir.IsDir() || !private(dir) || !os.SameFile(dir, st.root) {
		return false
	}
	fi, err := os.Lstat(st.file)
	if st.current == nil {
		return errors.Is(err, os.ErrNotExist)
	}
	return err == nil && fi.Mode().IsRegular() && private(fi) && os.SameFile(fi, st.current) &&
		fi.Size() == st.current.Size() && fi.ModTime().Equal(st.current.ModTime())
}

func (st *store) put(id string, a account) error {
	next := maps.Clone(st.accounts)
	if !a.Enabled && a.Next <= time.Now().Unix() {
		delete(next, id)
	} else {
		next[id] = a
	}
	return st.commit(next)
}

func (st *store) prune(now int64) {
	var next map[string]account
	for id, a := range st.accounts {
		if !a.Enabled && a.Next <= now {
			if next == nil {
				next = maps.Clone(st.accounts)
			}
			delete(next, id)
		}
	}
	if next != nil {
		_ = st.commit(next) // retry on the next tick if storage is unavailable
	}
}

func (st *store) commit(next map[string]account) error {
	if len(next) > maxAccounts || !st.unchanged() {
		return errStore
	}
	raw, err := json.Marshal(snapshot{Schema: 1, Accounts: next})
	if err != nil || len(raw) > maxFileSize {
		return errStore
	}
	f, err := os.CreateTemp(st.dir, ".briefing-*")
	if err != nil {
		return errStore
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	written, statErr := f.Stat()
	if closeErr := f.Close(); err != nil || statErr != nil || closeErr != nil {
		return errStore
	}
	fi, err := os.Lstat(f.Name())
	// Verify the temporary path still names the file we actually wrote.
	if err != nil || !fi.Mode().IsRegular() || !private(fi) || !os.SameFile(written, fi) || !st.unchanged() || os.Rename(f.Name(), st.file) != nil {
		return errStore
	}
	st.current, st.accounts = fi, next
	return nil
}
