package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/whale"
)

func TestModeOnboardingGeometry(t *testing.T) {
	sizes := [][2]float32{{1180, 780}, {880, 580}, {1400, 900}, {1920, 1080}, {600, 870}, {440, 290}, {500, 400}, {880, 1260}}
	fits := func(r ui.Rect, w, h float32) bool {
		return r.X >= -0.01 && r.Y >= -0.01 && r.W > 0 && r.H > 0 && r.X+r.W <= w+.01 && r.Y+r.H <= h+.01
	}
	for _, s := range sizes {
		l := modeChooserLayout(s[0], s[1], 46)
		for i, r := range l.cards {
			if !fits(r, s[0], s[1]) || r.Y < max(6, min(float32(46), s[1]*.15))-.01 || r.Y+r.H > l.footer.Y+.01 {
				t.Fatalf("%v card %d overlaps safe areas: %+v", s, i, l)
			}
			b := modeChooserCardLayout(r.W, r.H)
			if !fits(b.preview, r.W, r.H) || !fits(b.copy, r.W, r.H) {
				t.Fatalf("%v preview/copy %d overflow: %+v", s, i, b)
			}
			if b.preview.X+b.preview.W > b.copy.X+.01 && b.preview.Y+b.preview.H > b.copy.Y+.01 {
				t.Fatalf("%v preview/copy overlap: %+v", s, b)
			}
		}
		a, b := l.cards[0], l.cards[1]
		topGap := a.Y - max(6, min(float32(46), s[1]*.15))
		bottomGap := s[1] - min(22, max(5, s[1]*.028)) - l.footer.Y - l.footer.H
		if abs32(topGap-bottomGap) > .02 {
			t.Fatalf("cards/footer not centered as one composition %v: top=%g bottom=%g", s, topGap, bottomGap)
		}
		if abs32(a.W-b.W) > .01 || abs32(a.H-b.H) > .01 {
			t.Fatalf("unequal mode cards at %v: %+v", s, l.cards)
		}
		if a.X+a.W > b.X+.01 && a.Y+a.H > b.Y+.01 {
			t.Fatalf("%v cards overlap: %+v", s, l)
		}
	}
}

func modeOnboardingFixture(t *testing.T) *app {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ModeOnboardPending = true
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	// Match the actual program entry, but use an isolated empty library.
	a.route = route{page: pageWhaleLibrary}
	a.wh.loaded, a.lib.loaded, a.qql.loaded, a.bili.loaded = true, true, true, true
	a.wh.lib = &whale.Library{ByID: map[string]whale.Song{}}
	return a
}

func TestModeOnboardingAnimatedChoice(t *testing.T) {
	a := modeOnboardingFixture(t)
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	a.modeOnboarding.introAt = tt.Now().Add(-modeDriftTime)
	tt.Frame()
	if !a.settings.ModeOnboardPending || !tt.HasText("经典模式") || !tt.HasText("封面墙模式") {
		t.Fatal("first run must display both explicit modes before any choice")
	}
	before := a.pl.Current()
	if err := tt.Click("选择封面墙模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.modeOnboarding.choosing || !a.settings.ModeOnboardPending {
		t.Fatal("animated choice must remain on the chooser until its selected preview grows")
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !a.settings.ModeOnboardPending {
		t.Fatal("choice animation committed prematurely")
	}
	tt.Advance(modeChooseTime)
	tt.Frame()
	if a.settings.ModeOnboardPending || !a.settings.BrowseWall {
		t.Fatal("choosing cover wall must close onboarding and select the wall")
	}
	loaded := loadStartupSettingsFrom(a.settings.path)
	if loaded.ModeOnboardPending || !loaded.BrowseWall {
		t.Fatal("the selected mode must survive the next launch")
	}
	if a.pl.Current() != before {
		t.Fatal("first-run mode selection must not change playback")
	}
}

func TestModeOnboardingReducedMotionKeyboard(t *testing.T) {
	a := modeOnboardingFixture(t)
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Key(0, ui.Key1)
	tt.Frame()
	if a.settings.ModeOnboardPending || a.settings.BrowseWall {
		t.Fatal("reduced motion/keyboard classic choice should commit immediately")
	}
	if loaded := loadStartupSettingsFrom(a.settings.path); loaded.ModeOnboardPending || loaded.BrowseWall {
		t.Fatal("classic choice must be saved and never prompt on next launch")
	}
}

func TestModeOnboardingPendingSurvivesEarlySettingsSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new-settings.json")
	s := loadStartupSettingsFrom(path)
	if !s.ModeOnboardPending || s.BrowseWall {
		t.Fatal("a new profile must prompt once, with no choice yet")
	}
	// Startup/background settings writes before the listener chooses must
	// not be mistaken for an existing listener who has picked classic.
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if next := loadStartupSettingsFrom(path); !next.ModeOnboardPending {
		t.Fatal("closing the app before choosing must not skip onboarding")
	}
	legacy := filepath.Join(t.TempDir(), "legacy-settings.json")
	if err := os.WriteFile(legacy, []byte(`{"volume":0.4}`), 0600); err != nil {
		t.Fatal(err)
	}
	if next := loadStartupSettingsFrom(legacy); next.ModeOnboardPending || next.BrowseWall {
		t.Fatal("existing legacy listeners must stay in the classic interface")
	}
}

