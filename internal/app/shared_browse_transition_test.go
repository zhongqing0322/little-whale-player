package app

import (
	"fmt"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

func sharedBrowseFixture(t *testing.T, reduced bool) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = loadStartupSettingsFrom(filepath.Join(t.TempDir(), "settings.json"))
	a.settings.BrowseWall = false
	a.settings.ModeOnboardPending = false
	a.settings.save()
	a.route = route{page: pageWhaleLibrary}
	a.bili.loaded, a.qql.loaded, a.wh.loaded, a.lib.loaded, a.dl.loaded = true, true, true, true, true
	a.wh.lib = &whale.Library{}
	a.lib.tracks = testLibraryWallTracks(90)
	a.pl.Cue([]netease.Track{{ID: 90901, Name: "Offline fixture"}})
	if os.Getenv("WHALE_CLASSIC_LAYOUT_SHOTS") != "" {
		installSharedPreviewArt(t, a)
	}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
	settle(tt)
	settle(tt)
	return a, tt
}

func installSharedPreviewArt(t *testing.T, a *app) {
	t.Helper()
	for i := 0; i < 12; i++ {
		f, err := os.Open(filepath.Join("testdata", "library-sleeves", fmt.Sprintf("%02d.jpg", i)))
		if err != nil {
			t.Fatal(err)
		}
		im, err := jpeg.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		url := fmt.Sprintf("fixture-shared-%d", i)
		bmp := ui.NewBitmap(im)
		for _, size := range []int{80, 96, 120, 240, 320, 600} {
			a.art.art[netease.Sized(url, size)] = &artwork{bmp: bmp, tint: libraryWallTones[i%len(libraryWallTones)], used: time.Now()}
		}
	}
	for i := range a.lib.tracks {
		a.lib.tracks[i].Album.PicURL = fmt.Sprintf("fixture-shared-%d", i%12)
	}
	tr := *a.pl.Current()
	tr.Album.PicURL = "fixture-shared-0"
	a.pl.Cue([]netease.Track{tr})
}

