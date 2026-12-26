package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// Production startup, unlike a generic settings-file round trip, should show
// the chooser only for a new profile, including a pending unfinished choice.
func TestBrowseModeStartupMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	fresh := loadStartupSettingsFrom(path)
	if !fresh.ModeOnboardPending || fresh.BrowseWall {
		t.Fatalf("new profile should choose first: %+v", fresh.ModeOnboardPending)
	}
	if err := fresh.save(); err != nil {
		t.Fatal(err)
	}
	if !loadStartupSettingsFrom(path).ModeOnboardPending {
		t.Fatal("startup settings writes must not consume onboarding")
	}
	legacy := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(legacy, []byte(`{"appearance":"light","volume":0.37}`), 0600); err != nil {
		t.Fatal(err)
	}
	old := loadStartupSettingsFrom(legacy)
	if old.ModeOnboardPending || old.BrowseWall || old.Volume != 0.37 {
		t.Fatal("existing user must retain classic mode and existing choices")
	}
	a := newTestApp()
	a.settings = fresh
	a.route = route{page: pageWhaleLibrary}
	a.chooseBrowseMode(true)
	saved := loadStartupSettingsFrom(path)
	if saved.ModeOnboardPending || !saved.BrowseWall || a.route != browseLanding(browseLocal) {
		t.Fatal("first choice must persist and land on the local collection wall")
	}
	a.chooseBrowseMode(false)
	saved = loadStartupSettingsFrom(path)
	if saved.BrowseWall || saved.ModeOnboardPending || a.route.text != wallCollections {
		t.Fatal("later switch must not reopen the chooser")
	}
}

func TestBrowseModeKeepsQueueAndRoute(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageBiliFolder, id: 42}
	tracks := []netease.Track{{ID: 1, Name: "Synthetic first"}, {ID: 2, Name: "Synthetic second"}}
	// Queue replacement itself is silent: it does not invoke playback.
	a.pl.Cue(tracks)
	before := a.pl.Queue()
	a.chooseBrowseMode(true)
	a.chooseBrowseMode(false)
	if a.route != (route{page: pageBiliFolder, id: 42}) {
		t.Fatalf("presentation switch changed collection: %+v", a.route)
	}
	if q := a.pl.Queue(); len(q) != len(before) {
		t.Fatal("mode switch replaced queue")
	}
	if a.pl.Playing() {
		t.Fatal("mode switch unexpectedly started playback")
	}
}

func TestBrowseNavigationFit(t *testing.T) {
	for _, wh := range [][2]float32{{1180, 780}, {880, 580}, {720, 420}, {440, 290}} {
		w, h := wh[0], wh[1]
		l := browseNavGeometry(w, h)
		end := l.x + l.rail + l.panel
		if end >= w-90 || l.top+l.bottom >= h || l.x <= 0 {
			t.Fatalf("layout %v covers the entire wall: %+v", wh, l)
		}
	}
}

func TestBrowseSwitchFromClassic(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.route = route{page: pageWhaleLibrary}
	a.wh.loaded = true // no read of the developer's real profile
	a.bili.loaded = true
	a.qql.loaded = true
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("切换到封面墙模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.BrowseWall || !loadStartupSettingsFrom(a.settings.path).BrowseWall {
		t.Fatal("classic switch did not enable wall")
	}
	if err := tt.Click("收起导航"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.browseShell.folded {
		t.Fatal("navigation did not fold")
	}
	if err := tt.Click("展开导航"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.browseShell.folded {
		t.Fatal("navigation did not expand")
	}
	if err := tt.Click("曲库来源：哔哩哔哩"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageBilibili {
		t.Fatal("source rail did not open Bilibili library")
	}
	if err := tt.Click("切换到常规模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.BrowseWall || loadStartupSettingsFrom(a.settings.path).BrowseWall || a.menu.open {
		t.Fatal("single click should restore classic directly, persist preference, and never open dropdown")
	}
	if err := tt.Click("切换到封面墙模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.BrowseWall || !loadStartupSettingsFrom(a.settings.path).BrowseWall || a.route.page != pageBilibili {
		t.Fatal("classic switch must restore wall directly, preserve source, and persist preference")
	}
}
