package app

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

func newSourceSeamFixture(t *testing.T, finite, reduced bool) (*app, *ui.Tester) {
	t.Helper()
	oldQQ := qqName
	qqName = "Offline QQ seam fixture"
	t.Cleanup(func() { qqName = oldQQ })
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.BrowseWall = true
	a.settings.BrowseHomeFinite = finite
	a.settings.ModeOnboardPending = false
	a.settings.Motion = "full"
	a.wh.loaded, a.lib.loaded, a.dl.loaded, a.bili.loaded, a.qql.loaded = true, true, true, true, true
	a.wh.lib = &whale.Library{}
	a.lib.tracks = testLibraryWallTracks(70)
	a.pl.Cue([]netease.Track{{ID: 90901, Name: "Offline seam fixture"}})
	installSharedPreviewArt(t, a)
	a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 1001}
	var folders []bilibili.Folder
	for i := 0; i < 50; i++ {
		folders = append(folders, bilibili.Folder{ID: int64(100 + i), Name: fmt.Sprintf("Bili offline %02d", i), Cover: fmt.Sprintf("fixture-shared-%d", i%12), Count: 14})
	}
	initBiliBookFixtures(a, folders)
	for i := 0; i < 22; i++ {
		a.qql.made = append(a.qql.made, qqmusic.Playlist{ID: int64(800 + i), Name: fmt.Sprintf("QQ offline %02d", i), CoverURL: fmt.Sprintf("fixture-shared-%d", (i+3)%12), TrackCount: 15})
	}
	a.profile = &netease.Profile{UserID: 1002, Nickname: "Offline NetEase"}
	a.mine = []netease.Playlist{{ID: 1, Name: "NetEase collection 01", CoverURL: "fixture-shared-8", TrackCount: 2}, {ID: 2, Name: "NetEase collection 02", CoverURL: "fixture-shared-9", TrackCount: 1}}
	// Visit the tiny NetEase sheet first at its own original seam. Its
	// previously visited world camera must not be mistaken for window X.
	a.route = browseLanding(browseNetease)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
	settle(tt)
	settle(tt)
	return a, tt
}

type sourceSeamSample struct{ x, w float32 }

func sampleSourceSeam(a *app) sourceSeamSample {
	return sourceSeamSample{a.browseShell.seamX, a.browseShell.seamW}
}

func assertSourceSeamFrame(t *testing.T, a *app, want sourceSeamSample, why string) {
	t.Helper()
	got := sampleSourceSeam(a)
	if abs32(got.x-want.x) > 1 || abs32(got.w-want.w) > 1 {
		t.Fatalf("%s route=%+v binding jumped x/w %.2f/%.2f -> %.2f/%.2f", why, a.route, want.x, want.w, got.x, got.w)
	}
	p := a.libraryWall.pages[a.route]
	if p == nil || !p.initialized || p.routeSourceSeam != nil || p.layout.n <= 0 {
		return
	}
	f := p.layout.seam(wallCameraPoint(p))
	if abs32(f.left-got.x) > 1 || abs32(f.width-got.w) > 1 {
		t.Fatalf("%s physical fold mismatch (art could be obscured): actual %.2f/%.2f nav %.2f/%.2f", why, f.left, f.width, got.x, got.w)
	}
	at := wallCameraPoint(p)
	for _, s := range p.visibleSeats {
		x := s.rect.X + at.X
		if got.w > 1 && x < got.x+got.w-.2 && x+s.rect.W > got.x+.2 {
			t.Fatalf("%s seat overlaps actual spine", why)
		}
	}
}

