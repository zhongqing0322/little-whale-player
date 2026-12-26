package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBookSpineControlsStayInWall(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.BrowseWall = true
	a.route = route{page: pageBiliFolder, id: 100}
	a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
	a.bili.openID = 100
	a.bili.tracks = testLibraryWallTracks(90)
	a.bili.folderTotal = 90
	start := a.route
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	tap := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	seam := func() float32 { p := a.libraryWallPage(); return p.layout.seam(addPoint(p.shown, p.pan)).width }
	check := func() {
		t.Helper()
		if !a.coverBrowseActive() || !a.settings.BrowseWall || a.route != start || a.pl.Playing() {
			t.Fatalf("spine action escaped wall or altered playback: route=%+v wall=%v", a.route, a.settings.BrowseWall)
		}
	}
	open := seam()
	tap("收起导航")
	compact := seam()
	if !(compact > 0 && compact < open-20) {
		t.Fatalf("expected smaller physical seam, got %v -> %v", open, compact)
	}
	check()
	if _, ok := tt.Find("搜索歌曲"); !ok {
		t.Fatal("folded spine must still expose song search")
	}
	tap("完全收起书脊")
	if !a.browseShell.hidden || seam() != 0 {
		t.Fatal("hidden spine must release entire reserved band")
	}
	if _, ok := tt.Find("曲库来源：哔哩哔哩"); ok {
		t.Fatal("hidden provider rail is still interactive")
	}
	tap("重新打开导航")
	tap("展开导航")
	if seam() < open*.84 {
		t.Fatalf("reopened band did not reclaim width: %g, want %g", seam(), open)
	}
	check()
	if !a.settings.BrowseIconsOnly {
		t.Fatal("default spine must use icons only")
	}
	// The primary gear now opens Settings directly, and the retired
	// ellipsis/label submenu must not reappear.
	tap("书脊设置")
	if !a.settingsView.open || a.menu.open {
		t.Fatal("book gear did not directly open settings")
	}
	if _, ok := tt.Find("更多书脊工具"); ok {
		t.Fatal("retired more entry remained")
	}
	tap("关闭")
	if a.settingsView.open {
		t.Fatal("could not dismiss settings")
	}
	check()
	// Existing saved preferences still round-trip, but are not exposed
	// as a competing primary navigation menu.
	a.setBookIconsOnly(false)
	tt.Frame()
	if a.settings.BrowseIconsOnly || loadStartupSettingsFrom(a.settings.path).BrowseIconsOnly {
		t.Fatal("legacy saved labels preference not preserved")
	}
	a.setBookIconsOnly(true)
	tt.Frame()
	if !a.settings.BrowseIconsOnly || !loadStartupSettingsFrom(a.settings.path).BrowseIconsOnly {
		t.Fatal("icon-only preference not saved")
	}
	check()
	// Modal menu has a deliberate short click-through guard after dismiss.
	a.menu.closedAt = a.menu.closedAt.Add(-1000000000)
	if err := chooseItem(tt, "外观与主题色", "主题色", accentColors[1].label); err != nil {
		t.Fatal(err)
	}
	if a.settings.Accent != accentColors[1].hex {
		t.Fatal("theme color not applied")
	}
	check()
}

func TestSharedAppearanceGlyph(t *testing.T) {
	for _, tc := range []struct {
		appearance string
		want       *ui.SVG
	}{
		{"light", iconSun},
		{"dark", iconMoon},
		{"system", iconMonitor},
		{"", iconMonitor},
	} {
		if got := appearanceIcon(tc.appearance); got != tc.want {
			t.Errorf("appearance %q did not use the shared traditional glyph", tc.appearance)
		}
	}
}

func TestBookIconsOnlyDefaultAndMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if !loadStartupSettingsFrom(path).BrowseIconsOnly {
		t.Fatal("new profile should default to icons")
	}
	if err := os.WriteFile(path, []byte(`{"appearance":"dark","browseWall":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := loadStartupSettingsFrom(path)
	if !s.BrowseIconsOnly || !s.BrowseWall || s.Appearance != "dark" || s.ModeOnboardPending {
		t.Fatal("legacy profile should use icon-only default while preserving previous choices")
	}
	s.BrowseIconsOnly = false
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if loadStartupSettingsFrom(path).BrowseIconsOnly {
		t.Fatal("explicit false must survive restart")
	}
}

func TestBookRailRhythm(t *testing.T) {
	for _, h := range []float32{480, 625, 900} {
		for _, only := range []bool{true, false} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.BrowseWall, a.settings.BrowseIconsOnly = true, only
			a.route = browseLanding(browseLocal)
			a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
			tt := ui.NewTester(a.view, 1440, int(h))
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("height=%v iconsOnly=%t, missing %s", h, only, label)
				}
				return r
			}
			last := find("搜索歌曲")
			for _, s := range browseSources {
				next := find("曲库来源：" + s.name)
				gap := next.Y - (last.Y + last.H)
				if gap < bookRailGap(max(1, h-wallCaptionHeight-wallCaptionGap), only)-1 {
					t.Fatalf("height=%v iconsOnly=%t: gap %v too small", h, only, gap)
				}
				last = next
			}
			theme := find("外观与主题色")
			hide := find("完全收起书脊")
			limit := h - a.wallDockSafeFoot(1440, 12)
			if hide.Y+hide.H > limit+1 || theme.Y >= hide.Y {
				t.Fatalf("height=%v iconsOnly=%t: bottom tools enter capsule safety area: theme=%+v hide=%+v limit=%v", h, only, theme, hide, limit)
			}
			// Short windows independently scroll the middle providers.
			// The four bottom tools must remain docked even as the last
			// provider is scrolled into view.
			if last.Y+last.H > theme.Y {
				search := find("搜索歌曲")
				tt.Scroll(search.X+search.W/2, search.Y+search.H/2, 0, 500)
				settle(tt)
				if find("外观与主题色") != theme || find("完全收起书脊") != hide {
					t.Fatal("scrolling the directory moved its fixed footer")
				}
				src := browseSources[len(browseSources)-1]
				last = find("曲库来源：" + src.name)
				if last.Y+last.H > theme.Y+1 {
					t.Fatalf("short directory cannot scroll into view: provider=%+v footer=%+v", last, theme)
				}
			}
		}
	}
}

func TestSharedSpineStableModeSwitch(t *testing.T) {
	for _, startWall := range []bool{true, false} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.path = filepath.Join(t.TempDir(), "settings.json")
		a.settings.BrowseWall = startWall
		a.route = route{page: pageBiliFolder, id: 100}
		a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
		a.bili.openID = 100
		a.bili.openName = "Silent collection"
		a.bili.profile.LoggedIn = true
		a.bili.folders = []bilibili.Folder{{ID: 100, Name: "Silent collection"}}
		a.bili.tracks = testLibraryWallTracks(90)
		a.bili.folderTotal = 90
		tt := ui.NewTester(a.view, 1440, 900)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Frame()
		if startWall {
			// Move the physical seam; toggling must re-dock the conventional
			// sidebar at the left without taking the route or the controls away.
			tt.Scroll(1320, 430, 80, 0)
			tt.Frame()
			tt.Frame()
		}
		// The original fixed classic toolbar also exposes appearance; use the
		// uniquely named spine tools for dock-relative geometry. The book
		// appearance action itself is exercised by TestBookSpineControlsStayInWall.
		labels := []string{"曲库来源：本地曲库", "曲库来源：哔哩哔哩", "曲库来源：QQ 音乐", "bilibili · 收藏夹", "书脊设置", "完全收起书脊"}
		before := make([]ui.Rect, len(labels))
		initialSeamX := a.browseShell.seamX
		for i, label := range labels {
			var ok bool
			before[i], ok = tt.Find(label)
			if !ok {
				t.Fatalf("startWall=%v missing %s", startWall, label)
			}
			before[i].X -= initialSeamX
			// Poster has a fixed 36-DIP safe line while classic retains
			// its original 8-DIP edge; no hover-dependent layout.
			inset := float32(wallCaptionEdge)
			if startWall {
				inset = wallCaptionHeight + wallCaptionGap
			}
			if before[i].Y < inset-1 {
				t.Fatalf("control %s intersects caption safe line: %+v", label, before[i])
			}
		}
		railY := before[0].Y
		for i := 0; i < 3; i++ {
			before[i].Y -= railY
		}
		if _, ok := tt.Find("搜索歌曲"); ok != startWall {
			t.Fatal("only poster mode exposes primary search")
		}
		if startWall {
			tt.Move(initialSeamX+10, 4)
			tt.Frame()
			if !a.chrome.shown || a.chrome.inset != wallCaptionHeight+wallCaptionGap {
				t.Fatal("wall titlebar lost its fixed safe line")
			}
			for _, label := range labels {
				b, ok := tt.Find(label)
				if !ok || b.Y < wallCaptionHeight-1 {
					t.Fatalf("control %s intersects visible chrome: %+v", label, b)
				}
			}
			tt.Move(1320, 430)
			tt.Frame()
			if a.chrome.shown || a.chrome.inset != wallCaptionHeight+wallCaptionGap {
				t.Fatal("closed chrome changed the safe line")
			}
		}
		r := a.route
		for turn := 0; turn < 2; turn++ {
			label := "切换到封面墙模式"
			if a.settings.BrowseWall {
				label = "切换到常规模式"
			}
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()
			wantX := float32(0)
			if a.settings.BrowseWall {
				wantX = browseNavGeometry(1440, 900).x
			}
			if abs32(a.browseShell.seamX-wantX) > 1 || a.browseShell.seamW < 1 {
				t.Fatalf("mode switch from wall=%v turn=%d: seam=%v want %v width=%v", startWall, turn, a.browseShell.seamX, wantX, a.browseShell.seamW)
			}
			if _, ok := tt.Find("搜索歌曲"); ok != a.settings.BrowseWall {
				t.Fatal("classic rail must omit duplicate search")
			}
			local, _ := tt.Find("曲库来源：本地曲库")
			for i, label := range labels {
				x, ok := tt.Find(label)
				x.X -= wantX
				if i < 3 {
					x.Y -= local.Y
				}
				old := before[i]
				// The first row follows the actual fixed top (36 in
				// poster, 34 in classic to clear the new common hairline).
				// The footer retains its separate max-capsule reserve;
				// provider rhythm and route identity must remain intact.
				if i == 3 && a.settings.BrowseWall != startWall {
					delta := bookChromeContentTop(wallCaptionHeight+wallCaptionGap, 21) - bookChromeContentTop(wallCaptionEdge, 21)
					if startWall {
						delta = -delta
					}
					old.Y += delta
				}
				if i >= 4 && a.settings.BrowseWall != startWall {
					delta := float32(32 + wallDockExpandedHeight + wallDockSafeGap - 12)
					if !startWall {
						delta = -delta
					}
					old.Y += delta
				}
				if !ok || abs32(x.X-old.X) > 1 || abs32(x.Y-old.Y) > 1 || abs32(x.W-old.W) > 1 || abs32(x.H-old.H) > 1 {
					t.Fatalf("startWall=%v turn=%d %s changed its dock-relative geometry: before %+v after %+v", startWall, turn, label, old, x)
				}
			}
			if a.route != r || a.browseShell.folded || a.pl.Playing() {
				t.Fatal("switching changed source, fold state, or playback")
			}
		}
	}
}

func TestSharedSpineAnimatedSlide(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Appearance = "light"
	a.settings.Motion = "full"
	a.route = route{page: pageBiliFolder, id: 100}
	a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
	a.bili.openID = 100
	a.bili.tracks = testLibraryWallTracks(90)
	a.bili.folderTotal = 90
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: false})
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	target := browseNavGeometry(1440, 900).x
	if abs32(a.browseShell.seamX) > 1 {
		t.Fatal("classic must begin flush-left")
	}
	if err := tt.Click("切换到封面墙模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	ttt := tt // snapshot intermediate native frames, not only final layout
	_ = ttt
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	mid := a.browseShell.seamX
	if mid <= 1 || mid >= target-1 {
		t.Fatalf("expected intermediate rising seam, got %v target=%v", mid, target)
	}
	tt.Advance(browseMorphFull)
	tt.Frame()
	if abs32(a.browseShell.seamX-target) > 1 {
		t.Fatalf("wall final seam=%v target=%v", a.browseShell.seamX, target)
	}
	if err := tt.Click("切换到常规模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	mid = a.browseShell.seamX
	if mid <= 1 || mid >= target-1 {
		t.Fatalf("expected intermediate returning seam, got %v target=%v", mid, target)
	}
	tt.Advance(browseMorphFull)
	tt.Frame()
	if abs32(a.browseShell.seamX) > 1 || a.pl.Playing() {
		t.Fatalf("classic did not settle left: %v", a.browseShell.seamX)
	}
}
