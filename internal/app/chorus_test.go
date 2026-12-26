package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The chorus is asked of NetEase once a song, and none for programs or
// local songs (#94).
func TestChorusAskedOnce(t *testing.T) {
	asked := make(chan int64, 4)
	a := newTestApp()
	songChoruses = func(ids []int64) (map[int64]netease.Chorus, error) {
		asked <- ids[0]
		return map[int64]netease.Chorus{ids[0]: {Start: time.Minute, End: 90 * time.Second}}, nil
	}
	defer func() { songChoruses = func([]int64) (map[int64]netease.Chorus, error) { return nil, os.ErrNotExist } }()
	tr := &netease.Track{ID: 7}
	if _, ok := a.chorusOf(tr); ok {
		t.Fatal("known before asked")
	}
	a.chorusOf(tr)
	select {
	case id := <-asked:
		if id != 7 {
			t.Fatalf("asked of %d", id)
		}
	case <-time.After(time.Second):
		t.Fatal("not asked")
	}
	select {
	case <-asked:
		t.Error("asked twice")
	case <-time.After(50 * time.Millisecond):
	}
	for _, tr := range []*netease.Track{{ID: -3}, {ID: 9, ProgramID: 4}, nil} {
		a.chorusOf(tr)
	}
	select {
	case id := <-asked:
		t.Errorf("asked of %d, a program or local song", id)
	case <-time.After(50 * time.Millisecond):
	}
}

// Where the chorus lies along a bar.
func TestChorusSpan(t *testing.T) {
	span := netease.Chorus{Start: 60 * time.Second, End: 90 * time.Second}
	x0, x1, ok := chorusSpan(span, 100, 200, 120)
	if !ok || x0 != 200 || x1 != 250 {
		t.Errorf("at %v to %v, %v", x0, x1, ok)
	}
	if c, ok := chorusUnder([]netease.Chorus{span}, 220, 100, 200, 120); !ok || c != span {
		t.Error("the chorus under the pointer is not found")
	}
	if _, ok := chorusUnder([]netease.Chorus{span}, 150, 100, 200, 120); ok {
		t.Error("a chorus found where there is none")
	}
	if _, _, ok := chorusSpan(span, 0, 200, 0); ok {
		t.Error("a chorus shows before the song's length is known")
	}
}

// With NM_FRAMES set, saves the player bar with the chorus marked, the
// pointer away and over it, light and dark, and Now Playing's bar.
func TestChorusFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	save := func(name string, tt *ui.Tester) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, chorus := range []bool{false, true} {
			a := playerBarLayoutApp()
			a.settings.ChorusMarks = true
			if chorus {
				a.chorus = chorusState{spans: map[int64]netease.Chorus{7: {Start: 140 * time.Second, End: 190 * time.Second}}, asked: map[int64]bool{7: true}}
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetDark(dark)
			tt.Frame()
			tt.Advance(chorusFade)
			tt.Frame()
			name := theme + "-bar-none.png"
			if chorus {
				name = theme + "-bar-chorus.png"
			}
			save(name, tt)
			if !chorus {
				continue
			}
			r, ok := tt.Find("播放进度")
			if !ok {
				t.Fatal("no progress bar")
			}
			tt.Move(r.X+r.W*0.66, r.Y+r.H/2)
			for range 6 {
				tt.Advance(50 * time.Millisecond)
				tt.Frame()
			}
			save(theme+"-bar-chorus-hover.png", tt)
		}
	}
	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.chorus = chorusState{spans: map[int64]netease.Chorus{7: {Start: 140 * time.Second, End: 190 * time.Second}}, asked: map[int64]bool{7: true}}
	a.nowPlaying = true
	a.settings.NpCalm = false
	tt := ui.NewTester(a.view, 1200, 780)
	for range 4 {
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	save("np-chorus.png", tt)
}

// chorusLyrics is a song's lyrics: verse, a chorus of three lines, verse,
// the chorus again, a bridge, and the chorus twice more, four seconds a
// line.
func chorusLyrics() []lyrics.Line {
	texts := []string{"作词 : 某人", "第一段主歌一", "第一段主歌二",
		"副歌第一句", "副歌第二句，", "副歌第三句!",
		"第二段主歌一", "第二段主歌二",
		"副歌第一句", "副歌第二句", "副歌第三句",
		"桥段", "",
		"副歌第一句", "副歌第二句", "副歌第三句", "副歌第一句", "副歌第二句", "副歌第三句"}
	lines := make([]lyrics.Line, len(texts))
	for i, s := range texts {
		lines[i] = lyrics.Line{At: time.Duration(i*4) * time.Second, End: time.Duration(i*4+4) * time.Second, Text: s}
	}
	return lines
}

