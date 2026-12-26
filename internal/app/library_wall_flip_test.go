package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func flipTestFace(slot int, x float32, title string) wallFlipFace {
	return wallFlipFace{slot: homeWorldSlot{k: slot}, index: slot, screenRect: ui.Rect{X: x, Y: 20, W: 96, H: 80}, step: 48, item: libraryWallItem{title: title}, motion: uprightWallFlip()}
}
func TestWallFlipPhysicalSlotPlan(t *testing.T) {
	now := time.Unix(111, 0)
	before := []wallFlipFace{flipTestFace(0, 4, "old left"), flipTestFace(1, 220, "old right"), flipTestFace(2, 340, "unchanged")}
	after := []wallFlipFace{flipTestFace(0, 4, "new left"), flipTestFace(1, 220, "new right"), before[2]}
	f := newWallFlipState(before, ui.Point{X: 160, Y: 40}, true)
	f.begin(now, after, false)
	if f.reshape || f.complete() || len(f.liveSteps) != 2 || f.oldSteps[2].animate {
		t.Fatalf("stationary changed faces only: %+v", f)
	}
	for i := 0; i < 2; i++ {
		step := f.liveSteps[after[i].slot]
		d := step.delay
		m, visible := f.oldMotion(i, now.Add(d+90*time.Millisecond))
		if !visible || abs32(m.angle) < 2 || m.angle*step.dir <= 0 {
			t.Fatalf("old face turn %d %+v", i, m)
		}
		if _, show := f.liveMotion(after[i].slot, now.Add(d+149*time.Millisecond)); show {
			t.Fatal("new face appeared before midpoint")
		}
		if _, show := f.oldMotion(i, now.Add(d+wallFlipOut)); show {
			t.Fatal("old face visible after midpoint")
		}
		m, visible = f.liveMotion(after[i].slot, now.Add(d+wallFlipOut+30*time.Millisecond))
		if !visible || m.angle*step.dir >= 0 || abs32(m.angle) < 2 {
			t.Fatalf("new opening face %+v", m)
		}
	}
	if f.oldSteps[0].dir >= 0 || f.oldSteps[1].dir <= 0 {
		t.Fatal("faces don't turn outward from seam")
	}
	if wallFlipDelay(100000, 1) != wallFlipMaxStagger {
		t.Fatal("delay unbounded")
	}
	f.advance(now.Add(f.duration + time.Millisecond))
	if !f.complete() || f.before != nil {
		t.Fatal("snapshot not released")
	}
	// Partial slot overlap (camera/selected layout rebase): nothing new
	// covers a still-present old sheet.
	after[0].screenRect.X += 20
	f = newWallFlipState(before, ui.Point{X: 160}, true)
	f.begin(now, after, false)
	if !f.reshape || f.enterAt <= wallFlipOut {
		t.Fatal("incompatible seats blend")
	}
	for i := range after {
		if _, show := f.liveMotion(after[i].slot, now.Add(f.enterAt-time.Nanosecond)); show {
			t.Fatal("new sheet entered before old left")
		}
		if _, show := f.oldMotion(i, now.Add(f.enterAt)); show {
			t.Fatal("old face after rebase boundary")
		}
	}
	f = newWallFlipState(before, ui.Point{X: 160}, true)
	after[0].screenRect.X = 4
	f.begin(now, after, true)
	if f.duration != wallFlipReduced {
		t.Fatal("reduced motion should be 180ms", f.duration)
	}
	m, _ := f.oldMotion(0, now.Add(45*time.Millisecond))
	if m.angle != 0 || abs32(m.opacity-.5) > .001 {
		t.Fatal("reduced old motion", m)
	}
	m, show := f.liveMotion(after[0].slot, now.Add(135*time.Millisecond))
	if !show || m.angle != 0 || abs32(m.opacity-.5) > .001 {
		t.Fatal("reduced new motion", m)
	}
	// Retarget starts from last displayed angle/opacity.
	before[0].motion = wallFlipMotion{angle: -43, opacity: .8}
	f = newWallFlipState(before, ui.Point{X: 160}, true)
	f.begin(now, after, false)
	m, show = f.oldMotion(0, now)
	if !show || m.angle != -43 || abs32(m.opacity-.8) > .001 {
		t.Fatalf("retarget jumps %+v", m)
	}
}
func TestWallFlipViewportBudget(t *testing.T) {
	var before, after []wallFlipFace
	for j := 0; j < wallFlipMaxSeats*3; j++ {
		a := flipTestFace(j, float32(j*100), "old")
		b := a
		b.item.title = "new"
		before = append(before, a)
		after = append(after, b)
	}
	f := newWallFlipState(before, ui.Point{}, true)
	f.begin(time.Unix(1, 0), after, false)
	if len(f.liveSteps) != wallFlipMaxSeats || f.duration > wallFlipOut+wallFlipIn+wallFlipMaxStagger {
		t.Fatalf("budget %d duration %v", len(f.liveSteps), f.duration)
	}
	n := 0
	for _, s := range f.oldSteps {
		if s.animate {
			n++
		}
	}
	if n != wallFlipMaxSeats || !f.oldSteps[0].animate || f.oldSteps[len(f.oldSteps)-1].animate {
		t.Fatalf("incorrect nearest budget %d", n)
	}
}

