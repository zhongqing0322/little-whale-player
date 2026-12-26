package app

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

// An original non-square, synthetic art print and local metadata. These
// tests cue tracks without an audio backend or a network account.
func immersiveTestApp(t *testing.T, wall bool, lines []lyrics.Line, loaded bool) (*app, []netease.Track) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.BrowseWall = wall
	a.settings.ModeOnboardPending = false
	a.settings.NpCalm = false
	a.settings.HotComments = false
	a.settings.NpLight = false
	a.settings.Appearance = "system"
	a.wh.loaded, a.bili.loaded, a.qql.loaded, a.lib.loaded, a.dl.loaded = true, true, true, true, true
	a.wh.lib = &whale.Library{}
	a.route = browseLanding(browseLocal)
	tracks := make([]netease.Track, 2)
	for i := range tracks {
		tint := ui.RGB(140, 89, 145)
		if i == 1 {
			tint = ui.RGB(56, 116, 198)
		}
		im := image.NewRGBA(image.Rect(0, 0, 480, 340))
		for y := range 340 {
			for x := range 480 {
				u, v := float64(x)/479, float64(y)/339
				band := max(0., 1-math.Abs(v-(.5+.13*math.Sin(u*7)))*8)
				c := color.RGBA{R: uint8(float64(tint.R)*(.6+.4*u) + band*46),
					G: uint8(float64(tint.G)*(.6+.4*v) + band*34), B: uint8(float64(tint.B)*(.56+.44*u) + band*48), A: 255}
				// The narrow outer rails prove none of the art is cropped.
				if x < 8 || x >= 472 {
					c = color.RGBA{R: 244, G: 209, B: 112, A: 255}
				}
				im.SetRGBA(x, y, c)
			}
		}
		back := image.NewRGBA(image.Rect(0, 0, 48, 48))
		for y := range 48 {
			for x := range 48 {
				back.SetRGBA(x, y, color.RGBA{R: tint.R, G: tint.G, B: tint.B, A: 255})
			}
		}
		bm := ui.NewBitmap(im)
		art := &artwork{bmp: bm, backdrop: ui.NewBitmap(back), tint: tint, palette: []ui.Color{tint}, light: .54, size: 1, used: time.Now()}
		name := filepath.Join(t.TempDir(), fmt.Sprintf("silent-art-%d.png", i))
		tracks[i] = netease.Track{ID: -9300 - int64(i), Name: fmt.Sprintf("玻璃海岸 · %02d", i+1), Artists: []netease.Artist{{Name: "视觉测试作者"}}, Duration: 60000,
			Album: netease.Album{Name: "合成封面", PicURL: name}, LocalPath: filepath.Join(t.TempDir(), "never-play-audio")}
		for _, px := range []int{64, 80, 96, 120, 240, 400, 600, 640} {
			a.art.add(netease.Sized(name, px), art)
		}
		a.art.add(netease.Sized(name, 600)+"#backdrop", art)
	}
	a.pl.Cue(tracks)
	a.comments.track = tracks[0].ID
	if loaded {
		a.pl.SetLyrics(lines)
	}
	return a, tracks
}

func immersiveTestLines() []lyrics.Line {
	var out []lyrics.Line
	for i, txt := range []string{"纸鹤掠过窗边", "灯火落在静水", "微风翻过书页", "把这段光留住", "试试不同的句子"} {
		l := lyrics.Line{At: time.Duration(i) * 4 * time.Second, End: time.Duration(i*4+3) * time.Second, Text: txt, Timed: true}
		for j, r := range []rune(txt) {
			start := l.At + time.Duration(j)*400*time.Millisecond
			l.Words = append(l.Words, lyrics.Word{Text: string(r), Start: start, End: start + 400*time.Millisecond})
		}
		out = append(out, l)
	}
	return out
}

