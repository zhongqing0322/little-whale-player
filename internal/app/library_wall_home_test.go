package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"path/filepath"
	"testing"
	"time"
)

func TestLibraryWallHomeProjectionGeometry(t *testing.T) {
	const w, h = float32(1100), float32(720)
	for _, n := range []int{1, 3, 12, 81, 10000} {
		l := makeLibraryWallLayout(n, libraryWallColumns(n), w, h, 330, 0, 1)
		l.home, l.viewportH, l.viewportW = homeWallLoop, h, w
		l = l.posterLayout(1).withSeam(0, 250, w, 290)
		// A far-away view still has content, with distinct drawable keys.
		for _, at := range []ui.Point{l.start(w, h), {X: -139530, Y: 107288}, {X: 95000, Y: -85000}} {
			if l.clamp(at) != at {
				t.Fatalf("loop bounded %v", at)
			}
			keys := map[string]bool{}
			occ := map[int]int{}
			l.visible(at, w, h, func(i int, r ui.Rect) {
				if i < 0 || i >= n {
					t.Fatal(i)
				}
				f := l.seam(at)
				k := homeOccurrenceKey(r, l, f)
				if keys[k] {
					t.Fatal("duplicate occurrence", k)
				}
				keys[k] = true
				occ[i]++
				if f.width > 0 && r.X+at.X < f.left+f.width-.01 && r.X+r.W+at.X > f.left+.01 {
					t.Fatal("crosses seam", r, f)
				}
			})
			if len(keys) < 5 || len(keys) > 100 {
				t.Fatal("bad visible count", n, len(keys))
			}
			if n == 1 && occ[0] < 5 {
				t.Fatal("single collection must tile in loop")
			}
		}
		l.home = homeWallSingle
		l.homePlan = makeHomeFinitePlan(n)
		l = l.withSeam(0, 250, w, 290)
		if len(l.homePlan.rank) != n || len(l.homePlan.slots) != n {
			t.Fatal("finite count", n)
		}
		nextPlan := makeHomeFinitePlan(n + 27)
		for i, slot := range l.homePlan.slots {
			if nextPlan.slots[i] != slot {
				t.Fatal("pagination repacked finite slot", n, i)
			}
		}
		seen := map[int]bool{}
		for _, i := range l.homePlan.rank {
			if seen[i] || i < 0 || i >= n {
				t.Fatal("rank repeated", i)
			}
			seen[i] = true
		}
		l.visible(l.start(w, h), w, h, func(i int, r ui.Rect) {
			if !seen[i] {
				t.Fatal("invalid rank", i)
			}
			delete(seen, i)
		})
		if l.clamp(ui.Point{X: 1000000, Y: 1000000}) == (ui.Point{X: 1000000, Y: 1000000}) {
			t.Fatal("finite camera did not stop")
		}
		if n == 1 && (l.bounds.W > 0 || l.bounds.H > 0) {
			t.Fatal("single card should fit and lock", l.bounds)
		}
	}
}

func TestLibraryWallHomeModeEntry(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.BrowseWall = true
	a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
	// A genuinely empty library now shows the shared import card;
	// this projection regression needs one actual synthetic metadata row.
	a.lib.loaded = true
	a.lib.tracks = []netease.Track{{ID: 32100, Name: "Synthetic local metadata"}}
	a.route = browseLanding(browseLocal)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Advance(300 * time.Millisecond); tt.Frame() }
	frame()
	p := a.libraryWallPage()
	if p.layout.home != homeWallLoop {
		t.Fatal("wrong default", p.layout.home)
	}
	if _, ok := tt.Find("有限墙模式"); !ok {
		t.Fatal("no home tool")
	}
	if err := tt.Click("有限墙模式"); err != nil {
		t.Fatal(err)
	}
	frame()
	if !a.settings.BrowseHomeFinite || p.layout.home != homeWallSingle {
		t.Fatal("toggle did not project finite layer")
	}
	if !loadSettingsFrom(a.settings.path).BrowseHomeFinite {
		t.Fatal("not persisted")
	}
	seen := map[int]bool{}
	for _, hit := range p.hits {
		if seen[hit.index] {
			t.Fatal("repeated finite collection")
		}
		seen[hit.index] = true
	}
	if len(seen) != a.libraryWallData(p).len() {
		t.Fatal("small finite home lost cards", len(seen))
	}
	if err := tt.Click("有限墙模式"); err != nil {
		t.Fatal(err)
	}
	frame()
	at0 := addPoint(p.shown, p.pan)
	tt.Scroll(1150, 420, -5600, 5200)
	frame()
	at := addPoint(p.shown, p.pan)
	if abs32(at.X-at0.X) < 1000 || len(p.hits) == 0 {
		t.Fatal("far loop pan blank/immobile", at, at0, len(p.hits))
	}
	// Select a far-away repeated tile through its rendered instance; never
	// open a network stream. The fixture's three local cards only navigate.
	clicked := false
	for _, hit := range p.hits {
		r := hit.rect
		x, y := at.X+r.X+r.W/2, at.Y+r.Y+r.H/2
		if x < 550 || x > 1260 || y < 200 || y > 640 {
			continue
		}
		source := a.libraryWallData(p).cards[hit.index].target
		tt.ClickAt(x, y)
		frame()
		if a.route != source {
			t.Fatal("wrong repeated hit", hit.index, a.route, source)
		}
		clicked = true
		break
	}
	if !clicked {
		t.Fatal("no inspectable tile on far repeat")
	}
	if !a.libraryWallFiniteToolAvailable() || a.pl.Playing() {
		t.Fatal("song wall lost global tool or collection pick began playback")
	}
	a.route = browseLanding(browseLocal)
	frame()
	p = a.libraryWallPage()
	p.query = "最近"
	frame()
	if p.layout.home != homeWallSingle || a.settings.BrowseHomeFinite {
		t.Fatal("filter must be finite without changing pref", p.layout.home)
	}
	p.query = ""
	frame()
	if p.layout.home != homeWallLoop {
		t.Fatal("clearing filter should restore looping")
	}
}

