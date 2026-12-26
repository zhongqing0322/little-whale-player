package app

import (
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// Tests the actual native view, not just palette values. Synthetic solid
// covers are seeded locally; Cue never plays audio or signs into a provider.
func TestBookPlayingCoverAcrossBrowsers(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			a.settings.Accent = "#b682a1"
			a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
			a.route = browseLanding(browseLocal)
			a.browseShell.folded = false
			tracks := []netease.Track{{ID: 19100, Name: "Coral", Duration: 90000}, {ID: 19200, Name: "Cobalt", Duration: 120000}}
			arts := make([]*artwork, 2)
			for i, col := range []color.RGBA{{R: 221, G: 61, B: 51, A: 255}, {R: 42, G: 81, B: 226, A: 255}} {
				path := writeSolidPNG(t, t.TempDir(), tracks[i].Name+".png", col)
				tracks[i].Album.PicURL = path
				b := ui.NewBitmap(solidImage(col))
				art := &artwork{bmp: b, backdrop: b, tint: ui.RGB(col.R, col.G, col.B), light: .45, used: time.Now(), size: 1}
				arts[i] = art
				for _, px := range []int{64, 96, 120, 240, 400, 600} {
					a.art.add(netease.Sized(path, px), art)
				}
				a.art.add(netease.Sized(path, 600)+"#backdrop", art)
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetDark(dark)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			sample := func(label string) [2]color.RGBA {
				t.Helper()
				tt.Frame()
				a.browseShell.coverGlass.at = time.Now().Add(-2 * backdropFade)
				tt.Advance(1600 * time.Millisecond)
				tt.Frame()
				img := tt.Image()
				s := float32(img.Bounds().Dx()) / 1200
				x, w := a.browseShell.seamX, a.browseShell.seamW
				if w < 150 {
					t.Fatalf("missing expanded physical seam: x=%g w=%g", x, w)
				}
				g := browseNavGeometry(1200, 780)
				colors := [2]color.RGBA{img.RGBAAt(int((x+4)*s), int(390*s)), img.RGBAAt(int((x+g.rail+3)*s), int(390*s))}
				// Verify the foreground actually used by the original folder row.
				for _, bg := range colors {
					l := func(col ui.Color) float64 {
						component := func(u uint8) float64 {
							v := float64(u) / 255
							if v <= .04045 {
								return v / 12.92
							}
							return math.Pow((v+.055)/1.055, 2.4)
						}
						return .2126*component(col.R) + .7152*component(col.G) + .0722*component(col.B)
					}
					ink, ground := l(a.pal.text), l(ui.RGB(bg.R, bg.G, bg.B))
					if (max(ink, ground)+.05)/(min(ink, ground)+.05) < 4.5 {
						t.Fatalf("insufficient folder name contrast %+v on %+v", a.pal.text, bg)
					}
				}
				if dir := os.Getenv("WHALE_SPINE_FRAMES"); dir != "" {
					f, err := os.Create(filepath.Join(dir, "spine-"+name+"-"+label+".png"))
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, img)
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
				t.Logf("%s rail=%v panel=%v", label, colors[0], colors[1])
				return colors
			}
			idle := sample("idle")
			if idle[0] != idle[1] || idle[1] != (color.RGBA{R: a.pal.bg.R, G: a.pal.bg.G, B: a.pal.bg.B, A: 255}) {
				t.Fatalf("idle not the listener's common theme: %+v, %+v", idle, a.pal.bg)
			}
			a.pl.Cue(tracks)
			red := sample("classic-coral")
			if a.browseShell.coverGlass.shown != arts[0] {
				t.Fatal("not the cued cover")
			}
			if err := tt.Click("切换到封面墙模式"); err != nil {
				t.Fatal(err)
			}
			wall := sample("wall-coral")
			if a.browseShell.coverGlass.shown != arts[0] {
				t.Fatalf("mode switch replaced the playing cover: %+v", a.browseShell.coverGlass)
			}
			for _, c := range wall {
				if int(c.R)-int(c.B) < 14 {
					t.Fatalf("wall lost the playing red color: %v", wall)
				}
			}
			a.bili.openID = 100
			a.bili.tracks = testLibraryWallTracks(48)
			a.bili.folderTotal = len(a.bili.tracks)
			a.route = route{page: pageBiliFolder, id: 100}
			browsed := sample("wall-browse")
			if browsed != wall {
				t.Fatalf("navigation recolored the playing cover: %v -> %v", wall, browsed)
			}
			a.pl.Cue(tracks[1:])
			blue := sample("wall-cobalt")
			for i := range red {
				if int(red[i].R)-int(red[i].B) < 14 || int(blue[i].B)-int(blue[i].R) < 14 {
					t.Fatalf("panel %d failed to follow both actual cover hues: red %v blue %v", i, red[i], blue[i])
				}
			}
			if a.pl.Playing() {
				t.Fatal("native render fixture must remain silent")
			}
			a.settings.SidebarGlass = false
			back := sample("glass-off")
			if back[1] != (color.RGBA{R: a.pal.sidebar.R, G: a.pal.sidebar.G, B: a.pal.sidebar.B, A: 255}) {
				t.Fatalf("disabled wall glass didn't restore chosen sidebar theme: %+v, %+v", back, a.pal.sidebar)
			}
		})
	}
}

// Sample three rendered frames across an actual cover change. Native animation
// time is stepped for the tint, and the backdrop clock is placed in the
// requested part of its 700ms transition rather than sleeping in the test.
func TestBookCoverCrossfade(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	mk := func(c color.RGBA) *artwork {
		b := ui.NewBitmap(solidImage(c))
		return &artwork{tint: ui.RGB(c.R, c.G, c.B), backdrop: b, light: .5}
	}
	red, blue := mk(color.RGBA{R: 224, G: 40, B: 52, A: 255}), mk(color.RGBA{R: 32, G: 65, B: 222, A: 255})
	a.npArt = red
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionFull
		ui.Box(c).Fill().Background(a.pal.sidebar).Children(func() { a.paintSpineCover(c.Key("cover")) })
	}, 160, 180)
	tt.SetDark(true)
	tt.Frame()
	at := func(dt time.Duration) color.RGBA {
		a.browseShell.coverGlass.at = time.Now().Add(-dt)
		tt.Frame()
		return tt.Image().RGBAAt(70, 90)
	}
	begin := at(2 * backdropFade)
	a.npArt = blue
	tt.Frame()
	if a.browseShell.coverGlass.before != red || a.browseShell.coverGlass.shown != blue {
		t.Fatal("missing cached old/new pair")
	}
	mid := at(backdropFade / 3)
	tt.Advance(2 * backdropFade)
	end := at(2 * backdropFade)
	if !(begin.R > mid.R && mid.R > end.R && begin.B < mid.B && mid.B < end.B) {
		t.Fatalf("not a continuous red -> blue transition: %v -> %v -> %v", begin, mid, end)
	}
	t.Logf("real 700ms brush, old → intermediate → new: %v → %v → %v", begin, mid, end)
}
