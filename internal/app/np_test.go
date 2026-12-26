package app

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func TestNowPlayingClosesAsOneLayer(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := studioFixture(false)
		a.settings.BrowseWall = false
		a.nowPlaying = false
		tt := ui.NewTester(a.view, 1200, 800)
		tt.SetDark(dark)
		settle(tt)
		grab := func() *image.RGBA {
			im := tt.Image()
			clone := image.NewRGBA(im.Bounds())
			copy(clone.Pix, im.Pix)
			return clone
		}
		base := grab()
		a.nowPlaying = true
		settle(tt)
		opened := grab()
		if !a.npImmersiveActive() || a.npK != 1 || a.npFlying() {
			t.Fatal("single Still scene did not open")
		}
		a.nowPlaying = false
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
		mid := grab()
		if a.npK <= 0 || a.npK >= 1 {
			t.Fatal("no actual mid-closing frame")
		}
		// Real render, across both sides: the new page is simultaneously
		// fading over the book and the ordinary content, not cropping one
		// half or switching surfaces at different times. No dark-only
		// threshold because the user can now choose a light Still scene.
		diff := func(a, b *image.RGBA, l, r int) float64 {
			var v int
			for y := 200; y < 520; y += 6 {
				for x := l; x < r; x += 6 {
					p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
					v += int(abs32(float32(p.R)-float32(q.R)) + abs32(float32(p.G)-float32(q.G)) + abs32(float32(p.B)-float32(q.B)))
				}
			}
			return float64(v)
		}
		for _, leaf := range [][2]int{{20, 180}, {900, 1170}} {
			full := diff(base, opened, leaf[0], leaf[1])
			part := diff(base, mid, leaf[0], leaf[1])
			if full < 100 || part < full*.04 || part > full*1.1 {
				t.Fatalf("dark=%v leaf=%v partial/full changes %.0f / %.0f, k=%v", dark, leaf, part, full, a.npK)
			}
		}
		settle(tt)
		if a.nowPlaying || a.npK != 0 || tt.HasText("选歌") {
			t.Fatal("closing layer remained")
		}
	}
}

// The sidebar must be out of view before lyrics appear over the shared
// glass, and stay out until those lyrics have faded on the way back.
func TestGlobalGlassFadesPageBehindLyrics(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalGlass = true
	a.settings.BrowseWall = false
	a.route = route{page: pageWhaleLibrary}
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	tt := ui.NewTester(a.view, 1100, 700)
	tt.SetDark(true)
	tt.SetVibrancy(true)
	tt.Frame()
	tt.Advance(time.Second)
	nav, ok := tt.Find("最近播放")
	if !ok {
		t.Fatal("sidebar did not appear")
	}
	visible := func() bool {
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 1100
		for y := int(nav.Y * s); y < int((nav.Y+nav.H)*s); y++ {
			for x := int(nav.X * s); x < int((nav.X+nav.W)*s); x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r+g+b > 3*0x9000 {
					return true
				}
			}
		}
		return false
	}
	if !visible() {
		t.Fatal("sidebar text should be drawn at rest")
	}
	checkTransition := func(open bool) {
		t.Helper()
		a.nowPlaying = open
		tt.Frame()
		for elapsed := time.Duration(0); elapsed < npSettle; elapsed += 16 * time.Millisecond {
			tt.Advance(16 * time.Millisecond)
			if a.npK > 0.55 && a.npK < 0.68 {
				if visible() {
					t.Fatalf("sidebar text still shows while lyrics are visible (opening: %v)", open)
				}
				return
			}
		}
		t.Fatal("playback view did not animate through the handover")
	}
	checkTransition(true)
	tt.Advance(time.Second)
	checkTransition(false)
	tt.Advance(time.Second)
	if !visible() {
		t.Fatal("sidebar text did not come back")
	}
}

// Finishing the opening animation, or starting to close, must not suddenly
// reveal or dim a second glass backdrop under the playback page.
func TestGlobalGlassNowPlayingDoesNotFlash(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalGlass = true
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1100, 700)
	tt.SetDark(true)
	tt.SetVibrancy(true)
	tt.Frame()
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if a.npK != 1 {
		t.Fatalf("expected playback view at full size, got %v", a.npK)
	}
	backdrop := func() uint8 {
		img := tt.Image()
		return img.RGBAAt(img.Bounds().Dx()*9/10, img.Bounds().Dy()*3/4).A
	}
	before := backdrop()
	tt.Advance(80 * time.Millisecond)
	after := backdrop()
	if after != before {
		t.Errorf("the backdrop jumped as opening settled: %d to %d", before, after)
	}
	a.nowPlaying = false
	tt.Frame()
	if first := backdrop(); first != after {
		t.Errorf("the backdrop jumped on the first closing frame: %d to %d", after, first)
	}
}

