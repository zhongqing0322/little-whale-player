package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

func dockFixture(t *testing.T, width, height int, reduced bool) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	a.settings.Motion = "full"
	a.route = route{page: pageBiliFolder, id: 100}
	a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
	a.bili.openID = 100
	a.bili.openName = "Offline collection"
	a.bili.tracks = testLibraryWallTracks(90)
	a.bili.folderTotal = 90
	// Metadata only. Never request or play an actual song.
	a.pl.Cue([]netease.Track{{ID: 975, Name: "Silent test title", Duration: 210000, LocalPath: "never-play-audio"}})
	a.comments.track = 975
	a.pl.SetLyrics(immersiveTestLines())
	tt := ui.NewTester(a.view, width, height)
	tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
	tt.Move(float32(width)-70, float32(height)/2)
	dockSettle(tt)
	return a, tt
}

func dockSettle(tt *ui.Tester) {
	tt.Advance(400 * time.Millisecond)
	for range 4 {
		tt.Frame()
	}
}

func assertDockAnchor(t *testing.T, a *app, w, h, bottom float32) ui.Rect {
	t.Helper()
	r := a.barBox
	if r.W < 100 || r.H < 25 || abs32(r.X+r.W/2-w/2) > 1.1 || abs32(r.Y+r.H-(h-bottom)) > 1.1 {
		t.Fatalf("capsule lost its viewport anchor: got %+v want center=%v bottom=%v", r, w/2, h-bottom)
	}
	return r
}

func TestBrowseDockFixedWindowAnchor(t *testing.T) {
	const w, h = 1440, 900
	a, tt := dockFixture(t, w, h, false)
	closed := assertDockAnchor(t, a, w, h, 32)
	p := a.libraryWallPage()
	seam0 := p.layout.seam(addPoint(p.shown, p.pan))
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		dockSettle(tt)
	}
	sameSize := func() {
		t.Helper()
		r := assertDockAnchor(t, a, w, h, 32)
		if abs32(r.W-closed.W) > 1 || abs32(r.H-closed.H) > 1 {
			t.Fatalf("navigation changed capsule size: %v -> %v", closed, r)
		}
	}

	// Pan the live poster wall until its book seam travels offscreen.
	tt.Scroll(1320, 430, 2500, 0)
	dockSettle(tt)
	moved := p.layout.seam(addPoint(p.shown, p.pan))
	if abs32(moved.left-seam0.left) < 20 && abs32(moved.width-seam0.width) < 20 {
		t.Fatal("fixture did not move the cover wall")
	}
	sameSize()
	click("重新打开导航")
	sameSize()
	click("收起导航")
	sameSize()
	click("展开导航")
	sameSize()
	click("完全收起书脊")
	sameSize()
	click("重新打开导航")
	sameSize()

	tt.Key(ui.Alt, ui.KeyP)
	tt.Advance(90 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	mid := assertDockAnchor(t, a, w, h, 32)
	if mid.W <= closed.W || mid.W >= 480 {
		t.Fatalf("deck did not expand smoothly: closed=%v mid=%v", closed, mid)
	}
	dockSettle(tt)
	expanded := assertDockAnchor(t, a, w, h, 32)
	if abs32(expanded.W-480) > 1 || expanded.H <= closed.H || !a.browseShell.dockOpen {
		t.Fatalf("expanded deck wrong: %v", expanded)
	}

	// Actual rail interaction navigates a different provider/collection
	// while the live capsule is expanded. No geometry follows the seam.
	if err := tt.Click("曲库来源：本地曲库"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(95 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	r := assertDockAnchor(t, a, w, h, 32)
	if abs32(r.W-expanded.W) > 1 || abs32(r.H-expanded.H) > 1 {
		t.Fatalf("in-flight route changed capsule: %v -> %v", expanded, r)
	}
	dockSettle(tt)
	r = assertDockAnchor(t, a, w, h, 32)
	if abs32(r.W-expanded.W) > 1 || abs32(r.H-expanded.H) > 1 || !a.browseShell.dockOpen || a.pl.Playing() || a.pl.Current() == nil || a.pl.Current().ID != 975 {
		t.Fatal("route changed transport or playback")
	}
	tt.Key(ui.Alt, ui.KeyP)
	dockSettle(tt)
	sameSize()
}

func TestBrowseDockResponsiveAnchor(t *testing.T) {
	a, tt := dockFixture(t, 1166, 772, true)
	assertDockAnchor(t, a, 1166, 772, 32)
	for _, tc := range []struct {
		w      int
		bottom float32
	}{{955, 32}, {938, 16}, {955, 16}, {976, 32}, {880, 16}} {
		tt.SetSize(tc.w, 700)
		dockSettle(tt)
		assertDockAnchor(t, a, float32(tc.w), 700, tc.bottom)
	}
	tt.Key(ui.Alt, ui.KeyP)
	dockSettle(tt)
	r := assertDockAnchor(t, a, 880, 700, 16)
	if abs32(r.W-520) > 1 {
		t.Fatal("compact expanded width unexpected", r)
	}
	// Restore the original classic full transport, not the poster capsule.
	tt.SetSize(1440, 900)
	dockSettle(tt)
	if _, ok := tt.Find("切换到常规模式"); !ok {
		if err := tt.Click("重新打开导航"); err != nil {
			t.Fatal(err)
		}
		dockSettle(tt)
	}
	if err := tt.Click("切换到常规模式"); err != nil {
		t.Fatal(err)
	}
	dockSettle(tt)
	if a.settings.BrowseWall || !a.sharedClassicBarDrawn {
		t.Fatal("ordinary full playback bar was replaced by wall dock")
	}
	if _, ok := tt.Find("收起播放控件"); ok {
		t.Fatal("wall capsule leaked into classic page")
	}
	if a.pl.Playing() {
		t.Fatal("resize or mode switch started playback")
	}
}

func TestBrowseDockQueueOverlay(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(fmt.Sprint(reduced), func(t *testing.T) {
			a, tt := dockFixture(t, 1166, 772, reduced)
			tt.Key(ui.Alt, ui.KeyP)
			dockSettle(tt)
			if err := tt.Click("播放列表"); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 6; i++ {
				tt.Advance(100 * time.Millisecond)
				tt.Frame()
			}
			tt.Frame()
			g := a.growKeep("queue")
			t.Logf("queue open %v ready %v laid %v h %.1f kseen %d frame %d, rows %v", a.more.queue.open, g.ready, g.laid, g.h, g.kseen, a.mk.frame, a.queueRowsBuilt)
			b, ok := tt.Find("关闭")
			if !a.more.queue.open || !ok || b.Y > 560 {
				t.Fatalf("queue overlay absent: close %v %v", b, ok)
			}
			if _, ok := tt.Find("Silent test title"); !ok {
				t.Fatal("queue content missing")
			}
			if a.pl.Playing() {
				t.Fatal("queue overlay started playing")
			}
		})
	}
}
