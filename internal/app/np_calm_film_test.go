package app

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// calmFrames runs Still w×h through calming and waking, a frame each
// 16 ms, and returns where the cover and the title were in each.
func calmFrames(t *testing.T, w, h int, film string) (linesOut, docks []ui.Rect) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "客客气气 COURTESY", Duration: 200000, Artists: []netease.Artist{{Name: "鹤 The Crane"}}}})
	var lines []lyrics.Line
	for i := 0; i < 20; i++ {
		lines = append(lines, lyrics.Line{At: time.Duration(i) * 4 * time.Second, Text: fmt.Sprintf("第 %d 句歌词在这里", i)})
	}
	a.pl.SetLyrics(lines)
	a.nowPlaying = true
	pointer := mygo.Point{X: 10, Y: 10}
	old := npCursor
	npCursor = func() mygo.Point { return pointer }
	defer func() { npCursor = old }()
	tt := ui.NewTester(a.view, w, h)
	tt.Move(float32(w)/2, float32(h)/2)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	var shots []*image.RGBA
	step := func(n int) {
		for i := 0; i < n; i++ {
			tt.Advance(32 * time.Millisecond)
			tt.Frame()
			r, ok := tt.Find(lines[0].Text)
			if !ok || r.W <= 0 || r.H <= 0 {
				t.Fatalf("centered lyric missing at calm frame %d", i)
			}
			dock := a.more.npImmersive.dockBox
			if dock.W <= 0 || dock.H <= 0 {
				t.Fatalf("capsule missing at calm frame %d", i)
			}
			linesOut, docks = append(linesOut, r), append(docks, dock)
			if film != "" && i%3 == 0 {
				img := tt.Image()
				cp := image.NewRGBA(img.Bounds())
				draw.Draw(cp, cp.Bounds(), img, image.Point{}, draw.Src)
				shots = append(shots, cp)
			}
		}
	}
	// Still: it calms after npCalmStill.
	step(int(npCalmStill/(32*time.Millisecond)) + 50)
	// Moved: it wakes.
	pointer = mygo.Point{X: 20, Y: 20}
	tt.Move(float32(w)/2+5, float32(h)/2)
	step(30)
	if film != "" {
		writeFilm(t, film, shots)
	}
	return
}

