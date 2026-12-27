package creators

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"strings"
	"testing"

	"github.com/apache/answer/pkg/uid"
)

func TestValidation(t *testing.T) {
	// Demonstrate why an ordinary Answer member key cannot be sent through
	// the generic typed-content FollowController.
	if uid.DeShortID("2") == "2" {
		t.Fatal("recheck native member follow support")
	}
	for _, c := range []Command{
		{Op: "profile", Background: "url(https://wrong)", BadgeMode: "hidden"},
		{Op: "profile", Background: "forest", Signature: strings.Repeat("衡", 161), BadgeMode: "auto"},
		{Op: "profile", Background: "forest", Posts: []string{"2", "2"}, BadgeMode: "auto"},
		{Op: "profile", Background: "forest", BadgeMode: "chosen", Badges: []string{"not/valid"}},
		{Op: "create_column", Name: "text", Posts: []string{"01"}}, {Op: "create_column", Name: "\n"},
		{Op: "edit_column", Name: "hi", Column: "1"}, {Op: "subscribe", Column: "-1"},
		{Op: "rename_folder", Folder: "1", Name: "a\x00b"}, {Op: "follow", Creator: "../../"}, {Op: "move", Folder: "1", Bookmark: "3", From: "1"},
	} {
		if c.Validate() == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
	if !ValidKey("creator_test-0001") || ValidKey("short") || ValidKey(strings.Repeat("a", 97)) {
		t.Fatal("request key")
	}
}

func coverFixture(t *testing.T, width int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, 256)), nil); err != nil {
		t.Fatal(err)
	}
	return append(buf.Bytes(), []byte("untrusted-trailer")...)
}

func TestCoverNormalization(t *testing.T) {
	for _, b := range [][]byte{[]byte("not a jpeg"), coverFixture(t, 512)} {
		if _, err := normalizeCover(b); err != ErrInvalid {
			t.Fatal("bad image accepted")
		}
	}
	photo, err := normalizeCover(coverFixture(t, 1024))
	if err != nil || bytes.Contains(photo, []byte("untrusted-trailer")) {
		t.Fatal("untrusted data retained", err)
	}
	if len(photo) > MaxCover {
		t.Fatal("oversized JPEG")
	}
	if _, err = jpeg.Decode(bytes.NewReader(photo)); err != nil {
		t.Fatal(err)
	}
}

func TestOptionalMilestonesProjection(t *testing.T) {
	empty, e := json.Marshal(Profile{})
	if e != nil || bytes.Contains(empty, []byte(`"milestones"`)) {
		t.Fatal("unavailable achievements must be absent", e)
	}
	with, e := json.Marshal(Profile{Milestones: new(Milestones)})
	if e != nil || !bytes.Contains(with, []byte(`"milestones"`)) {
		t.Fatal("available achievements should be projected", e)
	}
}

func TestFrameKeysAndLegacyFingerprint(t *testing.T) {
	c := Command{Op: "profile", Background: "forest", BadgeMode: "auto", Version: 2}
	raw, err := json.Marshal(c)
	if err != nil || string(raw) != `{"op":"profile","version":2,"background":"forest","badge_mode":"auto"}` {
		t.Fatal("legacy fingerprint input changed")
	}
	for _, key := range []string{"none", "bamboo", "tide", "amber", "orbit"} {
		c.AvatarFrame = &key
		if c.Validate() != nil {
			t.Fatalf("unexpected rejection %s", key)
		}
	}
	for _, key := range []string{"", "Bamboo", "admin", "none ", "url(/other)", "#123456", "frame"} {
		c.AvatarFrame = &key
		if c.Validate() == nil {
			t.Fatalf("invalid frame %s", key)
		}
	}
}
