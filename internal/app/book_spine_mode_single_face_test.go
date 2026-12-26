package app

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// MyGo's pinned test renderer keeps inert exit copies in the actual
// paint tree, while Find/Texts deliberately omit them. Count the face
// nodes themselves, via read-only reflection in tests only. No unsafe
// or production dependency hooks. Also assert actual rendered pixels.
func countPaintedBookFaces(t *testing.T, tt *ui.Tester) (live, ghost int) {
	t.Helper()
	rt := reflect.ValueOf(tt).Elem().FieldByName("rt")
	if !rt.IsValid() || rt.IsNil() {
		t.Fatal("expected pinned native tester render tree")
	}
	root := rt.Elem().FieldByName("c").FieldByName("root")
	var walk func(reflect.Value, bool)
	walk = func(ptr reflect.Value, leaving bool) {
		if !ptr.IsValid() || ptr.IsNil() {
			return
		}
		n := ptr.Elem()
		leaving = leaving || n.FieldByName("leaving").Uint() != 0
		key := n.FieldByName("key")
		if key.Kind() == reflect.Interface && !key.IsNil() {
			k := key.Elem()
			if k.Kind() == reflect.String && k.String() == "book-live-face" {
				if leaving {
					ghost++
				} else {
					live++
				}
			}
		}
		for child := n.FieldByName("first"); child.IsValid() && !child.IsNil(); child = child.Elem().FieldByName("next") {
			walk(child, leaving)
		}
	}
	walk(root, false)
	return
}

// Reproduce the exact toolkit lifecycle failure without another app
// layer: one stable live host, the real production face helper, and
// synthetic colored pixels at the two presentation layouts.
func TestBookStableFaceDoesNotExitOnPresentationChange(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	a.motion = motionFull
	m := bookSpineMotion{known: true, wall: true, opacity: 1, width: 120, viewW: 120, viewH: 180}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c.Key("seam-track")).Fill().Clip().Background(ui.RGB(230, 230, 230)).Children(func() {
			a.drawBookSpineFace(c.Key("turning-book"), &m, 120, func(c *ui.Context, _ float32) {
				if a.settings.BrowseWall {
					ui.Box(c.Key("same-icon")).Absolute().Top(30).Left(20).Size(20, 20).Background(ui.RGB(220, 30, 20))
				} else {
					ui.Box(c.Key("same-icon")).Absolute().Top(80).Left(20).Size(20, 20).Background(ui.RGB(20, 40, 230))
				}
			})
		})
	}, 120, 180)
	check := func(wall bool) {
		t.Helper()
		live, ghost := countPaintedBookFaces(t, tt)
		if live != 1 || ghost != 0 {
			t.Fatalf("stable face has extra paint node: live=%d ghost=%d", live, ghost)
		}
		im := tt.Image()
		bg := color.RGBA{R: 230, G: 230, B: 230, A: 255}
		red := color.RGBA{R: 220, G: 30, B: 20, A: 255}
		blue := color.RGBA{R: 20, G: 40, B: 230, A: 255}
		old, new := im.RGBAAt(30, 40), im.RGBAAt(30, 90)
		if wall && (old != red || new != bg) || !wall && (old != bg || new != blue) {
			t.Fatalf("old and new mode painted together: wall=%v old=%v new=%v", wall, old, new)
		}
	}
	check(true)
	generation := m.generation
	for _, wall := range []bool{false, true, false, true, false} {
		a.settings.BrowseWall, m.wall = wall, wall
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
		check(wall)
		if m.generation != generation {
			t.Fatal("mere presentation change renewed native input host")
		}
	}
	tt.Advance(3200 * time.Millisecond)
	tt.Frame()
	check(false)
}

func saveBookModeFaceShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("WHALE_BOOK_MODE_FACE_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

// Audit all actual rendered sidebar instances and the real NetEase
// logo's pixels. A ghost can be invisible to input/AX yet still paint an
// extra red icon or old text at a shifted vertical location.
func assertSingleNativeBookModeFace(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	live, ghost := countPaintedBookFaces(t, tt)
	if live != 1 || ghost != 0 {
		t.Fatalf("two faces during mode motion: live=%d ghost=%d phase=%d", live, ghost, a.browseShell.turn.phase)
	}
	for _, src := range browseSources {
		label := "曲库来源：" + src.name
		n := 0
		for _, text := range tt.Texts() {
			if text == label {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("live accessible navigation count %q=%d", label, n)
		}
	}
	rect, ok := tt.Find("曲库来源：网易云音乐")
	if !ok {
		t.Fatal("native provider control not found")
	}
	img := tt.Image()
	inside, outside := 0, 0
	for y := 25; y < min(img.Bounds().Dy(), int(rect.Y+rect.H+105)); y++ {
		for x := max(0, int(rect.X)); x < min(img.Bounds().Dx(), int(rect.X+rect.W)); x++ {
			p := img.RGBAAt(x, y)
			if p.R > 155 && p.G < 82 && p.B < 100 {
				if float32(y) >= rect.Y-2 && float32(y) <= rect.Y+rect.H+2 {
					inside++
				} else {
					outside++
				}
			}
		}
	}
	if inside < 20 || outside > 3 {
		t.Fatalf("native red source icon painted in old row: rect=%+v inside=%d outside=%d", rect, inside, outside)
	}
}

func TestBookModeSingleNativeFaceFrames(t *testing.T) {
	oldQQ := qqName
	t.Cleanup(func() { qqName = oldQQ })
	cases := []struct {
		name, motion string
		w, h         int
		reduced      bool
	}{
		{"full-desktop", "full", 1440, 900, false},
		{"lite-short", "lite", 880, 680, false},
		{"reduced-short", "full", 880, 680, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := landingFixture(t, true, tc.w, tc.h)
			seedOnlineBookPlaylists(t, a)
			a.settings.Motion = tc.motion
			a.route = browseLanding(browseNetease)
			tt.SetPreferences(ui.Preferences{ReduceMotion: tc.reduced})
			landingSettle(a, tt)
			landingSettle(a, tt)
			assertSingleNativeBookModeFace(t, a, tt)
			generation := a.browseShell.turn.generation
			clickMode := func(wall bool) {
				t.Helper()
				label := "切换到常规模式"
				if wall {
					label = "切换到封面墙模式"
				}
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if a.settings.BrowseWall != wall {
					t.Fatalf("mode button had stale input: want wall %v", wall)
				}
			}
			sample := func(name string, d time.Duration) {
				t.Helper()
				tt.Advance(d)
				tt.Frame()
				assertSingleNativeBookModeFace(t, a, tt)
				if tc.name == "full-desktop" {
					saveBookModeFaceShot(t, tt, name)
				}
			}
			// Full logical frame checks; old Exit used to live 3s.
			clickMode(false)
			sample("classic-000ms", 0)
			sample("classic-065ms", 65*time.Millisecond)
			sample("classic-145ms", 80*time.Millisecond)
			sample("classic-300ms", 155*time.Millisecond)
			sample("classic-500ms", 200*time.Millisecond)
			sample("classic-3300ms", 2800*time.Millisecond)
			if a.browseShell.turn.generation != generation {
				t.Fatal("stable sidebar lost its native host identity")
			}
			// Immediate reverse uses the still-operable shared mode
			// control, not a second hidden navigation/input tree.
			clickMode(true)
			sample("poster-060ms", 60*time.Millisecond)
			clickMode(false)
			sample("rapid-reverse-060ms", 60*time.Millisecond)
			clickMode(true)
			sample("rapid-back-400ms", 400*time.Millisecond)
			sample("rapid-back-3300ms", 2900*time.Millisecond)
			// On a settled poster, a true source change must still
			// keep precisely one inert old face while it turns.
			if err := tt.Click("曲库来源：QQ 音乐"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(65 * time.Millisecond)
			tt.Frame()
			live, ghost := countPaintedBookFaces(t, tt)
			if tc.reduced {
				if live != 1 || ghost != 0 {
					t.Fatal("reduced motion created old face")
				}
			} else if a.browseShell.turn.phase == 1 {
				if live != 0 || ghost != 1 {
					t.Fatalf("true turn must retain exactly one outgoing face: live=%d ghost=%d", live, ghost)
				}
			} else if live+ghost != 1 {
				t.Fatalf("route face count %d+%d", live, ghost)
			}
			landingSettle(a, tt)
			assertSingleNativeBookModeFace(t, a, tt)
			if a.route != browseLanding(browseQQ) || a.pl.Playing() {
				t.Fatal("source switch or playback semantics changed")
			}
		})
	}
}

func TestBookModeSingleFaceWhileCollectionWaiting(t *testing.T) {
	a, tt := routeTransitionFixture(t, true, false)
	injectPendingFolder(a, 29)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !a.browseRouteVisual.waiting {
		t.Fatal("expected delayed collection")
	}
	assertSingleNativeBookModeFace(t, a, tt)
	if err := tt.Click("切换到常规模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, d := range []time.Duration{0, 80 * time.Millisecond, 90 * time.Millisecond} {
		tt.Advance(d)
		tt.Frame()
		assertSingleNativeBookModeFace(t, a, tt)
	}
	a.bili.tracks = a.bili.folderCache[29].tracks
	a.bili.tracksLoading = false
	a.bili.tracksLoaded = true
	tt.Frame()
	for _, d := range []time.Duration{65 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond, 3200 * time.Millisecond} {
		tt.Advance(d)
		tt.Frame()
		assertSingleNativeBookModeFace(t, a, tt)
	}
	if a.settings.BrowseWall || a.route.id != 29 || a.pl.Playing() {
		t.Fatal("delayed mode switch did not land correctly")
	}
}

// A new user action during an in-flight mode slide must neither create
// a second sidebar nor strand the search input after the slide ends.
func TestBookModeImmediateSourceAndSearch(t *testing.T) {
	a, tt := bookTurnFixture(t, false)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("切换到常规模式")
	landingSettle(a, tt)
	assertSingleNativeBookModeFace(t, a, tt)
	click("切换到封面墙模式")
	tt.Advance(55 * time.Millisecond)
	tt.Frame()
	if !a.browseVisual.modeActive {
		t.Fatal("expected actual mode slide")
	}
	assertSingleNativeBookModeFace(t, a, tt)
	click("曲库来源：本地曲库")
	for _, d := range []time.Duration{0, 45 * time.Millisecond, 85 * time.Millisecond, 150 * time.Millisecond, 400 * time.Millisecond} {
		tt.Advance(d)
		tt.Frame()
		live, ghost := countPaintedBookFaces(t, tt)
		if live+ghost != 1 || a.browseVisual.modeActive && ghost != 0 {
			t.Fatalf("source chosen during mode slide painted two faces: %d+%d", live, ghost)
		}
	}
	landingSettle(a, tt)
	assertSingleNativeBookModeFace(t, a, tt)
	if a.route != browseLanding(browseLocal) || !a.settings.BrowseWall {
		t.Fatal("source chosen on slide was lost")
	}
	click("搜索歌曲")
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if !a.browseShell.searchOpen {
		t.Fatal("real search face not open")
	}
	if _, ok := tt.Find("搜索在线平台"); !ok {
		t.Fatal("search input not mounted")
	}
	tt.Type("离线搜索焦点")
	tt.Frame()
	if a.browseShell.searchQuery != "离线搜索焦点" {
		t.Fatal("real search input lost focus")
	}
	if live, ghost := countPaintedBookFaces(t, tt); live != 1 || ghost != 0 {
		t.Fatalf("search face duplicated: %d+%d", live, ghost)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	landingSettle(a, tt)
	assertSingleNativeBookModeFace(t, a, tt)
	if a.browseShell.searchOpen || a.route != browseLanding(browseLocal) || a.pl.Playing() {
		t.Fatal("search close did not restore the current source")
	}
}