// NetEase marks one chorus: those sung again are found in the lyrics, the
// two last as one; with none marked, the lines sung most often are (#94).
func TestChorusSegments(t *testing.T) {
	s := func(a, b int) netease.Chorus {
		return netease.Chorus{Start: time.Duration(a) * time.Second, End: time.Duration(b) * time.Second}
	}
	lines := chorusLyrics()
	official := s(12, 24)
	want := []netease.Chorus{s(12, 24), s(32, 44), s(52, 76)}
	if got := chorusSegments(&official, lines); !slices.Equal(got, want) {
		t.Errorf("marked: %v, want %v", got, want)
	}
	if got := chorusSegments(nil, lines); !slices.Equal(got, want) {
		t.Errorf("none marked: %v, want %v", got, want)
	}
	// No lyrics: NetEase's alone; neither, none.
	if got := chorusSegments(&official, nil); !slices.Equal(got, []netease.Chorus{official}) {
		t.Errorf("no lyrics: %v", got)
	}
	if got := chorusSegments(nil, lines[:8]); len(got) != 0 {
		t.Errorf("nothing sung twice: %v", got)
	}
}

// The choruses come in on the bars over a moment, at once with no motion;
// turned off, none show (#94).
func TestChorusesComeInAndTurnOff(t *testing.T) {
	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.motion = motionFull
	a.pl.SetLyrics(chorusLyrics())
	now := time.Now()
	segs, since := a.choruses(now)
	if len(segs) != 3 || !since.Equal(now) {
		t.Fatalf("%d choruses since %v", len(segs), since)
	}
	if k := a.chorusAlpha(since, now); k != 0 {
		t.Errorf("in at once: %v", k)
	}
	if k := a.chorusAlpha(since, now.Add(chorusFade/2)); k <= 0 || k >= 1 {
		t.Errorf("half way: %v", k)
	}
	if k := a.chorusAlpha(since, now.Add(chorusFade)); k != 1 {
		t.Errorf("after: %v", k)
	}
	// Asked again, they came in when they did.
	if _, again := a.choruses(now.Add(time.Second)); !again.Equal(since) {
		t.Error("came in again")
	}
	a.motion = motionOff
	if k := a.chorusAlpha(now, now); k != 1 {
		t.Errorf("no motion: %v", k)
	}
	a.settings.ChorusMarks = false
	if segs, _ := a.choruses(now); len(segs) != 0 {
		t.Error("shown, turned off")
	}
}

// With NM_FRAMES set, saves the player bar as the choruses come in, every
// 90 ms, three of them from the lyrics.
func TestChorusFadeFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.motion = motionFull
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	lines := chorusLyrics()
	for i := range lines {
		lines[i].At, lines[i].End = lines[i].At*3, lines[i].End*3
	}
	a.pl.SetLyrics(lines)
	for i := range 6 {
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, "fade-"+string(rune('0'+i))+".png"))
		png.Encode(f, tt.Image())
		f.Close()
		tt.Advance(90 * time.Millisecond)
	}
}

