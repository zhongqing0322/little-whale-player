package app

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func TestFoliaPlaybackSettingsMigrationPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	// An old experimental profile's appearance only. No login or media.
	if err := os.WriteFile(path, []byte(`{"lyricTrans":false,"lyricRoman":true,"lyricsStage":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	old := loadSettingsFrom(path)
	p := old.Visualizer
	if p.Style != "monet" || p.Scene != "off" || p.Background != "monet" || p.ThemeSource != "cover" || p.SubtitleMode != "romanization" ||
		p.AlwaysBack || !p.ShowLyrics || p.BackgroundOpacity != .75 || !p.OrbitAxis || p.ClockworkGears != "subtle" {
		t.Fatalf("incorrect migrated defaults %+v", p)
	}
	p.Style, p.Scene, p.Background = "monet", "cinema", "sora"
	p.Appearance, p.ThemeSource, p.ThemePreset = "light", "custom", "rose"
	p.CustomPrimary, p.CustomSecondary, p.CustomAccent, p.CustomBackground = "#112233", "#657687", "#bBdDeE", "#f1e2d3"
	p.Transparent, p.Static, p.DisableGeometry, p.DisableVignette = true, true, true, true
	p.ShowLyrics, p.AlwaysBack, p.Mirror = false, true, true
	p.SubtitleMode, p.Portrait, p.Description = "both", "none", "never"
	p.BackgroundOpacity, p.VisualizerOpacity, p.SubtitleScale = 0, .36, 1.45
	p.OrbitRadius, p.OrbitFocus, p.OrbitTilt, p.OrbitAxis = 1.32, .45, 33, false
	p.ClockworkCover, p.ClockworkGradient, p.ClockworkGears = true, false, "full"
	p.ClockworkRadius, p.ClockworkArc, p.ClockworkFocus = .51, 125, 1.55
	p.normalize()
	old.Visualizer = p
	old.applyFoliaSubtitle()
	if err := old.save(); err != nil {
		t.Fatal(err)
	}
	reloaded := loadSettingsFrom(path)
	if !reflect.DeepEqual(p, reloaded.Visualizer) || !reloaded.LyricTrans || !reloaded.LyricRoman {
		t.Fatalf("preferences lost on reopen: got %+v want %+v", reloaded.Visualizer, p)
	}
	// Changing the real original settings toggles under the new panel
	// never leaves a contradictory subtitle mode after persistence.
	reloaded.LyricTrans, reloaded.LyricRoman = false, false
	if err := reloaded.save(); err != nil {
		t.Fatal(err)
	}
	if got := loadSettingsFrom(path).Visualizer.SubtitleMode; got != "none" {
		t.Fatalf("old settings toggles lost: %s", got)
	}
}

func TestFoliaVersionOneReturnMigrationOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"visualizer":{"version":1,"alwaysBack":true,"style":"still","background":"latent","themeSource":"custom","customPrimary":"#123456","monetOffset":-47}}`), 0600); err != nil {
		t.Fatal(err)
	}
	got := loadSettingsFrom(path)
	p := got.Visualizer
	if p.Version != 2 || p.AlwaysBack || p.Style != "still" || p.Background != "latent" || p.ThemeSource != "custom" || p.CustomPrimary != "#123456" || p.MonetOffset != -47 {
		t.Fatalf("migration reset unrelated appearance: %+v", p)
	}
	got.Visualizer.AlwaysBack = true
	if err := got.save(); err != nil {
		t.Fatal(err)
	}
	if next := loadSettingsFrom(path).Visualizer; !next.AlwaysBack || next.Version != 2 {
		t.Fatal("explicit opt-in could not persist after migration")
	}
}

