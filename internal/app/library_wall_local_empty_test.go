package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

func TestLocalEmptyPosterGeometry(t *testing.T) {
	for _, wh := range []ui.Point{{X: 1440, Y: 900}, {X: 880, Y: 680}, {X: 560, Y: 460}} {
		for _, zoom := range []float32{.64, 1, 1.7} {
			w, h := wh.X, wh.Y
			l := makeLibraryWallLayout(0, 1, w, h, 400, 0, zoom)
			l.home, l.viewportW, l.viewportH = homeWallLoop, w, h
			l = l.posterLayout(zoom).withSeam(0, min(260, w*.4), w, w*.38)
			for _, at := range []ui.Point{l.start(w, h), {X: w * .65, Y: -45}, {X: -149520, Y: 132126}} {
				left, right, total := 0, 0, 0
				f := l.seam(at)
				seen := map[ui.Rect]bool{}
				emptyLocalWallRects(l, at, w, h, func(r ui.Rect) {
					total++
					if seen[r] || r.X+r.W <= 0 || r.X >= w || r.Y+r.H <= 0 || r.Y >= h {
						t.Fatalf("bad empty seat %+v", r)
					}
					seen[r] = true
					if f.width > 0 {
						if r.X+r.W <= f.left+.06 {
							left++
						} else if r.X >= f.left+f.width-.06 {
							right++
						} else {
							t.Fatalf("blank seat crosses physical fold: %+v, %+v", r, f)
						}
					}
				})
				if total < 3 || total > 140 {
					t.Fatalf("unbounded or empty geometry: %d", total)
				}
				if f.width > 0 && f.left > l.step && w-f.left-f.width > l.step && (left == 0 || right == 0) {
					t.Fatal("expected actual placeholder geometry on both leaves")
				}
			}
		}
	}
}

