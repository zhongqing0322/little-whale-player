package app

import (
	"crypto/sha256"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Exercises the actual playback page at the native minimum window, with
// original synthetic lyrics and cached synthetic artwork. No audio engine
// is created, even when the visualizer changes styles or backgrounds.
func TestFoliaNativeMainStylesAndBackgrounds(t *testing.T) {
	lines := immersiveTestLines()
	lines[1].Translation = "Original subtitle fixture"
	lines[1].Roman = "Original romanization fixture"
	a, tracks := immersiveTestApp(t, false, lines, true)
	a.settings.Visualizer.Background = "common"
	a.settings.Visualizer.Static = true
	a.settings.Visualizer.SubtitleMode = "both"
	a.settings.Visualizer.Appearance = "light"
	a.pl.Seek(5 * time.Second)
	tt := immersiveStart(t, a, 1000, 650, false, true)
	styleFrames := map[[32]byte]string{}
	for _, mode := range []string{"classic", "still", "partita", "tilt", "monet"} {
		a.settings.Visualizer.Style = mode
		immersiveSettle(tt)
		im := tt.Image()
		h := sha256.Sum256(im.Pix)
		if before, ok := styleFrames[h]; ok {
			t.Fatalf("%s is merely the %s page", mode, before)
		}
		styleFrames[h] = mode
		if mode == "monet" {
			if !tt.HasText(tracks[0].Name) || !tt.HasText("专辑封面") {
				t.Fatalf("Monet poster metadata/portrait missing: %v", tt.Texts())
			}
		} else if tt.HasText("专辑封面") || tt.HasText("WHALE   /") || tt.HasText("LISTENING ROOM") {
			t.Fatalf("%s has the removed fixed cover masthead", mode)
		}
		if !tt.HasText(lines[1].Text) && mode != "monet" {
			t.Fatalf("%s did not render active lyric", mode)
		}
		if a.pl.Position() != 5*time.Second || a.pl.Playing() {
			t.Fatalf("%s changed paused position", mode)
		}
		immersiveShot(t, tt, "folio25-style-"+mode)
	}
	a.settings.Visualizer.Style = "monet"
	a.settings.Visualizer.Mirror = false
	immersiveSettle(tt)
	right := immersiveMustFind(t, tt, "专辑封面")
	a.settings.Visualizer.Mirror = true
	immersiveSettle(tt)
	left := immersiveMustFind(t, tt, "专辑封面")
	if left.X >= right.X-100 {
		t.Fatalf("mirror setting had no effect: %v → %v", right, left)
	}
	immersiveShot(t, tt, "folio25-monet-mirror")
	a.settings.Visualizer.Portrait = "none"
	immersiveSettle(tt)
	if tt.HasText("专辑封面") {
		t.Fatal("Monet portrait choice doesn't hide artwork")
	}
	a.settings.Visualizer.Style = "still"
	a.settings.Visualizer.ShowLyrics = false
	immersiveSettle(tt)
	if tt.HasText(lines[1].Text) {
		t.Fatal("show lyrics toggle ignored")
	}
	a.settings.Visualizer.ShowLyrics = true
	bgFrames := map[[32]byte]string{}
	for _, mode := range []string{"common", "latent", "monet", "nomand", "sora"} {
		a.settings.Visualizer.Background = mode
		immersiveSettle(tt)
		im := tt.Image()
		h := sha256.Sum256(im.Pix)
		if before, ok := bgFrames[h]; ok {
			t.Fatalf("%s background duplicates %s", mode, before)
		}
		bgFrames[h] = mode
		immersiveShot(t, tt, "folio25-bg-"+mode)
	}
	// Independent playback appearance, not the browsing window's theme.
	a.settings.Visualizer.Appearance = "dark"
	immersiveSettle(tt)
	if !a.foliaAppearance().Dark || a.pal.dark {
		t.Fatalf("playback appearance was coupled to browsing: look=%v browser=%v", a.foliaAppearance().Dark, a.pal.dark)
	}
	dark := tt.Image().RGBAAt(25, 200)
	a.settings.Visualizer.Appearance = "light"
	immersiveSettle(tt)
	light := tt.Image().RGBAAt(25, 200)
	if immersiveLuma(light)-immersiveLuma(dark) < 55 {
		t.Fatalf("appearance no visible effect: %v→%v", dark, light)
	}
	a.settings.Visualizer.ThemeSource = "custom"
	a.settings.Visualizer.CustomBackground = "#ead8cf"
	a.settings.Visualizer.CustomPrimary = "#302020"
	a.settings.Visualizer.CustomSecondary = "#6a4545"
	a.settings.Visualizer.CustomAccent = "#ad5757"
	a.settings.Visualizer.Transparent = true
	immersiveSettle(tt)
	if a.foliaAppearance().BG != ui.Hex("#ead8cf") {
		t.Fatal("custom colors not applied")
	}
	if a.pl.Position() != 5*time.Second || a.pl.Playing() {
		t.Fatal("appearance changed playback")
	}
	a.settings.Visualizer.Transparent = false
	a.settings.Visualizer.Scene = "cinema"
	immersiveSettle(tt)
	immersiveShot(t, tt, "folio25-cinema")
	if tt.Image().RGBAAt(10, 100) == light {
		t.Fatal("cinema did not create the visible auditorium")
	}
	t.Logf("rendered %d distinct main visualizer layouts, %d backgrounds, mirror and scene", len(styleFrames), len(bgFrames))
}

func TestFoliaNoLyricClassicDoesNotRecreateOldHero(t *testing.T) {
	for _, loaded := range []bool{false, true} {
		t.Run(fmt.Sprint(loaded), func(t *testing.T) {
			a, tracks := immersiveTestApp(t, true, nil, loaded)
			a.settings.Visualizer.Appearance = "dark"
			a.settings.Visualizer.Background = "common"
			a.settings.Visualizer.Style = "classic"
			tt := immersiveStart(t, a, 1000, 650, true, true)
			status := "等待歌词…"
			if loaded {
				status = "暂无歌词"
			}
			if !tt.HasText(status) || tt.HasText("专辑封面") {
				t.Fatalf("classic missing-lyrics state recreated cover: %v", tt.Texts())
			}
			immersiveShot(t, tt, fmt.Sprintf("folio25-no-lyrics-%v", loaded))
			// Only selecting the real Monet poster visualizer makes
			// its title/artwork composition available.
			a.settings.Visualizer.Style = "monet"
			a.settings.Visualizer.Portrait = "cover"
			immersiveSettle(tt)
			if !tt.HasText("专辑封面") || !tt.HasText(tracks[0].Name) {
				t.Fatal("Monet no-lyrics poster unavailable")
			}
			if a.pl.Playing() {
				t.Fatal("style change started audio")
			}
		})
	}
}

func colorDelta25(a, b color.RGBA) int {
	diff := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	return diff(a.R, b.R) + diff(a.G, b.G) + diff(a.B, b.B)
}

func TestFoliaCoverBackgroundHandoffAndStatic(t *testing.T) {
	a, tracks := immersiveTestApp(t, false, immersiveTestLines(), true)
	a.settings.Visualizer.Style = "still"
	a.settings.Visualizer.Background = "common"
	a.settings.Visualizer.ThemeSource = "cover"
	a.settings.Visualizer.Appearance = "dark"
	tt := immersiveStart(t, a, 1000, 650, true, false)
	sample := func() color.RGBA { return tt.Image().RGBAAt(81, 240) }
	before := sample()
	a.pl.Cue([]netease.Track{tracks[1]})
	a.comments.track = tracks[1].ID
	a.pl.SetLyrics(immersiveTestLines())
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	mid := sample()
	tt.Advance(time.Second)
	tt.Frame()
	after := sample()
	if colorDelta25(before, after) < 5 || mid == before || mid == after {
		t.Fatalf("cover handoff not visible: %v→%v→%v", before, mid, after)
	}
	a.settings.Visualizer.Static = true
	immersiveSettle(tt)
	first := sample()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if sample() != first {
		t.Fatal("paused static background kept changing")
	}
	immersiveShot(t, tt, "folio25-cover-handoff")
}

// Verify actual glyph geometry: mirroring Monet's rail changes both timed
// ink sweep and ordinary translated glyph alignment; huge unsplittable
// words fall back to wrapped native text instead of unplaced sprites.
func TestFoliaMirroredNativeWordsAndOversizedSpriteFallback(t *testing.T) {
	a, tracks := immersiveTestApp(t, false, immersiveTestLines(), true)
	line := lyrics.Line{At: time.Second, End: 4 * time.Second, Text: "合成文字", Translation: "Original", Words: []lyrics.Word{{Text: "合成", Start: time.Second, End: 2 * time.Second}, {Text: "文字", Start: 2 * time.Second, End: 4 * time.Second}}}
	tt := immersiveStart(t, a, 1000, 650, true, true)
	_ = tt
	cache := &foliaShapeCache{}
	left := a.foliaMeasure(cache, &tracks[0], 0, line, 530, 38, 650, false, true)
	right := a.foliaMeasure(cache, &tracks[0], 0, line, 530, 38, 650, false, true, true)
	if left.sweep == nil || right.sweep == nil {
		t.Fatal("timed native sweeps missing")
	}
	_, xl := left.sweep.sweepTo(0, .5)
	_, xr := right.sweep.sweepTo(0, .5)
	if xr-xl < 100 || left.main == right.main {
		t.Fatalf("mirrored timed ink not aligned right: %v → %v", xl, xr)
	}
	line.Text = strings.Repeat("测试文字", 120)
	line.Words = []lyrics.Word{{Text: line.Text, Start: line.At, End: line.End}}
	for _, mode := range []string{"classic", "partita", "tilt"} {
		plan := a.foliaSpritePlan(&foliaSpriteCache{}, &tracks[0], mode, line, ui.Rect{W: 440, H: 260}, 65)
		if len(plan.items) != 0 {
			t.Fatalf("%s retained oversized/incomplete glyph placement", mode)
		}
	}
}

// A real entry to the user's new default, with two silent synthetic
// album images. Verify cover extraction is independent of preset,
// and that the new Monet-only choices alter actual native pixels/bounds.
func TestFolia27MonetDefaultCoverThemeAndRenderer(t *testing.T) {
	a, tracks := immersiveTestApp(t, true, immersiveTestLines(), true)
	tt := immersiveStart(t, a, 1200, 760, false, true)
	v := &a.settings.Visualizer
	if v.Style != "monet" || v.Background != "monet" || v.ThemeSource != "cover" || v.MonetPortraitStyle != "square" {
		t.Fatalf("incorrect default %+v", *v)
	}
	cover := immersiveMustFind(t, tt, "专辑封面")
	if abs32(cover.W-cover.H) > 2 || cover.X < 600 {
		t.Fatalf("native default not square and right positioned: %v", cover)
	}
	before := a.foliaAppearance()
	px := func() color.RGBA { return tt.Image().RGBAAt(1120, 100) }
	beforePixel := px()
	v.ThemePreset = "rose"
	immersiveSettle(tt)
	if a.foliaAppearance() != before || px() != beforePixel {
		t.Fatal("cover source still mixed fixed preset")
	}
	immersiveShot(t, tt, "monet27-default-cover-a")
	a.pl.Cue(tracks[1:])
	a.comments.track = tracks[1].ID
	a.pl.SetLyrics(immersiveTestLines())
	immersiveSettle(tt)
	after := a.foliaAppearance()
	if before.BG == after.BG || before.Accent == after.Accent || before.Ink == after.Ink || px() == beforePixel {
		t.Fatalf("extracted cover theme failed to update: %+v -> %+v", before, after)
	}
	immersiveShot(t, tt, "monet27-default-cover-b")
	full := sha256.Sum256(tt.Image().Pix)
	v.MonetBGLayout = "half-pane-gradient"
	immersiveSettle(tt)
	half := sha256.Sum256(tt.Image().Pix)
	if full == half {
		t.Fatal("half pane is a fake toggle")
	}
	v.MonetStreaks = false
	immersiveSettle(tt)
	without := sha256.Sum256(tt.Image().Pix)
	if half == without {
		t.Fatal("streaks toggle produced no visual change")
	}
	immersiveShot(t, tt, "monet27-half-no-streak")
	v.MonetPortraitStyle = "rectangular"
	v.MonetHanger = "always"
	immersiveSettle(tt)
	rect := immersiveMustFind(t, tt, "专辑封面")
	if abs32(rect.W/rect.H-.74) > .04 {
		t.Fatalf("rectangular print aspect %v", rect)
	}
	grip := immersiveMustFind(t, tt, "立绘拖动条")
	gx, gy := grip.X+grip.W/2, grip.Y+grip.H*.72
	tt.Press(gx, gy)
	tt.Move(gx-46, gy)
	tt.Advance(60 * time.Millisecond)
	tt.Move(gx-86, gy)
	tt.Release(gx-86, gy)
	immersiveSettle(tt)
	moved := immersiveMustFind(t, tt, "专辑封面")
	if moved.X >= rect.X-18 || v.MonetOffset > -18 {
		t.Fatalf("native portrait drag not persisted: %v -> %v, stored %v", rect, moved, v.MonetOffset)
	}
	immersiveShot(t, tt, "monet27-rect-dragged")
	if a.pl.Playing() {
		t.Fatal("visual preferences started audio")
	}
	for i := 0; i < 150; i++ {
		base := ui.Rect{W: 1200, H: 760}
		r := foliaMonetDriftRect(base, float64(i))
		if r.X > 0 || r.Y > 0 || r.X+r.W < base.W || r.Y+r.H < base.H {
			t.Fatal("cached drift revealed an edge")
		}
	}
	if foliaMonetDriftRect(ui.Rect{W: 1200, H: 760}, 0) == foliaMonetDriftRect(ui.Rect{W: 1200, H: 760}, 12) {
		t.Fatal("drift transform is static")
	}
}
