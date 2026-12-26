package app

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// A synthetic artwork and entirely fabricated lyric lines: the preview
// never fetches a real track, private cover, or playback history.
func studioFixture(lyrical bool) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.NpCalm = false
	a.settings.LyricPerspective = false
	url := "https://fixture.invalid/studio"
	img := studioSleeveFixture()
	fixture := &artwork{bmp: ui.NewBitmap(img), tint: ui.RGB(131, 109, 151), used: time.Now(), palette: []ui.Color{ui.RGB(42, 56, 88), ui.RGB(180, 116, 139), ui.RGB(249, 177, 135)}}
	for _, px := range []int{64, 80, 96, 120, 240, 400, 600, 640} {
		a.art.add(netease.Sized(url, px), fixture)
		a.art.add(netease.Sized(url, px)+"#backdrop", fixture)
	}
	var q []netease.Track
	for i := range 8 {
		q = append(q, netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("深海回声 · %02d", i+1), Duration: 186000,
			Artists: []netease.Artist{{Name: "Whale 视觉实验"}}, Album: netease.Album{Name: "海平线之后", PicURL: url}})
	}
	a.pl.Cue(q)
	var lines []lyrics.Line
	if lyrical {
		for i, text := range []string{"静谧的海面，泛起微光", "让每一瞬间，随潮汐呼吸", "远方的灯火，在夜色中回望", "星辰落入深海的怀抱", "微光沿着海面蔓延", "在遥远的海平线上重逢", "等浪花写下新的故事", "让此刻成为无声的风景"} {
			lines = append(lines, lyrics.Line{At: time.Duration(i) * 4 * time.Second, Text: text})
		}
	}
	a.pl.SetLyrics(lines)
	a.nowPlaying = true
	return a
}

func TestNowPlayingStudioGeometry(t *testing.T) {
	if npStudioFits(1597, 2557) || npStudioFits(912, 1368) || !npStudioFits(1100, 680) {
		t.Fatal("portrait and narrow windows must retain their own layouts")
	}
	for _, size := range [][2]float32{{1000, 620}, {1200, 800}, {1752, 1158}, {2560, 1440}} {
		w, h := size[0], size[1]
		l := layoutNpStudio(w, h, 40, 0, true)
		if l.stage.W < 440 || l.stage.H < 350 || l.panel.W < 280 || l.stage.X+l.stage.W >= l.panel.X || l.panel.X+l.panel.W > w || l.dock.Y+l.dock.H > h || l.dock.Y <= l.stage.Y+l.stage.H {
			t.Fatalf("%vx%v: layout does not fit: %+v", w, h, l)
		}
		hide := layoutNpStudio(w, h, 40, 0, false)
		if hide.panel.W != 0 || hide.stage.W <= l.stage.W || hide.dock.Y != l.dock.Y {
			t.Fatalf("collapse must increase stage room without moving the bottom bar: %+v", hide)
		}
	}
}

