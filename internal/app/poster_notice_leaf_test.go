package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
)

func assertNoticeWithinLeaf(t *testing.T, tt *ui.Tester, leaf ui.Rect, label, action string) ui.Rect {
	t.Helper()
	card, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no real notice %q", label)
	}
	if card.X < leaf.X-.5 || card.X+card.W > leaf.X+leaf.W+.5 || card.W <= 1 {
		t.Fatalf("notice over spine/list: card=%+v leaf=%+v", card, leaf)
	}
	if abs32(card.X+card.W/2-(leaf.X+leaf.W/2)) > 2.0 {
		t.Fatalf("notice not centered in chosen leaf: %+v leaf %+v", card, leaf)
	}
	if action != "" {
		b, ok := tt.Find(action)
		if !ok || b.X < card.X-.5 || b.X+b.W > card.X+card.W+.5 || b.Y < card.Y-.5 || b.Y+b.H > card.Y+card.H+.5 {
			t.Fatalf("action clipped: %q %+v card %+v found=%v", action, b, card, ok)
		}
	}
	return card
}
func actualNoticeLeaf(a *app, w float32) ui.Rect {
	s := sampleSourceSeam(a)
	return libraryNoticeLeaf(w, libraryWallSeam{left: s.x, width: s.w}, 0)
}

func TestPosterNoticeRealSourceLeafAtBothEdges(t *testing.T) {
	oldQQ := qqName
	qqName = ""
	t.Cleanup(func() { qqName = oldQQ })
	for _, target := range []float32{45, 651.336} {
		t.Run(fmt.Sprintf("x=%.1f", target), func(t *testing.T) {
			const w, h = 1166, 772
			a, tt := landingFixture(t, true, w, h)
			a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 199}
			var fs []bilibili.Folder
			for i := 0; i < 28; i++ {
				fs = append(fs, bilibili.Folder{ID: int64(11 + i), Name: fmt.Sprintf("Synthetic collection %d", i), Count: 3})
			}
			initBiliBookFixtures(a, fs)
			if err := tt.Click("曲库来源：哔哩哔哩"); err != nil {
				t.Fatal(err)
			}
			landingSettle(a, tt)
			before := sampleSourceSeam(a)
			leaf := actualNoticeLeaf(a, w)
			// Use the actual wall's ordinary horizontal wheel/pan, not a fake
			// repositioned sidebar or a direct status renderer.
			tt.Scroll(leaf.X+leaf.W/2, 390, before.x-target, 0)
			landingSettle(a, tt)
			expect := sampleSourceSeam(a)
			if abs32(expect.x-target) > 1 {
				t.Fatalf("test camera didn't reach intended X: %.2f", expect.x)
			}
			for _, src := range []browseSource{browseQQ, browseNetease} {
				if err := tt.Click("曲库来源：" + browseSources[src].name); err != nil {
					t.Fatal(err)
				}
				landingSettle(a, tt)
				if got := sampleSourceSeam(a); abs32(got.x-expect.x)+abs32(got.w-expect.w) > 1 {
					t.Fatal("status positioning moved source seam")
				}
				leaf = actualNoticeLeaf(a, w)
				card := assertNoticeWithinLeaf(t, tt, leaf, "曲库空态", "账号登录")
				if card.Y < 0 || card.Y+card.H > h-80 {
					t.Fatalf("status card under chrome/dock: %+v", card)
				}
				saveSharedPreview(t, tt, fmt.Sprintf("poster-notice-%.0f-%d.png", target, src))
			}
			// The action remains the real provider account settings route.
			if err := tt.Click("账号登录"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !a.settingsView.open {
				t.Fatal("login action no longer opens settings")
			}
			if a.pl.Playing() {
				t.Fatal("fixture played music")
			}
		})
	}
}