func TestModeOnboardingFrames(t *testing.T) {
	dir := os.Getenv("WHALE_ONBOARD_FRAMES")
	if dir == "" {
		t.Skip("set WHALE_ONBOARD_FRAMES to capture synthetic native mode chooser")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	items := []struct {
		name          string
		w, h          int
		dark          bool
		hover, flight bool
	}{
		{"light", 1400, 900, false, false, false},
		{"dark", 1180, 780, true, false, false},
		{"compact", 880, 580, false, false, false},
		{"tiny", 440, 290, false, false, false},
		{"wide", 1920, 1080, false, false, false},
		{"portrait", 540, 830, false, false, false},
		{"hover", 1180, 780, false, true, false},
		{"flight", 1180, 780, false, false, true},
	}
	for _, item := range items {
		a := modeOnboardingFixture(t)
		tt := ui.NewTester(a.view, item.w, item.h)
		tt.SetDark(item.dark)
		a.modeOnboarding.introAt, a.modeOnboarding.introSet = tt.Now().Add(-modeDriftTime), true
		tt.Frame()
		if item.hover {
			r, ok := tt.Find("选择封面墙模式")
			if !ok {
				t.Fatal("wall choice unavailable")
			}
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			tt.Frame()
		}
		if item.flight {
			if err := tt.Click("选择封面墙模式"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(130 * time.Millisecond)
			tt.Frame()
		}
		f, err := os.Create(filepath.Join(dir, "onboarding-"+item.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestModeOnboardingModernNativeLayout(t *testing.T) {
	for _, size := range [][2]int{{440, 290}, {500, 400}, {540, 830}, {880, 580}, {1180, 780}, {1920, 1080}} {
		a := modeOnboardingFixture(t)
		tt := ui.NewTester(a.view, size[0], size[1])
		for _, dark := range []bool{false, true} {
			tt.SetDark(dark)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			x, ok1 := tt.Find("选择经典模式")
			y, ok2 := tt.Find("选择封面墙模式")
			skip, ok3 := tt.Find("暂用经典模式")
			if !ok1 || !ok2 || !ok3 || abs32(x.W-y.W) > 1 || abs32(x.H-y.H) > 1 {
				t.Fatalf("native accessible cards not equal %v: classic=%+v poster=%+v", size, x, y)
			}
			for _, r := range []ui.Rect{x, y, skip} {
				if r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+1 || r.Y+r.H > float32(size[1])+1 {
					t.Fatalf("native control outside window %v %+v", size, r)
				}
			}
			for _, extra := range []string{"Whale", "选择你的听歌方式", "同一份曲库，两种浏览体验。", "从哪里开始听", "LISTENING LIBRARY", "INDEX   /"} {
				if tt.HasText(extra) {
					t.Fatalf("redundant onboarding heading %q mounted at %v", extra, size)
				}
			}
		}
	}
}

func TestModeOnboardingModernKeyboardAndEscape(t *testing.T) {
	a := modeOnboardingFixture(t)
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("选择经典模式") {
		t.Fatal("first native tab is not the classic card")
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("选择封面墙模式") {
		t.Fatal("second native tab is not the poster card")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.settings.ModeOnboardPending || !a.settings.BrowseWall || a.route != browseLanding(browseLocal) {
		t.Fatalf("keyboard did not enter actual poster library %+v", a.route)
	}
	if _, ok := tt.Find("选择经典模式"); ok || a.pl.Playing() {
		t.Fatal("onboarding still mounted or triggered audio")
	}
	// A truly new process with the saved choice never draws the wizard.
	b := modeOnboardingFixture(t)
	b.settings = loadStartupSettingsFrom(a.settings.path)
	b.route = browseLanding(browseLocal)
	reboot := ui.NewTester(b.view, 880, 580)
	reboot.SetPreferences(ui.Preferences{ReduceMotion: true})
	reboot.Frame()
	if _, ok := reboot.Find("选择封面墙模式"); b.settings.ModeOnboardPending || !b.settings.BrowseWall || ok {
		t.Fatal("selected mode was not restored")
	}
	c := modeOnboardingFixture(t)
	esc := ui.NewTester(c.view, 880, 580)
	esc.SetPreferences(ui.Preferences{ReduceMotion: true})
	esc.Key(0, ui.KeyEscape)
	esc.Frame()
	if c.settings.ModeOnboardPending || c.settings.BrowseWall || loadStartupSettingsFrom(c.settings.path).ModeOnboardPending {
		t.Fatal("explicit escape/default did not persist classic mode")
	}
}

// Optional sequence of ACTUAL native renders, including first entrance,
// hover and confirmation of a mode, finishing on the real empty library.
func TestModeOnboardingModernMotionSequence(t *testing.T) {
	dir := os.Getenv("WHALE_ONBOARD_MOTION_FRAMES")
	if dir == "" {
		t.Skip("opt-in native onboarding animation capture")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	a := modeOnboardingFixture(t)
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{})
	n := 0
	capture := func() {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%03d.png", n)))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		n++
	}
	frameStep := func() { tt.Advance(35 * time.Millisecond); tt.Frame(); capture() }
	tt.Frame()
	capture()
	for range 18 {
		frameStep()
	}
	r, ok := tt.Find("选择封面墙模式")
	if !ok {
		t.Fatal("poster card missing after entrance")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	for range 7 {
		frameStep()
	}
	if err := tt.Click("选择封面墙模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for range 16 {
		frameStep()
	}
	if a.settings.ModeOnboardPending || !a.settings.BrowseWall || a.pl.Playing() {
		t.Fatal("confirmation did not enter real poster mode")
	}
}
