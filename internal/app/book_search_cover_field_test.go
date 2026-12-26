package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

func TestPosterSearchResultSharedCoverField(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			const w, h = 1200, 780
			const q = "Synthetic QA: nebula"
			a := newTestApp()
			a.settings = loadStartupSettingsFrom(filepath.Join(t.TempDir(), "settings.json"))
			a.settings.BrowseWall = true
			a.settings.ModeOnboardPending = false
			a.settings.Accent = "#6580a2"
			a.settings.SearchSource = "netease"
			a.settings.SearchHistory = []string{q}
			a.wh.loaded, a.bili.loaded, a.qql.loaded, a.lib.loaded, a.dl.loaded = true, true, true, true, true
			a.wh.lib = &whale.Library{}
			a.route = route{page: pageWhaleLibrary}
			original := a.route
			a.lib.tracks = testLibraryWallTracks(30)
			// These are generated uniform-gradient pictures and metadata,
			// never real audio, network, or the listener's saved credentials.
			mk := func(flip bool) *artwork {
				im := image.NewRGBA(image.Rect(0, 0, 160, 90))
				for y := 0; y < 90; y++ {
					for x := 0; x < 160; x++ {
						j := x
						if flip {
							j = 159 - x
						}
						im.SetRGBA(x, y, color.RGBA{R: uint8(45 + j), G: uint8(70 + y), B: uint8(220 - j), A: 255})
					}
				}
				b := ui.NewBitmap(im)
				tint := ui.RGB(56, 100, 212)
				if flip {
					tint = ui.RGB(212, 100, 56)
				}
				return &artwork{bmp: b, backdrop: b, tint: tint, light: .52, size: 1, used: time.Now()}
			}
			arts := []*artwork{mk(false), mk(true)}
			tracks := []netease.Track{{ID: 48101, Name: "Synthetic playing cover A", Duration: 60000}, {ID: 48102, Name: "Synthetic playing cover B", Duration: 90000}}
			for i := range tracks {
				path := filepath.Join(t.TempDir(), "synthetic.png")
				tracks[i].Album.PicURL = path
				for _, px := range []int{64, 96, 120, 240, 400, 600} {
					a.art.add(netease.Sized(path, px), arts[i])
				}
				a.art.add(netease.Sized(path, 600)+"#backdrop", arts[i])
			}
			a.pl.Cue(tracks)
			nr := route{page: pageSearch, query: q, kind: netease.SearchSongs}
			qr := route{page: pageQQ, query: q, kind: netease.SearchSongs}
			br := route{page: pageBilibili, query: q, kind: netease.SearchSongs}
			a.lastNetSearch = nr
			a.searches[nr] = &searchData{res: netease.SearchResult{Songs: []netease.Track{{ID: 14900, Name: "Synthetic NetEase result", Duration: 60000, Album: tracks[0].Album}}, Total: 1}, page: paged{loaded: true}}
			a.qql.searchRoute, a.qql.searchLoaded, a.qql.searchTotal = qr, true, 1
			a.qql.result = []netease.Track{{ID: 14901, Name: "Synthetic QQ result", Provider: "qq", Duration: 60000, Album: tracks[0].Album}}
			a.qql.qqResults = qqmusic.SearchResult{Songs: []qqmusic.Track{{}}, Total: 1}
			a.bili.searchQuery, a.bili.searchLoaded, a.bili.total = q, true, 1
			a.bili.search = []netease.Track{{ID: -14902, Name: "Synthetic Bilibili result", Provider: "bilibili", BiliViews: 25, BiliBVID: "fixture-not-a-real-video", Duration: 60000, Album: tracks[0].Album}}
			tt := ui.NewTester(a.view, w, h)
			tt.SetDark(dark)
			tt.SetPreferences(ui.Preferences{ReduceMotion: !dark})
			advance := func() {
				tt.Frame()
				a.browseShell.coverGlass.at = time.Now().Add(-2 * backdropFade)
				tt.Advance(1400 * time.Millisecond)
				tt.Frame()
				tt.Move(w-70, h-200)
				tt.Frame()
			}
			click := func(s string) {
				t.Helper()
				if err := tt.Click(s); err != nil {
					t.Fatal(err)
				}
				advance()
			}
			shot := func(label string) {
				t.Helper()
				dir := os.Getenv("WHALE_SPINE_FRAMES")
				if dir == "" {
					return
				}
				f, err := os.Create(filepath.Join(dir, "search-field-"+name+"-"+label+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			advance()

			// Verify entering search with the real first-level magnifier
			// does not turn the poster browser into a result background.
			click("搜索歌曲")
			if !a.browseShell.searchOpen || a.route != original || a.browseSearchUsesSharedField() {
				t.Fatal("search form discarded the underlying gallery")
			}
			shot("book-form")
			tt.Type(q)
			tt.Frame()
			if a.browseShell.searchQuery != q {
				t.Fatalf("search pane did not preserve input focus: %q", a.browseShell.searchQuery)
			}
			// Capture the actual first result frames, not just the final
			// settled palette. The full cover field must already be behind
			// both sides even while the old search-book controls are turning.
			if err := tt.Click("提交歌曲搜索"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if dark {
				ref := newTestApp()
				ref.settings = a.settings
				ref.npArt = arts[0]
				ref.motion = motionOff
				ref.pal = a.pal
				field := ui.NewTester(func(c *ui.Context) { ref.drawSharedClassicBackdrop(c.Key("expected")) }, w, h)
				field.SetDark(dark)
				field.SetPreferences(ui.Preferences{ReduceMotion: true})
				field.Frame()
				want := field.Image()
				scale := float32(want.Bounds().Dx()) / w
				for j := 0; j < 10; j++ {
					got := tt.Image()
					for _, x := range []float32{7, 1172} {
						px, py := int(scale*x), int(scale*535)
						if gv, wv := got.RGBAAt(px, py), want.RGBAAt(px, py); gv != wv {
							t.Fatalf("search transition flashed in frame %d at x=%g: %v != %v", j, x, gv, wv)
						}
					}
					tt.Advance(33 * time.Millisecond)
					tt.Frame()
				}
			}
			advance()
			if a.route != nr || !a.settings.BrowseWall || a.browseShell.searchOpen {
				t.Fatalf("search did not submit to its native result route: %+v", a.route)
			}

			proof := func(label string, art *artwork) {
				t.Helper()
				advance()
				ref := newTestApp()
				ref.settings = a.settings
				ref.npArt = art
				ref.motion = motionOff
				ref.pal = a.pal
				field := ui.NewTester(func(c *ui.Context) { ref.drawSharedClassicBackdrop(c.Key("expected")) }, w, h)
				field.SetDark(dark)
				field.SetPreferences(ui.Preferences{ReduceMotion: true})
				field.Frame()
				got, want := tt.Image(), field.Image()
				s := float32(got.Bounds().Dx()) / w
				left, end := a.browseShell.seamX, a.browseShell.seamX+a.browseShell.seamW
				if a.settings.BrowseWall && (left > 2 || end-left < 46) {
					t.Fatalf("result did not retain docked primary rail: %g–%g", left, end)
				}
				for _, x := range []float32{left + 4, end - 4, end + 4, 1172} {
					for _, y := range []float32{430, 480, 535} {
						px, py := int(s*x), int(s*y)
						if gv, wv := got.RGBAAt(px, py), want.RGBAAt(px, py); gv != wv {
							t.Fatalf("%s noncontinuous background at (%g,%g), got %v want %v", label, x, y, gv, wv)
						}
					}
				}
				if _, ok := tt.Find("音乐来源"); !ok {
					t.Fatal("source selector lost")
				}
				if _, ok := tt.Find("搜索类型"); !ok {
					t.Fatal("category selector lost")
				}
				if a.settings.BrowseWall {
					if _, ok := tt.Find("返回选歌"); !ok {
						t.Fatal("missing return to browser")
					}
					if _, ok := tt.Find("展开播放控件"); !ok {
						t.Fatal("poster transport changed")
					}
				}
				if a.pl.Playing() {
					t.Fatal("metadata fixture must remain silent")
				}
				t.Logf("%s matched original field on both sides of actual seam [%g,%g]", label, left, end)
				shot(label)
			}
			proof("netease", arts[0])
			// Return before trying providers: resume the previously open gallery
			// and recover the real in-plane poster seam.
			click("返回选歌")
			if a.route != original || !a.settings.BrowseWall || a.browseSearchUsesSharedField() {
				t.Fatal("return lost old gallery")
			}
			shot("returned-wall")
			click("搜索歌曲")
			click("搜索历史：" + q)
			click("QQ 音乐")
			if a.route != qr {
				t.Fatalf("wrong QQ results: %+v", a.route)
			}
			proof("qq", arts[0])
			click("bilibili")
			if a.route != br {
				t.Fatalf("wrong Bilibili results: %+v", a.route)
			}
			proof("bilibili", arts[0])
			a.pl.Cue(tracks[1:])
			proof("bilibili-cover-b", arts[1])
			click("网易云音乐")
			if a.route != nr {
				t.Fatalf("wrong NetEase results: %+v", a.route)
			}
			proof("netease-cover-b", arts[1])
			a.settings.MainGlass, a.settings.SidebarGlass, a.settings.GlobalGlass = false, false, false
			proof("glass-disabled", arts[1])
			a.settings.MainGlass, a.settings.SidebarGlass = true, true
			click("切换到常规模式")
			if a.settings.BrowseWall || a.route != nr {
				t.Fatal("mode change discarded search route")
			}
			proof("classic-same-results", arts[1])
		})
	}
}
