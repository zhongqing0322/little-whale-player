package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func TestPosterPacking(t *testing.T) {
	for _, n := range []int{1, 2, 7, 8, 13, 30, 727, 10000} {
		for _, playing := range []int{0, n / 2, n - 1} {
			l := posterSheet(n, playing, 1200, 600, 1)
			used := map[[2]int]bool{}
			for i := range n {
				r := l.slot(i, playing)
				if i == playing && r.H != 2 {
					t.Fatal(r)
				}
				if l.groupAt(int(r.Y)/3*l.cols+int(r.X)/4) != i/spreadSize {
					t.Fatal(n, i, r)
				}
				for x := 0; x < int(r.W); x++ {
					for y := 0; y < int(r.H); y++ {
						cell := [2]int{int(r.X) + x, int(r.Y) + y}
						if used[cell] {
							t.Fatal(n, i, cell)
						}
						used[cell] = true
					}
				}
			}
		}
	}
}
func TestPosterInteractions(t *testing.T) {
	a, tt := wallStyleApp(t, 300, 0, false)
	s := &a.wallState.poster
	r := find(t, tt, "歌002")
	tt.ClickAt(r.X+11, r.Y+r.H/2)
	tt.Frame()
	if a.pl.Current().Name != "歌000" || s.pick != 2 {
		t.Fatalf("single click played a song or failed to select: current=%v pick=%d", a.pl.Current().Name, s.pick)
	}
	tt.Advance(time.Second)
	tt.Frame()
	r = find(t, tt, "歌002")
	if r.W < 300 || abs32(r.X+r.W/2-600) > 12 {
		t.Fatal("selected poster was not enlarged and centered", r)
	}
	if err := tt.Click("播放所选歌曲"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pl.Current().Name != "歌002" || s.pick != -1 {
		t.Fatalf("explicit play did not promote current track: current=%v pick=%d", a.pl.Current().Name, s.pick)
	}
	tt.Advance(time.Second)
	tt.Frame()
	r = find(t, tt, "歌002")
	drag(tt, r, -130, 200*time.Millisecond)
	if moved := find(t, tt, "歌002"); moved.X > r.X-100 || a.pl.Current().Name != "歌002" || !s.browsing {
		t.Fatal("drag", moved)
	}
	z, at := s.zoom, addPoint(s.shown, s.pan)
	tt.Wheel(600, 350, 0, 100)
	tt.Frame()
	if s.zoom != z || addPoint(s.shown, s.pan).Y >= at.Y-40 {
		t.Fatalf("ordinary wheel must pan, not zoom: zoom=%v offset=%v", s.zoom, addPoint(s.shown, s.pan))
	}
	tt.Pinch(600, 350, 1.2)
	tt.Frame()
	if s.zoom <= z {
		t.Fatal("pinch did not zoom", s.zoom)
	}
	// A track advance does not override the manual camera, but Locate does.
	at = addPoint(s.shown, s.pan)
	a.pl.Jump(258)
	tt.Frame()
	if addPoint(s.shown, s.pan) != at {
		t.Fatal("automatic playback stole the camera")
	}
	if err := tt.Click("定位到正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	r = find(t, tt, "歌258")
	if abs32(r.X+r.W/2-600) > 12 || s.browsing {
		t.Fatal("locate", r)
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Move(580, 400)
	tt.Frame()
	if tt.HasText("选歌") {
		t.Fatal("navigation visible away from top")
	}
	if _, ok := tt.Find("上一首"); !ok {
		t.Fatal("missing persistent dock")
	}
	tt.Move(190, 42)
	tt.Frame()
	findOnWall(t, tt, "歌020")
	r = find(t, tt, "歌020")
	if abs32(r.X+r.W/2-600) > 12 {
		t.Fatal(r)
	}
	tt.SetSize(860, 610)
	tt.SetScale(1.25)
	tt.Frame()
	if resized := find(t, tt, "歌020"); abs32(resized.X+resized.W/2-430) > 12 {
		t.Fatal("resize", resized)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Move(200, 42)
	tt.Frame()
	if err := tt.Click("切换到方格"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.wallState.grid || a.pl.Current().Name != "歌258" {
		t.Fatal("switch")
	}
}

func TestPosterEscapeAndSearchFocus(t *testing.T) {
	a, tt := wallStyleApp(t, 300, 0, false)
	s := &a.wallState.poster
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	r := find(t, tt, "歌002")
	tt.ClickAt(r.X+11, r.Y+r.H/2)
	tt.Frame()
	if s.pick != 2 || a.pl.Current().Name != "歌000" {
		t.Fatal("did not select a poster")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !a.wallState.find.open {
		t.Fatal("search did not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.wallState.find.open || s.pick != 2 || !a.nowPlaying {
		t.Fatal("Escape should close search before the selected poster")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.pick != -1 || !a.nowPlaying || a.pl.Current().Name != "歌000" {
		t.Fatal("Escape should collapse selection without closing Now Playing or switching tracks")
	}
	tt.Move(190, 42)
	tt.Frame()
	findOnWall(t, tt, "歌258")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	r = find(t, tt, "歌258")
	if a.pl.Current().Name != "歌258" || a.wallState.find.open || s.browsing || r.W < 300 || abs32(r.X+r.W/2-600) > 12 {
		t.Fatal("search Enter did not play and center the promoted poster", r)
	}
	// A second explicit play of the same track also returns to it.
	tt.Move(190, 42)
	tt.Frame()
	findOnWall(t, tt, "歌258")
	tt.Wheel(600, 350, 0, 150)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	r = find(t, tt, "歌258")
	if s.browsing || abs32(r.Y+r.H/2-400) > 12 || a.pl.Current().Name != "歌258" {
		t.Fatal("search Enter did not recenter the current song", r)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.nowPlaying {
		t.Fatal("Escape with no search or selection should close Now Playing")
	}
}

func TestPosterLoad(t *testing.T) {
	dir := os.Getenv("WHALE_POSTER_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a, tt := wallStyleApp(t, 10000, 5000, false)
	colors := []ui.Color{ui.RGB(232, 109, 88), ui.RGB(36, 78, 132), ui.RGB(245, 197, 87), ui.RGB(53, 165, 151), ui.RGB(121, 96, 169)}
	for i := range a.pl.Queue() {
		tr := &a.pl.Queue()[i]
		tr.Artists = []netease.Artist{{Name: "Whale Studio"}}
		url := fmt.Sprintf("poster%d", i%61)
		tr.Album.PicURL = url
		for _, size := range []int{240, 640} {
			key := netease.Sized(url, size)
			if a.art.art[key] == nil {
				a.art.art[key] = &artwork{bmp: solidBitmap(colors[i%5]), tint: colors[i%5]}
			}
		}
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	file, err := os.Create(filepath.Join(dir, "poster.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
	file.Close()
	// Measure one headless wall build and raster per step, without the tester
	// repeating pending animation frames of unrelated controls.
	frames := 0
	a.motion = motionFull
	isolated := ui.NewTester(func(c *ui.Context) {
		frames++
		a.posterWall(c, 1200, 800)
	}, 1200, 800)
	isolated.Frame()
	start := time.Now()
	frames = 0
	for range 40 {
		a.wallState.poster.pan.X -= 3
		isolated.Frame()
	}
	t.Logf("1200x800 offscreen poster pan: %d renders, %.2f fps", frames, float64(frames)/time.Since(start).Seconds())
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	start = time.Now()
	peak := 0
	for i := range 50 {
		idx := (i * 7919) % 10000
		a.pl.Jump(idx)
		tt.Frame()
		peak = max(peak, len(a.wallState.poster.hits))
		if a.pl.Current().ID != int64(idx+1) || peak > 100 {
			t.Fatal(idx, peak)
		}
	}
	t.Logf("50 jumps in %v, max %d visible cards", time.Since(start), peak)
}