func TestFoliaPlaybackConfigurationRejectsUnsupportedValues(t *testing.T) {
	p := defaultFoliaPlaybackSettings()
	p.Style, p.Scene, p.Background = "unimplemented", "unimplemented", "remote-video"
	p.CustomPrimary, p.CustomAccent = "#123", "please fetch"
	p.VisualizerOpacity, p.BackgroundOpacity, p.SubtitleScale = math.NaN(), -3, 100
	p.OrbitRadius, p.ClockworkArc = 7, -30
	p.ClockworkGears = "bad"
	p.normalize()
	if p.Style != "monet" || p.Scene != "off" || p.Background != "monet" || p.ThemeSource != "cover" ||
		p.CustomPrimary != "#e9edf4" || p.CustomAccent != "#85aeff" || p.VisualizerOpacity != 1 || p.BackgroundOpacity != 0 ||
		p.SubtitleScale != 2 || p.OrbitRadius != 1.6 || p.ClockworkArc != 55 || p.ClockworkGears != "subtle" {
		t.Fatalf("invalid choices or bounds leaked through %+v", p)
	}
	for _, list := range [][]foliaChoice{foliaStyleOptions, foliaSceneOptions, foliaBackgroundOptions, foliaThemeOptions} {
		seen := map[string]bool{}
		for _, ch := range list {
			if ch.id == "" || ch.label == "" || seen[ch.id] {
				t.Fatalf("broken native registry %+v", list)
			}
			seen[ch.id] = true
		}
		if foliaChoiceCycle(list, list[0].id, -1) != list[len(list)-1].id ||
			foliaChoiceCycle(list, list[len(list)-1].id, 1) != list[0].id {
			t.Fatal("stepper did not wrap actual registry")
		}
	}
}

func TestFoliaPlaybackPreferencesNeverReplacePlayerOrBrowseRoute(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.BrowseWall = true
	a.route = route{page: pageBiliFolder, id: 880099}
	a.history = []route{{page: pageWhaleLibrary}}
	a.pl.Cue([]netease.Track{{ID: 880095, Name: "Synthetic song A", Duration: 120000}, {ID: 880096, Name: "Synthetic song B", Duration: 145000}})
	a.pl.Seek(24 * time.Second)
	before := takeSharedStillSnapshot(a)
	a.setFoliaVisualizer(func(p *foliaPlaybackSettings) {
		p.Style, p.Scene, p.Background = "monet", "cinema", "nomand"
		p.RandomStyle = false
		p.Appearance = "dark"
		p.SubtitleMode = "both"
		p.BackgroundOpacity = .51
	})
	if a.foliaStyle() != "monet" || !a.settings.LyricTrans || !a.settings.LyricRoman {
		t.Fatal("actual preference actions not applied")
	}
	a.setFoliaVisualizer(func(p *foliaPlaybackSettings) { p.RandomStyle = true })
	pick := a.foliaStyle()
	for range 30 {
		if a.foliaStyle() != pick {
			t.Fatal("random style changed on every frame")
		}
	}
	a.setFoliaStyle("still")
	if a.foliaStyle() != "still" || a.settings.Visualizer.RandomStyle {
		t.Fatal("explicit choice did not stop random style")
	}
	a.setFoliaLyricScale(1.4)
	reloaded := loadSettingsFrom(a.settings.path)
	if reloaded.Visualizer.Style != "still" || reloaded.Visualizer.Scene != "cinema" || reloaded.Visualizer.Background != "nomand" || reloaded.LyricScale != 1.4 {
		t.Fatalf("not persisted %+v", reloaded.Visualizer)
	}
	assertSharedStillSnapshot(t, a, before)
}

