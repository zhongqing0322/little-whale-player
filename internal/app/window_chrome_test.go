package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func makeChromeFixture(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	a.route = browseLanding(browseLocal)
	a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
	a.chrome.own = true
	tt := ui.NewTester(a.view, 1180, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Move(920, 300)
	tt.Frame()
	return a, tt
}

func TestWallChromeEdgeRevealsAndReleasesControlArea(t *testing.T) {
	a, tt := makeChromeFixture(t)
	has := func(s string) bool { _, ok := tt.Find(s); return ok }
	if has("锁定窗口位置") {
		t.Fatal("hidden title strip captured controls")
	}
	// The original Folia threshold is the whole 56-DIP reveal region,
	// not just a tiny sliver. Inspect immediately after the move; a
	// pass-through sibling formerly failed unless another frame happened.
	tt.Move(780, 57)
	if a.chrome.shown {
		t.Fatal("showing past the reveal boundary")
	}
	tt.Move(780, 56)
	if !a.chrome.shown {
		t.Fatal("did not reveal at exact top-56 boundary")
	}
	tt.Move(780, 57)
	if a.chrome.shown {
		t.Fatal("hover stayed after crossing boundary")
	}
	tt.Move(780, 40)
	if !a.chrome.shown {
		t.Fatal("moving inside a cover did not wake chrome")
	}
	for _, s := range []string{"锁定窗口位置", "迷你窗口", "全屏 (F11)", "最小化", "最大化", "关闭窗口"} {
		if !has(s) {
			t.Fatalf("missing edge action %q", s)
		}
	}
	tt.Move(780, 26)
	tt.Frame()
	drag := tt.WindowDrags()
	tt.Press(780, 26)
	tt.Release(780, 26)
	if tt.WindowDrags() <= drag {
		t.Fatal("blank glass didn't move window")
	}
	// The real app uses these same six cells at the far right. Test physical
	// clicks as well as the accessible labels: a lock release cannot activate
	// the adjacent mini-window control.
	called := 0
	prev := onShowMini
	t.Cleanup(func() { onShowMini = prev })
	onShowMini = func(*app) { called++ }
	lockX := float32(1180 - 6*captionCell + captionCell/2)
	tt.ClickAt(lockX, 23)
	tt.Frame()
	if called != 0 {
		t.Fatal("lock click also opened the mini window")
	}
	if !a.chrome.locked || !has("解锁窗口位置") {
		t.Fatal("lock not reflected")
	}
	drag = tt.WindowDrags()
	tt.Press(780, 26)
	tt.Release(780, 26)
	if tt.WindowDrags() != drag {
		t.Fatal("locked title strip still drags")
	}
	tt.Move(815, 275)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if has("关闭窗口") {
		t.Fatal("strip didn't hide when pointer left")
	}
	if !a.coverBrowseActive() {
		t.Fatal("window controls changed browser mode")
	}
}

func TestWallChromeFullscreenMiniAndClassic(t *testing.T) {
	a, tt := makeChromeFixture(t)
	tt.Key(ui.Alt, ui.KeyW)
	tt.Frame()
	if err := tt.Click("全屏 (F11)"); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		tt.Frame()
	}
	if !a.npFull || !a.chrome.wallFull || a.nowPlaying {
		t.Fatal("full screen did not stay on gallery")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.npFull || a.chrome.wallFull {
		t.Fatal("Escape did not restore")
	}
	tt.Key(0, ui.KeyF11)
	tt.Frame()
	if !a.npFull {
		t.Fatal("F11 did not enter gallery fullscreen")
	}
	called := false
	prev := onShowMini
	t.Cleanup(func() { onShowMini = prev })
	onShowMini = func(*app) { called = true }
	if err := tt.Click("迷你窗口"); err != nil {
		t.Fatal(err)
	}
	if !called || a.npFull {
		t.Fatal("mini action failed to restore main/window handoff")
	}
	a.settings.BrowseWall = false
	tt.Frame()
	if _, ok := tt.Find("最小化"); !ok {
		t.Fatal("classic lost its standard title buttons")
	}
	if _, ok := tt.Find("锁定窗口位置"); !ok {
		t.Fatal("fixed classic lost shared lock")
	}
	if _, ok := tt.Find("关闭窗口"); ok {
		t.Fatal("unrequested close key retained in classic")
	}
	tt.Move(600, 6)
	tt.Frame()
	tt.Key(ui.Alt, ui.KeyW)
	if a.chrome.shown {
		t.Fatal("traditional mode woke the immersive titlebar")
	}
	if _, ok := tt.Find("搜索"); !ok {
		t.Fatal("classic lost original search")
	}
	if _, ok := tt.Find("书脊设置"); !ok {
		t.Fatal("classic lost real settings gear in spine")
	}
	tt.Move(600, 250)
	a.settings.BrowseWall = true
	tt.Frame()
	tt.Key(ui.Alt, ui.KeyW)
	if !a.chrome.shown {
		t.Fatal("explicit keyboard reveal failed in wall mode")
	}
	// The native OnHide/OnMinimize/OnBlur hooks clear the keyboard override.
	a.suspendWindowChrome()
	tt.Frame()
	if a.chrome.shown || a.chrome.keyboard {
		t.Fatal("lost visibility kept reveal sticky")
	}
	tt.Move(780, 40)
	if !a.chrome.shown {
		t.Fatal("new motion did not restore normal hover")
	}
	tt.Move(780, -2)
	if a.chrome.shown {
		t.Fatal("pointer beyond window did not hide")
	}
}

func TestWallChromeStableInsetAndReachableBook(t *testing.T) {
	for _, tc := range []struct {
		w, h    int
		reduced bool
	}{
		{1180, 760, false},
		{880, 700, true},
		{760, 480, true},
	} {
		t.Run(fmt.Sprint(tc.w, "x", tc.h), func(t *testing.T) {
			a, tt := sharedBrowseFixture(t, tc.reduced)
			a.chrome.own = true
			a.settings.Motion = "full"
			tt.SetSize(tc.w, tc.h)
			a.settings.BrowseWall = true
			settle(tt)
			settle(tt)
			w, h := float32(tc.w), float32(tc.h)
			tt.Move(w-10, h/2)
			settle(tt)
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("missing %s", label)
				}
				return r
			}
			capture := func(labels []string) []ui.Rect {
				rs := make([]ui.Rect, len(labels))
				for i, l := range labels {
					rs[i] = find(l)
				}
				return rs
			}
			unchanged := func(labels []string, old []ui.Rect) {
				t.Helper()
				for i, l := range labels {
					r := find(l)
					if r != old[i] {
						t.Fatalf("hover shifted %s from %+v to %+v", l, old[i], r)
					}
				}
			}
			labels := []string{"收起导航", "搜索歌曲", "曲库来源：本地曲库", "全部歌曲"}
			base := capture(labels)
			if base[0].Y < wallCaptionHeight || base[0].Y > 42 || base[3].Y < wallCaptionHeight || a.chrome.inset != wallCaptionHeight+wallCaptionGap {
				t.Fatalf("wrong minimal fixed safe reserve: %.1f fold=%+v secondary=%+v", a.chrome.inset, base[0], base[3])
			}
			t.Logf("closed fixed top %.1f fold=%+v secondary=%+v", a.chrome.inset, base[0], base[3])
			saveSharedPreview(t, tt, fmt.Sprintf("fixed-chrome-%d-%d-hidden.png", tc.w, tc.h))
			// Wake from the empty top of an artwork or the spine, then
			// verify all the controls remain on exactly the same pixels.
			tt.Move(w-10, 4)
			tt.Advance(75 * time.Millisecond)
			tt.Frame()
			unchanged(labels, base)
			settle(tt)
			if !a.chrome.shown || a.chrome.progress < .99 {
				t.Fatal("frosted strip did not reveal")
			}
			unchanged(labels, base)
			saveSharedPreview(t, tt, fmt.Sprintf("fixed-chrome-%d-%d-shown.png", tc.w, tc.h))
			drag := tt.WindowDrags()
			tt.Press(w-310, 15)
			tt.Release(w-310, 15)
			tt.Frame()
			if tt.WindowDrags() <= drag {
				t.Fatal("blank chrome stopped dragging")
			}
			unchanged(labels, base)
			if tc.w == 760 {
				tt.Move(w/2, h-3)
				settle(tt)
				settle(tt)
				if !a.browseShell.dockOpen {
					t.Fatal("short window capsule failed to expand")
				}
				list := find("展开 / 收起列表")
				p := a.libraryWallPage()
				was := p.listOpen
				t.Logf("short window list=%+v dock=%+v", list, a.barBox)
				tt.ClickAt(list.X+list.W/2, list.Y+list.H/2)
				settle(tt)
				settle(tt)
				if p.listOpen == was {
					t.Fatal("expanded capsule blocked short-window list button")
				}
				if err := tt.Click("展开 / 收起列表"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				settle(tt)
				if p.listOpen != was {
					t.Fatal("could not restore previous list state")
				}
				unchanged(labels, base)
			}
			// Rapid hover reversal can't make any rail item move a pixel.
			for range 3 {
				tt.Move(w-8, h/2)
				tt.Advance(30 * time.Millisecond)
				tt.Frame()
				unchanged(labels, base)
				tt.Move(w-8, 4)
				tt.Advance(30 * time.Millisecond)
				tt.Frame()
				unchanged(labels, base)
			}
			settle(tt)
			if err := tt.Click("收起导航"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			settle(tt)
			if !a.browseShell.folded {
				t.Fatal("fold underneath visible strip wasn't clickable")
			}
			tt.Move(w-8, h/2)
			settle(tt)
			if a.chrome.shown {
				t.Fatal("strip remained after leaving")
			}
			fold := find("展开导航")
			if fold.Y != base[0].Y {
				t.Fatalf("closed fold jumped %v -> %v", base[0], fold)
			}
			tt.Move(fold.X+fold.W/2, fold.Y+fold.H/2)
			if a.chrome.shown {
				t.Fatal("pointing at book button woke hidden strip")
			}
			if err := tt.Click("展开导航"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			settle(tt)
			if a.browseShell.folded {
				t.Fatal("unfold under hidden strip was not clickable")
			}
			unchanged(labels, base)
			// Search takes the same book seam, not a separate moving
			// overlay. Check its real text box and close/history header.
			if err := tt.Click("搜索歌曲"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			settle(tt)
			tt.Move(w-8, h/2)
			settle(tt)
			searchLabels := []string{"返回书库", "关闭搜索", "搜索在线平台"}
			searchBase := capture(searchLabels)
			if searchBase[0].Y < wallCaptionHeight || searchBase[0].Y > 54 {
				t.Fatalf("search header misaligned %+v", searchBase[0])
			}
			tt.Move(w-8, 4)
			settle(tt)
			unchanged(searchLabels, searchBase)
			tt.Move(w-8, h/2)
			settle(tt)
			unchanged(searchLabels, searchBase)
			if err := tt.Click("关闭搜索"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			settle(tt)
			if a.browseShell.searchOpen {
				t.Fatal("search cannot close after hover")
			}
			if a.pl.Playing() {
				t.Fatal("fixture unexpectedly started playback")
			}
			// Classic keeps the original fixed toolbar with a full leaf.
			a.settings.BrowseWall = false
			settle(tt)
			settle(tt)
			if a.browseVisual.leafRect.Y > .5 {
				t.Fatalf("classic has a blank upper gutter: %+v", a.browseVisual.leafRect)
			}
			before := find("最小化")
			tt.Move(w-10, 6)
			settle(tt)
			if after := find("最小化"); before != after || a.chrome.shown {
				t.Fatal("classic native-style buttons moved on hover")
			}
		})
	}
}

func TestClassicWindowCaptionFiveFixedControls(t *testing.T) {
	for _, width := range []int{1180, 880} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, tt := makeChromeFixture(t)
			a.settings.BrowseWall = false
			a.history = []route{browseLanding(browseLocal)}
			tt.SetSize(width, 760)
			tt.Move(float32(width)-15, 350)
			settle(tt)
			settle(tt)
			labels := []string{"锁定窗口位置", "迷你窗口", "全屏 (F11)", "最小化", "最大化"}
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok || r.W <= 0 || r.H <= 0 {
					t.Fatalf("missing %s", label)
				}
				return r
			}
			var base [5]ui.Rect
			for i, label := range labels {
				base[i] = find(label)
				if base[i].Y < 0 || abs32(base[i].H-wallCaptionHeight) > 1 || abs32(base[i].W-captionCell) > 1 {
					t.Fatalf("wrong fixed caption %s: %+v", label, base[i])
				}
				if i > 0 && abs32(base[i].X-base[i-1].X-captionCell) > 1 {
					t.Fatal("window actions overlap/duplicate")
				}
			}
			if base[4].X+base[4].W > float32(width)+1 {
				t.Fatal("rightmost key clipped")
			}
			if _, ok := tt.Find("关闭窗口"); ok {
				t.Fatal("unrequested visible X")
			}
			search, back := find("搜索"), find("返回")
			if row := find("全部歌曲"); row.Y < wallCaptionHeight {
				t.Fatalf("first real directory row intersects shared title strip: %+v", row)
			}
			if search.W < 35 || search.X+search.W > base[0].X || back.X+back.W > search.X {
				t.Fatalf("left controls clipped or covered: search=%+v return=%+v caption=%+v", search, back, base[0])
			}
			for _, pt := range []ui.Point{{X: float32(width) - 15, Y: 5}, {X: float32(width) - 15, Y: 300}} {
				tt.Move(pt.X, pt.Y)
				settle(tt)
				if a.chrome.shown {
					t.Fatal("traditional bar became hover-only")
				}
				for i, label := range labels {
					if find(label) != base[i] {
						t.Fatalf("fixed action %s moved", label)
					}
				}
			}
			saveSharedPreview(t, tt, fmt.Sprintf("classic-five-caption-%d.png", width))
			// Search stays a real fixed input under the frosted backing,
			// not a visual-only icon over a drag hit target.
			tt.ClickAt(search.X+search.W/2, search.Y+search.H/2)
			if !tt.Focused("搜索") {
				t.Fatal("frosted classic search did not receive real focus")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Move(float32(width)-15, 350)
			settle(tt)
			// Blank strip drag remains native and the actual lock prevents it.
			x := base[0].X - 12
			drag := tt.WindowDrags()
			tt.Press(x, 2)
			tt.Release(x, 2)
			tt.Frame()
			if tt.WindowDrags() <= drag {
				t.Fatal("traditional blank top lost native drag")
			}
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				settle(tt)
			}
			called := 0
			old := onShowMini
			t.Cleanup(func() { onShowMini = old })
			onShowMini = func(*app) { called++ }
			click("锁定窗口位置")
			if !a.chrome.locked || called != 0 {
				t.Fatal("lock failed or also fired adjacent mini")
			}
			drag = tt.WindowDrags()
			tt.Press(x, 2)
			tt.Release(x, 2)
			tt.Frame()
			if tt.WindowDrags() != drag {
				t.Fatal("locked traditional window still drags")
			}
			click("解锁窗口位置")
			if a.chrome.locked {
				t.Fatal("unlock did not persist")
			}
			click("全屏 (F11)")
			if !a.npFull || !a.chrome.wallFull || a.nowPlaying {
				t.Fatal("classic window failed to remain fullscreen")
			}
			find("退出全屏 (Esc)")
			find("还原窗口")
			click("还原窗口")
			if a.npFull || a.chrome.wallFull {
				t.Fatal("native restore not bound to actual fullscreen")
			}
			tt.Key(0, ui.KeyF11)
			settle(tt)
			if !a.npFull {
				t.Fatal("F11 unavailable in classic")
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			if a.npFull || a.nowPlaying {
				t.Fatal("Escape failed to leave classic fullscreen")
			}
			click("迷你窗口")
			if called != 1 {
				t.Fatal("mini did not trigger actual action")
			}
			click("书脊设置")
			if !a.settingsView.open {
				t.Fatal("left gear cannot open actual settings")
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			if a.settingsView.open || a.settings.BrowseWall {
				t.Fatal("settings return changed presentation")
			}
		})
	}
}