func TestQueueStaysAsATrackIsPlayed(t *testing.T) {
	a := newTestApp()
	var tracks []netease.Track
	for i := range 12 {
		tracks = append(tracks, netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("歌%02d", i), Duration: 200000})
	}
	a.pl.Cue(tracks)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("歌05"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌05" {
		t.Fatalf("playing %q, want 歌05", got)
	}
	// The tracks before it are still listed, as they were.
	for _, s := range []string{"歌01", "歌04", "歌06", "歌09"} {
		if !tt.HasText(s) {
			t.Errorf("missing %q in %q", s, tt.Texts())
		}
	}
}

// The app chooses Now Playing's pane before it makes the player: it
// crashed on start when the choice asked the player what played.
func TestLyricsPaneBeforePlayer(t *testing.T) {
	a := &app{settings: settings{LyricsStage: true}}
	if pane := a.lyricsPaneChosen(); pane != paneLyrics {
		t.Errorf("visualizer choice unexpectedly opened an old pane %d", pane)
	}
}

// 上一首 plays the song before, however far this one has played: a few
// seconds in, it went back to this one's start, and took a second click.
func TestPrevGoesBackASong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 200000}, {ID: 2, Name: "二", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.pl.Hold(30 * time.Second)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("上一首"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id := a.pl.Current().ID; id != 2 {
		t.Errorf("playing %d, want the one before, 2", id)
	}
}

// Now Playing holds still as the quality's badge goes, while the next song
// loads, and comes back: the row of times grew with it, moving the column.
func TestNowPlayingHoldsStillWithoutBadge(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	// Left alone it calms, which folds the column on purpose.
	a.settings.NpCalm = false
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	var at []float32
	for _, st := range []*netease.Stream{{Level: "lossless"}, nil} {
		a.pl.SetStream(st)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r, ok := tt.Find("专辑封面")
		if !ok {
			t.Fatal("no cover")
		}
		at = append(at, r.Y)
	}
	if at[0] != at[1] {
		t.Errorf("the cover moved from %v to %v as the badge went", at[0], at[1])
	}
}

// ⌘ and a number choose Now Playing's tab in that place, for a song and
// for an episode, whose first tab is its introduction.
func TestCmdNumberChoosesTab(t *testing.T) {
	for _, c := range []struct {
		track netease.Track
		keys  []int // from 1, 0 for the last tab
		panes []int
	}{
		{netease.Track{ID: 1, Name: "宝船", Duration: 200000}, []int{3, 2, 1}, []int{paneWall, paneStage, paneLyrics}},
		{netease.Track{ID: 2, Name: "节目", ProgramID: 9, Duration: 200000}, []int{1}, []int{paneProgram}},
	} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.pl.Cue([]netease.Track{c.track})
		a.pl.SetLyrics(nil)
		a.nowPlaying = true
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		for i, n := range c.keys {
			if n == 0 {
				n = len(a.npTabs())
			}
			tt.Key(ui.Cmd, ui.Key1+ui.Key(n-1))
			tt.Frame()
			if a.npPane != c.panes[i] {
				t.Errorf("%s: ⌘%d chose pane %d, want %d", c.track.Name, n, a.npPane, c.panes[i])
			}
		}
	}
}

// The user approved removing every old top mode tab. The single back
// circle is now the stable anchor, including when explicitly selecting
// an old style via keyboard and as unrelated count data change.
func TestNowPlayingMinimalReturnStaysPut(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.NpCalm = false
	a.settings.Visualizer.AlwaysBack = true // explicit source setting
	a.pl.Cue([]netease.Track{{ID: 880090, Name: "Synthetic stage switch", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Move(700, 400)
	settle(tt)
	back, ok := tt.Find("返回")
	if !ok || back.W <= 0 {
		t.Fatal("no new return circle")
	}
	check := func() {
		t.Helper()
		settle(tt)
		r, ok := tt.Find("返回")
		if !ok || r != back {
			t.Fatalf("return circle moved %+v -> %+v", back, r)
		}
		for _, label := range []string{"歌词", "律动", "选歌"} {
			if r, ok := tt.Find(label); ok && r.W > 0 && r.H > 0 {
				t.Fatalf("obsolete tab %q is still in the accessibility tree", label)
			}
		}
	}
	check()
	for i, style := range []string{"still", "classic", "monet", "still"} {
		key := ui.Key1
		if style == "classic" {
			key = ui.Key2
		} else if style == "monet" {
			key = ui.Key3
		}
		tt.Key(ui.Cmd, key)
		settle(tt)
		if a.npPane != paneLyrics || a.foliaStyle() != style {
			t.Fatalf("keyboard style %d did not select shared visual %s", i, style)
		}
		a.comments.loaded, a.comments.total = true, 12345678
		check()
	}
}