func saveSharedPreview(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("WHALE_CLASSIC_LAYOUT_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

func assertSharedSourceRect(t *testing.T, tt *ui.Tester, before ui.Rect) {
	t.Helper()
	r, ok := tt.Find("曲库来源：本地曲库")
	if !ok || abs32(r.X-before.X) > 1.2 || abs32(r.Y-before.Y) > 1.2 || abs32(r.W-before.W) > 1.2 || abs32(r.H-before.H) > 1.2 {
		t.Fatalf("shared sidebar moved on presentation switch: before=%+v after=%+v found=%v", before, r, ok)
	}
}

func TestSharedBrowseModeContentOnly(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	old := a.route
	before, ok := tt.Find("曲库来源：本地曲库")
	if !ok {
		t.Fatal("classic does not mount shared book navigation")
	}
	classicSpine := before
	if abs32(a.browseShell.seamX) > 1 {
		t.Fatal("classic spine not docked at left edge")
	}
	if !a.wallUsesDetail() || len(a.shownTracks) != 90 {
		t.Fatalf("classic list not functional: n=%d", len(a.shownTracks))
	}
	if _, ok := tt.Find("在列表内搜索"); !ok {
		t.Fatal("not the real classic track list")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		settle(tt)
	}
	// Keep the actual list position across presentation switches.
	tt.Scroll(1110, 520, 0, 470)
	tt.Frame()
	y := a.pageScroll.Y
	click("切换到封面墙模式")
	if !a.settings.BrowseWall || a.route != old || a.wallUsesDetail() {
		t.Fatal("switch abandoned selected page")
	}
	posterSpine := classicSpine
	posterSpine.X += browseNavGeometry(1440, 900).x
	search, exists := tt.Find("搜索歌曲")
	if !exists {
		t.Fatal("poster lost its own search rail row")
	}
	posterSpine.Y += search.H + bookRailGap(900-a.chrome.inset, a.settings.BrowseIconsOnly) + bookChromeContentTop(a.chrome.inset, 21) - bookChromeContentTop(wallCaptionEdge, 21)
	assertSharedSourceRect(t, tt, posterSpine)
	p := a.libraryWallPage()
	p.selectTrack(a.libraryWallData(p), 13)
	settle(tt)
	settle(tt)
	cam := addPoint(p.shown, p.pan)
	before, ok = tt.Find("曲库来源：本地曲库")
	// Selection can pan the seam offscreen naturally. Reopen it using
	// the real control to measure a visible book position.
	if !ok {
		click("重新打开导航")
		before, ok = tt.Find("曲库来源：本地曲库")
		cam = addPoint(p.shown, p.pan)
	}
	if !ok {
		t.Fatal("cannot inspect shared spine after selecting a tile")
	}
	click("切换到常规模式")
	assertSharedSourceRect(t, tt, classicSpine)
	if abs32(a.browseShell.seamX) > 1 {
		t.Fatal("panned wall left a blank classic gutter")
	}
	if a.route != old || a.settings.BrowseWall || len(a.shownTracks) != 90 {
		t.Fatal("switch did not restore classic native list")
	}
	if a.pageScroll.Y != y {
		t.Fatalf("mode switch changed classic scroll %.1f -> %.1f", y, a.pageScroll.Y)
	}
	zoom := p.zoom
	click("切换到封面墙模式")
	assertSharedSourceRect(t, tt, posterSpine)
	next := a.libraryWallPage()
	// X is intentionally re-anchored at the natural poster inset; Y, zoom, selection and route stay.
	if next != p || next.selected != 13 || abs32(next.zoom-zoom) > .001 || abs32(addPoint(next.shown, next.pan).Y-cam.Y) > 2 {
		t.Fatalf("mode switch lost wall selection/camera: selected=%d old=%v new=%v", next.selected, cam, addPoint(next.shown, next.pan))
	}
	if a.pl.Playing() || a.pl.Current() == nil || a.pl.Current().ID != 90901 {
		t.Fatal("mode switch changed playback")
	}
}

func TestSharedBrowseClassicFullRemainder(t *testing.T) {
	for _, width := range []int{880, 1166, 1440} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, _ := sharedBrowseFixture(t, true)
			tt := ui.NewTester(a.view, width, 900)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			settle(tt)
			settle(tt)
			leaf, book := a.browseVisual.leafRect, a.browseShell.seamW
			if abs32(a.browseShell.seamX) > 1 || abs32(leaf.X-book) > 1.1 || abs32(leaf.X+leaf.W-float32(width)) > 1.1 {
				t.Fatalf("classic not occupying the entire right remainder: book x=%v w=%v leaf=%+v", a.browseShell.seamX, book, leaf)
			}
			if !a.sharedClassicBarDrawn {
				t.Fatal("usable classic player bar was not mounted")
			}
			cover := barElement(t, tt, "播放栏封面")
			tool := barElement(t, tt, "歌曲详情")
			prog := barElement(t, tt, "播放进度")
			if cover.X < leaf.X || prog.W < 48 || tool.X+tool.W > float32(width)-4 {
				t.Fatalf("classic player clipped: cover=%v progress=%v detail=%v", cover, prog, tool)
			}
			if dir := os.Getenv("WHALE_CLASSIC_LAYOUT_SHOTS"); dir != "" {
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("classic-%d.png", width)))
				if err != nil {
					t.Fatal(err)
				}
				if err = png.Encode(f, tt.Image()); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
		})
	}
}

