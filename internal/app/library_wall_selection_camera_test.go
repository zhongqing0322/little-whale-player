package app

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// No real provider/account, media, or audio. The selected track may be
// cued as a silent current record, independently of poster selection.
func newSelectionCameraFixture(t *testing.T, finite, reduced bool) (*app, *ui.Tester, *libraryWallPageState) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.BrowseWall = true
	a.settings.BrowseHomeFinite = finite
	a.settings.ModeOnboardPending = false
	a.settings.Motion = "full"
	a.wh.loaded, a.bili.loaded, a.qql.loaded, a.lib.loaded, a.dl.loaded = true, true, true, true, true
	a.route = route{page: pageBiliFolder, id: 106}
	a.bili.openID = 106
	a.bili.openName = "Synthetic camera selection"
	n := 9
	if finite {
		n = 180
	}
	a.bili.tracks = testLibraryWallTracks(n)
	a.bili.folderTotal = n
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
	settle(tt)
	settle(tt)
	return a, tt, a.libraryWallPage()
}

func wallCameraPoint(p *libraryWallPageState) ui.Point { return addPoint(p.shown, p.pan) }

func selectionCameraSeat(t *testing.T, p *libraryWallPageState, avoidSelected bool) (libraryWallVisibleSeat, ui.Point) {
	t.Helper()
	at := wallCameraPoint(p)
	for _, seat := range p.visibleSeats {
		if avoidSelected && seat.index == p.selected {
			continue
		}
		r := seat.rect
		left, right := max(float32(210), at.X+r.X+12), min(float32(1320), at.X+r.X+r.W-12)
		top, bottom := max(float32(165), at.Y+r.Y+12), min(float32(680), at.Y+r.Y+r.H-12)
		if right-left < 24 || bottom-top < 24 {
			continue
		}
		x, y := (left+right)/2, (top+bottom)/2
		if p.selected >= 0 && p.homeSelectionKnown && seat.slot != p.homeSelection {
			hero := p.layout.seam(at).project(p.layout.homeRaw(p.homeSelection))
			if x >= hero.X+at.X && x < hero.X+hero.W+at.X && y >= hero.Y+at.Y && y < hero.Y+hero.H+at.Y {
				continue
			}
		}
		return seat, ui.Point{X: x, Y: y}
	}
	t.Fatal("couldn't find ordinary visible poster hit")
	return libraryWallVisibleSeat{}, ui.Point{}
}

// Even the blank area outside the finite sheet is a canvas, not a
// selection cancellation. Choose safe viewport coordinates clear of the
// actual moving spine and floating playback controls.
func selectionCameraGesturePoint(p *libraryWallPageState) ui.Point {
	at := wallCameraPoint(p)
	f := p.layout.seam(at)
	for _, x := range []float32{1220, 950, 740, 380, 160} {
		if x < f.left-10 || x > f.left+f.width+10 || f.width < 1 {
			return ui.Point{X: x, Y: 420}
		}
	}
	return ui.Point{X: 1300, Y: 300}
}

func finiteAwayTarget(t *testing.T, p *libraryWallPageState) ui.Point {
	t.Helper()
	l := p.layout
	for i := l.n - 1; i >= 0; i-- {
		slot := l.homePlan.slots[i]
		if slot == p.homeSelection {
			continue
		}
		r := l.homeRaw(slot)
		goal := l.clamp(ui.Point{X: 920 - r.X - r.W/2, Y: 420 - r.Y - r.H/2})
		hero := l.seam(goal).project(l.homeRaw(p.homeSelection))
		if hero.X+goal.X < 1440 && hero.X+hero.W+goal.X > 0 && hero.Y+goal.Y < 900 && hero.Y+hero.H+goal.Y > 0 {
			continue
		}
		visible := false
		l.visibleHomeSlots(goal, 1440, 900, func(_ int, _ homeWorldSlot, rr ui.Rect) {
			x, y := rr.X+goal.X+rr.W/2, rr.Y+goal.Y+rr.H/2
			if x > 210 && x < 1320 && y > 165 && y < 680 {
				visible = true
			}
		})
		if visible {
			return goal
		}
	}
	t.Fatal("couldn't reach a filled part of finite wall outside selected square")
	return ui.Point{}
}

