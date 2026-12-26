package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

const sharedStillExercise = "A quiet original exercise"

func setSharedStillFixture(a *app) {
	a.settings.NpCalm = false
	a.settings.LyricsStage = false
	a.settings.Visualizer = defaultFoliaPlaybackSettings()
	a.settings.Visualizer.Style = "still"
	a.npPane = paneLyrics
	a.pl.Cue([]netease.Track{
		{ID: 88001, Name: "Synthetic blue card", Duration: 180000},
		{ID: 88002, Name: "Synthetic amber card", Duration: 200000},
	})
	a.pl.SetLyrics([]lyrics.Line{
		{At: 0, Text: "A silent blue square"},
		{At: 4 * time.Second, Text: sharedStillExercise},
		{At: 8 * time.Second, Text: "Three dots in the margin"},
		{At: 12 * time.Second, Text: "A fourth practice line"},
	})
	a.pl.Seek(5 * time.Second)
}

type sharedStillSnapshot struct {
	r                route
	before, after    []route
	wall             bool
	queue            []netease.Track
	current          int64
	at               time.Duration
	scrollX, scrollY float32
}

func takeSharedStillSnapshot(a *app) sharedStillSnapshot {
	return sharedStillSnapshot{
		r: a.route, before: append([]route(nil), a.history...), after: append([]route(nil), a.forward...),
		wall: a.settings.BrowseWall, queue: append([]netease.Track(nil), a.pl.Queue()...),
		current: a.pl.Current().ID, at: a.pl.Position(), scrollX: a.pageScroll.X, scrollY: a.pageScroll.Y,
	}
}

func assertSharedStillSnapshot(t *testing.T, a *app, want sharedStillSnapshot) {
	t.Helper()
	got := takeSharedStillSnapshot(a)
	if !reflect.DeepEqual(got, want) || a.pl.Playing() {
		t.Fatalf("scene entered/exited with changed navigation or playback state: got %+v; want %+v; playing %v", got, want, a.pl.Playing())
	}
}

func assertSharedStillScene(t *testing.T, a *app, tt *ui.Tester, width, height float32) ui.Rect {
	t.Helper()
	ln, ok := tt.Find(sharedStillExercise)
	if !a.nowPlaying || !a.npOpen || !a.npImmersiveActive() || !ok || ln.W <= 0 || ln.H <= 0 {
		t.Fatalf("shared scene missing: open=%v pane=%v lyric=%+v found=%v", a.nowPlaying, a.npPane, ln, ok)
	}
	if abs32((ln.X+ln.W/2)-width/2) > 1 || ln.Y < height*.2 || ln.Y+ln.H > height*.8 {
		t.Fatalf("not a central lyric scene %+v (%vx%v)", ln, width, height)
	}
	if a.more.npStudio.active || a.npFlying() || a.npSpot.cover.W > 0 {
		t.Fatal("the old studio / fake hero flight leaked into centered lyrics")
	}
	if r, ok := tt.Find("专辑封面"); ok && r.W > 1 && r.H > 1 {
		t.Fatalf("a permanent cover overlaps the lyric scene: %+v", r)
	}
	return ln
}

func TestSharedStillClassicActualEntryAndReturn(t *testing.T) {
	a, tt := sharedBrowseFixture(t, false)
	setSharedStillFixture(a)
	a.history = []route{{page: pageHome}}
	a.forward = []route{{page: pageRecent}}
	settle(tt)
	tt.Wheel(900, 480, 0, 180)
	settle(tt)
	want := takeSharedStillSnapshot(a)
	// Both the cover and the rest of the old transport open one real scene.
	for _, entry := range []string{"播放栏封面", "打开正在播放"} {
		if err := tt.Click(entry); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
		tt.Frame()
		if a.npK <= 0 || a.npK >= 1 || !a.npSimpleTransition || a.npFlying() {
			t.Fatalf("expected one real entering sheet, k=%v", a.npK)
		}
		settle(tt)
		assertSharedStillScene(t, a, tt, 1440, 900)
		assertSharedStillSnapshot(t, a, want)
		// Actual mouse-back key, not directly rewriting the fixture.
		tt.Key(0, ui.KeyBack)
		tt.Frame()
		tt.Advance(80 * time.Millisecond)
		tt.Frame()
		if a.npK >= 1 || a.npK <= 0 {
			t.Fatalf("mid-exit k=%v", a.npK)
		}
		settle(tt)
		if a.nowPlaying || a.npOpen || tt.HasText(sharedStillExercise) {
			t.Fatal("closing did not reveal the underlying classic page")
		}
		assertSharedStillSnapshot(t, a, want)
	}
}