func TestPosterNoticeNarrowShortAndLateData(t *testing.T) {
	oldQQ := qqName
	qqName = ""
	t.Cleanup(func() { qqName = oldQQ })
	for _, sz := range []struct{ w, h int }{{640, 480}, {780, 320}} {
		t.Run(fmt.Sprintf("%dx%d", sz.w, sz.h), func(t *testing.T) {
			a, tt := landingFixture(t, true, sz.w, sz.h)
			// Reuse an explicit synthetic retained source seed to simulate a
			// previously panned book when the window is resized. The actual native
			// empty card, text, action, and layout below still go through a.view.
			a.open(browseLanding(browseQQ))
			p := a.libraryWallPage()
			nominal := a.browseShell.seamNominal
			x := float32(sz.w) - nominal - 44
			p.routeSourceSeam = &wallSourceSeamAnchor{center: x + nominal/2, margin: 14}
			landingSettle(a, tt)
			want := sampleSourceSeam(a)
			leaf := actualNoticeLeaf(a, float32(sz.w))
			assertNoticeWithinLeaf(t, tt, leaf, "曲库空态", "账号登录")
			if err := tt.Click("账号登录"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !a.settingsView.open {
				t.Fatal("narrow/short login not actionable")
			}
			// Recreate the same source in a separate clean native fixture for
			// loading and late data; no actual sign-in or credentials.
			b, tb := landingFixture(t, true, sz.w, sz.h)
			b.open(browseLanding(browseQQ))
			bp := b.libraryWallPage()
			bp.routeSourceSeam = &wallSourceSeamAnchor{center: want.x + want.w/2, margin: 14}
			qqName = "Synthetic QQ"
			b.qql.loaded = false
			b.qql.loading = true
			landingSettle(b, tb)
			// Loading has a real centered status in the same larger leaf.
			assertNoticeWithinLeaf(t, tb, actualNoticeLeaf(b, float32(sz.w)), "曲库提示", "")
			saveSharedPreview(t, tb, fmt.Sprintf("poster-notice-short-%dx%d.png", sz.w, sz.h))
			qqName = ""
		})
	}
}

func TestPosterNoticeSearchOpenKeepsFreeLeaf(t *testing.T) {
	oldQQ := qqName
	qqName = ""
	t.Cleanup(func() { qqName = oldQQ })
	const w, h = 1166, 772
	a, tt := landingFixture(t, true, w, h)
	a.open(browseLanding(browseQQ))
	p := a.libraryWallPage()
	nominal := a.browseShell.seamNominal
	p.routeSourceSeam = &wallSourceSeamAnchor{center: 651 + nominal/2, margin: 14}
	landingSettle(a, tt)
	want := sampleSourceSeam(a)
	tt.Key(ui.Ctrl, ui.KeyF)
	landingSettle(a, tt)
	if !a.browseShell.searchOpen {
		t.Fatal("native poster search did not open")
	}
	assertNoticeWithinLeaf(t, tt, actualNoticeLeaf(a, w), "曲库空态", "账号登录")
	if err := tt.Click("关闭搜索"); err != nil {
		t.Fatal(err)
	}
	landingSettle(a, tt)
	assertSourceSeamFrame(t, a, want, "search closed")
	assertNoticeWithinLeaf(t, tt, actualNoticeLeaf(a, w), "曲库空态", "账号登录")
}

func TestPosterNoticeErrorRetryAndListSafeLeaf(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	p := &libraryWallPageState{selected: -1}
	retry := 0
	d := libraryWallData{err: "离线测试：读取曲库失败", retry: func() { retry++ }}
	for _, tc := range []struct {
		w, h float32
		fold libraryWallSeam
		list float32
	}{{1166, 772, libraryWallSeam{left: 651, width: 255}, 0}, {580, 310, libraryWallSeam{left: 180, width: 210}, 0}, {960, 540, libraryWallSeam{left: 450, width: 220}, 170}} {
		tt := ui.NewTester(func(c *ui.Context) {
			a.libraryWallStatus(c, p, d, tc.w, tc.h, tc.fold, tc.list)
		}, int(tc.w), int(tc.h))
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		leaf := libraryNoticeLeaf(tc.w, tc.fold, 0) // no list is drawn for empty status
		assertNoticeWithinLeaf(t, tt, leaf, "曲库提示", "重试")
		n := retry
		if err := tt.Click("重试"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(50 * time.Millisecond)
		if retry != n+1 {
			t.Fatal("retry action did not execute")
		}
		if l := libraryNoticeLeaf(tc.w, tc.fold, tc.list); l.X+l.W > tc.w-tc.list-14+.5 && tc.list >= 130 {
			t.Fatal("list not excluded from populated-wall leaf")
		}
	}
}
