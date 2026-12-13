package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

// Moving an older profile to separate audio preferences preserves its QQ tier on the first NetEase edit.
func TestProviderQualityChoicesAreIndependent(t *testing.T) {
	a := newTestApp()
	path := filepath.Join(t.TempDir(), "settings.json")
	a.settings = loadSettingsFrom(path)
	a.settings.Quality = "hires"
	a.setQuality("standard", false)
	if a.settings.streamQuality(true) != "hires" {
		t.Fatal("NetEase choice changed the old QQ preference")
	}
	a.setQuality("lossless", true)
	got := loadSettingsFrom(path)
	if got.streamQuality(false) != "standard" || got.streamQuality(true) != "lossless" {
		t.Fatalf("saved different preferences: NetEase=%q QQ=%q", got.streamQuality(false), got.streamQuality(true))
	}

	// QQ Music's menu offers lossless while NetEase is signed out.
	for _, level := range a.qualityAction(&netease.Track{ID: -9, QQID: 34}).sub[0] {
		if level.checked {
			if level.label != "无损" || level.locked != "" {
				t.Fatalf("wrong QQ quality status: %q %q", level.label, level.locked)
			}
			return
		}
	}
	t.Fatal("QQ did not show the selected quality")
}

// Imports are checked for both cloud sources by tag and duration only while the preference is active.
func TestImportedLibraryMatchesBothProviders(t *testing.T) {
	a := newTestApp()
	path := filepath.Join(t.TempDir(), "audio.bin")
	a.wh.lib = &whale.Library{Songs: []whale.Song{
		{ID: "test", Title: "晴天", Artist: "周杰伦", Duration: 269, Audio: path},
	}}
	by := []netease.Track{
		{ID: 7, Name: "晴天", Duration: 269100, Artists: []netease.Artist{{Name: "周杰伦"}}},
		{ID: -17, QQID: 64, Name: "晴天", Duration: 269000, Artists: []netease.Artist{{Name: "周杰伦 / 合唱者"}}},
	}
	for _, enabled := range []bool{true, false} {
		a.settings.PreferLocal = enabled
		a.noteLocalFiles()
		for _, track := range by {
			if got := a.localFileFor(track); enabled && got != path || !enabled && got != "" {
				t.Fatalf("source %d, enabled=%v: %q", track.ID, enabled, got)
			}
		}
	}
}

// A settings search only offers calendar controls when the recommendations page is available.
func TestRecommendationSettingsFollowSidebarVisibility(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.settingsView.query = true, "台历"
	screen := ui.NewTester(a.view, 1200, 800)
	screen.SetPreferences(ui.Preferences{ReduceMotion: true})
	screen.Frame()
	if _, ok := screen.Find("管理台历内容"); ok {
		t.Fatal("hidden recommendations exposed calendar settings")
	}
	a.setSideShown("home", true)
	screen.Frame()
	if err := screen.Click("管理台历内容"); err != nil || !a.deckDrawer {
		t.Fatalf("enabled recommendations could not configure their calendar: %v", err)
	}
}
