package app

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
)

func transportFixturePreset(a *app, kind transportSurfaceKind) {
	s := &a.settings
	s.GlobalGlass, s.MainGlass, s.SidebarGlass, s.LiquidGlass, s.GlassPanels = false, false, false, false, false
	s.BarFrost, s.PowerSaver, s.opaque = false, false, false
	switch kind {
	case transportFrosted:
		s.MainGlass, s.SidebarGlass, s.LiquidGlass, s.GlassPanels = true, true, true, true
	case transportLiquid:
		s.GlobalGlass = true
	}
}

func transportPixelDifference(a, b *image.RGBA, r image.Rectangle) float64 {
	var sum, n int
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c, d := a.RGBAAt(x, y), b.RGBAAt(x, y)
			abs := func(v int) int { return max(v, -v) }
			sum += abs(int(c.R)-int(d.R)) + abs(int(c.G)-int(d.G)) + abs(int(c.B)-int(d.B))
			n += 3
		}
	}
	return float64(sum) / float64(max(1, n))
}

// A real backdrop with two differently colored panes, then the exact
// production material. The solid must be solid, frosted must sample
// both panes but retain tint, liquid controls must affect the real pixels.
func TestTransportMaterialActuallyComposites(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprint(dark), func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.npArt = &artwork{tint: ui.RGB(145, 92, 190)}
			bg := ui.Hex("#e8edf2")
			if dark {
				bg = ui.Hex("#14253b")
			}
			tt := ui.NewTester(func(c *ui.Context) {
				c.Root().Background(bg).Children(func() {
					ui.Box(c.Key("warm")).Absolute().Left(0).Top(0).Size(180, 160).Background(ui.RGB(225, 94, 44))
					ui.Box(c.Key("cool")).Absolute().Right(0).Top(0).Size(180, 160).Background(ui.RGB(30, 110, 218))
					// A fine stripe through the rim proves genuine refraction.
					for i := range 18 {
						ui.Box(c.Key(i)).Absolute().Left(float32(i*20)).Top(0).Size(3, 160).Background(ui.RGB(10, 22, 40))
					}
					e := ui.Box(c.Key("material")).Absolute().Left(30).Top(28).Size(300, 104)
					a.paintTransportSurface(e, dark, bg, 52, 1, true)
				})
			}, 360, 160)
			tt.SetDark(dark)
			shot := func() *image.RGBA { tt.Frame(); return tt.Image() }
			transportFixturePreset(a, transportSolid)
			flat := shot()
			if flat.RGBAAt(100, 80) != flat.RGBAAt(250, 80) {
				t.Fatal("solid material reads from backdrop")
			}
			transportFixturePreset(a, transportFrosted)
			frost := shot()
			if frost.RGBAAt(100, 80) == frost.RGBAAt(250, 80) {
				t.Fatal("frost became a fake opaque color")
			}
			if delta := transportPixelDifference(flat, frost, image.Rect(76, 55, 280, 110)); delta < 5 {
				t.Fatalf("cover tint / blur not actually visible, delta %.2f", delta)
			}
			a.npArt.tint = ui.RGB(35, 203, 90)
			frostChanged := shot()
			if delta := transportPixelDifference(frost, frostChanged, image.Rect(76, 55, 280, 110)); delta < 5 {
				t.Fatalf("actual playing-cover hue not applied, delta %.2f", delta)
			}
			transportFixturePreset(a, transportLiquid)
			a.settings.GlassClear, a.settings.GlassBend = .1, .15
			a.settings.GlassClearDark = new(.1)
			lensA := shot()
			a.settings.GlassClear, a.settings.GlassBend = .92, .98
			a.settings.GlassClearDark = new(.92)
			lensB := shot()
			if delta := transportPixelDifference(lensA, lensB, image.Rect(44, 40, 316, 120)); delta < 3 {
				t.Fatalf("liquid clarity/bend controls don't affect pixels, delta %.2f", delta)
			}
			a.settings.PowerSaver = true
			power := shot()
			if transportPixelDifference(flat, power, image.Rect(78, 50, 282, 110)) != 0 {
				t.Fatal("power saver did not remove backdrop effect")
			}
			a.settings.PowerSaver = false
			a.sysOpaque = true
			systemOpaque := shot()
			if transportPixelDifference(flat, systemOpaque, image.Rect(78, 50, 282, 110)) != 0 {
				t.Fatal("system transparency-off not honored")
			}
			a.settings.IgnoreSystemTransparency = true
			ignored := shot()
			if transportPixelDifference(flat, ignored, image.Rect(78, 50, 282, 110)) < 3 {
				t.Fatal("explicit system transparency override not honored")
			}
		})
	}
}