// A single global setting controls both playlist-cover and individual-track
// canvases. Exercise the actual app.view with synthetic tracks, no logged-in
// service, no network and no media playback.
func TestLibraryWallGlobalSongProjection(t *testing.T) {
	for _, n := range []int{1, 10000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			a.settings.BrowseWall = true
			a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
			// A genuinely empty library now shows the shared import card;
			// this projection regression needs one actual synthetic metadata row.
			a.lib.loaded = true
			a.lib.tracks = []netease.Track{{ID: 32100, Name: "Synthetic local metadata"}}
			a.route = route{page: pageBiliFolder, id: 100}
			a.bili.openID = 100
			a.bili.openName = "Synthetic track wall"
			a.bili.tracks = testLibraryWallTracks(n)
			a.bili.folderTotal = n
			tt := ui.NewTester(a.view, 1440, 900)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			frame := func() { tt.Frame(); tt.Advance(300 * time.Millisecond); tt.Frame() }
			frame()
			p := a.libraryWallPage()
			if p.layout.home != homeWallLoop || !a.libraryWallFiniteToolAvailable() {
				t.Fatal("song wall lacks global default", p.layout.home)
			}
			if _, ok := tt.Find("有限墙模式"); !ok {
				t.Fatal("song wall lacks finite control")
			}
			// Pan far in the repeating plane and click a visible song. It
			// must focus the clicked occurrence, not the copy at origin.
			tt.Scroll(1150, 420, -5600, 5200)
			frame()
			at := addPoint(p.shown, p.pan)
			if len(p.hits) == 0 || len(p.hits) > 100 {
				t.Fatal("invalid song culling", len(p.hits))
			}
			clicked := -1
			var address homeWorldSlot
			for _, hit := range p.hits {
				r := hit.rect
				x, y := at.X+r.X+r.W/2, at.Y+r.Y+r.H/2
				if x < 560 || x > 1260 || y < 200 || y > 640 {
					continue
				}
				address, _ = p.layout.homeAddress(r, p.layout.seam(at))
				clicked = hit.index
				tt.ClickAt(x, y)
				break
			}
			frame()
			if clicked < 0 || p.selected != clicked || !p.homeSelectionKnown || p.homeSelection != address {
				t.Fatal("wrong repeated song occurrence", clicked, p.selected, p.homeSelection, address)
			}
			if a.pl.Playing() || a.pl.Current() != nil {
				t.Fatal("click played synthetic music")
			}
			i, ok := p.layout.homeIndex(p.homeSelection)
			if !ok || i != clicked {
				t.Fatal("selected repeated address wrong")
			}
			// The actual finite action is global. Return to the seam first
			// because a free panning poster wall may have moved the spine offscreen.
			p.clearSelection()
			p.resetCamera = true
			frame()
			if err := tt.Click("有限墙模式"); err != nil {
				t.Fatal(err)
			}
			frame()
			if p.layout.home != homeWallSingle || !a.settings.BrowseHomeFinite || !loadSettingsFrom(a.settings.path).BrowseHomeFinite {
				t.Fatal("global toggle did not persist")
			}
			seen := map[int]bool{}
			for _, hit := range p.hits {
				if seen[hit.index] {
					t.Fatal("finite song repeated", hit.index)
				}
				seen[hit.index] = true
			}
			if len(seen) == 0 || len(seen) > 100 {
				t.Fatal("finite song culling", len(seen))
			}
			p.selectTrack(a.libraryWallData(p), n-1)
			frame()
			if i, ok := p.layout.homeIndex(p.homeSelection); !ok || i != n-1 {
				t.Fatal("finite focus rank incorrect", i)
			}
			seenLast := false
			for _, h := range p.hits {
				if h.index == n-1 {
					seenLast = true
				}
			}
			if !seenLast {
				t.Fatal("finite distant selection not visible")
			}
			a.route = browseLanding(browseLocal)
			frame()
			if a.libraryWallPage().layout.home != homeWallSingle {
				t.Fatal("song preference not shared by home")
			}
			if err := tt.Click("有限墙模式"); err != nil {
				t.Fatal(err)
			}
			frame()
			a.route = route{page: pageBiliFolder, id: 100}
			frame()
			if p.layout.home != homeWallLoop || a.settings.BrowseHomeFinite {
				t.Fatal("home preference not shared with songs")
			}
			p.query = a.bili.tracks[n-1].Name
			frame()
			if p.visibleCount(a.libraryWallData(p)) != 1 || p.layout.home != homeWallSingle || a.settings.BrowseHomeFinite {
				t.Fatal("song filter did not force finite", p.layout.home)
			}
			p.query = ""
			frame()
			if p.layout.home != homeWallLoop {
				t.Fatal("clearing song filter did not restore global loop")
			}
			a.settings.BrowseWall = false
			if a.libraryWallFiniteToolAvailable() {
				t.Fatal("classic should not enable finite control")
			}
			if a.pl.Playing() {
				t.Fatal("fixture played music")
			}
		})
	}
}
