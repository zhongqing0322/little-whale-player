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
)

// Deliberately nonuniform ground: re-stretching across either sidebar, or
// making a uniformly colored card in front of this field, will fail even if
// the new card happens to match the mean tint of the current cover.
func TestClassicOnePlayingCoverField(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			const w, h = 1200, 780
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			a.settings.Accent = "#627f9b"
			a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
			a.route = browseLanding(browseLocal)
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
				bmp := ui.NewBitmap(im)
				tint := ui.RGB(56, 100, 212)
				if flip {
					tint = ui.RGB(212, 100, 56)
				}
				return &artwork{bmp: bmp, backdrop: bmp, tint: tint, light: .52, size: 1, used: time.Now()}
			}
			tracks := []netease.Track{{ID: 18509, Name: "Studio gradient", Duration: 60000}, {ID: 18510, Name: "Studio reversed gradient", Duration: 90000}}
			arts := []*artwork{mk(false), mk(true)}
			for i := range tracks {
				path := filepath.Join(t.TempDir(), "synthetic-cover.png")
				tracks[i].Album.PicURL = path
				for _, px := range []int{64, 96, 120, 240, 400, 600} {
					a.art.add(netease.Sized(path, px), arts[i])
				}
				a.art.add(netease.Sized(path, 600)+"#backdrop", arts[i])
			}
			a.pl.Cue(tracks)
			tt := ui.NewTester(a.view, w, h)
			tt.SetDark(dark)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			advance := func() {
				tt.Frame()
				a.browseShell.coverGlass.at = time.Now().Add(-2 * backdropFade)
				tt.Advance(1600 * time.Millisecond)
				tt.Frame()
			}
			advance()
			proof := func(label string, art *artwork) {
				t.Helper()
				a.browseShell.coverGlass.at = time.Now().Add(-2 * backdropFade)
				advance()
				pal := a.pal
				ref := newTestApp()
				ref.settings = a.settings
				ref.npArt = art
				ref.motion = motionOff
				ref.pal = pal
				// Compare against the same original brush at whole-window
				// coordinates. Sampling 2D cover pixels rules out faux flat
				// colors, repeated image stretching and independent alpha panes.
				field := ui.NewTester(func(c *ui.Context) {
					ref.drawSharedClassicBackdrop(c.Key("expected"))
				}, w, h)
				field.SetDark(dark)
				field.SetPreferences(ui.Preferences{ReduceMotion: true})
				field.Frame()
				got, want := tt.Image(), field.Image()
				coords := browseNavGeometry(w, h)
				s := float32(got.Bounds().Dx()) / w
				seamEnd := a.browseShell.seamW
				// The shared empty-library card is deliberately above the
				// field. Sample the exposed right margin, not the card.
				card, ok := tt.Find("曲库空态")
				if !ok || card.X+card.W >= 1172 {
					t.Fatalf("missing landing card or background sample occluded: %+v", card)
				}
				for _, x := range []float32{7, coords.rail - 3, coords.rail + 4, seamEnd - 4, seamEnd + 4, 1172} {
					for _, y := range []float32{410, 465, 525} {
						px, py := int(s*x), int(s*y)
						if gv, wv := got.RGBAAt(px, py), want.RGBAAt(px, py); gv != wv {
							t.Fatalf("%s continuous field mismatch at (%g,%g), got %v want %v", label, x, y, gv, wv)
						}
					}
				}
				// The left and right must be genuinely different samples
				// of the same continuous image.
				p, q := got.RGBAAt(int(7*s), int(465*s)), got.RGBAAt(int(1172*s), int(465*s))
				if p == q {
					t.Fatal("fixture painted flat instead of preserving the album color field")
				}
				t.Logf("%s left %v / right %v; every tested region equals full window", label, p, q)
				if dir := os.Getenv("WHALE_SPINE_FRAMES"); dir != "" {
					f, err := os.Create(filepath.Join(dir, "classic-continuous-"+name+"-"+label+".png"))
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, got)
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			proof("cover-a", arts[0])
			if err := tt.Click("切换到封面墙模式"); err != nil {
				t.Fatal(err)
			}
			advance()
			if !a.settings.BrowseWall || a.browseShell.coverGlass.shown != arts[0] {
				t.Fatal("mode did not retain playing cover")
			}
			a.pl.Cue(tracks[1:])
			advance()
			if a.browseShell.coverGlass.shown != arts[1] {
				t.Fatal("wall stopped following cue")
			}
			if err := tt.Click("切换到常规模式"); err != nil {
				t.Fatal(err)
			}
			proof("cover-b-return", arts[1])
			if a.settings.BrowseWall || a.pl.Playing() {
				t.Fatal("fixture unexpectedly changed mode or played audio")
			}
			a.settings.SidebarGlass = false
			advance()
			img := tt.Image()
			sx := float32(img.Bounds().Dx()) / w
			bg := a.pal.bg
			if q := img.RGBAAt(int(12*sx), int(465*sx)); q != (color.RGBA{R: bg.R, G: bg.G, B: bg.B, A: 255}) {
				t.Fatalf("sidebar glass override lost: %v", q)
			}
			a.settings.SidebarGlass = true
			a.settings.MainGlass = false
			advance()
			img = tt.Image()
			if q := img.RGBAAt(int(1172*sx), int(465*sx)); q != (color.RGBA{R: bg.R, G: bg.G, B: bg.B, A: 255}) {
				t.Fatalf("content glass override lost: %v", q)
			}
		})
	}
}
