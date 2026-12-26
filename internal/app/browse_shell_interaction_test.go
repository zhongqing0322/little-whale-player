package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"testing"
)

func TestBrowseCompactTransportAndIndex(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	a.route = browseLanding(browseLocal)
	a.wh.loaded = true
	a.bili.loaded = true
	a.qql.loaded = true
	a.pl.Cue([]netease.Track{{ID: 975, Name: "Silent fixture"}})
	tt := ui.NewTester(a.view, 1180, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	tt.Key(ui.Alt, ui.KeyP)
	tt.Frame()
	if !a.browseShell.dockOpen {
		t.Fatal("missing expanded transport")
	}
	tt.Key(ui.Alt, ui.KeyP)
	tt.Frame()
	if a.browseShell.dockOpen || a.pl.Playing() {
		t.Fatal("collapsing transport must not change playback")
	}
	click("曲库来源：哔哩哔哩")
	search, ok := tt.Find("搜索歌曲")
	if !ok {
		t.Fatal("missing first-level search")
	}
	bili, ok := tt.Find("曲库来源：哔哩哔哩")
	if !ok || search.X > bili.X+bili.W || search.Y >= bili.Y {
		t.Fatal("search must be above sources in the same primary rail")
	}
	original := a.route
	click("搜索歌曲")
	if !a.browseShell.searchOpen || a.route != original || !a.coverBrowseActive() {
		t.Fatal("global search must expand the physical seam without changing route")
	}
	if _, ok := tt.Find("搜索在线平台"); !ok {
		t.Fatal("search input absent")
	}
	if _, ok := tt.Find("曲库来源：哔哩哔哩"); ok {
		t.Fatal("normal rail must be replaced, not duplicated")
	}
	click("关闭搜索")
	if a.browseShell.searchOpen || a.route != original || a.browseShell.folded {
		t.Fatal("closing should restore original expanded navigation")
	}
	click("收起导航")
	click("搜索歌曲")
	if !a.browseShell.searchOpen || !a.browseShell.folded {
		t.Fatal("search must remain reachable in compact rail")
	}
	click("关闭搜索")
	if a.browseShell.searchOpen || !a.browseShell.folded || a.route != original {
		t.Fatal("closing should restore compact rail")
	}
}

func TestBrowseSeamMovesAndReopens(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	a.route = route{page: pageBiliFolder, id: 100}
	a.wh.loaded = true
	a.bili.loaded = true
	a.qql.loaded = true
	a.bili.openID = 100
	a.bili.openName = "Silent collection"
	a.bili.tracks = testLibraryWallTracks(90)
	a.bili.folderTotal = 90
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	p := a.libraryWallPage()
	before := p.layout.seam(addPoint(p.shown, p.pan))
	if before.width <= 0 {
		t.Fatal("initial wall has no open seam", before)
	}
	source := "曲库来源：哔哩哔哩"
	if _, ok := tt.Find(source); !ok {
		t.Fatal("initial seam does not expose source rail")
	}
	tt.Scroll(1320, 430, 2500, 0)
	tt.Frame()
	tt.Frame()
	after := p.layout.seam(addPoint(p.shown, p.pan))
	if after.width > 1 {
		t.Fatal("camera pan did not close offscreen seam", after)
	}
	if _, ok := tt.Find("重新打开导航"); !ok {
		t.Fatal("closed seam missing its edge handle")
	}
	if err := tt.Click("重新打开导航"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	reopened := p.layout.seam(addPoint(p.shown, p.pan))
	if reopened.width < before.width*.86 {
		t.Fatal("edge handle did not restore usable seam", reopened)
	}
	if _, ok := tt.Find(source); !ok {
		t.Fatal("source rail not restored")
	}
	for _, hit := range p.hits {
		r := hit.rect
		at := addPoint(p.shown, p.pan)
		x0, x1 := at.X+r.X, at.X+r.X+r.W
		if x1 > reopened.left+.6 && x0 < reopened.left+reopened.width-.6 {
			t.Fatalf("cover hit overlaps navigation seam: tile %d screen [%f,%f] seam [%f,%f]", hit.index, x0, x1, reopened.left, reopened.left+reopened.width)
		}
	}
	if a.pl.Playing() {
		t.Fatal("moving seam starts playback")
	}
}

func TestBookSearchRestoresOffscreenSeam(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	a.route = route{page: pageBiliFolder, id: 100}
	a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
	a.bili.openID = 100
	a.bili.tracks = testLibraryWallTracks(90)
	a.bili.folderTotal = 90
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	p := a.libraryWallPage()
	tt.Scroll(1320, 430, 2500, 0)
	tt.Frame()
	tt.Frame()
	oldAt := addPoint(p.shown, p.pan)
	oldCol := p.seamCol
	if p.layout.seam(oldAt).width > 1 {
		t.Fatal("fixture seam not closed")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Frame()
	if !a.browseShell.searchOpen || a.browseShell.searchCamera == nil {
		t.Fatal("search should reveal offscreen seam safely")
	}
	if _, ok := tt.Find("搜索在线平台"); !ok {
		t.Fatal("new search input not reachable")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	at := addPoint(p.shown, p.pan)
	if a.browseShell.searchOpen || p.seamCol != oldCol || abs32(at.X-oldAt.X) > 1 || abs32(at.Y-oldAt.Y) > 1 {
		t.Fatalf("search closure lost original camera: was %v/%v now %v/%v", oldAt, oldCol, at, p.seamCol)
	}
	if a.pl.Playing() {
		t.Fatal("opening search started playback")
	}
}