func nativePosterDrag(t *testing.T, tt *ui.Tester, p *libraryWallPageState) {
	t.Helper()
	_, pt := selectionCameraSeat(t, p, true)
	at := wallCameraPoint(p)
	dx := float32(155)
	dy := float32(55)
	if p.layout.home == homeWallSingle {
		b := p.layout.bounds
		if b.X+b.W-at.X < 155 {
			dx = -155
		}
		if b.Y+b.H-at.Y < 55 {
			dy = -55
		}
	}
	if pt.X+dx > 1415 || pt.X+dx < 20 {
		dx = -dx
	}
	tt.Press(pt.X, pt.Y)
	tt.Advance(18 * time.Millisecond)
	tt.Move(pt.X+dx*.43, pt.Y+dy*.43)
	tt.Frame()
	tt.Advance(25 * time.Millisecond)
	tt.Move(pt.X+dx, pt.Y+dy)
	tt.Frame()
	tt.Release(pt.X+dx, pt.Y+dy)
	tt.Frame()
}

func assertPersistentSelection(t *testing.T, a *app, p *libraryWallPageState, i int, slot homeWorldSlot) {
	t.Helper()
	if p.selected != i || !p.homeSelectionKnown || p.homeSelection != slot || !p.posterFocus.has || p.posterFocus.slot != slot {
		t.Fatalf("selection/occurrence lost: selected=%d slot=%+v wanted %d %+v", p.selected, p.homeSelection, i, slot)
	}
	raw := p.layout.homeRaw(slot)
	if abs32(raw.W-6*p.layout.step) > .05 || abs32(raw.H-6*p.layout.step) > .05 {
		t.Fatalf("expanded occurrence collapsed: raw=%+v step %.2f", raw, p.layout.step)
	}
	if a.pl.Playing() {
		t.Fatal("camera action began playback")
	}
	if p.layout.home == homeWallLoop {
		c, _ := posterPeriod(p.layout.n)
		repeat := homeWorldSlot{col: slot.col + c, row: slot.row, k: slot.k}
		if ri, ok := p.layout.homeIndex(repeat); !ok || ri != p.viewIndex(i) {
			t.Fatal("wrong repeated fixture")
		}
		expected := homeGeom(repeat)
		other := p.layout.homeRaw(repeat)
		if abs32(other.W-expected.W*p.layout.step) > .05 || abs32(other.H-expected.H*p.layout.step) > .05 {
			t.Fatal("another occurrence of the same song expanded")
		}
	}
}

