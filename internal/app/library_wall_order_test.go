package app

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

func TestPosterOrderIsCanonicalOccurrence(t *testing.T) {
	a := newTestApp()
	d := libraryWallData{tracks: testLibraryWallTracks(1399), total: 1399}
	d.tracks[1] = d.tracks[0] // same recording, separate playlist entries
	d.tracks[9].Duration = 0
	for _, i := range []int{0, 1, 9, 172, 998, 999, 1398} {
		if got, want := a.libraryWallItem(d, i).badge, fmt.Sprintf("%03d", i+1); got != want {
			t.Fatalf("canonical entry %d: got %q want %q", i, got, want)
		}
		// Growing a partial prefix must not reinterpret any existing rank.
		partial := d
		partial.tracks = d.tracks[:i+1]
		if a.libraryWallItem(partial, i).badge != a.libraryWallItem(d, i).badge {
			t.Fatal("pagination changed the badge")
		}
	}
	a.pl.Cue([]netease.Track{d.tracks[0]})
	if item := a.libraryWallItem(d, 0); !item.current || item.badge != "001" {
		t.Fatal("current highlighting must not replace the rank", item)
	}
	coll := libraryWallData{collections: true, cards: []libraryWallCollection{{title: "Original collection", count: 1399}}}
	if item := a.libraryWallItem(coll, 0); !item.stacked || item.badge != "\u6b4c\u5355 \u00b7 1399" {
		t.Fatal("collection count badge changed", item)
	}
	if a.pl.Playing() {
		t.Fatal("cue must not start media")
	}
}

func TestPosterOrderNativeWallFocusAndFilter(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Appearance = "light"
	a.settings.BrowseWall = true
	a.wh.loaded, a.lib.loaded, a.bili.loaded, a.qql.loaded = true, true, true, true
	a.bili.profile = bilibili.Profile{LoggedIn: true}
	info := bilibili.Folder{ID: 27, Name: "Offline rank fixture", Count: 1399}
	a.route = route{page: pageBiliFolder, id: info.ID}
	a.bili.folders = []bilibili.Folder{info}
	a.bili.openID, a.bili.openName, a.bili.folderTotal = info.ID, info.Name, info.Count

	tracks := testLibraryWallTracks(info.Count)
	for i := range 8 {
		url := fmt.Sprintf("synthetic-numbered-art-%d", i)
		a.art.art[url] = &artwork{bmp: fixtureWallArt(i), tint: libraryWallTones[i]}
	}
	for i := range tracks {
		tracks[i].Name = fmt.Sprintf("Original poster %04d", i+1)
		tracks[i].Album.PicURL = fmt.Sprintf("synthetic-numbered-art-%d", i%8)
	}
	tracks[0].Duration = 137000
	tracks[1] = tracks[0]
	tracks[1398].Name = "Unique late original poster"

	a.applyBiliFolderSnapshot(a.bili.accountVersion, a.bili.request, info.ID, biliFolderSnapshot{info: info, tracks: tracks[:3]})
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Advance(time.Second); tt.Frame() }
	frame()
	p := a.libraryWallPage()
	assertFaces := func() {
		t.Helper()
		if len(p.lastFlipSeats) == 0 {
			t.Fatal("no native poster faces")
		}
		for _, f := range p.lastFlipSeats {
			if f.item.badge != fmt.Sprintf("%03d", f.index+1) {
				t.Fatalf("world seat changed occurrence rank: %+v", f)
			}
		}
	}
	assertFaces()
	if len(p.lastFlipSeats) <= 3 || !tt.HasText("001") || !tt.HasText("002") {
		t.Fatal("infinite copies or duplicate track occurrences did not retain distinct numbers")
	}
	saveSharedPreview(t, tt, "27-badge-loop-before.png")
	// Move through repeated copies without reassigning playlist order.
	tt.Move(960, 300)
	tt.Press(960, 300)
	tt.Move(610, 320)
	tt.Release(610, 320)
	frame()
	assertFaces()

	a.settings.BrowseHomeFinite = true
	p.resetCamera = true
	frame()
	assertFaces()
	if p.layout.home != homeWallSingle {
		t.Fatal("fixture did not become finite")
	}
	// Click the actual second occurrence badge, not a track identity lookup.
	if err := tt.Click("002"); err != nil {
		t.Fatal(err)
	}
	frame()
	assertFaces()
	if p.selected != 1 || p.selectedNth != 1 {
		t.Fatalf("second duplicate selected wrong occurrence: %d #%d", p.selected, p.selectedNth)
	}
	found := false
	for _, f := range p.lastFlipSeats {
		if !f.selected {
			continue
		}
		r, ok := tt.Find("002")
		if f.index != 1 || f.item.badge != "002" || !ok || r.X < f.screenRect.X || r.Y < f.screenRect.Y || r.X+r.W > f.screenRect.X+f.screenRect.W || r.Y+r.H > f.screenRect.Y+f.screenRect.H {
			t.Fatalf("expanded duplicate does not print its rank in the square: %+v badge %+v", f, r)
		}
		found = true
	}
	if !found || !tt.HasText("2:17") || a.pl.Playing() {
		t.Fatal("selected surface lost rank or duration, or started playback")
	}
	saveSharedPreview(t, tt, "27-badge-selected.png")

	// Complete the original list and filter down to a late entry. The
	// wall rank must still be 1399, not 001, even though it is the only
	// visible item; the previous duplicate's index stays canonical.
	p.clearSelection()
	a.applyBiliFolderSnapshot(a.bili.accountVersion, a.bili.request, info.ID, biliFolderSnapshot{info: info, tracks: tracks, complete: true})
	p.query = tracks[1398].Name
	frame()
	assertFaces()
	if p.visibleCount(a.libraryWallData(p)) != 1 || p.sourceIndex(0) != 1398 {
		t.Fatal("filtered source index lost original order")
	}
	if _, ok := tt.Find("1399"); !ok {
		t.Fatal("late filtered poster was renumbered")
	}
	if _, ok := tt.Find("001"); ok {
		t.Fatal("filtered poster displayed false first-position rank")
	}
	saveSharedPreview(t, tt, "27-badge-filtered-1399.png")
}
