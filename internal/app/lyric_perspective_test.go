package app

import (
	"encoding/json"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Still mounts exactly the previous, current and next timed lines. The
// old arc preference remains stored, but cannot move the new central
// scene. The native adjacent-line targets must seek after a reflow, font
// change and translation toggle, including first and last boundary rows.
func TestStillLyricAdjacentSeeksAfterReflow(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricPerspective = true
	a.settings.LyricTrans = true
	a.settings.NpCalm = false
	a.settings.Motion = "full"
	a.nowPlaying = true
	a.pl.Cue([]netease.Track{{ID: 880044, Name: "原创静默歌词测试", Duration: 60000}})
	names := []string{"第一句歌词", "第二句歌词", "第三句歌词", "最后一句歌词"}
	a.pl.SetLyrics(lyrics.Build("[00:00]第一句歌词\n[00:05]第二句歌词\n[00:10]第三句歌词\n[00:15]最后一句歌词", "[00:05]第二句翻译\n[00:10]第三句翻译", ""))
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetScale(.25) // fewer physical pixels; hit geometry remains in DIPs.
	settle := func() { tt.Frame(); tt.Advance(time.Second); tt.Frame() }
	frame := func(index int, w, h float32) ui.Rect {
		t.Helper()
		settle()
		var active ui.Rect
		visible := 0
		for i, text := range names {
			r, ok := tt.Find(text)
			expected := i >= index-1 && i <= index+1
			if ok != expected {
				t.Fatalf("index=%d unexpectedly mounted %q: %v", index, text, ok)
			}
			if !ok {
				continue
			}
			visible++
			if r.W <= 0 || r.H <= 0 || abs32(r.X+r.W/2-w/2) > 2 || r.Y < 0 || r.Y+r.H > h+1 {
				t.Fatalf("centered adjacent line out of native viewport %q %+v", text, r)
			}
			if i == index {
				active = r
			}
		}
		if visible < 2 || visible > 3 || active.Y+active.H/2 < h*.30 || active.Y+active.H/2 > h*.62 {
			t.Fatalf("active line not in Still center: index=%d active=%+v visible=%d", index, active, visible)
		}
		if index > 0 {
			prev, _ := tt.Find(names[index-1])
			if prev.Y+prev.H > active.Y+.5 || prev.W >= active.W-1 {
				t.Fatalf("previous line overlaps or dominates current: %+v %+v", prev, active)
			}
		}
		if index+1 < len(names) {
			next, _ := tt.Find(names[index+1])
			if next.Y < active.Y+active.H-.5 || next.W >= active.W-1 {
				t.Fatalf("next line overlaps or dominates current: %+v %+v", next, active)
			}
		}
		return active
	}
	seek := func(index int) {
		t.Helper()
		settle()
		if err := tt.Click(names[index]); err != nil {
			t.Fatal(err)
		}
		if want := time.Duration(index*5) * time.Second; a.pl.Position() != want {
			t.Fatalf("native adjacent click %q sought %v, want %v", names[index], a.pl.Position(), want)
		}
	}
	frame(0, 1100, 760)
	seek(1)
	frame(1, 1100, 760)
	if _, ok := tt.Find("第二句翻译"); !ok {
		t.Fatal("current translation missing")
	}
	tt.SetSize(1300, 860)
	frame(1, 1300, 860)
	seek(2)
	frame(2, 1300, 860)
	if _, ok := tt.Find("第三句翻译"); !ok {
		t.Fatal("translation lost at reflow")
	}
	a.settings.LyricTrans = false
	base := frame(2, 1300, 860)
	if _, ok := tt.Find("第三句翻译"); ok {
		t.Fatal("translation toggle not reflected in actual rows")
	}
	a.settings.LyricScale = 1.5
	larger := frame(2, 1300, 860)
	if larger.H <= base.H*1.15 {
		t.Fatalf("actual current lyric typography not larger: %+v -> %+v", base, larger)
	}
	// Legacy tilt is not this scene's layout, but its setting stays
	// available/persisted for older presentation code.
	a.settings.LyricTilt = 0
	flat := frame(2, 1300, 860)
	a.settings.LyricTilt = .8
	still := frame(2, 1300, 860)
	if abs32(flat.Y-still.Y) > 1 || abs32(flat.H-still.H) > 1 {
		t.Fatal("legacy tilt moved fixed centered Still lyrics")
	}
	seek(3)
	frame(3, 1300, 860)
	seek(2)
	frame(2, 1300, 860)
	if a.pl.Playing() {
		t.Fatal("silent adjacent-seek exercise began playback")
	}
}

// Old settings keep the original arc, and setting either slider to zero
// must survive reopening the app.
func TestLyricPerspectiveSettingsKeepZero(t *testing.T) {
	s := defaultSettings()
	if err := json.Unmarshal([]byte(`{"lyricPerspective":true}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.LyricTilt != 0.5 {
		t.Fatalf("the old arc loaded at %v tilt, want 0.5", s.LyricTilt)
	}
	s.LyricTilt, s.LyricBounce = 0, 0
	s.path = filepath.Join(t.TempDir(), "settings.json")
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	loaded := loadSettingsFrom(s.path)
	if loaded.LyricTilt != 0 || loaded.LyricBounce != 0 {
		t.Fatalf("zero settings reloaded as tilt %v, bounce %v", loaded.LyricTilt, loaded.LyricBounce)
	}
}

// The spring can overshoot the sung line, while zero strength approaches
// the line from the same side throughout the animation.
func TestLyricGlideBounce(t *testing.T) {
	overshoot := func(strength float32) float64 {
		var glide lyricGlide
		var scroll ui.ScrollState
		tt := ui.NewTester(func(c *ui.Context) {
			if glide.start.IsZero() {
				glide.to(c, &scroll, 100, strength)
			}
		}, 100, 100)
		tt.Frame()
		var peak float64
		for i := 0; i <= 100; i++ {
			lag, _ := glide.at(glide.start.Add(time.Duration(i) * 10 * time.Millisecond))
			peak = max(peak, lag)
		}
		return peak
	}
	if peak := overshoot(0); peak != 0 {
		t.Errorf("the smooth scroll overshot by %v DIPs", peak)
	}
	mid, full := overshoot(0.5), overshoot(1)
	if mid <= 1 || full <= mid || full > 20 {
		t.Errorf("unexpected overshoot at 50%% and 100%%: %v, %v DIPs", mid, full)
	}
}

// The wheel over the middle values makes fine adjustments, kept once it
// rests, while clicking them still resets what was set either way.
func TestLyricToolsWheelValues(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.npPointer = true
	const id = 1
	tt := ui.NewTester(func(c *ui.Context) {
		a.lyricTools(c, id, ui.Rect{X: 20, Y: 60, W: 430, H: 32}, lyricToolsAll)
	}, 470, 160)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	wheel := func(label string, notches int) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q button", label)
		}
		before := loadSettingsFrom(a.settings.path)
		for range max(notches, -notches) {
			dy := float32(-100)
			if notches < 0 {
				dy = 100
			}
			tt.Wheel(r.X+r.W/2, r.Y+r.H/2, 0, dy)
		}
		tt.Frame()
		during := loadSettingsFrom(a.settings.path)
		if during.LyricScale != before.LyricScale || during.LyricShift[id] != before.LyricShift[id] {
			t.Fatal("the wheel saved settings before it rested")
		}
		a.lyricWheelAt = time.Now().Add(-lyricWheelRest)
		tt.Frame()
	}
	click("歌词字号增大")
	wheel("恢复歌词字号", -3)
	if got := a.lyricScale(); math.Abs(float64(got)-1.07) > 0.00001 {
		t.Errorf("the wheel set scale to %v, want 107%%", got)
	}
	click("恢复歌词字号")
	if got := a.lyricScale(); got != 1 {
		t.Errorf("click reset scale to %v, want 100%%", got)
	}
	click("歌词提前 0.1 秒")
	wheel("恢复歌词时间", 3)
	if got := a.lyricShift(id); got != 130*time.Millisecond {
		t.Errorf("the wheel shifted lyrics by %v, want 130 ms", got)
	}
	if got := loadSettingsFrom(a.settings.path).LyricShift[id]; got != 130 {
		t.Errorf("saved shift is %d ms, want 130 ms", got)
	}
	click("恢复歌词时间")
	if got := a.lyricShift(id); got != 0 {
		t.Errorf("click reset shift to %v, want 0", got)
	}
}