func immersiveStart(t *testing.T, a *app, w, h int, dark, reduce bool) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(a.view, w, h)
	tt.SetDark(dark)
	tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
	tt.Move(float32(w)*.5, float32(h)-22)
	immersiveSettle(tt)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatalf("actual open-player entry: %v", err)
	}
	tt.Move(float32(w)*.1, float32(h)*.20)
	immersiveSettle(tt)
	if !a.nowPlaying || !a.npImmersiveActive() {
		t.Fatal("not in the shared immersive scene")
	}
	return tt
}

func immersiveSettle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
}

func immersiveShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("WHALE_IMMERSIVE_FRAMES")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}

func immersiveMustFind(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("missing native label %q (%+v), texts=%v", label, r, tt.Texts())
	}
	return r
}

func immersiveLuma(c color.RGBA) float64 {
	return float64(c.R)*.2126 + float64(c.G)*.7152 + float64(c.B)*.0722
}

func immersiveCountInk(tt *ui.Tester, r ui.Rect, w, h int, dark bool) (count int, cx float64) {
	im := tt.Image()
	sx, sy := float64(im.Bounds().Dx())/float64(w), float64(im.Bounds().Dy())/float64(h)
	for y := max(0, int(float64(r.Y)*sy)); y < min(im.Bounds().Dy(), int(float64(r.Y+r.H)*sy)); y++ {
		for x := max(0, int(float64(r.X)*sx)); x < min(im.Bounds().Dx(), int(float64(r.X+r.W)*sx)); x++ {
			l := immersiveLuma(im.RGBAAt(x, y))
			if !dark && l < 90 || dark && l > 185 {
				count++
				cx += float64(x) / sx
			}
		}
	}
	if count > 0 {
		cx /= float64(count)
	}
	return
}

func TestImmersiveStillSceneFromBothBrowseEntries(t *testing.T) {
	const w, h = 1400, 900
	for _, wall := range []bool{false, true} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("wall=%v/dark=%v", wall, dark), func(t *testing.T) {
				lines := immersiveTestLines()
				a, _ := immersiveTestApp(t, wall, lines, true)
				a.settings.Visualizer.Style = "still"
				a.settings.Visualizer.Background = "common"
				a.pl.Seek(4*time.Second + 900*time.Millisecond)
				tt := immersiveStart(t, a, w, h, dark, false)
				active := immersiveMustFind(t, tt, lines[1].Text)
				prev := immersiveMustFind(t, tt, lines[0].Text)
				next := immersiveMustFind(t, tt, lines[2].Text)
				center := func(r ui.Rect) float32 { return r.Y + r.H/2 }
				if prev.Y+prev.H >= active.Y || active.Y+active.H >= next.Y {
					t.Fatalf("overlap: prev=%+v active=%+v next=%+v", prev, active, next)
				}
				if math.Abs(float64(active.X+active.W/2-w/2)) > 2 || math.Abs(float64(center(active)-h*.46)) > 33 {
					t.Fatalf("active lyric not at visual center: %+v", active)
				}
				if tt.HasText("WHALE   /") || tt.HasText("LISTENING ROOM") || tt.HasText("COVER") || tt.HasText(lines[3].Text) || tt.HasText("专辑封面") {
					t.Fatalf("default scene still shows old workbench or more than three lyric rows: %v", tt.Texts())
				}
				// Real, painted glyphs should be on the centered stage, not
				// just a placeholder node with the expected accessibility label.
				count, cx := immersiveCountInk(tt, active, w, h, dark)
				if count < 60 || math.Abs(cx-w/2) > 110 {
					t.Fatalf("active glyph paint missing/off-center: count=%d x=%g", count, cx)
				}
				immersiveShot(t, tt, fmt.Sprintf("still-wall%v-dark%v", wall, dark))
				a.pl.Seek(4*time.Second + 2300*time.Millisecond)
				immersiveSettle(tt)
				more, _ := immersiveCountInk(tt, immersiveMustFind(t, tt, lines[1].Text), w, h, dark)
				if more <= count {
					t.Fatalf("measured word fill did not advance: %d -> %d", count, more)
				}
				// A native click on the next line seeks to that lyric's
				// actual timestamp. There is no audio backend in this fixture.
				if err := tt.Click(lines[2].Text); err != nil {
					t.Fatal(err)
				}
				immersiveSettle(tt)
				if a.pl.Position() != lines[2].At {
					t.Fatalf("line click didn't seek: %v", a.pl.Position())
				}
				r := immersiveMustFind(t, tt, lines[2].Text)
				if math.Abs(float64(center(r)-center(active))) > 2 {
					t.Fatalf("new active lyric moved the focus rail: %+v then %+v", active, r)
				}
				immersiveShot(t, tt, fmt.Sprintf("still-seek-wall%v-dark%v", wall, dark))
			})
		}
	}
}

