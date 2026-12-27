package spotlight

import (
	"testing"

	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/marketplace"
)

func TestSpotlightSelection(t *testing.T) {
	for _, cmd := range []Command{{IDs: []string{}}, {IDs: []string{"18446744073709551615", "3", "7"}, Version: 4}} {
		if !cmd.Valid() {
			t.Fatal(cmd)
		}
	}
	for _, cmd := range []Command{{}, {IDs: []string{"0"}}, {IDs: []string{"1", "1"}}, {IDs: []string{"01"}}, {IDs: []string{"-9"}}, {IDs: []string{"1", "2", "3", "4"}}, {IDs: []string{"18446744073709551616"}}, {IDs: []string{}, Version: -1}, {IDs: []string{}, Version: 1 << 53}} {
		if cmd.Valid() {
			t.Fatal(cmd)
		}
	}
}
func TestSpotlightGameEligibility(t *testing.T) {
	e := marketplace.Entry{Kind: "project", DisplayMode: "play", DemoURL: marketplace.TokenFarmURL, CoverURL: "/uploads/post/5VW7QZSN5z7.jpg"}
	if v, ok := game("1", "Farm", e); !ok || v.Art != "farm" || v.Cover != "" {
		t.Fatal("legacy farm")
	}
	e.DemoURL = "https://duobao.xiaolihh.top/"
	e.CoverURL = "/uploads/post/5X5TF8eXJew.jpg"
	if v, ok := game("2", "Treasure", e); !ok || v.Art != "treasure" || v.Cover != "" {
		t.Fatal("legacy treasure")
	}
	e.CoverURL = "/uploads/post/New9.jpg"
	if v, ok := game("2", "Treasure", e); !ok || v.Cover != e.CoverURL {
		t.Fatal("new cover ignored")
	}
	e.WorkType = "tool"
	if _, ok := game("1", "Tool", e); ok {
		t.Fatal("explicit type lost")
	}
	e.WorkType = "game"
	e.DisplayMode = ""
	e.DemoURL = "https://games.example.org/play"
	e.CoverURL = "https://elsewhere.example.org/a.png"
	if v, ok := game("2", "Game", e); !ok || v.Cover != "" {
		t.Fatal("intro game / external cover")
	}
	for _, raw := range []string{"", marketplace.TokenFarmURL, "http://games.example.org/", "https://127.0.0.1/", "javascript:alert(1)"} {
		e.DemoURL = raw
		if _, ok := game("2", "Game", e); ok {
			t.Fatal("invalid destination")
		}
	}
	e.DemoURL = "https://games.example.org/"
	e.Kind = "idea"
	if _, ok := game("1", "Idea", e); ok {
		t.Fatal("idea shown")
	}
}