func TestSharedBrowseModeContentFade(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		a, tt := sharedBrowseFixture(t, reduced)
		old, ok := tt.Find("曲库来源：本地曲库")
		if !ok {
			t.Fatal("missing stationary nav")
		}
		if err := tt.Click("切换到封面墙模式"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if reduced && a.browseVisual.opacity != 1 {
			t.Fatal("reduced motion still animated")
		}
		if !reduced && (a.browseVisual.opacity < 0 || a.browseVisual.opacity >= 1) {
			t.Fatalf("content didn't visibly ease in: %.2f", a.browseVisual.opacity)
		}
		goal := browseNavGeometry(1440, 900).x
		if !reduced {
			tt.Advance(65 * time.Millisecond)
			tt.Frame()
			mid := a.browseShell.seamX
			if mid <= 1 || mid >= goal-1 {
				t.Fatalf("poster transition did not slide through intermediate x: %.1f of %.1f", mid, goal)
			}
			if rr, ok := tt.Find("曲库来源：本地曲库"); !ok || rr.Y <= old.Y+.3 || rr.Y >= old.Y+55 {
				t.Fatalf("wall-only rail search snapped the existing provider rows: old %.1f mid %.1f", old.Y, rr.Y)
			}
			saveSharedPreview(t, tt, "poster-mid-1440.png")
		}
		tt.Advance(browseMorphFull)
		tt.Frame()
		if a.browseVisual.opacity != 1 {
			t.Fatal("content transition failed to settle")
		}
		poster := old
		poster.X += goal
		search, exists := tt.Find("搜索歌曲")
		if !exists {
			t.Fatal("poster lost its independent search row")
		}
		poster.Y += search.H + bookRailGap(900-a.chrome.inset, a.settings.BrowseIconsOnly) + bookChromeContentTop(a.chrome.inset, 21) - bookChromeContentTop(wallCaptionEdge, 21)
		assertSharedSourceRect(t, tt, poster)
		if !reduced {
			saveSharedPreview(t, tt, "poster-settled-1440.png")
		}
		if err := tt.Click("切换到常规模式"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !reduced {
			tt.Advance(65 * time.Millisecond)
			tt.Frame()
			mid := a.browseShell.seamX
			if mid <= 1 || mid >= goal-1 {
				t.Fatalf("reverse did not slide through intermediate x: %.1f of %.1f", mid, goal)
			}
			leaf := a.browseVisual.leafRect
			// The traditional list lays out at its final full width while the
			// retained poster sheet retracts. This prevents responsive
			// toolbar/list breakpoints from snapping halfway through.
			if abs32(leaf.X+leaf.W-1440) > 1.5 || abs32(leaf.X-a.browseShell.seamW) > 2 || a.browseVisual.clipRight < mid+a.browseShell.seamW-2 || a.browseVisual.clipRight >= 1440 {
				t.Fatalf("list/real reveal does not fill the right remainder: %v reveal %.1f", leaf, a.browseVisual.clipRight)
			}
			saveSharedPreview(t, tt, "classic-mid-1440.png")
		}
		tt.Advance(browseMorphFull)
		tt.Frame()
		tt.Frame()
		assertSharedSourceRect(t, tt, old)
		if abs32(a.browseVisual.leafRect.X-a.browseShell.seamW) > 1.2 || abs32(a.browseVisual.leafRect.X+a.browseVisual.leafRect.W-1440) > 1.2 {
			t.Fatal("classic left gutter persisted after animation")
		}
	}
}

func TestSharedBrowseUnifiedSearchClassicAndWall(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	q := "Synthetic metadata"
	r := route{page: pageSearch, query: q, kind: netease.SearchSongs}
	a.searches[r] = &searchData{res: netease.SearchResult{Songs: []netease.Track{{ID: 901, Name: "Offline found"}}, Total: 1}, page: paged{loaded: true}}
	a.settings.SearchSource = "netease"
	original := a.route
	if _, ok := tt.Find("搜索歌曲"); ok {
		t.Fatal("classic must not mount rail search")
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != original || a.settings.BrowseWall || a.browseShell.searchOpen {
		t.Fatal("clicking traditional top search must not replace current view")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if a.route != original {
		t.Fatal("classic Ctrl+F must only focus top input")
	}
	tt.Type(q)
	tt.Frame()
	if a.query != q {
		t.Fatalf("classic top search did not accept typing: query=%q", a.query)
	}
	if err := tt.Click("提交搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	settle(tt)
	if a.route != r || a.query != q || len(a.shownTracks) != 1 {
		t.Fatalf("classic search lost original backend: route=%#v query=%q shown=%d source=%q", a.route, a.query, len(a.shownTracks), a.settings.SearchSource)
	}
	if _, ok := tt.Find("曲库来源：本地曲库"); !ok {
		t.Fatal("classic search removed spine")
	}
    if _, ok := tt.Find("搜索结果"); ok {
        t.Fatal("duplicate secondary search results shortcut present")
    }
    if _, ok := tt.Find("搜索"); !ok {
        t.Fatal("traditional unified search field lost")
    }
	if err := tt.Click("切换到封面墙模式"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.route != r || a.query != q || len(a.shownTracks) != 1 || !a.settings.BrowseWall {
		t.Fatal("search changed route or results on switching presentation")
	}
	if _, ok := tt.Find("搜索歌曲"); !ok {
		t.Fatal("poster mode missing primary search")
	}
	if _, ok := tt.Find("音乐来源"); !ok {
		t.Fatal("three-platform switch missing")
	}
	if a.pl.Playing() {
		t.Fatal("search unexpectedly started audio")
	}
}
