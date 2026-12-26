package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

func newWallNavFixture(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = loadStartupSettingsFrom(filepath.Join(t.TempDir(), "settings.json"))
	a.settings.BrowseWall = true
	a.settings.ModeOnboardPending = false
	a.settings.save()
	a.route = browseLanding(browseLocal)
	a.bili.loaded, a.qql.loaded, a.wh.loaded, a.lib.loaded, a.dl.loaded = true, true, true, true, true
	a.lib.tracks = []netease.Track{{ID: 110, Name: "Sodium Sunrise"}, {ID: 120, Name: "fixture", Album: netease.Album{Name: "Sodium Night"}}, {ID: 130, Name: "Unrelated"}}
	tt := ui.NewTester(a.view, 1120, 740)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	return a, tt
}

func TestWallBookNativeDetailsKeepChrome(t *testing.T) {
	a, tt := newWallNavFixture(t)
	// A real loaded library owns a Stats object, even before any
	// listening history. Use an empty synthetic profile in this fixture.
	a.wh.stats = whale.LoadStats(t.TempDir())
	initial := a.route
	old := a.libraryWallPage()
	old.zoom = 1.25
	// Commit the directly injected zoom before looking up a button in
	// the painted navigation. A real zoom gesture paints the displaced
	// seam first; a stale AX rectangle belonged to the previous zoom.
	tt.Frame()
	for _, label := range []string{"统计", "下载歌曲"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if _, ok := tt.Find("返回选歌"); !ok {
			stat, found := tt.Find(label)
			t.Fatalf("%s did not expose a usable detail leaf: route=%+v, button=%+v found=%v seam=%.2f width=%.2f",label, a.route, stat, found, a.browseShell.seamX, a.browseShell.seamW)
		}
		if _, ok := tt.Find("曲库来源：哔哩哔哩"); !ok || !a.coverBrowseActive() {
			t.Fatalf("%s removed wall chrome", label)
		}
		if _, ok := tt.Find("返回封面墙"); ok {
			t.Fatalf("%s accidentally mounted classic sidebar", label)
		}
		if err := tt.Click("返回选歌"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.route != initial || a.libraryWallPage() != old || old.zoom != 1.25 {
			t.Fatalf("%s destroyed original route/camera", label)
		}
	}
	if !loadStartupSettingsFrom(a.settings.path).BrowseWall || a.pl.Playing() {
		t.Fatal("navigation changed persisted mode or player")
	}
}

func TestWallGlobalSongSearchKeyboardAndRestoration(t *testing.T) {
	a, tt := newWallNavFixture(t)
	a.route = route{page: pageBiliFolder, id: 100}
	a.bili.openID = 100
	a.bili.tracks = testLibraryWallTracks(90)
	a.bili.folderTotal = 90
	a.bili.openName = "Offline collection"
	a.bili.loaded = true
	tt.Frame()
	original := a.route
	origin := a.libraryWallPage()
	origin.zoom = 1.23
	const q = "Synthetic offline metadata"
	n := route{page: pageSearch, query: q, kind: netease.SearchSongs}
	a.settings.SearchSource = "netease"
	one := []netease.Track{{ID: 712, Name: q}}
	a.searches[n] = &searchData{res: netease.SearchResult{Songs: one, Total: 1}, page: paged{loaded: true}}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !a.browseShell.searchOpen || a.route != original || a.wallUsesDetail() {
		t.Fatal("Ctrl+F should expand search in-place while retaining original wall")
	}
	if _, ok := tt.Find("搜索在线平台"); !ok {
		t.Fatal("in-seam search field absent")
	}
	if len(origin.hits) == 0 {
		t.Fatal("wall art no longer visible")
	}
	for _, hit := range origin.hits {
		at := addPoint(origin.shown, origin.pan)
		x0, x1 := at.X+hit.rect.X, at.X+hit.rect.X+hit.rect.W
		if x1 > a.browseShell.seamX+.6 && x0 < a.browseShell.seamX+a.browseShell.seamW-.6 {
			t.Fatal("search pane overlaid wall hit target")
		}
	}
	if _, ok := tt.Find("搜索来源：本地曲库"); ok {
		t.Fatal("obsolete per-provider selector still present")
	}
	tt.Type("Discard this draft");tt.Frame()
	if err:=tt.Click("清除搜索关键词");err!=nil{t.Fatal(err)}
	tt.Frame()
	if a.browseShell.searchQuery!=""||a.route!=original {t.Fatal("clearing draft should not submit or change wall")}
	tt.Type(q)
	tt.Frame()
	if err := tt.Click("提交歌曲搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.coverBrowseActive() || a.route != n || !a.wallUsesDetail() {
		t.Fatalf("wrong result route %#v", a.route)
	}
	if _, ok := tt.Find("音乐来源"); !ok {
		t.Fatal("native three-provider search result filters missing")
	}
	if _, ok := tt.Find("曲库来源：本地曲库"); !ok {
		t.Fatal("no book spine on result page")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route != original || a.libraryWallPage() != origin || origin.zoom != 1.23 || a.pl.Playing() {
		t.Fatal("result/back lost wall provider/camera or started playback")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if err := tt.Click("关闭搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.browseShell.searchOpen || a.route != original {
		t.Fatal("empty search landing did not return correctly")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	if a.browseShell.searchOpen || !origin.filterOpen {
		t.Fatal("page filter and global search conflated")
	}
}

func TestWallSongSearchOnlineUsesExistingResultRoutes(t *testing.T) {
	a, tt := newWallNavFixture(t)
	const q = "Three offline results"
	n := route{page: pageSearch, query: q, kind: netease.SearchSongs}
	qq := route{page: pageQQ, query: q, kind: netease.SearchSongs}
	bili := route{page: pageBilibili, query: q, kind: netease.SearchSongs}
	a.searches[n] = &searchData{res: netease.SearchResult{Songs: []netease.Track{{ID: 712, Name: "NetEase result"}}, Total: 1}, page: paged{loaded: true}}
	a.qql.searchRoute, a.qql.result, a.qql.searchLoaded = qq, []netease.Track{{ID: 713, Name: "QQ result"}}, true
	a.bili.searchQuery, a.bili.search, a.bili.searchLoaded = q, []netease.Track{{ID: 714, Name: "Bilibili result"}}, true
	a.settings.SearchSource = "netease"
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type(q)
	tt.Frame()
	if err := tt.Click("提交歌曲搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, case_ := range []struct {
		r             route
		button, label string
	}{{n, "", "NetEase result"}, {qq, "QQ 音乐", "QQ result"}, {bili, "bilibili", "Bilibili result"}, {n, "网易云音乐", "NetEase result"}} {
		if case_.button != "" {
			if err := tt.Click(case_.button); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
		}
		if a.route != case_.r || !a.coverBrowseActive() || !a.wallUsesDetail() || a.pl.Playing() {
			t.Fatalf("switch %s failed: route %#v", case_.button, a.route)
		}
		if _, ok := tt.Find("音乐来源"); !ok {
			t.Fatal("missing native provider selector")
		}
		if len(a.shownTracks) != 1 || a.shownTracks[0].Name != case_.label {
			t.Fatalf("wrong provider result %s: %v", case_.button, a.shownTracks)
		}
	}
	if a.query != q {
		t.Fatal("provider switches altered the unified query")
	}
	if err := tt.Click("曲库来源：哔哩哔哩"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != browseLanding(browseBilibili) || a.wallSearchRouteActive() || !a.coverBrowseActive() {
		t.Fatal("provider button did not exit first-level search")
	}
}

func TestWallPresentationOnlyChangesExplicitly(t *testing.T) {
	a, tt := newWallNavFixture(t)
	for _, r := range []route{{page: pageWhaleLibrary}, {page: pageWhaleStats}, {page: pageDownloads}, {page: pageDaily}, {page: pageDaily, text: dailyQQSource}, {page: pageFM}, {page: pageCloud}, {page: pageSearch, query: "offline", kind: netease.SearchAlbums}, {page: pageBiliFolder, id: 41}, {page: pageQQPlaylist, id: 9}} {
		a.route = r
		if !a.coverBrowseActive() || a.wallUsesDetail() != (a.wallSearchRouteActive() || !a.libraryWallSupports(r)) {
			t.Fatalf("bad mode ownership %+v", r)
		}
	}
	a.route = browseLanding(browseLocal)
	a.batch.on = true
	if !a.coverBrowseActive() || !a.wallUsesDetail() {
		t.Fatal("batch edit switched shell")
	}
	a.batch.on = false
	a.nowPlaying = true
	a.back()
	tt.Frame()
	if !a.coverBrowseActive() || a.nowPlaying || a.pl.Playing() {
		t.Fatal("leaving player lost wall")
	}
	a.chooseBrowseMode(false)
	if a.coverBrowseActive() || loadStartupSettingsFrom(a.settings.path).BrowseWall {
		t.Fatal("explicit mode switch was not honored")
	}
}
