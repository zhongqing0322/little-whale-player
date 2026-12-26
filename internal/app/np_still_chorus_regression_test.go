package app

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

func TestStillChorusRetainsRealMarksAndHover(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	a.settings.NpCalm = false
	a.settings.Visualizer.Style = "still"
	a.settings.ChorusMarks = true
	a.settings.NpLight = false
	a.pl.Cue([]netease.Track{{ID: 880040, Name: "Synthetic repeated lyric exercise", Duration: 90000}})
	a.pl.SetLyrics(chorusLyrics())
	a.pl.Seek(0)
	tt.SetDark(true)
	settle(tt)
	before := takeSharedStillSnapshot(a)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.npImmersiveActive() || a.npFlying() {
		t.Fatal("this test exercises the actual Still player, not a hidden legacy flight")
	}
	scrub, ok := tt.Find("播放进度")
	if !ok || scrub.W < 50 || scrub.H <= 0 {
		t.Fatal("real progress missing", scrub)
	}
	marks, _ := a.choruses(tt.Now())
	if len(marks) != 3 {
		t.Fatalf("synthetic chorus extraction found %d, want 3", len(marks))
	}
	grab := func() *image.RGBA {
		im := tt.Image()
		copyIm := image.NewRGBA(im.Bounds())
		copy(copyIm.Pix, im.Pix)
		return copyIm
	}
	on := grab()
	a.settings.ChorusMarks = false
	settle(tt)
	off := grab()
	// Compare actual rendered progress pixels at each repeated, unplayed
	// chorus span. Reading source or checking a cached mark is insufficient.
	for _, mark := range marks {
		x0, x1, ok := chorusSpan(mark, scrub.X, scrub.W, a.pl.Duration().Seconds())
		if !ok {
			t.Fatal("invalid visible mark")
		}
		diff, count := float64(0), 0
		for y := int(scrub.Y+scrub.H/2) - 1; y <= int(scrub.Y+scrub.H/2)+1; y++ {
			for x := int(x0 + (x1-x0)*.25); x <= int(x0+(x1-x0)*.75); x++ {
				p, q := on.RGBAAt(x, y), off.RGBAAt(x, y)
				diff += float64(abs32(float32(p.R)-float32(q.R)) + abs32(float32(p.G)-float32(q.G)) + abs32(float32(p.B)-float32(q.B)))
				count++
			}
		}
		if count < 1 || diff/float64(count) < 6 {
			t.Fatalf("chorus %+v not visibly painted, mean pixel difference %.2f", mark, diff/float64(max(1, count)))
		}
	}
	if segs, _ := a.choruses(tt.Now()); len(segs) != 0 {
		t.Fatal("off switch still exposed choruses")
	}
	a.settings.ChorusMarks = true
	settle(tt)
	// Enter the actual scrubber; automatic dock expansion may change its
	// width, so locate the same marked times in the resulting geometry.
	scrub, _ = tt.Find("播放进度")
	tt.Move(scrub.X+scrub.W*.2, scrub.Y+scrub.H/2)
	dockSettle(tt)
	for range 3 {
		scrub, _ = tt.Find("播放进度")
		x0, x1, _ := chorusSpan(marks[0], scrub.X, scrub.W, a.pl.Duration().Seconds())
		tt.Move((x0+x1)/2, scrub.Y+scrub.H/2)
		settle(tt)
	}
	if a.npScrub.chorusNamed != marks[0] {
		t.Fatalf("real hover did not resolve chorus name %+v, want %+v", a.npScrub.chorusNamed, marks[0])
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	assertSharedStillSnapshot(t, a, before)
}

func TestStillActualAdjacentLyricSeekResizeAndTranslation(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	a.settings.NpCalm = false
	a.settings.Visualizer.Style = "still"
	a.settings.LyricTrans = true
	a.settings.LyricPerspective = true // preserved preference, fixed Still uses three lines
	a.pl.Cue([]netease.Track{{ID: 880041, Name: "Synthetic translation exercise", Duration: 60000}})
	a.pl.SetLyrics(lyrics.Build("[00:00]First quiet line\n[00:05]Second quiet line\n[00:10]Third quiet line", "[00:05]第二行翻译\n[00:10]第三行翻译", ""))
	settle(tt)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if _, ok := tt.Find("First quiet line"); !ok {
		t.Fatal("initial current lyric absent")
	}
	if _, ok := tt.Find("Third quiet line"); ok {
		t.Fatal("not the intended focused three-line window")
	}
	seek := func(line string, want time.Duration) {
		t.Helper()
		if err := tt.Click(line); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if at := a.pl.Position(); at != want {
			t.Fatalf("actual lyric %q sought %v, want %v", line, at, want)
		}
	}
	seek("Second quiet line", 5*time.Second)
	if _, ok := tt.Find("第二行翻译"); !ok {
		t.Fatal("translated current line absent")
	}
	tt.SetSize(1300, 860)
	settle(tt)
	seek("Third quiet line", 10*time.Second)
	if _, ok := tt.Find("第三行翻译"); !ok {
		t.Fatal("translation lost after reflow")
	}
	a.settings.LyricScale = 1.5
	a.settings.LyricTrans = false
	settle(tt)
	if _, ok := tt.Find("第三行翻译"); ok {
		t.Fatal("translation off switch ignored")
	}
	seek("Second quiet line", 5*time.Second)
	seek("Third quiet line", 10*time.Second)
	if a.pl.Playing() {
		t.Fatal("seeking metadata-only fixture started audio")
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.nowPlaying || a.pl.Position() != 10*time.Second {
		t.Fatal("return changed lyric seek or player")
	}
}
