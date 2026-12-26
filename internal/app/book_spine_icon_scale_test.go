package app

import (
	"fmt"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Pixel extents around the centre of an actual primary control. The
// native input/layout bounds are checked independently.
func bookGlyphPixels(tt *ui.Tester, box ui.Rect, w, h int, hit func(color.RGBA) bool) (width, height float32) {
	im := tt.Image()
	sx, sy := float32(im.Bounds().Dx())/float32(w), float32(im.Bounds().Dy())/float32(h)
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	minX, minY, maxX, maxY := im.Bounds().Dx(), im.Bounds().Dy(), -1, -1
	for y := max(0, int((cy-14)*sy)); y < min(im.Bounds().Dy(), int((cy+14)*sy)); y++ {
		for x := max(0, int((cx-14)*sx)); x < min(im.Bounds().Dx(), int((cx+14)*sx)); x++ {
			if !hit(im.RGBAAt(x, y)) {
				continue
			}
			minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
		}
	}
	if maxX < 0 {
		return 0, 0
	}
	return float32(maxX-minX+1) / sx, float32(maxY-minY+1) / sy
}

func TestBookPrimaryLargerGlyphsKeepRailGeometry(t *testing.T) {
	ink := func(c color.RGBA) bool { return c.R < 150 && c.G < 165 && c.B < 185 }
	// The gear has blank viewBox margins, so its painted extent is
	// smaller than the requested glyph box. Measure the exact original
	// 17 DIP and new 20 DIP glyph in a native reference rather than
	// confusing the ink bounding box with the requested glyph size.
	gearReference := func(size float32) (float32, float32) {
		ref := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(ui.Hex("#f7f7f7")).Center().Children(func() {
				iconButton(c, iconSettings, size, ui.Hex("#506071"), "reference").Size(35, 33)
			})
		}, 100, 100)
		r, ok := ref.Find("reference")
		if !ok {
			t.Fatal("native reference gear missing")
		}
		return bookGlyphPixels(ref, r, 100, 100, ink)
	}
	oldW, oldH := gearReference(17)
	newW, newH := gearReference(20)
	if newW < oldW+1 || newH < oldH+1 {
		t.Fatalf("native SVG reference size did not increase: %vx%v -> %vx%v", oldW, oldH, newW, newH)
	}
	for _, tc := range []struct {
		wall bool
		w, h int
	}{
		{false, 1440, 900}, {true, 1440, 900}, {false, 880, 580}, {true, 880, 580},
	} {
		t.Run(fmt.Sprintf("wall=%v-%dx%d", tc.wall, tc.w, tc.h), func(t *testing.T) {
			a, tt := sharedBrowseFixture(t, true)
			a.settings.Appearance = "system"
			a.settings.BrowseIconsOnly = true
			tt.SetDark(false)
			tt.SetSize(tc.w, tc.h)
			settle(tt)
			settle(tt)
			if tc.wall {
				if err := tt.Click("切换到封面墙模式"); err != nil {
					t.Fatal(err)
				}
			}
			tt.Move(float32(tc.w)-8, float32(tc.h)*.45)
			settle(tt)
			settle(tt)
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok || r.W <= 0 || r.H <= 0 {
					t.Fatalf("no primary %s", label)
				}
				return r
			}
			rail := browseNavGeometry(float32(tc.w), float32(tc.h)).rail
			wantW := min(rail-8, float32(55))
			for _, label := range []string{"曲库来源：本地曲库", "统计"} {
				r := find(label)
				if abs32(r.W-wantW) > 1.1 || abs32(r.H-38) > 1.1 {
					t.Fatalf("visual icon scale changed its hit target %s: %+v", label, r)
				}
			}
			// Real Bilibili cyan occupies ~24 DIP, not the old 20.
			if tc.h >= 900 {
				bili := find("曲库来源：哔哩哔哩")
				biliW, biliH := bookGlyphPixels(tt, bili, tc.w, tc.h, func(c color.RGBA) bool {
					return c.R < 120 && c.G > 105 && c.B > 165 && int(c.B)-int(c.R) > 80
				})
				if biliW < 22 || biliH < 20 || biliW > 26 || biliH > 26 {
					t.Fatalf("cyan primary logo not visually enlarged: %vx%v", biliW, biliH)
				}
			}
			statW, statH := bookGlyphPixels(tt, find("统计"), tc.w, tc.h, ink)
			if statW < 20 || statH < 16 || statW > 26 || statH > 26 {
				t.Fatalf("chart did not paint at new size: %vx%v", statW, statH)
			}
			gear := find("书脊设置")
			gearW, gearH := bookGlyphPixels(tt, gear, tc.w, tc.h, ink)
			if abs32(gearW-newW) > 1.1 || abs32(gearH-newH) > 1.1 || gearH < oldH+1 {
				t.Fatalf("settings stroke did not paint at enlarged 20 DIP reference: actual %vx%v; old %vx%v; new %vx%v", gearW, gearH, oldW, oldH, newW, newH)
			}
			t.Logf("chart ink %.0fx%.0f; gear old %.0fx%.0f new %.0fx%.0f actual %.0fx%.0f", statW, statH, oldW, oldH, newW, newH, gearW, gearH)
			fold := find("收起导航")
			if abs32(fold.W-32) > 1.1 || abs32(fold.H-30) > 1.1 || abs32(gear.W-35) > 1.1 {
				t.Fatalf("changed fixed tool hit geometry fold=%v gear=%v", fold, gear)
			}
			hide, tool := find("完全收起书脊"), find("展开 / 收起列表")
			if abs32(hide.Y+hide.H-tool.Y-tool.H) > 1.1 {
				t.Fatalf("icon scale disturbed alignment: %v/%v", hide, tool)
			}
			saveSharedPreview(t, tt, fmt.Sprintf("rail-icons-wall-%v-%dx%d.png", tc.wall, tc.w, tc.h))
			if err := tt.Click("书脊设置"); err != nil {
				t.Fatal(err)
			}
			if !a.settingsView.open || a.menu.open || a.pl.Playing() {
				t.Fatal("enlarged gear no longer opens actual settings")
			}
		})
	}
}

func TestBookPrimaryCaptionIconRoom(t *testing.T) {
	for _, tc := range []struct {
		tight, only bool
		size, h     float32
	}{
		{true, true, 24, 38}, {true, false, 24, 38}, {false, true, 24, 38}, {false, false, 28, 55},
	} {
		if bookPrimaryIconSize(tc.tight, tc.only) != tc.size || bookPrimaryHeight(tc.tight, tc.only) != tc.h {
			t.Fatalf("unexpected caption/compact visual or input dimensions: %+v", tc)
		}
	}
	if bookRailControlIconSize != 20 || bookRailCaptionIconSize != 19 {
		t.Fatal("primary tool visual sizes diverged")
	}
}
