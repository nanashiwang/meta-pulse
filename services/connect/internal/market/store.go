package market

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

const maxBytes = 8 << 20

var errUnchanged = errors.New("no change")

type database struct {
	Schema int                `json:"schema"`
	Site   string             `json:"site"`
	Items  map[string]*record `json:"items"` // canonical question ID is the only listing key
}

type store struct {
	mu            sync.Mutex
	db            database
	dir, file     string
	root, current os.FileInfo
}

func private(info os.FileInfo) bool {
	// On Windows the service account must inherit a private ACL from dir.
	return runtime.GOOS == "windows" || info.Mode().Perm()&0077 == 0
}

func openStore(base, site string) (*store, error) {
	base, err := filepath.Abs(base)
	if err != nil || os.MkdirAll(base, 0700) != nil {
		return nil, errStore
	}
	if fi, err := os.Lstat(base); err != nil || !fi.IsDir() {
		return nil, errStore
	}
	st := &store{dir: filepath.Join(base, "market"), db: database{Schema: 1, Site: site, Items: map[string]*record{}}}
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
		if err = st.commit(st.db); err != nil {
			return nil, err
		}
		return st, nil
	}
	if err != nil || !st.current.Mode().IsRegular() || !private(st.current) || st.current.Size() > maxBytes {
		return nil, errStore
	}
	f, err := os.Open(st.file)
	if err != nil {
		return nil, errStore
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(opened, st.current) {
		return nil, errStore
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	var db database
	if err != nil || len(raw) > maxBytes || json.Unmarshal(raw, &db) != nil || db.Schema != 1 || db.Site != site || db.Items == nil || len(db.Items) > maxItems {
		return nil, errStore
	}
	// Only our own canonical JSON is accepted, including on restart. This also
	// rejects duplicate, aliased or unknown fields and invalid UTF-8.
	canonical, err := json.Marshal(db)
	if err != nil || !bytes.Equal(bytes.TrimSpace(raw), canonical) {
		return nil, errStore
	}
	count := map[string]int{}
	for id, r := range db.Items {
		if !validID(id) || !r.valid() {
			return nil, errStore
		}
		count[r.Owner]++
		if count[r.Owner] > maxByOwner {
			return nil, errStore
		}
	}
	st.db = db
	return st, nil
}

func (st *store) unchanged() bool {
	dir, err := os.Lstat(st.dir)
	if err != nil || !dir.IsDir() || !private(dir) || !os.SameFile(st.root, dir) {
		return false
	}
	info, err := os.Lstat(st.file)
	if st.current == nil {
		return errors.Is(err, os.ErrNotExist)
	}
	return err == nil && info.Mode().IsRegular() && private(info) && os.SameFile(st.current, info) && info.Size() == st.current.Size() && info.ModTime().Equal(st.current.ModTime())
}

// All fallible preparation is before the rename. No failed write publishes
// any part of the new snapshot or truncates the previous file.
func (st *store) commit(next database) error {
	data, err := json.Marshal(next)
	if err != nil {
		return errStore
	}
	if len(data) > maxBytes {
		return errLimit
	}
	if !st.unchanged() {
		return errStore
	}
	f, err := os.CreateTemp(st.dir, ".market-*")
	if err != nil {
		return errStore
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	written, statErr := f.Stat()
	if closeErr := f.Close(); err != nil || closeErr != nil || statErr != nil {
		return errStore
	}
	info, err := os.Lstat(f.Name())
	// Publish only if the temporary name still points at the file we synced.
	if err != nil || !info.Mode().IsRegular() || !private(info) || !os.SameFile(written, info) || !st.unchanged() || os.Rename(f.Name(), st.file) != nil {
		return errStore
	}
	st.current = info
	st.db = next
	return nil
}

// Snapshots are immutable. Forum I/O is always outside the lock. update runs
// against the latest record and rechecks ownership/revision before publishing.
func (st *store) snapshot() map[string]*record {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.db.Items
}

func (st *store) update(id string, change func(*record) error) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	var r record
	existing := st.db.Items[id]
	if existing != nil {
		r = *existing
		r.Marks = maps.Clone(existing.Marks)
	}
	if err := change(&r); err != nil {
		if err == errUnchanged {
			return nil
		}
		return err
	}
	if r.Revision > maxRevision || len(r.Marks) > maxActors {
		return errLimit
	}
	if existing == nil {
		if len(st.db.Items) >= maxItems {
			return errLimit
		}
		count := 0
		for _, v := range st.db.Items {
			if v.Owner == r.Owner {
				count++
			}
		}
		if count >= maxByOwner {
			return errLimit
		}
	}
	if !r.valid() {
		return errInvalid
	}
	next := st.db
	next.Items = maps.Clone(st.db.Items)
	next.Items[id] = &r
	return st.commit(next)
}