// The Still lyrics page no longer has a duplicate flying progress bar.
// Its real chorus segments and hover action must survive the actual
// animated handover to the new player and the return to the browse bar.
// The separate TestStillChorusRetainsRealMarksAndHover compares painted
// pixels with the marks turned off; here exercise full-motion entry/exit.
func TestChorusStillHandoverWithNowPlaying(t *testing.T) {
	a, tt := sharedBrowseFixture(t, false)
	a.settings.Motion = "full"
	a.settings.NpCalm = false
	a.settings.ChorusMarks = true
	a.settings.NpLight = false
	a.pl.Cue([]netease.Track{{ID: 880043, Name: "Offline repeated lyric exercise", Duration: 90000}})
	a.pl.SetLyrics(chorusLyrics())
	a.pl.Seek(0)
	settle(tt)
	want := takeSharedStillSnapshot(a)
	segments, _ := a.choruses(tt.Now())
	if len(segments) != 3 {
		t.Fatalf("synthetic chorus count %d", len(segments))
	}
	for _, open := range []bool{true, false} {
		if open {
			if err := tt.Click("打开正在播放"); err != nil {
				t.Fatal(err)
			}
		} else {
			tt.Key(0, ui.KeyBack)
		}
		tt.Frame()
		moving := false
		for range 23 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
			if a.npFlying() {
				t.Fatal("old duplicate flight leaked into Still scene")
			}
			if a.npK > .1 && a.npK < .9 {
				moving = true
			}
			got, _ := a.choruses(tt.Now())
			if !slices.Equal(got, segments) {
				t.Fatal("transition lost real chorus segments")
			}
		}
		if !moving {
			t.Fatalf("open=%v: no animated Still handover", open)
		}
		settle(tt)
		if a.nowPlaying != open || a.pl.Playing() {
			t.Fatal("handover changed active scene or playback")
		}
		progress, ok := tt.Find("播放进度")
		if !ok || progress.W < 40 || progress.H <= 0 {
			t.Fatal("actual progress control missing after handover", progress)
		}
		if open {
			if !a.npImmersiveActive() || a.npK != 1 {
				t.Fatal("not the real Still lyrics page")
			}
			// Hover opens the normal capsule, so re-read its real
			// geometry before pointing at the actual marked time.
			tt.Move(progress.X+progress.W*.2, progress.Y+progress.H/2)
			dockSettle(tt)
			for range 3 {
				progress, ok = tt.Find("播放进度")
				if !ok {
					t.Fatal("expanded progress missing")
				}
				x0, x1, ok := chorusSpan(segments[0], progress.X, progress.W, a.pl.Duration().Seconds())
				if !ok {
					t.Fatal("invalid actual chorus span")
				}
				tt.Move((x0+x1)/2, progress.Y+progress.H/2)
				settle(tt)
			}
			if a.npScrub.chorusNamed != segments[0] {
				t.Fatal("actual Still progress hover lost chorus mark")
			}
		}
	}
	assertSharedStillSnapshot(t, a, want)
}

// The choruses of the flight hand over to the scrubber at either end
// without both showing: together as faint as one.
func TestFlyChorusHandsOver(t *testing.T) {
	const a = 0.3
	for _, k := range []float32{0, flightTouch / 2, 1 - flightTouch/2, 1} {
		if got := flyChorusIn(k, a); got != 0 {
			t.Errorf("at %v the flight draws %v; the scrubber is all there", k, got)
		}
	}
	if got := flyChorusIn(0.5, a); got != 1 {
		t.Errorf("mid-way the flight draws %v", got)
	}
	k := float32(1 - (flightEnd+flightTouch)/2)
	land := easeRange(k, 1-flightEnd, 1-flightTouch)
	if sum := a*land + a*flyChorusIn(k, a)*(1-a*land); sum < a-0.001 || sum > a+0.001 {
		t.Errorf("handing over, the two make %v, want %v", sum, a)
	}
}

// With NM_FRAMES set, saves the actual Now Playing entrance and exit,
// every 40 ms, including chorus marks on the real progress controls.
func TestChorusNowPlayingFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.motion = motionFull
	a.settings.NpCalm = false
	lines := chorusLyrics()
	for i := range lines {
		lines[i].At, lines[i].End = lines[i].At*3, lines[i].End*3
	}
	a.pl.SetLyrics(lines)
	tt := ui.NewTester(a.view, 1200, 780)
	for range 6 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	for _, open := range []bool{true, false} {
		a.nowPlaying = open
		name := "np-close-"
		if open {
			name = "np-open-"
		}
		for i := range 16 {
			tt.Frame()
			f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("%s%02d.png", name, i)))
			png.Encode(f, tt.Image())
			f.Close()
			tt.Advance(40 * time.Millisecond)
		}
	}
}

// The choruses are off until turned on, also for those updating, whose
// settings say nothing of them (#94).
func TestChorusMarksOffByDefault(t *testing.T) {
	if defaultSettings().ChorusMarks {
		t.Error("on by default")
	}
	a := playerBarLayoutApp()
	a.pl.SetLyrics(chorusLyrics())
	if segs, _ := a.choruses(time.Now()); len(segs) != 0 {
		t.Errorf("%d shown, never turned on", len(segs))
	}
}
