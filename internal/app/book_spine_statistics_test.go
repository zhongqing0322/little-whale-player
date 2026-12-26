package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/whale"
)

// The two modes share exactly the same primary destination. Keep the
// original poster history regression and extend it to classic as well.
func TestPosterStatisticsMovesToPrimaryAndKeepsHistory(t *testing.T) {
	for _, wall := range []bool{false, true} {
		t.Run(fmt.Sprintf("wall=%v", wall), func(t *testing.T) {
			a, tt := sharedBrowseFixture(t, true)
			a.wh.stats = whale.LoadStats(t.TempDir())
			if wall {
				if err := tt.Click("切换到封面墙模式"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				settle(tt)
			}
			var statsY float32
			for i, src := range []browseSource{browseLocal, browseBilibili, browseQQ, browseNetease} {
				// Offline loaded fixture: never sign in or ask a provider to
				// retrieve anything. The actual global statistics button is
				// then used as a listener uses it from this visible source.
				a.route = browseLanding(src)
				settle(tt)
				settle(tt)
				initial := a.route
				stat, found := tt.Find("统计")
				theme, themeOK := tt.Find("书脊设置")
				if !found || !themeOK || stat.Y+stat.H > theme.Y || abs32((stat.X+stat.W/2)-(theme.X+theme.W/2)) > 1.1 {
					t.Fatalf("stats not global primary at src=%v stat=%v theme=%v", src, stat, theme)
				}
				if i == 0 {
					statsY = stat.Y
				} else if abs32(statsY-stat.Y) > 1.1 {
					t.Fatalf("statistics jumps by source: %v vs %v", stat.Y, statsY)
				}
				checkUniqueStatistics(t, tt)
				checkSharedBookFooter(t, tt)
				if err := tt.Click("统计"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				settle(tt)
				if a.route.page != pageWhaleStats || a.settings.BrowseWall != wall {
					t.Fatalf("statistics caused wrong navigation: %+v", a.route)
				}
				if !tt.HasText("听歌统计") {
					t.Fatalf("existing real statistics page not rendered: %v", tt.Texts())
				}
				checkUniqueStatistics(t, tt)
				before := len(a.history)
				if err := tt.Click("统计"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				if a.route.page != pageWhaleStats || len(a.history) != before || a.browseShell.folded {
					t.Fatal("re-clicking global statistics disturbed state")
				}
				tt.Key(0, ui.KeyBack)
				settle(tt)
				settle(tt)
				if a.route != initial {
					t.Fatalf("keyboard Back lost source %v: route %+v want %+v", src, a.route, initial)
				}
				tt.Key(0, ui.KeyForward)
				settle(tt)
				settle(tt)
				if a.route.page != pageWhaleStats {
					t.Fatal("keyboard Forward no longer works")
				}
				if src == browseLocal {
					if err := tt.Click("曲库来源：本地曲库"); err != nil {
						t.Fatal(err)
					}
					settle(tt)
					settle(tt)
					if a.route.page != pageWhaleLibrary || a.browseShell.folded || a.settings.BrowseWall != wall {
						t.Fatalf("local icon re-click from statistics folded instead of returning: %+v", a.route)
					}
				}
			}
			if a.pl.Playing() {
				t.Fatal("navigation started playback")
			}
			saveSharedPreview(t, tt, fmt.Sprintf("stats-global-wall-%v.png", wall))
		})
	}
}

func checkUniqueStatistics(t *testing.T, tt *ui.Tester) {
	t.Helper()
	n := 0
	for _, text := range tt.Texts() {
		if text == "统计" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("duplicate or missing statistics: count=%d", n)
	}
}

func checkSharedBookFooter(t *testing.T, tt *ui.Tester) {
	t.Helper()
	hide, ok := tt.Find("完全收起书脊")
	if !ok {
		t.Fatal("bottom primary icon missing")
	}
	// The three tools appear on applicable pages; when a classic
	// feature omits a non-applicable one, the final remaining tool
	// must still share the primary footer baseline.
	var last ui.Rect
	for _, label := range []string{"筛选当前页", "有限墙模式", "展开 / 收起列表"} {
		if r, found := tt.Find(label); found && r.Y+r.H > last.Y+last.H {
			last = r
		}
	}
	if last.H == 0 || abs32(hide.Y+hide.H-last.Y-last.H) > 1.1 ||
		abs32((hide.Y+hide.H/2)-(last.Y+last.H/2)) > 1.1 {
		t.Fatalf("two footer columns misaligned: primary=%+v detail=%+v", hide, last)
	}
	for _, label := range []string{"后退", "前进"} {
		if arrow, found := tt.Find(label); found && arrow.Y > hide.Y-220 {
			t.Fatalf("removed lower history arrow is still present: %s %+v", label, arrow)
		}
	}
}

// There is a single live statistics button through the actual mode
// transition, not two ghosts or a replacement in the secondary column.
func TestSharedStatisticsAndFooterModeContinuity(t *testing.T) {
	a, tt := sharedBrowseFixture(t, false)
	a.settings.Motion = "full"
	a.wh.stats = whale.LoadStats(t.TempDir())
	if err := tt.Click("统计"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	settle(tt)
	if !tt.HasText("听歌统计") {
		t.Fatal("missing real statistics view")
	}
	if err := tt.Click("近 7 天"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.wh.statsRange != 7 {
		t.Fatal("real statistics date control did not work")
	}
	initial := a.route
	for _, dest := range []bool{true, false, true, false} {
		button := "切换到封面墙模式"
		if !dest {
			button = "切换到常规模式"
		}
		if err := tt.Click(button); err != nil {
			t.Fatal(err)
		}
		for _, dt := range []time.Duration{0, 55 * time.Millisecond, 65 * time.Millisecond, 95 * time.Millisecond, 450 * time.Millisecond} {
			tt.Advance(dt)
			tt.Frame()
			checkUniqueStatistics(t, tt)
			live, ghost := countPaintedBookFaces(t, tt)
			if live != 1 || ghost != 0 {
				t.Fatalf("mode shift duplicated navigation: live=%d ghost=%d", live, ghost)
			}
			stat, ok := tt.Find("统计")
			theme, themeOK := tt.Find("书脊设置")
			if !ok || !themeOK || abs32((stat.X+stat.W/2)-(theme.X+theme.W/2)) > 1.3 || stat.Y+stat.H > theme.Y {
				t.Fatalf("statistics jumped out of the primary rail during mode shift: %v/%v", stat, theme)
			}
		}
		settle(tt)
		settle(tt)
		if a.route != initial || a.wh.statsRange != 7 || a.settings.BrowseWall != dest {
			t.Fatalf("mode switch lost statistics route or range: route=%+v range=%v", a.route, a.wh.statsRange)
		}
		checkSharedBookFooter(t, tt)
	}
	tt.SetSize(880, 580)
	settle(tt)
	settle(tt)
	checkUniqueStatistics(t, tt)
	checkSharedBookFooter(t, tt)
	saveSharedPreview(t, tt, "stats-global-classic-short.png")
	if a.pl.Playing() {
		t.Fatal("mode change started playback")
	}
}

// The local source mark is the already-designed light/dark Whale
// bitmap. Compare the actual painted icon at its native 20 DIP size,
// not merely the existence of a variable or file.
func TestSharedWhaleSourceUsesThemeBrand(t *testing.T) {
	for _, wall := range []bool{false, true} {
		t.Run(fmt.Sprintf("wall=%v", wall), func(t *testing.T) {
			a, tt := sharedBrowseFixture(t, true)
			a.settings.Appearance = "system"
			a.settings.BrowseIconsOnly = true
			if wall {
				if err := tt.Click("切换到封面墙模式"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				settle(tt)
			}
			measure := func(dark bool) (int, int, ui.Rect) {
				t.Helper()
				tt.SetDark(dark)
				settle(tt)
				settle(tt)
				if a.pal.dark != dark {
					t.Fatalf("theme fixture did not switch dark=%v", dark)
				}
				r, ok := tt.Find("曲库来源：本地曲库")
				if !ok {
					t.Fatal("local source label missing")
				}
				im := tt.Image()
				sx, sy := float32(im.Bounds().Dx())/1440, float32(im.Bounds().Dy())/900
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				blue, white := 0, 0
				for y := int((cy - 8) * sy); y < int((cy+8)*sy); y++ {
					for x := int((cx - 8) * sx); x < int((cx+8)*sx); x++ {
						p := im.RGBAAt(x, y)
						if int(p.B)-int(p.R) > 80 && p.B > 210 && int(p.G) > int(p.R)+12 {
							blue++
						}
						if p.R > 240 && p.G > 240 && p.B > 240 {
							white++
						}
					}
				}
				saveSharedPreview(t, tt, fmt.Sprintf("whale-source-wall-%v-dark-%v.png", wall, dark))
				return blue, white, r
			}
			blueL, whiteL, light := measure(false)
			blueD, whiteD, dark := measure(true)
			// Light is the white-backed logo with a blue whale;
			// dark is the blue-backed logo with its white mark.
			if blueD <= blueL+35 || whiteL <= whiteD+35 {
				t.Fatalf("not the two existing Whale theme logo images: blue L/D=%d/%d white L/D=%d/%d", blueL, blueD, whiteL, whiteD)
			}
			if abs32(light.X-dark.X) > 1 || abs32(light.Y-dark.Y) > 1 || light.W != dark.W || light.H != dark.H {
				t.Fatalf("logo changes primary button geometry when theme flips: %v->%v", light, dark)
			}
			if a.pl.Playing() {
				t.Fatal("theme switch started audio")
			}
		})
	}
}