// Production view (classic wide, classic narrow, poster, immersive).
// All presets use identical geometry; actual visible capsule pixels
// change without a fake sample swatch or an actual user/media session.
func TestTransportMaterialNativeThreeModes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, mode := range []string{"classic", "classic-narrow", "poster", "playback"} {
			t.Run(fmt.Sprintf("%s/%v", mode, dark), func(t *testing.T) {
				a, _ := immersiveTestApp(t, mode == "poster" || mode == "playback", immersiveTestLines(), true)
				a.settings.Visualizer.Style = "monet"
				a.settings.Visualizer.Background = "monet"
				a.settings.Visualizer.Static = true
				a.settings.Visualizer.ThemeSource = "cover"
				a.settings.Motion = "off"
				a.bili.profile = bilibili.Profile{LoggedIn: true}
				a.route = route{page: pageBiliFolder, id: 27}
				a.bili.openID, a.bili.openName, a.bili.folderTotal = 27, "Original color specimens", 16
				a.bili.folders = []bilibili.Folder{{ID: 27, Name: a.bili.openName, Count: 16}}
				a.bili.tracks, a.bili.tracksLoaded = testLibraryWallTracks(16), true
				for i := range 8 {
					u := fmt.Sprintf("transport-background-sleeve-%d", i)
					a.art.art[u] = &artwork{bmp: fixtureWallArt(i), tint: libraryWallTones[i]}
				}
				for i := range a.bili.tracks {
					a.bili.tracks[i].Album.PicURL = fmt.Sprintf("transport-background-sleeve-%d", i%8)
				}
				w, h := 1440, 900
				if mode == "classic-narrow" {
					w, h = 820, 680
				}
				transportFixturePreset(a, transportSolid)
				tt := ui.NewTester(a.view, w, h)
				tt.SetDark(dark)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				if mode == "playback" {
					// Real click out of the poster capsule to playback.
					tt.Move(float32(w)*.5, float32(h)-46)
					immersiveSettle(tt)
					if err := tt.Click("\u6253\u5f00\u6b63\u5728\u64ad\u653e"); err != nil {
						t.Fatal(err)
					}
					immersiveSettle(tt)
					if !a.nowPlaying || !a.npImmersiveActive() {
						t.Fatal("not in actual playback")
					}
				}
				tt.Move(float32(w)*.5, float32(h)-46)
				immersiveSettle(tt)
				rect := func() ui.Rect {
					if mode == "playback" {
						return a.more.npImmersive.dockBox
					}
					return a.barBox
				}
				want := rect()
				if want.W < 130 || want.H < 30 {
					t.Fatalf("native transport not mounted: %+v", want)
				}
				pixels := image.Rect(int(want.X+want.W*.20), int(want.Y+4), int(want.X+want.W*.80), int(want.Y+11))
				flat := tt.Image()
				immersiveShot(t, tt, fmt.Sprintf("material-%s-%v-flat", mode, dark))
				transportFixturePreset(a, transportFrosted)
				immersiveSettle(tt)
				frost := tt.Image()
				if got := rect(); got != want {
					t.Fatalf("cover changed capsule geometry: %+v -> %+v", want, got)
				}
				transportFixturePreset(a, transportLiquid)
				immersiveSettle(tt)
				lens := tt.Image()
				if got := rect(); got != want {
					t.Fatalf("liquid changed capsule geometry: %+v -> %+v", want, got)
				}
				for _, v := range []struct {
					name string
					a, b *image.RGBA
				}{{"flat/frost", flat, frost}, {"frost/lens", frost, lens}, {"flat/lens", flat, lens}} {
					delta := transportPixelDifference(v.a, v.b, pixels)
					t.Logf("%s native interior delta %.2f", v.name, delta)
					if delta < 1.5 {
						t.Fatalf("%s material does not actually change capsule pixels", v.name)
					}
				}
				immersiveShot(t, tt, fmt.Sprintf("material-%s-%v-liquid", mode, dark))
				transportFixturePreset(a, transportFrosted)
				immersiveSettle(tt)
				immersiveShot(t, tt, fmt.Sprintf("material-%s-%v-cover", mode, dark))
				if a.pl.Playing() {
					t.Fatal("material changes started audio")
				}
			})
		}
	}
}

func TestTransportPresetSelectionPersistsActualMaterial(t *testing.T) {
	a, _ := immersiveTestApp(t, true, nil, true)
	a.settingsView.open, a.settingsView.tab = true, settingsAppearance
	a.settingsView.query = "\u6750\u8d28"
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	immersiveSettle(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		immersiveSettle(tt)
	}
	for _, v := range []struct {
		label string
		kind  transportSurfaceKind
	}{
		{"\u6750\u8d28\uff1a\u7eaf\u8272", transportSolid},
		{"\u6750\u8d28\uff1a\u5c01\u9762\u8272", transportFrosted},
		{"\u6750\u8d28\uff1a\u6db2\u6001\u73bb\u7483", transportLiquid},
	} {
		click(v.label)
		if v.kind == transportLiquid {
			if !a.settingsView.confirmGlass {
				t.Fatal("global glass did not ask first")
			}
			click("\u786e\u8ba4\u5f00\u542f")
		}
		if got := a.transportLook(false, a.pal.bg, 1).kind; got != v.kind {
			t.Fatalf("actual settings choice did not drive renderer: %v != %v", got, v.kind)
		}
		// Use the same startup load as the app and resolve again, not a
		// separate manually assembled material state.
		a.settings = loadSettingsFrom(a.settings.path)
		if got := a.transportLook(false, a.pal.bg, 1).kind; got != v.kind {
			t.Fatalf("startup material changed after persistence: %v != %v", got, v.kind)
		}
	}
}
