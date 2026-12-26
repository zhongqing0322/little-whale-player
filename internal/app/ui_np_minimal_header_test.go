package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestNpMinimalHeaderProximity(t *testing.T) {
	for _, tc := range []struct {
		w, h                int
		wall, dark, instant bool
	}{
		{1267, 776, false, false, false}, {880, 580, true, true, true},
	} {
		t.Run(fmt.Sprintf("%dx%d", tc.w, tc.h), func(t *testing.T) {
			a, tracks := immersiveTestApp(t, tc.wall, immersiveTestLines(), true)
			a.chrome.own = true
			if tc.instant {
				a.settings.Motion = "off"
			}
			tt := immersiveStart(t, a, tc.w, tc.h, tc.dark, tc.instant)
			st := &a.more.npMinimalHeader
			labels := []string{"锁定窗口位置", "迷你窗口", "全屏 (F11)", "最小化", "最大化", "关闭窗口"}
			has := func(label string) bool { _, ok := tt.Find(label); return ok }
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok || r.W <= 0 || r.H <= 0 {
					t.Fatalf("missing visible %s: %+v", label, r)
				}
				return r
			}
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				immersiveSettle(tt)
			}
			hidden := func() {
				t.Helper()
				for _, label := range append(append([]string{}, labels...), "返回", "设置", "按 F11 全屏，Esc 退出", "律动", "选歌") {
					if has(label) {
						t.Errorf("old/hidden control %s at rest", label)
					}
				}
			}
			// immersiveStart's 10%/20% pointer is inside the left
			// proximity on narrow windows, so explicitly leave it.
			tt.Move(float32(tc.w)*.65, 180)
			immersiveSettle(tt)
			hidden()
			if a.settings.Visualizer.AlwaysBack {
				t.Fatal("new default retained stale permanent return")
			}
			dock := a.more.npImmersive.dockBox
			immersiveShot(t, tt, fmt.Sprintf("folia28-header-%d-rest", tc.w))
			x := float32(tc.w) * .65
			tt.Move(x, npHeaderProximity+1)
			immersiveSettle(tt)
			if st.shown {
				t.Fatal("revealed outside same poster boundary")
			}
			tt.Move(x, npHeaderProximity)
			if tc.instant {
				tt.Frame()
				if st.progress < .999 {
					t.Fatal("reduced reveal not instant")
				}
			}
			immersiveSettle(tt)
			if !st.shown || has("设置") || has("返回") {
				t.Fatal("shared title strip contains old controls")
			}
			for i, label := range labels {
				r := find(label)
				wantX := float32(tc.w - (len(labels)-i)*captionCell)
				if abs32(r.X-wantX) > 1 || abs32(r.Y) > 1 || abs32(r.W-captionCell) > 1 || abs32(r.H-wallCaptionHeight) > 1 {
					t.Fatalf("stage action %q differs from actual poster geometry %+v", label, r)
				}
			}
			if dock != a.more.npImmersive.dockBox {
				t.Fatal("title strip changed deck geometry")
			}
			immersiveShot(t, tt, fmt.Sprintf("folia28-header-%d-reveal", tc.w))

			// The blank section is the same native drag region and lock
			// has exactly the same action/hit bounds as in the wall.
			drag := tt.WindowDrags()
			tt.Press(x, 14)
			tt.Release(x, 14)
			tt.Frame()
			if tt.WindowDrags() <= drag {
				t.Fatal("stage glass strip does not drag")
			}
			called := 0
			previous := onShowMini
			t.Cleanup(func() { onShowMini = previous })
			onShowMini = func(*app) { called++ }
			click("锁定窗口位置")
			if !a.chrome.locked || called != 0 {
				t.Fatal("shared lock action failed/triggered mini")
			}
			drag = tt.WindowDrags()
			tt.Press(x, 14)
			tt.Release(x, 14)
			tt.Frame()
			if tt.WindowDrags() != drag {
				t.Fatal("lock still permits stage drag")
			}
			click("解锁窗口位置")
			if a.chrome.locked {
				t.Fatal("could not unlock stage")
			}
			click("全屏 (F11)")
			if !a.npFull || a.chrome.wallFull || !has("退出全屏 (Esc)") || !has("还原窗口") {
				t.Fatal("stage fullscreen diverged from shared actions")
			}
			tt.Key(0, ui.KeyEscape)
			immersiveSettle(tt)
			if a.npFull || !a.nowPlaying {
				t.Fatal("Escape failed to restore stage")
			}
			tt.Move(x, 8)
			immersiveSettle(tt)
			click("迷你窗口")
			if called != 1 || a.pl.Playing() {
				t.Fatal("stage mini did not invoke real action")
			}
			tt.Move(x, 8)
			immersiveSettle(tt)
			a.suspendWindowChrome()
			immersiveSettle(tt)
			if st.shown {
				t.Fatal("focus loss retained visible strip")
			}
			hidden()

			// Folia's independent left proximity is larger than the top
			// titlebar threshold; it need not reveal a second set of controls.
			tt.Move(npReturnProximity+1, npReturnProximity)
			immersiveSettle(tt)
			if has("返回") {
				t.Fatal("return visible outside its left proximity")
			}
			tt.Move(npReturnProximity, npReturnProximity)
			immersiveSettle(tt)
			r := find("返回")
			if st.shown || r.X > 1 || r.Y > 1 || r.H != wallCaptionHeight || r.W != captionCell {
				t.Fatalf("independent return has wrong anchor: %+v", r)
			}
			immersiveShot(t, tt, fmt.Sprintf("folia28-header-%d-left", tc.w))
			tt.Move(x, 180)
			immersiveSettle(tt)
			hidden()
			tt.Key(ui.Alt, ui.KeyW)
			immersiveSettle(tt)
			if !st.shown || find("返回") != r || !has("关闭窗口") {
				t.Fatal("keyboard reveal inaccessible")
			}
			tt.Key(ui.Alt, ui.KeyW)
			immersiveSettle(tt)
			hidden()
			// Source alignment keeps the explicit optional always-on
			// setting working, even though the corrected default is hidden.
			a.setFoliaVisualizer(func(p *foliaPlaybackSettings) { p.AlwaysBack = true })
			immersiveSettle(tt)
			if find("返回") != r || has("关闭窗口") {
				t.Fatal("opt-in return changed or woke all controls")
			}
			a.setFoliaVisualizer(func(p *foliaPlaybackSettings) { p.AlwaysBack = false })
			immersiveSettle(tt)
			hidden()
			tt.Move(18, 17)
			immersiveSettle(tt)
			if find("返回") != r {
				t.Fatal("left approach shifted return")
			}
			immersiveShot(t, tt, fmt.Sprintf("folia28-header-%d-back-and-strip", tc.w))
			click("返回")
			if a.nowPlaying || a.pl.Playing() || a.pl.Current().ID != tracks[0].ID {
				t.Fatal("return lost paused track")
			}
			tt.Move(float32(tc.w)*.65, 180)
			immersiveSettle(tt)
			immersiveShot(t, tt, fmt.Sprintf("folia28-header-%d-browse", tc.w))
		})
	}
}