func TestLocalEmptyPosterHistoryAndNavigation(t *testing.T) {
	// No account, real music, or profile files; synthetic recent metadata
	// mimics the screenshot's eight online history entries.
	oldData, oldProfile, oldHistory := candidateData, candidateProfile, historyPath
	candidateData, candidateProfile = t.TempDir(), t.TempDir()
	historyPath = func() (string, error) { return filepath.Join(candidateData, "fixture-history.json"), nil }
	t.Cleanup(func() { candidateData, candidateProfile, historyPath = oldData, oldProfile, oldHistory })
	a, tt := landingFixture(t, true, 1440, 900)
	a.recent.loaded = true
	for i := range 8 {
		a.recent.played = append(a.recent.played, playedSong{Track: netease.Track{ID: int64(50000 + i), Name: fmt.Sprintf("Sample online history %d", i), Duration: 13000}, At: int64(i + 1)})
	}
	landingSettle(a, tt)
	p := a.libraryWallPage()
	d := a.libraryWallData(p)
	if !d.localLandingEmpty || d.len() != 0 || len(p.hits) != 0 || len(a.recent.played) != 8 {
		t.Fatalf("online history was mistaken for local items: %+v count=%d", d, len(p.hits))
	}
	if _, ok := tt.Find("还没有导入本地音乐"); !ok {
		t.Fatal("missing local empty title")
	}
	if _, ok := tt.Find("曲库空态"); ok {
		t.Fatal("old fake center card still exists")
	}
	saveLocalEmptyFrame(t, tt, "empty-history-eight")
	// Global finite choice persists but actual empty paper is still draggable.
	a.settings.BrowseHomeFinite = true
	landingSettle(a, tt)
	if p.layout.home != homeWallLoop {
		t.Fatal("empty sheet incorrectly became bounded data")
	}
	before := addPoint(p.shown, p.pan)
	f0 := p.layout.seam(before)
	leaf := libraryNoticeLeaf(1440, f0, 0)
	x := leaf.X + leaf.W*.5
	tt.Move(x, 290)
	tt.Press(x, 290)
	tt.Move(x-210, 300)
	tt.Release(x-210, 300)
	landingSettle(a, tt)
	now := addPoint(p.shown, p.pan)
	if abs32(now.X-before.X) < 80 {
		t.Fatalf("blank paper did not drag: %+v -> %+v", before, now)
	}
	f := p.layout.seam(now)
	leaf = libraryNoticeLeaf(1440, f, 0)
	hint, ok := tt.Find("本地音乐空墙说明")
	if !ok || hint.X < leaf.X-.6 || hint.X+hint.W > leaf.X+leaf.W+.6 {
		t.Fatalf("hint left larger leaflet: %+v leaf=%+v", hint, leaf)
	}
	saveLocalEmptyFrame(t, tt, "empty-dragged")
	tt.ClickAt(leaf.X+leaf.W*.5, 210)
	landingSettle(a, tt)
	if p.selected >= 0 || len(p.hits) != 0 || a.route != browseLanding(browseLocal) || a.pl.Playing() {
		t.Fatal("a blank placeholder became a fake item")
	}
	// Move to real recent route; actual eight entries remain available.
	a.route = route{page: pageWhaleRecent}
	landingSettle(a, tt)
	if got := a.libraryWallData(a.libraryWallPage()); got.localLandingEmpty || len(got.tracks) != 8 {
		t.Fatalf("history lost or hidden: %+v", got)
	}
	// Back to blank local source, filter is not an onboarding hint.
	a.route = browseLanding(browseLocal)
	p = a.libraryWallPage()
	p.query = "none"
	landingSettle(a, tt)
	if _, ok := tt.Find("还没有导入本地音乐"); ok {
		t.Fatal("filter no-match rendered as unconfigured import guidance")
	}
	p.query = ""
	landingSettle(a, tt)
	// Actual user-created playlist (even empty) remains real; the old built-in
	// placeholders are not repeated merely because the user created a list.
	a.wh.lib.Catalog.Playlists = []whale.Playlist{{ID: "fixture-p", Name: "Actual synthetic playlist"}}
	a.wh.rev++
	landingSettle(a, tt)
	d = a.libraryWallData(a.libraryWallPage())
	if d.localLandingEmpty || d.len() != 1 || d.cards[0].target.page != pageWhalePlaylist {
		t.Fatalf("real collection not preserved: %+v", d)
	}
	// Adding a real watched/imported track restores ordinary poster collections.
	a.lib.tracks = []netease.Track{{ID: 70001, Name: "Actual local fixture", LocalPath: filepath.Join(candidateData, "not-played.raw")}}
	a.wh.tracksWithFolders = nil
	landingSettle(a, tt)
	d = a.libraryWallData(a.libraryWallPage())
	if d.localLandingEmpty || d.len() < 3 || d.cards[0].count != 1 {
		t.Fatalf("local item still hidden: %+v", d)
	}
}

func TestLocalEmptyPosterReadinessAndNarrow(t *testing.T) {
	a, tt := landingFixture(t, true, 880, 680)
	p := a.libraryWallPage()
	for _, caseFn := range []func(){
		func() { a.wh.loaded = false },
		func() { a.wh.loaded = true; a.lib.loaded = false },
		func() { a.lib.loaded = true; a.lib.err = "Synthetic read failure" },
		func() { a.lib.err = ""; a.settings.LocalFolders = []string{"synthetic folder not scanned"} },
	} {
		caseFn()
		if a.localPosterLibraryUnconfigured() {
			t.Fatal("not a truly ready unconfigured library")
		}
		d := a.libraryWallData(p)
		if d.localLandingEmpty {
			t.Fatal("incorrectly marked loading/error/configured source as unconfigured")
		}
	}
	a.settings.LocalFolders = nil
	landingSettle(a, tt)
	if !a.localPosterLibraryUnconfigured() {
		t.Fatal("ready empty source not recognized")
	}
	fold := libraryWallSeam{left: 210, width: 250}
	leaf := libraryNoticeLeaf(880, fold, 0)
	if leaf.X != 460 || leaf.W != 420 {
		t.Fatalf("wrong larger leaflet: %+v", leaf)
	}
	hint, ok := tt.Find("本地音乐空墙说明")
	if !ok || hint.W < 80 || hint.Y < 0 || hint.Y+hint.H > 680 {
		t.Fatalf("bad narrow hint bounds %+v", hint)
	}
	saveLocalEmptyFrame(t, tt, "empty-narrow")
}

func saveLocalEmptyFrame(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("WHALE_EMPTY_POSTER_FRAMES")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
