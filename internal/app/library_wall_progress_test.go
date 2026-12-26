package app

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
)

// Exercise the actual native poster entry and provider publication function,
// not an independent mock toast. Only synthetic metadata and original art.
func TestBiliPosterBackgroundPagesDontCoverWall(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.BrowseWall = true
	a.wh.loaded, a.lib.loaded, a.bili.loaded, a.qql.loaded = true, true, true, true
	a.bili.profile = bilibili.Profile{LoggedIn: true}
	info := bilibili.Folder{ID: 27, Name: "Offline progressive fixture", Count: 1399}
	a.route = route{page: pageBiliFolder, id: info.ID}
	a.bili.folders = []bilibili.Folder{info}
	a.bili.openID, a.bili.openName, a.bili.folderTotal = info.ID, info.Name, info.Count
	a.bili.tracksLoading = true
	tracks := testLibraryWallTracks(info.Count)
	for i := range 8 {
		url := fmt.Sprintf("silent-progress-art-%d", i)
		a.art.art[url] = &artwork{bmp: fixtureWallArt(i), tint: libraryWallTones[i]}
	}
	for i := range tracks {
		tracks[i].Album.PicURL = fmt.Sprintf("silent-progress-art-%d", i%8)
	}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	has := func(label string) bool { _, ok := tt.Find(label); return ok }
	const status = "\u66f2\u5e93\u63d0\u793a"
	frame()
	if !has(status) || !has("\u6b63\u5728\u8bfb\u53d6\u66f2\u5e93\u2026") {
		t.Fatal("first load must still have truthful loading feedback")
	}

	for _, n := range []int{274, 809, 1399} {
		a.applyBiliFolderSnapshot(a.bili.accountVersion, a.bili.request, info.ID, biliFolderSnapshot{
			info: info, tracks: tracks[:n], complete: n == len(tracks), savedAt: time.Now(),
		})
		frame()
		p := a.libraryWallPage()
		d := a.libraryWallData(p)
		if d.len() != n || d.total != info.Count || d.loading != (n < info.Count) || len(p.hits) == 0 {
			t.Fatalf("partial data did not reach the actual cover wall: len %d, loading %v, hits %d", d.len(), d.loading, len(p.hits))
		}
		if has(status) || has(fmt.Sprintf("\u6b63\u5728\u8865\u9f50\u6b4c\u66f2 \u00b7 \u5df2\u8bfb\u53d6 %d / %d", n, info.Count)) {
			t.Fatalf("background progress covers existing posters at %d", n)
		}
		if n == 274 {
			// An actual failure with useful content retains the retry card.
			a.bili.trackErr = "Offline retry fixture"
			frame()
			if !has(status) || !has(a.bili.trackErr) || !has("\u91cd\u8bd5") {
				t.Fatal("background progress suppression also hid a real error")
			}
			a.bili.trackErr = ""
			p.query = "No matching synthetic songs"
			frame()
			if p.visibleCount(a.libraryWallData(p)) != 0 || !has("\u6b63\u5728\u8bfb\u53d6\u66f4\u591a\u6b4c\u66f2\uff0c\u5df2\u52a0\u8f7d\u5185\u5bb9\u6682\u672a\u5339\u914d") {
				t.Fatal("zero-match while loading needs genuine feedback")
			}
			p.query = ""
			frame()
			if has(status) || len(p.hits) == 0 {
				t.Fatal("clearing filter did not restore uncovered wall")
			}
		}
	}
	if a.bili.tracksLoading || !a.bili.folderCache[info.ID].complete || a.bili.progress.received != info.Count || !a.bili.tracksLoaded || a.pl.Playing() {
		t.Fatal("provider publication or paused player changed")
	}
}

func TestPosterManualPaginationRemainsActionable(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	a.route = route{page: pageSearch}
	p := &libraryWallPageState{zoom: 1, selected: -1}
	clicks := 0
	d := libraryWallData{tracks: testLibraryWallTracks(8), total: 80, loading: true, more: func() { clicks++ }}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		p.sync(d)
		a.libraryWallStatus(c, p, d, 1100, 780, libraryWallSeam{}, 0)
	}, 1100, 780)
	tt.Frame()
	if _, ok := tt.Find("\u66f2\u5e93\u63d0\u793a"); ok {
		t.Fatal("pending pagination raises an unnecessary card")
	}
	d.loading = false
	tt.Frame()
	if err := tt.Click("\u52a0\u8f7d\u66f4\u591a"); err != nil || clicks != 1 {
		t.Fatalf("idle manual pagination no longer works: %v count %d", err, clicks)
	}
}