func clickSourceSeam(t *testing.T, a *app, tt *ui.Tester, src browseSource, want sourceSeamSample, frames int, prefix string) {
	t.Helper()
	if err := tt.Click("曲库来源：" + browseSources[src].name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	assertSourceSeamFrame(t, a, want, prefix+" click frame")
	if browseSourceFor(a.route) != src {
		t.Fatalf("source click failed: %+v", a.route)
	}
	if prefix != "" {
		saveSharedPreview(t, tt, prefix+"-00.png")
	}
	for i := 1; i <= frames; i++ {
		tt.Advance(24 * time.Millisecond)
		tt.Frame()
		assertSourceSeamFrame(t, a, want, fmt.Sprintf("%s frame %d", prefix, i))
		if prefix != "" && (i == 5 || i == 9 || i == 16 || i == frames) {
			saveSharedPreview(t, tt, fmt.Sprintf("%s-%02d.png", prefix, i))
		}
	}
}

func settleSourceSeam(t *testing.T, a *app, tt *ui.Tester, want sourceSeamSample) {
	t.Helper()
	for i := 0; i < 3; i++ {
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		assertSourceSeamFrame(t, a, want, "settled/late timer")
	}
}

func TestPosterSourceSeamEveryFrame(t *testing.T) {
	for _, mode := range []struct{ finite, reduced bool }{{false, false}, {true, false}, {true, true}} {
		t.Run(fmt.Sprintf("finite=%v/reduced=%v", mode.finite, mode.reduced), func(t *testing.T) {
			a, tt := newSourceSeamFixture(t, mode.finite, mode.reduced)
			initial := sampleSourceSeam(a)
			net := a.libraryWall.pages[a.route]
			oldNetZoom, oldNetY := net.zoom, wallCameraPoint(net).Y
			clickSourceSeam(t, a, tt, browseBilibili, initial, 18, "")
			settleSourceSeam(t, a, tt, initial)
			p := a.libraryWall.pages[a.route]
			point := selectionCameraGesturePoint(p)
			tt.Scroll(point.X, point.Y, -260, 0)
			settle(tt)
			settle(tt)
			next := sampleSourceSeam(a)
			if abs32(next.x-initial.x) < 80 || next.x+next.w > 1360 {
				t.Fatalf("test drag didn't move physical source seam safely: initial=%+v after=%+v", initial, next)
			}
			t.Logf("initial seam x/w %.2f/%.2f; deliberately dragged to %.2f/%.2f", initial.x, initial.w, next.x, next.w)
			prefix := fmt.Sprintf("source-seam-%v-%v", mode.finite, mode.reduced)
			saveSharedPreview(t, tt, prefix+"-bili.png")
			clickSourceSeam(t, a, tt, browseQQ, next, 18, prefix+"-qq")
			// Click NetEase as soon as the new book is open, while the staggered
			// old/new poster cards are permitted to still be turning.
			clickSourceSeam(t, a, tt, browseNetease, next, 19, prefix+"-netease")
			settleSourceSeam(t, a, tt, next)
			if a.libraryWall.pages[browseLanding(browseNetease)] != net || abs32(net.zoom-oldNetZoom) > .001 || abs32(wallCameraPoint(net).Y-oldNetY) > 1 {
				t.Fatal("source reentry lost own zoom/vertical browsing state")
			}
			clickSourceSeam(t, a, tt, browseLocal, next, 18, "")
			settleSourceSeam(t, a, tt, next)
			clickSourceSeam(t, a, tt, browseBilibili, next, 18, "")
			settleSourceSeam(t, a, tt, next)
			// A deliberate drag after settling must still carry the world binding.
			current := a.libraryWall.pages[a.route]
			point = selectionCameraGesturePoint(current)
			tt.Scroll(point.X, point.Y, 120, 0)
			settle(tt)
			settle(tt)
			if abs32(sampleSourceSeam(a).x-next.x) < 35 {
				t.Fatal("source anchor became a permanent drag lock")
			}
			if a.pl.Playing() {
				t.Fatal("silent fixture started playback")
			}
		})
	}
}

func TestPosterSourceSeamPartialAndFolded(t *testing.T) {
	a, tt := newSourceSeamFixture(t, false, true)
	old := sampleSourceSeam(a)
	p := a.libraryWall.pages[a.route]
	pt := selectionCameraGesturePoint(p)
	// Move the actual world fold to the left edge, where it is narrower
	// than its normal opening but still has clearly usable provider icons.
	desired := float32(14) + old.w*.46
	dx := old.x + old.w/2 - desired
	tt.Scroll(pt.X, pt.Y, dx, 0)
	settle(tt)
	settle(tt)
	partial := sampleSourceSeam(a)
	if partial.w >= old.w-20 || partial.w < 90 {
		t.Fatalf("not a usable narrowed physical seam: %+v", partial)
	}
	clickSourceSeam(t, a, tt, browseQQ, partial, 2, "")
	settleSourceSeam(t, a, tt, partial)
	p = a.libraryWall.pages[a.route]
	pt = selectionCameraGesturePoint(p)
	tt.Scroll(pt.X, pt.Y, -260, 0)
	settle(tt)
	settle(tt)
	if err := tt.Click("收起导航"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	settle(tt)
	folded := sampleSourceSeam(a)
	if !a.browseShell.folded || folded.w > 100 {
		t.Fatalf("explicit fold not respected: %+v", folded)
	}
	clickSourceSeam(t, a, tt, browseBilibili, folded, 2, "")
	settleSourceSeam(t, a, tt, folded)
	if !a.browseShell.folded {
		t.Fatal("changing provider silently reopened navigation")
	}
}

func TestPosterFocusCameraIgnoresDockHover(t *testing.T) {
	a, tt, p := newSelectionCameraFixture(t, true, false)
	a.pl.Cue([]netease.Track{{ID: 90901, Name: "Offline selected dock fixture"}})
	tt.Move(1400, 180)
	settle(tt)
	settle(tt)
	seat, pt := selectionCameraSeat(t, p, true)
	tt.ClickAt(pt.X, pt.Y)
	settle(tt)
	settle(tt)
	if p.selected != seat.index || p.focusManual {
		t.Fatal("fixture didn't deliberately select a song")
	}
	at := wallCameraPoint(p)
	seam := sampleSourceSeam(a)
	safe := p.focusSafeBottom
	tt.Move(720+183, 897)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	settle(tt)
	if !a.browseShell.dockOpen {
		t.Fatal("actual hover did not open dock")
	}
	assertSourceSeamFrame(t, a, seam, "opened dock")
	if p.focusSafeBottom != safe || abs32(wallCameraPoint(p).X-at.X)+abs32(wallCameraPoint(p).Y-at.Y) > 1 {
		t.Fatal("hovering dock moved the focused poster")
	}
	tt.Move(1400, 180)
	settle(tt)
	settle(tt)
	if a.browseShell.dockOpen || p.focusSafeBottom != safe || abs32(wallCameraPoint(p).X-at.X)+abs32(wallCameraPoint(p).Y-at.Y) > 1 {
		t.Fatal("dock closing altered focused poster")
	}
	assertPersistentSelection(t, a, p, seat.index, seat.slot)
}

func TestPosterSourceSeamEmptyAndLateData(t *testing.T) {
	a, tt := newSourceSeamFixture(t, true, false)
	initial := sampleSourceSeam(a)
	clickSourceSeam(t, a, tt, browseBilibili, initial, 18, "")
	settleSourceSeam(t, a, tt, initial)
	p := a.libraryWall.pages[a.route]
	pt := selectionCameraGesturePoint(p)
	tt.Scroll(pt.X, pt.Y, -210, 0)
	settle(tt)
	settle(tt)
	expected := sampleSourceSeam(a)
	if abs32(expected.x-initial.x) < 60 {
		t.Fatal("fixture not moved")
	}
	// Previously initialized tiny NetEase is empty while its provider loads.
	oldMine := a.mine
	a.mine = nil
	a.saved = nil
	a.librarySync.busy = true
	clickSourceSeam(t, a, tt, browseNetease, expected, 8, "")
	if !a.browseRouteVisual.waiting {
		t.Fatal("slow provider didn't retain old scene")
	}
	// Cross the bounded pending limit, turn the empty view, then wait again.
	settleSourceSeam(t, a, tt, expected)
	settleSourceSeam(t, a, tt, expected)
	if a.browseRouteVisual.inFlight {
		t.Fatal("empty route never settled")
	}
	saveSharedPreview(t, tt, "source-seam-empty-net.png")
	a.mine = oldMine
	a.librarySync.busy = false
	tt.Frame()
	assertSourceSeamFrame(t, a, expected, "late real first usable NetEase data")
	settleSourceSeam(t, a, tt, expected)
	saveSharedPreview(t, tt, "source-seam-late-net.png")
	// Logged-out source is confirmed empty rather than an in-flight loader.
	qqName = ""
	clickSourceSeam(t, a, tt, browseQQ, expected, 18, "")
	settleSourceSeam(t, a, tt, expected)
	saveSharedPreview(t, tt, "source-seam-empty-qq.png")
	qqName = "Offline QQ seam fixture"
	tt.Frame()
	settleSourceSeam(t, a, tt, expected)
	saveSharedPreview(t, tt, "source-seam-late-qq.png")
	// A default favorite arrives asynchronously and replaces temporary source
	// landing without adding an artificial Back entry or moving its seam.
	clickSourceSeam(t, a, tt, browseLocal, expected, 18, "")
	settleSourceSeam(t, a, tt, expected)
	a.bili.loaded = false
	a.bili.folders = nil
	a.biliBook = biliBookNavState{}
	clickSourceSeam(t, a, tt, browseBilibili, expected, 8, "")
	if !a.biliBook.pending {
		t.Fatal("fixture did not request default-folder metadata")
	}
	n := len(a.history)
	initBiliBookFixtures(a, []bilibili.Folder{{ID: 991, Name: "默认收藏夹", Count: 14}})
	a.finishBiliBookEntry()
	tt.Frame()
	assertSourceSeamFrame(t, a, expected, "automatic default folder")
	settleSourceSeam(t, a, tt, expected)
	if a.route != (route{page: pageBiliFolder, id: 991}) || len(a.history) != n || a.pl.Playing() {
		t.Fatal("late automatic entry lost route/history")
	}
}