func TestPosterSelectionSurvivesCameraGestures(t *testing.T) {
	for _, finite := range []bool{false, true} {
		for _, reduced := range []bool{false, true} {
			t.Run(fmt.Sprintf("finite=%v/reduced=%v", finite, reduced), func(t *testing.T) {
				a, tt, p := newSelectionCameraFixture(t, finite, reduced)
				oldAt := wallCameraPoint(p)
				nativePosterDrag(t, tt, p)
				settle(tt)
				settle(tt)
				preSelect := wallCameraPoint(p)
				if p.selected >= 0 || a.pl.Playing() || abs32(preSelect.X-oldAt.X)+abs32(preSelect.Y-oldAt.Y) < 10 {
					t.Fatal("normal drag unexpectedly selected a song or didn't move")
				}
				picked, point := selectionCameraSeat(t, p, true)
				tt.ClickAt(point.X, point.Y)
				settle(tt)
				settle(tt)
				if p.selected != picked.index || p.homeSelection != picked.slot {
					t.Fatalf("wrong click occurrence: got %d %+v expected %d %+v", p.selected, p.homeSelection, picked.index, picked.slot)
				}
				assertPersistentSelection(t, a, p, picked.index, picked.slot)
				// Cue metadata to simulate a current song, without starting playback.
				tr := a.bili.tracks[picked.index]
				a.pl.Cue([]netease.Track{tr})
				settle(tt)
				settle(tt)
				origin := wallCameraPoint(p)
				zoom := p.zoom
				saveSharedPreview(t, tt, fmt.Sprintf("camera-focus-%v-%v-before.png", finite, reduced))
				nativePosterDrag(t, tt, p)
				tt.Advance(110 * time.Millisecond)
				tt.Frame()
				assertPersistentSelection(t, a, p, picked.index, picked.slot)
				settle(tt)
				settle(tt)
				afterDrag := wallCameraPoint(p)
				if !p.focusManual || abs32(afterDrag.X-origin.X)+abs32(afterDrag.Y-origin.Y) < 10 {
					t.Fatalf("drag after selecting failed: before=%+v after=%+v manual=%v", origin, afterDrag, p.focusManual)
				}
				// Move the actual expanded world slot completely offscreen.
				_, pointer := selectionCameraSeat(t, p, true)
				target := ui.Point{X: afterDrag.X + 2600, Y: afterDrag.Y - 1800}
				if finite {
					target = finiteAwayTarget(t, p)
				}
				tt.Scroll(pointer.X, pointer.Y, afterDrag.X-target.X, afterDrag.Y-target.Y)
				settle(tt)
				settle(tt)
				far := wallCameraPoint(p)
				assertPersistentSelection(t, a, p, picked.index, picked.slot)
				raw := p.layout.seam(far).project(p.layout.homeRaw(picked.slot))
				if raw.X+far.X < 1440 && raw.X+far.X+raw.W > 0 && raw.Y+far.Y < 900 && raw.Y+far.Y+raw.H > 0 {
					t.Fatalf("fixture did not move expanded occurrence outside viewport: %+v at %+v", raw, far)
				}
				saveSharedPreview(t, tt, fmt.Sprintf("camera-focus-%v-%v-away.png", finite, reduced))
				tt.Advance(2 * time.Second)
				tt.Frame()
				still := wallCameraPoint(p)
				if abs32(still.X-far.X)+abs32(still.Y-far.Y) > 1.5 {
					t.Fatal("offscreen selection automatically recentered")
				}
				// A zoom gesture changes pitch; it must not change the occurrence,
				// fly the camera to it, or forcibly shrink zoom to the focus-fit size.
				pointer = selectionCameraGesturePoint(p)
				tt.Pinch(pointer.X, pointer.Y, 1.22)
				settle(tt)
				settle(tt)
				if p.zoom <= zoom+.03 {
					t.Fatalf("manual zoom was forcibly undone: %.3f->%.3f", zoom, p.zoom)
				}
				assertPersistentSelection(t, a, p, picked.index, picked.slot)
				pointer = selectionCameraGesturePoint(p)
				tt.Pinch(pointer.X, pointer.Y, zoom/p.zoom)
				settle(tt)
				settle(tt)
				backFrom := wallCameraPoint(p)
				pointer = selectionCameraGesturePoint(p)
				tt.Scroll(pointer.X, pointer.Y, backFrom.X-origin.X, backFrom.Y-origin.Y)
				settle(tt)
				settle(tt)
				assertPersistentSelection(t, a, p, picked.index, picked.slot)
				saveSharedPreview(t, tt, fmt.Sprintf("camera-focus-%v-%v-back.png", finite, reduced))
				if _, ok := tt.Find("收起所选歌曲"); !ok {
					t.Fatalf("expanded occurrence didn't reappear on return: camera %+v original %+v", wallCameraPoint(p), origin)
				}
				if a.pl.Current() == nil || a.pl.Current().ID != tr.ID || len(a.pl.Queue()) != 1 {
					t.Fatal("camera changed the silent current record/queue")
				}
				// A new deliberate song selection still retargets the actual square,
				// and Escape closes selection, including if the square is offscreen.
				other, pt := selectionCameraSeat(t, p, true)
				tt.ClickAt(pt.X, pt.Y)
				settle(tt)
				settle(tt)
				assertPersistentSelection(t, a, p, other.index, other.slot)
				if p.focusManual {
					t.Fatal("new deliberate selection did not reenable one-time focus")
				}
				tt.Key(0, ui.KeyEscape)
				settle(tt)
				settle(tt)
				if p.selected >= 0 || p.posterFocus.has || len(p.layout.reflow) != 0 {
					t.Fatal("Escape didn't explicitly close selection")
				}
				if a.pl.Playing() || a.pl.Current() == nil || a.pl.Current().ID != tr.ID {
					t.Fatal("selection/closing altered current playback")
				}
			})
		}
	}
}

func TestPosterSelectionRemovedFromDirectory(t *testing.T) {
	a, tt, p := newSelectionCameraFixture(t, false, true)
	seat, pt := selectionCameraSeat(t, p, true)
	tt.ClickAt(pt.X, pt.Y)
	settle(tt)
	settle(tt)
	if p.selected != seat.index {
		t.Fatal("fixture selection not established")
	}
	removed := a.bili.tracks[seat.index].ID
	// Synthetic directory refresh with the selected track genuinely absent.
	var next []netease.Track
	for _, song := range a.bili.tracks {
		if song.ID != removed {
			next = append(next, song)
		}
	}
	a.bili.tracks = next
	a.bili.folderTotal = len(next)
	settle(tt)
	settle(tt)
	if p.selected >= 0 || p.posterFocus.has {
		t.Fatal("deleted track retained stale selection")
	}
	if a.pl.Playing() {
		t.Fatal("metadata refresh began audio")
	}
}
