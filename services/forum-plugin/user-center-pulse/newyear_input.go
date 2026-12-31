package pulse_user_center

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/events"
)

// The private producer supplies final amounts. The publishing administrator and
// the expected digest are configured independently of the file.
const (
	newYearInputEnv  = "FORUM_NEWYEAR_2027_INPUT"
	newYearActorEnv  = "FORUM_NEWYEAR_2027_ACTOR"
	newYearDigestEnv = "FORUM_NEWYEAR_2027_SHA256"
	newYearMaxInput  = 4 << 20
	newYearCount     = 574
)

type newYearSnapshot struct {
	Version int            `json:"version"`
	AsOf    int64          `json:"as_of"`
	Count   int            `json:"count"`
	Users   []newYearInput `json:"users"`
}

type newYearInput struct {
	User         string `json:"user_id"`
	External     string `json:"external_id"`
	Usage        int64  `json:"usage_cents"`
	Contribution int64  `json:"contribution_cents"`
	Admin        int64  `json:"admin_cents"`
	Total        int64  `json:"total_cents"`
}

func newYearInputPath() string {
	path := os.Getenv(newYearInputEnv)
	digest := os.Getenv(newYearDigestEnv)
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Dir(path) == path ||
		!canonicalCommunityID(os.Getenv(newYearActorEnv)) || len(digest) != 2*sha256.Size {
		return ""
	}
	for _, c := range digest {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return ""
		}
	}
	return path
}

func readNewYearInput(path string) ([]byte, error) {
	if path == "" || path != newYearInputPath() {
		return nil, events.ErrInvalid
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	// The parent directory is a private, read-only mount. Never follow a
	// published symlink, read a stream or accept a world-readable roster.
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > newYearMaxInput {
		return nil, events.ErrInvalid
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, events.ErrInvalid
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) || !privateNewYearFile(f, actual) {
		return nil, events.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, newYearMaxInput+1))
	after, statErr := f.Stat()
	if err != nil || statErr != nil || int64(len(data)) != info.Size() || after.Size() != info.Size() ||
		!after.ModTime().Equal(info.ModTime()) || !privateNewYearFile(f, after) {
		return nil, events.ErrInvalid
	}
	// Hash the exact bytes, including any whitespace, before parsing them.
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != os.Getenv(newYearDigestEnv) {
		return nil, events.ErrInvalid
	}
	return data, nil
}

func parseNewYear(data []byte, now time.Time) ([]events.NewYearRecipient, error) {
	if len(data) > newYearMaxInput || now.Before(events.NewYearFreezeAt()) || !now.Before(events.NewYearOpenAt()) {
		return nil, events.ErrInvalid
	}
	var s newYearSnapshot
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&s) != nil || s.Version != 2 || s.Count != newYearCount || len(s.Users) != s.Count ||
		s.AsOf < events.NewYearFreezeAt().Unix() || s.AsOf > now.Unix() {
		return nil, events.ErrInvalid
	}
	// Require the producer's canonical keys, including explicit zero amounts.
	// A normal Go struct decode alone would silently accept aliases and duplicates.
	canonical, err := json.Marshal(s)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, data) != nil || !bytes.Equal(compact.Bytes(), canonical) {
		return nil, events.ErrInvalid
	}

	// Counts, not weights. No redistribution is permitted even if totals agree.
	remaining := map[int64]int{
		58: 261, 117: 58, 147: 62, 205: 77, 293: 41,
		409: 26, 584: 31, 936: 7, 2770: 4, 11688: 5,
	}
	users, externals := make(map[string]bool, s.Count), make(map[string]bool, s.Count)
	rows := make([]events.NewYearRecipient, 0, s.Count)
	var usage, contribution, admin, total int64
	for _, u := range s.Users {
		if !canonicalCommunityID(u.User) || !canonicalCommunityID(u.External) || users[u.User] || externals[u.External] {
			return nil, events.ErrInvalid
		}
		users[u.User], externals[u.External] = true, true
		if u.Admin != 0 {
			if u.Admin != events.NewYearAdminCents || u.Usage != 0 || u.Contribution != 0 {
				return nil, events.ErrInvalid
			}
		} else {
			if remaining[u.Usage] <= 0 || (u.Contribution != 0 && u.Contribution != events.NewYearContributionCents) {
				return nil, events.ErrInvalid
			}
			remaining[u.Usage]--
		}
		// All components are bounded before addition. Never repair a mismatch.
		if u.Total != u.Usage+u.Contribution+u.Admin {
			return nil, events.ErrInvalid
		}
		usage += u.Usage
		contribution += u.Contribution
		admin += u.Admin
		total += u.Total
		rows = append(rows, events.NewYearRecipient{
			NewYearAllocation: events.NewYearAllocation{
				UserID: u.User, UsageCents: u.Usage, ContributionCents: u.Contribution, TotalCents: u.Total,
			},
			ExternalID: u.External, AdminCents: u.Admin,
		})
	}
	for _, n := range remaining {
		if n != 0 {
			return nil, events.ErrInvalid
		}
	}
	if usage != events.NewYearUsageCap || contribution != events.NewYearContributionCap ||
		admin != events.NewYearAdminCap || total != events.NewYearTotalCap {
		return nil, events.ErrInvalid
	}
	return rows, nil
}