func TestWallFlipNativeFiniteToggle(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(fmt.Sprint("reduced=", reduced), func(t *testing.T) {
			a, tt, p := newSelectionCameraFixture(t, false, reduced)
			// Synthetic original geometric bitmap fixtures, no account or
			// audio. Cache is preseeded, so turning must not fetch art.
			a.bili.tracks = testLibraryWallTracks(16)
			a.bili.folderTotal = 16
			for i := range a.bili.tracks {
				u := fmt.Sprintf("finite-flip-fixture-%02d", i)
				a.bili.tracks[i].Album.PicURL = u
				a.bili.tracks[i].Name = fmt.Sprintf("Synthetic sleeve %02d", i+1)
				a.art.art[u] = &artwork{bmp: fixtureWallArt(i), tint: libraryWallTones[i%8]}
			}
			settle(tt)
			settle(tt)
			if p.layout.home != homeWallLoop || len(p.lastFlipSeats) < 5 {
				t.Fatal("initial wall missing", len(p.lastFlipSeats))
			}
			write := func(name string) {
				if dir := os.Getenv("WHALE_FLIP_FRAMES"); dir != "" && !reduced {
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
			turn := func() {
				t.Helper()
				if e := tt.Click("有限墙模式"); e != nil {
					t.Fatal(e)
				}
				tt.Frame()
			}
			seam := a.browseShell.seamX
			write("finite-00-loop")
			turn()
			if p.layout.home != homeWallSingle || !a.settings.BrowseHomeFinite || p.finiteFlip == nil || p.finiteFlip.complete() {
				t.Fatal("finite switch didn't arm real flip")
			}
			if abs32(a.browseShell.seamX-seam) > 1 {
				t.Fatal("book moved at toggle", seam, a.browseShell.seamX)
			}
			foundOld, foundTurn, foundNew := false, false, false
			for j := 1; j <= 10; j++ {
				tt.Advance(55 * time.Millisecond)
				tt.Frame()
				if abs32(a.browseShell.seamX-seam) > 1 {
					t.Fatal("book moved during turn", j, seam, a.browseShell.seamX)
				}
				for _, s := range p.lastFlipSeats {
					if s.motion.outgoing {
						foundOld = true
					}
					if s.motion.locked && !s.motion.outgoing {
						foundNew = true
					}
					if (reduced && s.motion.opacity < .98) || (!reduced && abs32(s.motion.angle) > 2) {
						foundTurn = true
					}
					if reduced && abs32(s.motion.angle) > .001 {
						t.Fatal("reduced motion rotated")
					}
				}
				if j == 2 || j == 4 || j == 6 {
					write(fmt.Sprintf("finite-%02d-turn", j))
				}
			}
			if !foundOld || !foundTurn || !foundNew {
				t.Fatal("no old/turned/new native faces", foundOld, foundTurn, foundNew)
			}
			tt.Advance(time.Second)
			tt.Frame()
			if !p.finiteFlip.complete() || !loadSettingsFrom(a.settings.path).BrowseHomeFinite {
				t.Fatal("turn did not settle/save")
			}
			seen := map[int]bool{}
			for _, hit := range p.hits {
				if seen[hit.index] {
					t.Fatal("unique finite wall repeated")
				}
				seen[hit.index] = true
			}
			if len(seen) == 0 {
				t.Fatal("finite wall blank")
			}
			write("finite-12-settled")
			turn()
			tt.Advance(70 * time.Millisecond)
			tt.Frame()
			write("loop-01-turning")
			turn() // reverse half-way, ending on finite again
			tt.Advance(time.Second * 2)
			tt.Frame()
			if p.layout.home != homeWallSingle || !p.finiteFlip.complete() || !a.settings.BrowseHomeFinite {
				t.Fatal("rapid reversal stalled or wrong mode")
			}
			for _, f := range p.lastFlipSeats {
				if f.motion.locked || f.motion.outgoing || abs32(f.motion.angle) > .001 || f.item != a.libraryWallItem(a.libraryWallData(p), f.index) {
					t.Fatal("stale face after toggle", f.index)
				}
			}
			turn()
			tt.Advance(30 * time.Millisecond)
			tt.Frame()
			before := wallCameraPoint(p)
			pt := selectionCameraGesturePoint(p)
			tt.Scroll(pt.X, pt.Y, 450, 310)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			if !p.finiteFlip.complete() || p.layout.home != homeWallLoop || wallCameraPoint(p) == before || len(p.hits) == 0 {
				t.Fatal("camera didn't interrupt flip")
			}
			if a.pl.Playing() || a.pl.Current() != nil || len(a.art.busy) > 0 {
				t.Fatal("selection/turn triggered media or new cache request")
			}
			write("loop-12-settled")
		})
	}
}