// writeFilm writes the frames side by side, four to a row, at half size.
func writeFilm(t *testing.T, path string, shots []*image.RGBA) {
	if len(shots) == 0 {
		return
	}
	b := shots[0].Bounds()
	cw, ch := b.Dx()/2, b.Dy()/2
	cols := 4
	rows := (len(shots) + cols - 1) / cols
	out := image.NewRGBA(image.Rect(0, 0, cw*cols, ch*rows))
	for i, s := range shots {
		x0, y0 := (i%cols)*cw, (i/cols)*ch
		for y := 0; y < ch; y++ {
			for x := 0; x < cw; x++ {
				out.Set(x0+x, y0+y, s.At(x*2, y*2))
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, out)
}

// Calming and waking move the cover and the title a little each frame:
// nothing jumps, at any size of window.
func TestNowPlayingCalmsSmoothly(t *testing.T) { checkCalmsSmoothly(t, 1200, 800) }

// The same in smaller windows, each a test of its own for testshard to deal
// out, as they are slow.
func TestNowPlayingCalmsSmoothlyMedium(t *testing.T) { checkCalmsSmoothly(t, 870, 575) }
func TestNowPlayingCalmsSmoothlyLow(t *testing.T)    { checkCalmsSmoothly(t, 900, 470) }
func TestNowPlayingCalmsSmoothlySmall(t *testing.T)  { checkCalmsSmoothly(t, 760, 420) }

func checkCalmsSmoothly(t *testing.T, w, h int) {
	dir := os.Getenv("CALM_FILM")
	film := ""
	if dir != "" {
		film = filepath.Join(dir, fmt.Sprintf("still-calm-%dx%d.png", w, h))
	}
	lines, docks := calmFrames(t, w, h, film)
	if len(lines) < 30 || len(lines) != len(docks) {
		t.Fatal("missing actual scene frame sequence")
	}
	anchor := lines[0]
	dock := docks[0]
	for i, r := range lines {
		if abs32(r.Y-anchor.Y) > 1 || abs32(r.X-anchor.X) > 1 || abs32(r.W-anchor.W) > 1 || abs32(r.H-anchor.H) > 1 {
			t.Fatalf("centered lyric reflowed while chrome idled/woke at frame %d: %+v vs %+v", i, r, anchor)
		}
		d := docks[i]
		if abs32(d.X+d.W/2-float32(w)/2) > 1 || abs32(d.Y+d.H-dock.Y-dock.H) > 1 || d.Y < 0 || d.Y+d.H > float32(h) {
			t.Fatalf("capsule jumped or escaped its fixed anchor at frame %d: %+v", i, d)
		}
	}
	t.Logf("%dx%d: %d real frames, no lyric reflow and fixed capsule", w, h, len(lines))
}

// Resizing the window moves the line sung only as far as the window
// changes: it does not jump.
func TestNowPlayingLyricsHoldWhileResized(t *testing.T) {
	if os.Getenv("CALM_RESIZE") == "" {
		t.Skip("slow; set CALM_RESIZE")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "客客气气 COURTESY", Duration: 200000, Artists: []netease.Artist{{Name: "鹤 The Crane"}}}})
	var lines []lyrics.Line
	for i := 0; i < 20; i++ {
		lines = append(lines, lyrics.Line{At: time.Duration(i) * 4 * time.Second, Text: fmt.Sprintf("第 %d 句歌词在这里", i)})
	}
	a.pl.SetLyrics(lines)
	a.nowPlaying = true
	old := npCursor
	npCursor = func() mygo.Point { return mygo.Point{} }
	defer func() { npCursor = old }()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Move(600, 400)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	var prev ui.Rect
	w, h := 1200, 800
	for i := 0; i < 90; i++ {
		w, h = w-5, h-4
		tt.SetSize(w, h)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		r, _ := tt.Find("第 0 句歌词在这里")
		cv, _ := tt.Find("专辑封面")
		if i > 0 && (abs32(r.Y-prev.Y) > 12 || abs32(r.X-prev.X) > 12) {
			t.Errorf("%dx%d: line 0 jumped %v → %v (cover %v)", w, h, prev, r, cv)
		}
		prev = r
	}
}

// Calm, the pointer is hidden over a line of lyrics too, which shows a
// hand, and the first click on one wakes the view rather than seeking.
func TestNowPlayingCalmHidesPointerEverywhere(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 200000}})
	var lines []lyrics.Line
	for i := 0; i < 12; i++ {
		lines = append(lines, lyrics.Line{At: time.Duration(i) * 4 * time.Second, Text: fmt.Sprintf("第 %d 句", i)})
	}
	a.pl.SetLyrics(lines)
	a.nowPlaying = true
	old := npCursor
	npCursor = func() mygo.Point { return mygo.Point{} }
	defer func() { npCursor = old }()
	tt := ui.NewTester(a.view, 1200, 800)
	settle(tt)
	r, ok := tt.Find("第 1 句")
	if !ok {
		t.Fatal("no line")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Move(x, y)
	tt.Frame()
	if tt.Cursor() == ui.CursorNone {
		t.Fatal("pointer hidden while awake")
	}
	for i := 0; i < 40; i++ {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if !a.more.npCalm.calm {
		t.Fatal("not calm after 4 s still")
	}
	if c := tt.Cursor(); c != ui.CursorNone {
		t.Fatalf("pointer over a line while calm is %v, want none", c)
	}
	tt.ClickAt(x, y)
	tt.Frame()
	if a.more.npCalm.calm {
		t.Error("a click did not wake the view")
	}
	if pos := a.pl.Position(); pos > time.Second {
		t.Errorf("the click went through to the line and seeked to %v", pos)
	}
}
