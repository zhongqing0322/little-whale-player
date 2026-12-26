package app

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

// Synthetic accounting and gradients, not a real listener's activity.
// Clicking the actual global stats entry renders the same full-window
// playing-cover field as a submitted search, without changing its data.
func TestStatisticsSharedCoverFieldBothModes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			const w, h = 1200, 820
			a := newTestApp()
			a.settings = loadStartupSettingsFrom(filepath.Join(t.TempDir(), "settings.json"))
			a.settings.BrowseWall = true
			a.settings.ModeOnboardPending = false
			a.settings.Accent = "#6580a2"
			a.wh.loaded, a.bili.loaded, a.qql.loaded, a.lib.loaded, a.dl.loaded = true, true, true, true, true
			a.wh.lib = &whale.Library{}
			a.route = browseLanding(browseLocal)
			a.lib.tracks = testLibraryWallTracks(24)
			initial := a.route
			now := time.Now()
			stats := whale.LoadStats(t.TempDir())
			stats.StartedAt = now.AddDate(0, 0, -4).UnixMilli()
			for i, src := range []string{whale.SourceLocal, whale.SourceNetease, whale.SourceQQ, whale.SourceBilibili} {
				id := fmt.Sprintf("synthetic-%d", i)
				date := now.AddDate(0, 0, -i).Format("2006-01-02")
				stats.Days[date] = whale.Day{Tracks: map[string]whale.TrackUse{id: {ID: id, Source: src, Title: "统计测试曲目" + fmt.Sprint(i), Artist: "合成测试作者", MS: float64((i + 1) * 60000)}}}
				stats.SetDuration(src, id, 60)
			}
			a.wh.stats = stats
			mk := func(reverse bool) *artwork {
				im := image.NewRGBA(image.Rect(0, 0, 180, 100))
				for yy := 0; yy < 100; yy++ {
					for xx := 0; xx < 180; xx++ {
						x := xx
						if reverse {
							x = 179 - xx
						}
						im.SetRGBA(xx, yy, color.RGBA{R: uint8(30 + x), G: uint8(40 + yy), B: uint8(231 - x), A: 255})
					}
				}
				bmp := ui.NewBitmap(im)
				tint := ui.RGB(50, 90, 208)
				if reverse {
					tint = ui.RGB(208, 91, 50)
				}
				return &artwork{bmp: bmp, backdrop: bmp, tint: tint, light: .52, size: 1, used: time.Now()}
			}
			arts := []*artwork{mk(false), mk(true)}
			tracks := []netease.Track{{ID: 62710, Name: "统计图像测试 A", Duration: 60000}, {ID: 62711, Name: "统计图像测试 B", Duration: 60000}}
			for i := range tracks {
				path := filepath.Join(t.TempDir(), "synthetic.png")
				tracks[i].Album.PicURL = path
				for _, px := range []int{64, 96, 120, 240, 400, 600} {
					a.art.add(netease.Sized(path, px), arts[i])
				}
				a.art.add(netease.Sized(path, 600)+"#backdrop", arts[i])
			}
			a.pl.Cue(tracks)
			tt := ui.NewTester(a.view, w, h)
			tt.SetDark(dark)
			tt.SetPreferences(ui.Preferences{ReduceMotion: !dark})
			advance := func() {
				tt.Frame()
				a.browseShell.coverGlass.at = time.Now().Add(-2 * backdropFade)
				tt.Advance(1600 * time.Millisecond)
				tt.Frame()
				tt.Move(w-21, h-160)
				tt.Frame()
			}
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				advance()
			}
			shot := func(label string) {
				t.Helper()
				dir := os.Getenv("WHALE_STATS_FRAMES")
				if dir == "" {
					return
				}
				f, err := os.Create(filepath.Join(dir, "stats27-"+name+"-"+label+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			compare := func(label string, art *artwork) *image.RGBA {
				t.Helper()
				advance()
				if a.route.page != pageWhaleStats || !a.browseDetailUsesSharedField() {
					t.Fatalf("%s did not reach existing statistics leaf: %+v", label, a.route)
				}
				ref := newTestApp()
				ref.settings = a.settings
				ref.npArt = art
				ref.motion = motionOff
				ref.pal = a.pal
				base := ui.NewTester(func(c *ui.Context) { ref.drawSharedClassicBackdrop(c.Key("reference")) }, w, h)
				base.SetDark(dark)
				base.SetPreferences(ui.Preferences{ReduceMotion: true})
				base.Frame()
				got, want := tt.Image(), base.Image()
				shot(label)
				scale := float32(got.Bounds().Dx()) / w
				g := browseNavGeometry(w, h)
				seam := a.browseShell.seamX + a.browseShell.seamW
				for _, x := range []float32{7, g.rail - 3, g.rail + 4, seam - 4, seam + 4, w - 18} {
					for _, y := range []float32{405, 434, 468} {
						px, py := int(scale*x), int(scale*y)
						if gv, wv := got.RGBAAt(px, py), want.RGBAAt(px, py); gv != wv {
							t.Fatalf("%s shared field at (%g,%g), got %v want %v; seam=%g", label, x, y, gv, wv, seam)
						}
					}
				}
				card, ok := tt.Find("收听统计概览")
				if !ok {
					t.Fatal("statistics overview card is missing")
				}
				px, py := int(scale*(card.X+8)), int(scale*(card.Y+card.H*.62))
				v, bg := got.RGBAAt(px, py), want.RGBAAt(px, py)
				fill, _ := a.whaleStatsCardColors()
				expected := fill.Over(ui.RGB(bg.R, bg.G, bg.B))
				if d := abs32(float32(v.R)-float32(expected.R)) + abs32(float32(v.G)-float32(expected.G)) + abs32(float32(v.B)-float32(expected.B)); d > 7 {
					t.Fatalf("%s card washed out original cover: got %v expected blend %v base %v", label, v, expected, bg)
				}
				if a.pl.Playing() {
					t.Fatal("statistics started audio")
				}
				t.Logf("%s shared full-window exact field, translucent card pixel %v (base %v)", label, v, bg)
				return want
			}
			advance()
			click("统计")
			compare("poster-bars", arts[0])
			if !tt.HasText("10 分 0 秒") || a.wh.statsCache.summary.TotalMS != 600000 || a.wh.statsCache.summary.TrackCount != 4 {
				t.Fatalf("statistics values changed: %+v", a.wh.statsCache.summary)
			}
			click("饼图")
			compare("poster-pie", arts[0])
			if !tt.HasText("来源占比") {
				t.Fatal("pie selector did not show source proportions")
			}
			click("QQ 音乐")
			if a.wh.statsSource != whale.SourceQQ || a.wh.statsCache.summary.TotalMS != 180000 {
				t.Fatalf("source filter lost real summary: %s %g", a.wh.statsSource, a.wh.statsCache.summary.TotalMS)
			}
			click("全部来源")
			click("柱状图")
			click("近 7 天")
			if a.wh.statsRange != 7 || a.wh.statsCache.summary.TotalMS != 600000 {
				t.Fatal("range filter lost counted data")
			}
			a.pl.Cue(tracks[1:])
			compare("poster-cover-b", arts[1])
			click("切换到常规模式")
			if a.settings.BrowseWall {
				t.Fatal("mode stayed poster")
			}
			compare("classic-cover-b", arts[1])
			a.settings.MainGlass, a.settings.SidebarGlass, a.settings.GlobalGlass = false, false, false
			compare("glass-disabled", arts[1])
			a.settings.MainGlass, a.settings.SidebarGlass, a.settings.GlobalGlass = true, true, true
			click("切换到封面墙模式")
			compare("poster-again", arts[1])
			click("返回选歌")
			if a.route != initial || a.browseDetailUsesSharedField() || !a.settings.BrowseWall {
				t.Fatalf("return lost actual poster page: %v", a.route)
			}
			shot("returned-wall")
		})
	}
}
