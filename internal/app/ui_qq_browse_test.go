package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

// Source switching keeps a shared result type and the keyword in both directions.
func TestQQSearchSharesCategoriesWithNetEase(t *testing.T) {
	oldQQ, oldNetEase := searchQQResults, searchResults
	t.Cleanup(func() { searchQQResults, searchResults = oldQQ, oldNetEase })
	want := make(chan qqmusic.SearchType, 1)
	searchQQResults = func(query string, kind qqmusic.SearchType, _, _ int, _ qqmusic.SearchSource) (qqmusic.SearchResult, error) {
		want <- kind
		return qqmusic.SearchResult{}, nil
	}
	searchResults = func(query string, kind netease.SearchType, _, _ int) (netease.SearchResult, error) {
		return netease.SearchResult{}, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageSearch, query: "牵丝戏", kind: netease.SearchAlbums}
	a.searches[a.route] = &searchData{page: paged{loaded: true}}
	screen := ui.NewTester(a.view, 1160, 820)
	screen.SetPreferences(ui.Preferences{ReduceMotion: true})
	screen.Frame()
	if err := screen.Click("QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	screen.Advance(time.Second)
	select {
	case kind := <-want:
		if kind != qqmusic.SearchAlbums || a.route.query != "牵丝戏" {
			t.Fatalf("switched to %v for %q", kind, a.route.query)
		}
	case <-time.After(time.Second):
		t.Fatal("no QQ search")
	}
	if _, ok := screen.Find("歌单"); !ok {
		t.Fatal("QQ search did not expose playlist search")
	}
	if _, ok := screen.Find("用户"); ok {
		t.Fatal("QQ search showed an unsupported category")
	}
	if err := screen.Click("网易云音乐"); err != nil {
		t.Fatal(err)
	}
	if a.route.kind != netease.SearchAlbums || a.route.query != "牵丝戏" {
		t.Fatalf("return switched the search: %+v", a.route)
	}
}

// Signed-out browsing can open a public QQ playlist without reaching the account login.
func TestQQHomePublicSectionsAndOpenPlaylist(t *testing.T) {
	last := qqName
	qqName = ""
	t.Cleanup(func() { qqName = last })
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageHome}
	a.homeDailyQQ = true
	a.qql.home.charts.lists = []qqmusic.Playlist{{ID: 50, Name: "公开榜单样例"}}
	a.qql.home.featured.lists = []qqmusic.Playlist{{ID: 51, Name: "公开歌单样例", Tracks: []qqmusic.Track{{ID: 27, Name: "公开歌曲样例"}}}}
	screen := ui.NewTester(a.view, 1160, 1020)
	screen.SetPreferences(ui.Preferences{ReduceMotion: true})
	screen.Frame()
	if !screen.HasText("QQ 音乐榜单") || !screen.HasText("热门歌单") {
		t.Fatal("public sections did not show while signed out")
	}
	if err := screen.Click("公开歌单样例"); err != nil {
		t.Fatal(err)
	}
	screen.Advance(time.Second)
	if a.route.page != pageQQPlaylist || !screen.HasText("公开歌曲样例") {
		t.Fatal("public QQ playlist did not open")
	}
}