// The user's chosen default is Monet with its real side portrait (not
// the old centered masthead). Subsequent styles still replace only the
// actual native scene, not the player or browse route.
func TestFoliaDefaultInstrumentalAndSharedThemeRender(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	a.settings.NpCalm = false
	a.settings.Visualizer = defaultFoliaPlaybackSettings()
	a.pl.Cue([]netease.Track{{ID: 880100, Name: "Synthetic instrumental card", Duration: 96000}})
	a.pl.SetLyrics(nil)
	tt.SetDark(false)
	settle(tt)
	want := takeSharedStillSnapshot(a)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Move(760, 420)
	settle(tt)
	if !a.npOpen || a.npPane != paneLyrics || a.foliaStyle() != "monet" || a.settings.Visualizer.Background != "monet" || a.settings.Visualizer.ThemeSource != "cover" || a.more.npStudio.active || a.npSpot.cover.W > 0 {
		t.Fatal("opening an instrumental fell back to an old song player")
	}
	if cover, ok := tt.Find("专辑封面"); !ok || cover.W <= 130 || cover.H <= 130 || cover.X < 720 {
		t.Fatalf("default Monet did not use an actual right-side portrait %+v", cover)
	}
	if _, ok := tt.Find("返回"); ok {
		t.Fatal("default return remains visible away from its proximity")
	}
	tt.Move(40, 40)
	settle(tt)
	if r, ok := tt.Find("返回"); !ok || r.W <= 0 {
		t.Fatal("real shared return is unreachable on approach")
	}
	tt.Move(760, 420)
	settle(tt)
	for _, style := range []string{"still", "partita", "tilt", "monet", "fume", "cappella", "claddagh", "pendolo", "classic"} {
		a.setFoliaStyle(style)
		settle(tt)
		if a.npPane != paneLyrics || a.foliaStyle() != style || !a.npOpen || a.more.npStudio.active || a.npFlying() {
			t.Fatalf("style %s entered old layout or another page", style)
		}
		assertSharedStillSnapshot(t, a, want)
	}
	// Day/night is genuinely independent from the browsing appearance.
	a.setFoliaVisualizer(func(p *foliaPlaybackSettings) { p.Appearance = "light" })
	settle(tt)
	light := tt.Image().RGBAAt(1000, 150)
	if a.pal.dark || a.foliaAppearance().Dark {
		t.Fatal("light look incorrect")
	}
	a.setFoliaVisualizer(func(p *foliaPlaybackSettings) { p.Appearance = "dark" })
	settle(tt)
	dark := tt.Image().RGBAAt(1000, 150)
	if a.pal.dark || !a.foliaAppearance().Dark || light == dark {
		t.Fatal("playback theme did not really change without changing browsing theme")
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.nowPlaying || a.npOpen {
		t.Fatal("shared return failed")
	}
	assertSharedStillSnapshot(t, a, want)
}

// Missing fields adopt the new defaults, even in old partial settings.
// Explicit old choices (including the old default values) survive.
func TestFolia27NewDefaultsPreserveExplicitLegacyChoices(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct{ name, body, style, bg, source string }{
		{"fresh", "", "monet", "monet", "cover"},
		{"pre-folia", `{"lyricTrans":false,"lyricRoman":true}`, "monet", "monet", "cover"},
		{"partial", `{"visualizer":{"version":1,"style":"still"}}`, "still", "monet", "cover"},
		{"explicit-old", `{"visualizer":{"version":1,"style":"classic","background":"latent","themeSource":"default","themePreset":"ocean"}}`, "classic", "latent", "default"},
		{"explicit-custom", `{"visualizer":{"version":0,"style":"tilt","background":"sora","themeSource":"custom","customBackground":"#abcd12"}}`, "tilt", "sora", "custom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(root, tc.name+".json")
			if tc.body != "" {
				if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			s := loadStartupSettingsFrom(path)
			if p := s.Visualizer; p.Style != tc.style || p.Background != tc.bg || p.ThemeSource != tc.source {
				t.Fatalf("defaults overwritten or explicit choice lost: %+v", p)
			}
			if err := s.save(); err != nil {
				t.Fatal(err)
			}
			if p := loadStartupSettingsFrom(path).Visualizer; p.Style != tc.style || p.Background != tc.bg || p.ThemeSource != tc.source {
				t.Fatalf("roundtrip lost choices: %+v", p)
			}
		})
	}
}