func TestSharedStillPosterSelectionAndCapsuleActualEntry(t *testing.T) {
	a, tt, p := newSelectionCameraFixture(t, true, true)
	setSharedStillFixture(a)
	_, at := selectionCameraSeat(t, p, false)
	tt.ClickAt(at.X, at.Y)
	settle(tt)
	if p.selected < 0 || !p.homeSelectionKnown {
		t.Fatal("poster not selected")
	}
	// Manual scroll after focus should leave the exact world occurrence large.
	tt.Wheel(1000, 420, 0, 80)
	settle(tt)
	camera, slot, index, zoom := wallCameraPoint(p), p.homeSelection, p.selected, p.zoom
	want := takeSharedStillSnapshot(a)
	// The actual expanded selection has a separate enter-playback button;
	// leave via Escape and check the same world occurrence and camera.
	if err := tt.Click("进入播放页"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	fromSelection := assertSharedStillScene(t, a, tt, 1440, 900)
	if a.npK != 1 {
		t.Fatal("reduce motion should open instantly")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	checkPoster := func() {
		t.Helper()
		now := wallCameraPoint(p)
		if p.selected != index || !p.homeSelectionKnown || p.homeSelection != slot || p.zoom != zoom || abs32(now.X-camera.X) > 1 || abs32(now.Y-camera.Y) > 1 {
			t.Fatalf("poster returned to a different occurrence/camera, selected=%d slot=%v camera=%v (was %v)", p.selected, p.homeSelection, now, camera)
		}
		assertSharedStillSnapshot(t, a, want)
	}
	checkPoster()
	// Opening through the floating browse capsule must be the identical
	// scene, not the older Now Playing workspace.
	tt.Move(720, 896)
	tt.Advance(dockHoverExpand + time.Millisecond)
	dockSettle(tt)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	fromDock := assertSharedStillScene(t, a, tt, 1440, 900)
	if fromSelection != fromDock {
		t.Fatalf("entry-dependent geometry %+v vs %+v", fromSelection, fromDock)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.nowPlaying {
		t.Fatal("escape failed to close shared scene")
	}
	checkPoster()
}

func TestSharedStillNativeRapidReversalAndSearch(t *testing.T) {
	a, tt := sharedBrowseFixture(t, false)
	setSharedStillFixture(a)
	settle(tt)
	want := takeSharedStillSnapshot(a)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(110 * time.Millisecond)
	tt.Frame()
	before := a.npK
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if d := abs32(a.npK - before); d > .05 {
		t.Fatalf("closing jumped: %v -> %v", before, a.npK)
	}
	tt.Advance(45 * time.Millisecond)
	tt.Frame()
	// Reverse while closing using the same shared state; the actual
	// transport under the non-intercepting departing sheet remains usable.
	before = a.npK
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d := abs32(a.npK - before); d > .08 {
		t.Fatalf("reopening jumped: %v -> %v", before, a.npK)
	}
	settle(tt)
	assertSharedStillScene(t, a, tt, 1440, 900)
	tt.Key(ui.Cmd, ui.KeyF)
	settle(tt)
	if a.nowPlaying || a.npOpen || !tt.Focused("搜索") {
		t.Fatal("classic search shortcut did not return to the original toolbar")
	}
	assertSharedStillSnapshot(t, a, want)
}

func TestFoliaKeyboardStyleAndFullscreenControls(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	setSharedStillFixture(a)
	settle(tt)
	want := takeSharedStillSnapshot(a)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Key(0, ui.KeyF11)
	tt.Frame()
	if !a.npFull || !a.nowPlaying {
		t.Fatal("fullscreen shortcut lost player")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.npFull || !a.nowPlaying {
		t.Fatal("first escape should exit fullscreen, not playback page")
	}
	tt.Key(ui.Cmd, ui.Key2)
	settle(tt)
	if a.npPane != paneLyrics || a.foliaStyle() != "classic" || !a.nowPlaying {
		t.Fatal("keyboard should select the new Classic visualizer, not the old stage")
	}
	tt.Key(ui.Cmd, ui.Key3)
	settle(tt)
	if a.npPane != paneLyrics || a.foliaStyle() != "monet" || !a.nowPlaying {
		t.Fatal("keyboard should select the new Monet visualizer, not another song route")
	}
	tt.Key(ui.Cmd, ui.Key1)
	settle(tt)
	assertSharedStillScene(t, a, tt, 1440, 900)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.nowPlaying {
		t.Fatal("escape failed")
	}
	assertSharedStillSnapshot(t, a, want)
}

// The in-seam search is a draft on the browsing surface. Entering the
// current song's playback page must not submit it, reset it or replace the
// original route. No platform request is made by typing this fixture.
func TestSharedStillPosterSearchDraftSurvivesReturn(t *testing.T) {
	a, tt, _ := newSelectionCameraFixture(t, false, true)
	setSharedStillFixture(a)
	settle(tt)
	if err := tt.Click("搜索歌曲"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Type("Synthetic draft, not submitted")
	tt.Frame()
	if !a.browseShell.searchOpen || a.browseShell.searchQuery != "Synthetic draft, not submitted" {
		t.Fatal("real draft was not entered")
	}
	want := takeSharedStillSnapshot(a)
	tt.Move(720, 896)
	tt.Advance(dockHoverExpand + time.Millisecond)
	dockSettle(tt)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	assertSharedStillScene(t, a, tt, 1440, 900)
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if !a.browseShell.searchOpen || a.browseShell.searchQuery != "Synthetic draft, not submitted" {
		t.Fatal("return forgot original search draft")
	}
	if _, ok := tt.Find("搜索在线平台"); !ok {
		t.Fatal("search surface not restored")
	}
	assertSharedStillSnapshot(t, a, want)
}

// The mini window's actual return command is still a return to the same
// main player app, not a new browse mode or a second playback route. Use the
// existing native test hook instead of opening a real user's desktop window.
func TestSharedStillMiniActualReturnKeepsScene(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	setSharedStillFixture(a)
	settle(tt)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	want := takeSharedStillSnapshot(a)
	old := onCloseMini
	returned := false
	onCloseMini = func(got *app) { returned = got == a }
	t.Cleanup(func() { onCloseMini = old })
	mini := ui.NewTester(a.miniView, 420, 132)
	mini.Move(200, 60)
	settle(mini)
	if err := mini.Click("回到主窗口"); err != nil {
		t.Fatal(err)
	}
	if !returned {
		t.Fatal("mini return command did not reach the same app")
	}
	settle(tt)
	assertSharedStillScene(t, a, tt, 1440, 900)
	assertSharedStillSnapshot(t, a, want)
}

// Software motion preference is distinct from OS ReduceMotion. It must
// snap our retained channel even when the operating system still allows
// springs. The first actual build of the playback surface must be visible,
// because the old browsing page has already been unmounted.
func TestSharedStillAppMotionOffActualImmediate(t *testing.T) {
	a, tt := sharedBrowseFixture(t, false)
	setSharedStillFixture(a)
	tt.SetPreferences(ui.Preferences{ReduceMotion: false})
	settle(tt)
	a.settings.Motion = "off"
	tt.Frame()
	want := takeSharedStillSnapshot(a)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.npOpen || a.npK != 1 || a.motion != motionOff {
		t.Fatalf("first real build with application motion off must visibly cover the window: open=%v k=%v motion=%v", a.npOpen, a.npK, a.motion)
	}
	tt.Frame()
	assertSharedStillScene(t, a, tt, 1440, 900)
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.npOpen || a.npK != 0 || a.nowPlaying {
		t.Fatal("motion-off return did not immediately close the scene")
	}
	assertSharedStillSnapshot(t, a, want)
	// Re-enabling motion at the closed endpoint must animate normally,
	// rather than resume the pre-off channel's stale position.
	a.settings.Motion = "full"
	tt.Frame()
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(90 * time.Millisecond)
	tt.Frame()
	if a.npK <= 0 || a.npK >= 1 {
		t.Fatalf("motion re-enabled but no real fade: k=%v", a.npK)
	}
	a.settings.Motion = "off"
	tt.Frame()
	if a.npK != 1 {
		t.Fatal("disabling motion in-flight did not snap the current visible scene")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.npOpen || a.npK != 0 || a.nowPlaying {
		t.Fatal("motion-off second return did not close immediately")
	}
	assertSharedStillSnapshot(t, a, want)
}