func TestImmersiveStillLongLinesNarrowReducedMotion(t *testing.T) {
	lines := immersiveTestLines()
	lines[1].Text = strings.Repeat("折好的纸船在安静的湖上慢慢地漂着，", 5)
	lines[1].Translation = "This is a synthetic long-line placement test with the original subtitle."
	lines[1].Words = nil
	lines[1].Timed = false
	a, _ := immersiveTestApp(t, false, lines, true)
	a.settings.Visualizer.Style = "still"
	a.settings.Visualizer.Background = "common"
	a.settings.LyricScale = 1.6
	a.pl.Seek(5 * time.Second)
	const w, h = 880, 580
	tt := immersiveStart(t, a, w, h, false, true)
	prev := immersiveMustFind(t, tt, lines[0].Text)
	main := immersiveMustFind(t, tt, lines[1].Text)
	next := immersiveMustFind(t, tt, lines[2].Text)
	if !tt.HasText(lines[1].Translation) || prev.Y < 0 || prev.Y+prev.H >= main.Y || main.Y+main.H >= next.Y || next.Y+next.H > h-90 {
		t.Fatalf("narrow/large-font rows overlap/clip: prev=%+v current=%+v next=%+v", prev, main, next)
	}
	immersiveShot(t, tt, "still-long-narrow")
	a.settings.LyricTrans = false
	a.settings.LyricRoman = true
	a.settings.Visualizer.SubtitleMode = "romanization"
	lines[1].Roman = "Synthetic romanization"
	a.pl.SetLyrics(lines)
	immersiveSettle(tt)
	if !tt.HasText(lines[1].Roman) || tt.HasText(lines[1].Translation) {
		t.Fatal("subtitle preference was ignored")
	}
	immersiveShot(t, tt, "still-roman-narrow")
}

// The former default centered portrait test was superseded by the
// explicitly selected Folia visualizers. TestFoliaNoLyricClassicDoesNotRecreateOldHero
// covers the current no-lyrics contract, and TestFoliaCoverBackgroundHandoffAndStatic
// retains the real color handoff assertion.
func TestImmersiveSlotGeometryNoOverlap(t *testing.T) {
	for _, h := range []float32{190, 350, 720} {
		for _, heights := range [][3]float32{{44, 60, 52}, {120, 300, 160}, {420, 900, 440}} {
			s := [3]immersiveLineSlot{}
			for i := range s {
				s[i].measure.height = heights[i]
			}
			placeImmersiveLines(&s, h, 14)
			top := func(i int) float32 { return s[i].center - s[i].measure.height*s[i].scale/2 }
			bottom := func(i int) float32 { return s[i].center + s[i].measure.height*s[i].scale/2 }
			if top(0) < -.001 || bottom(2) > h+.001 || bottom(0) > top(1) || bottom(1) > top(2) || s[1].center != h/2 {
				t.Fatalf("invalid measured slots at %g %+v: %+v", h, heights, s)
			}
		}
	}
}