func TestNowPlayingStillPanelAndQueue(t *testing.T) {
	a := studioFixture(true)
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Move(800, 600)
	settle(tt)
	st := &a.more.npImmersive
	if a.more.npStudio.active || st.panelOpen {
		t.Fatal("the replacement should start as a single focused reading scene")
	}
	if err := tt.Click("展开播放面板"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !st.panelOpen || !tt.HasText("封面") || !tt.HasText("队列") {
		t.Fatal("the real optional panel did not open")
	}
	if err := tt.Click("队列"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !st.panelOpen || st.tab != npImmersiveQueue || a.pl.Current().ID != 1 || len(a.pl.Queue()) != 8 || a.pl.Playing() {
		t.Fatal("the new queue should reveal existing tracks without changing playback")
	}
	if err := tt.Click("收起播放面板"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if st.panelOpen {
		t.Fatal("panel could not be dismissed")
	}
	if err := tt.Click("展开播放面板"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !st.panelOpen || st.tab != npImmersiveQueue {
		t.Fatal("panel lost last tab")
	}
}

func TestNowPlayingStillFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to inspect the native Still scene")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name   string
		lyrics bool
		w, h   int
		hide   bool
	}{
		{"lyrics", true, 1400, 900, false},
		{"instrumental", false, 1400, 900, false},
		{"focus", true, 1400, 900, true},
		{"compact", true, 1100, 680, false},
		{"portrait", true, 912, 1368, false},
		{"queue", true, 1400, 900, false},
		{"controls", true, 1000, 620, false},
	} {
		a := studioFixture(item.lyrics)
		tt := ui.NewTester(a.view, item.w, item.h)
		tt.Move(float32(item.w)*.44, 18)
		tt.Frame()
		tt.Advance(time.Second)
		if item.name == "queue" || item.name == "controls" {
			if err := tt.Click("展开播放面板"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			tab := "队列"
			if item.name == "controls" {
				tab = "控制"
			}
			if err := tt.Click(tab); err != nil {
				t.Fatal(err)
			}
		}
		for i := 0; i < 4; i++ {
			tt.Advance(160 * time.Millisecond)
			tt.Frame()
		}
		f, err := os.Create(filepath.Join(dir, "still-"+item.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
}

// An original, silent process-print sleeve (coastline at dusk). It lets the
// visual regression catch poor cover scaling on a detailed, non-square-grid
// image without ever touching the user's art, queue, history or network.
func studioSleeveFixture() *image.RGBA {
	const n = 480
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	cl := func(v float64) float64 { return math.Max(0, math.Min(1, v)) }
	mix := func(a, b [3]float64, k float64) [3]float64 {
		k = cl(k)
		return [3]float64{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k, a[2] + (b[2]-a[2])*k}
	}
	sky, rose, horizon := [3]float64{42, 56, 88}, [3]float64{180, 116, 139}, [3]float64{249, 177, 135}
	cold, deep := [3]float64{109, 117, 154}, [3]float64{21, 40, 71}
	for y := range n {
		for x := range n {
			u, v := float64(x)/n, float64(y)/n
			noise := float64(((x*3571+y*2143)^((x+y)*131))%41)/41 - .5
			pix := mix(sky, rose, v/.51)
			pix = mix(pix, horizon, (v-.26)/.35)
			dx, dy := u-.59, v-.37
			dist := math.Hypot(dx, dy)
			pix = mix(pix, [3]float64{255, 194, 144}, math.Exp(-8*dist)*.39)
			pix = mix(pix, [3]float64{255, 220, 171}, cl((.113-dist)*580))
			// Windswept cloud veils cross the disc itself.
			ribbon := math.Sin(28*v + 3*math.Sin(u*3.8) + .53*math.Sin(9*u-v*3))
			cloud := math.Pow(cl((ribbon-.67)*2.3), 2) * cl(1-math.Abs(v-.34)*3)
			pix = mix(pix, [3]float64{104, 88, 123}, cloud*.28)
			hh := .55 + .035*math.Sin(9*u) + .023*math.Sin(22*u+.8) + .006*math.Sin(67*u)
			if v > hh {
				pix = mix([3]float64{122, 114, 149}, [3]float64{151, 133, 151}, (1-u)*.55)
			}
			if v > .602 {
				d := (v - .602) / .398
				pix = mix(cold, deep, d*.75)
				glint := math.Exp(-math.Pow((u-.59)/(.05+.13*d), 2))
				lines := (math.Sin(317*v+.8*math.Sin(u*31+5*math.Sin(v*21))) + 1) * .5
				pix = mix(pix, horizon, glint*(.28+.58*lines)*(1-.57*d))
				pix = mix(pix, [3]float64{172, 154, 162}, math.Pow(lines, 9)*(.26-.17*d))
			}
			front := .83 + .125*math.Sin(u*5-1.5) + .022*math.Sin(24*u) + .009*math.Cos(48*u)
			if v > front {
				pix = mix([3]float64{30, 44, 72}, [3]float64{18, 29, 51}, (v-front)*3+.34*u)
			}
			for j := range pix {
				pix[j] = cl((pix[j]+noise*3.4)/255) * 255
			}
			img.SetRGBA(x, y, color.RGBA{uint8(pix[0]), uint8(pix[1]), uint8(pix[2]), 255})
		}
	}
	return img
}

func TestNowPlayingStillControls(t *testing.T) {
	a := studioFixture(true)
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Move(350, 380)
	settle(tt)
	if err := tt.Click("展开播放面板"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("控制"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.more.npImmersive.tab != npImmersiveControls || !tt.HasText("音质") || !tt.HasText("播放顺序") || a.pl.Current().ID != 1 || a.pl.Playing() {
		t.Fatal("control panel must contain the provider-aware real actions and preserve playback")
	}
	immersiveClickTab(t, tt, a, npImmersiveCover)
	if a.more.npImmersive.tab != npImmersiveCover {
		t.Fatal("should return to the artwork from the control drawer")
	}
}
