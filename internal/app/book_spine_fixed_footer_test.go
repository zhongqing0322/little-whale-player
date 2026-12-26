package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBookSpineFixedBottomSafeArea(t *testing.T) {
	for _, tc := range []struct {
		w, h    int
		reduced bool
	}{
		{1440, 900, false},
		{880, 700, true},
		{760, 480, true},
	} {
		t.Run(fmt.Sprintf("%dx%d", tc.w, tc.h), func(t *testing.T) {
			a, tt := sharedBrowseFixture(t, tc.reduced)
			w, h := float32(tc.w), float32(tc.h)
			a.settings.Motion = "full"
			tt.SetSize(tc.w, tc.h)
			a.settings.BrowseWall = true
			settle(tt)
			settle(tt)
			tt.Move(w-8, h*.44)
			settle(tt)
			labels := []string{"统计", "外观与主题色", "切换到常规模式", "书脊设置", "完全收起书脊", "筛选当前页", "有限墙模式", "展开 / 收起列表"}
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("missing book footer %s seam=%.1f/%.1f", label, a.browseShell.seamX, a.browseShell.seamW)
				}
				return r
			}
			base := map[string]ui.Rect{}
			safe := a.wallDockSafeFoot(w, 12)
			for _, label := range labels {
				r := find(label)
				base[label] = r
				if r.Y+r.H > h-safe+1 {
					t.Fatalf("initial %s %+v enters fixed capsule area (bottom %.1f)", label, r, h-safe)
				}
			}
			checkFooter := func() {
				t.Helper()
				last, tool := find("完全收起书脊"), find("展开 / 收起列表")
				if abs32(last.Y+last.H/2-tool.Y-tool.H/2) > 1.1 || abs32(last.Y+last.H-tool.Y-tool.H) > 1.1 {
					t.Fatalf("last tool not aligned to original vertical rail: rail=%+v page=%+v", last, tool)
				}
				for _, label := range []string{"外观与主题色", "切换到常规模式", "书脊设置"} {
					x := find(label)
					if abs32(x.X-last.X) > 1.1 || x.Y >= last.Y {
						t.Fatalf("primary tools no longer form one vertical column: %s %+v", label, x)
					}
				}
				if abs32(last.Y+last.H-(h-safe)) > 1.25 {
					t.Fatalf("last rail button not snug to maximum capsule safe line: bottom=%.1f want=%.1f", last.Y+last.H, h-safe)
				}
				if stat := find("统计"); stat.Y+stat.H > find("外观与主题色").Y {
					t.Fatalf("stat icon not above bottom controls: %+v", stat)
				}
				for _, label := range []string{"后退", "前进"} {
					if _, ok := tt.Find(label); ok {
						t.Fatalf("poster arrows still visible: %s", label)
					}
				}
			}
			checkFooter()
			anchor := a.browseShell.seamX
			sameY := func() {
				t.Helper()
				checkFooter()
				for _, label := range labels {
					r, old := find(label), base[label]
					if abs32(r.Y-old.Y) > .05 || abs32(r.H-old.H) > .05 {
						t.Fatalf("seam x %.1f moved %s vertically: %+v -> %+v", a.browseShell.seamX, label, old, r)
					}
					if r.Y+r.H > h-safe+1 {
						t.Fatalf("%s %+v enters maximum capsule", label, r)
					}
				}
			}
			saveSharedPreview(t, tt, fmt.Sprintf("fixed-footer-%dx%d-left.png", tc.w, tc.h))
			// The real surface receives a held mouse pan, not an injected
			// camera coordinate. Move the binding across the capsule
			// footprint in steps and verify every participating frame.
			goal := (w - a.browseShell.seamW) / 2
			delta := goal - anchor
			if delta < 35 {
				t.Fatalf("fixture starts too near center: left=%v goal=%v", anchor, goal)
			}
			x0, y0 := max(float32(10), anchor*.4), h*.43
			tt.Press(x0, y0)
			for i := 1; i <= 5; i++ {
				tt.Move(x0+delta*float32(i)/5, y0)
				tt.Advance(25 * time.Millisecond)
				tt.Frame()
				sameY()
			}
			// Let release velocity decay, as when the user stops at the
			// center rather than throwing the book out of frame.
			tt.Advance(120 * time.Millisecond)
			tt.Frame()
			tt.Release(x0+delta, y0)
			settle(tt)
			settle(tt)
			middle := a.browseShell.seamX
			t.Logf("anchor %.1f -> %.1f, fixed footer %.1f below", anchor, middle, safe)
			if abs32(middle-anchor) < 40 {
				t.Fatal("mouse drag did not move actual book")
			}
			sameY()
			// The large capsule is actually open, not just an imagined
			// bounding rectangle. All buttons remain above it and on
			// precisely their original y-coordinates.
			tt.Move(w/2, h-3)
			settle(tt)
			settle(tt)
			if !a.browseShell.dockOpen {
				t.Fatal("dock did not expand from proximity")
			}
			expanded := a.barBox
			rail := find("外观与主题色")
			if rail.X+rail.W < expanded.X || rail.X > expanded.X+expanded.W {
				t.Fatalf("mouse pan did not carry rail into actual capsule x-span: rail=%+v dock=%+v", rail, expanded)
			}
			sameY()
			saveSharedPreview(t, tt, fmt.Sprintf("fixed-footer-%dx%d-center-open.png", tc.w, tc.h))
			// Click the actual list control while the expanded capsule
			// is present; the previous collision intercepted this click.
			list := find("展开 / 收起列表")
			page := a.libraryWallPage()
			was := page.listOpen
			tt.ClickAt(list.X+list.W/2, list.Y+list.H/2)
			settle(tt)
			settle(tt)
			if page.listOpen == was {
				t.Fatal("expanded capsule blocked actual list toggle")
			}
			if err := tt.Click("展开 / 收起列表"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			settle(tt)
			if page.listOpen != was {
				t.Fatal("couldn't restore list state")
			}
			sameY()
			// Reverse the real pan from the opposite artwork strip; the
			// footer must not return to a lower y when it leaves the dock.
			x1 := min(w-12, a.browseShell.seamX+a.browseShell.seamW+20)
			back := anchor - a.browseShell.seamX
			tt.Press(x1, y0)
			for i := 1; i <= 5; i++ {
				tt.Move(x1+back*float32(i)/5, y0)
				tt.Advance(25 * time.Millisecond)
				tt.Frame()
				sameY()
			}
			tt.Advance(120 * time.Millisecond)
			tt.Frame()
			tt.Release(x1+back, y0)
			settle(tt)
			settle(tt)
			sameY()
			if abs32(a.browseShell.seamX-middle) < 30 {
				t.Fatal("reverse pan didn't leave center")
			}
			// Hover off, then on again from the window bottom. No
			// manual right-click, no playback needed.
			tt.Move(w-8, h*.44)
			settle(tt)
			settle(tt)
			if a.browseShell.dockOpen {
				t.Fatal("dock failed to retract")
			}
			sameY()
			tt.Move(w/2, h-3)
			settle(tt)
			settle(tt)
			sameY()
			if err := tt.Click("书脊设置"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !a.settingsView.open || a.menu.open {
				t.Fatal("primary footer direct settings click blocked or opened popup")
			}
			if err := tt.Click("关闭"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.pl.Playing() {
				t.Fatal("drag or footer action started playback")
			}
		})
	}
}
