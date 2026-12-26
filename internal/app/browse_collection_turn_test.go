package app

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func settleRouteTurn(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	for i := 0; i < 5 && a.browseRouteVisual.inFlight; i++ {
		settle(tt)
	}
	if a.browseRouteVisual.inFlight {
		t.Fatal("route turn did not settle")
	}
}

func TestHomeLoopRouteAnchorInverse(t *testing.T) {
	for _, n := range []int{1, 14, 117, 1034} {
		l := libraryWallLayout{home: homeWallLoop, n: n, step: 75, center: ui.Point{X: 650, Y: 420}, homeOffset: n / 2}
		for i := 0; i < min(50, n); i++ {
			slot := l.homeSlotNear(i, ui.Point{X: 1545, Y: -1756})
			if got, ok := l.homeIndex(slot); !ok || got != i {
				t.Fatalf("route offset inverse %d/%d -> %d", i, n, got)
			}
		}
	}
}

func TestHomeFiniteRouteAnchorRankSwap(t *testing.T) {
	plan := makeHomeFinitePlan(40)
	l := libraryWallLayout{home: homeWallSingle, homePlan: plan, n: 14, homeFiniteFirstRank: 2}
	for _, n := range []int{2, 3, 14, 40} {
		l.n = n
		seen := map[int]bool{}
		for rank, slot := range plan.slots[:n] {
			i, ok := l.homeIndex(slot)
			if !ok || seen[i] || i < 0 || i >= n || l.homeSlotNear(i, ui.Point{}) != slot {
				t.Fatalf("finite anchor repeated or lost rank %d/%d", rank, n)
			}
			if rank != 0 && rank != 2 && rank != i {
				t.Fatal("unrelated finite seat changed rank")
			}
			seen[i] = true
		}
		if n > 2 {
			if i, _ := l.homeIndex(plan.slots[2]); i != 0 {
				t.Fatal("clicked finite seat did not receive first song")
			}
		}
	}
}

// Exercise the real hit-testing entrypoint and history, not a direct route
// assignment. Artificial provider metadata and authored covers only.
func TestBrowseCollectionNativeTurnAndReturn(t *testing.T) {
	for _, finite := range []bool{false, true} {
		for _, reduced := range []bool{false, true} {
			t.Run(fmt.Sprintf("finite=%v/reduced=%v", finite, reduced), func(t *testing.T) {
				a, tt := routeTransitionFixture(t, true, reduced)
				// Ensure distinct visible synthetic collection faces.
				for i := range a.bili.folders {
					a.bili.folders[i].Cover = fmt.Sprintf("fixture-shared-%d", i+8)
				}
				a.settings.BrowseHomeFinite = finite
				tt.Frame()
				clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
				settleRouteTurn(t, a, tt)
				parent := a.route
				if parent != browseLanding(browseBilibili) {
					t.Fatalf("not collections: %+v", parent)
				}
				p := a.libraryWall.pages[parent]
				if p == nil || len(p.visibleSeats) == 0 {
					t.Fatal("no actual visible collection")
				}
				// A modest vertical drag differentiates a saved camera from default.
				if !finite {
					tt.Scroll(1020, 410, 0, 96)
					settle(tt)
					settle(tt)
				}
				at := wallCameraPoint(p)
				zoom, fold := p.zoom, p.layout.seam(at)
				var picked libraryWallVisibleSeat
				var point ui.Point
				for _, s := range p.visibleSeats {
					if s.index == 0 {
						continue
					} // initial default folder is already cached
					r := s.rect
					x, y := at.X+r.X+r.W/2, at.Y+r.Y+r.H/2
					if x > fold.left+fold.width+15 && x < 1350 && y > 100 && y < 725 {
						picked = s
						point = ui.Point{X: x, Y: y}
						break
					}
				}
				if point.X == 0 {
					for _, s := range p.visibleSeats {
						if s.index == 0 {
							continue
						}
						r := s.rect
						x, y := at.X+r.X+r.W/2, at.Y+r.Y+r.H/2
						if x > 30 && x < fold.left-15 && y > 100 && y < 725 {
							picked = s
							point = ui.Point{X: x, Y: y}
							break
						}
					}
				}
				if point.X == 0 {
					t.Fatal("no free visible non-default collection to click")
				}
				targetID := a.bili.folders[picked.index].ID
				target := route{page: pageBiliFolder, id: targetID}
				oldRect := wallScreenRect(picked.rect, at)
				old := tt.Image()
				prefix := fmt.Sprintf("collection-turn-%v-%v", finite, reduced)
				saveSharedPreview(t, tt, prefix+"-00.png")
				tt.ClickAt(point.X, point.Y)
				tt.Frame()
				v := &a.browseRouteVisual
				if a.route != target || a.pl.Playing() {
					t.Fatalf("click routed to %+v want %+v", a.route, target)
				}
				if !reduced {
					if !v.inFlight || v.waiting || v.flip == nil || v.flip.seamOrigin || abs32(v.flip.origin.X-point.X)+abs32(v.flip.origin.Y-point.Y) > .6 {
						t.Fatal("collection click did not seed ready real clicked-origin turn")
					}
					if len(v.flip.before) == 0 {
						t.Fatal("no retained real old faces")
					}
				} else if v.inFlight || v.flip != nil {
					t.Fatal("Reduce Motion must enter immediately")
				}
				child := a.libraryWall.pages[target]
				if child == nil {
					t.Fatal("missing real song wall")
				}
				{
					i, ok := child.layout.homeIndex(picked.slot)
					nextRect := wallScreenRect(child.layout.seam(wallCameraPoint(child)).project(child.layout.homeRaw(picked.slot)), wallCameraPoint(child))
					if !ok || i != 0 || !wallFlipSameRect(oldRect, nextRect) {
						t.Fatalf("clicked collection did not map first song at same seat: i=%d old=%+v new=%+v", i, oldRect, nextRect)
					}
				}
				first := tt.Image()
				saveSharedPreview(t, tt, prefix+"-01.png")
				if !reduced {
					var middle image.Image
					for i := 1; i <= 32; i++ {
						tt.Advance(20 * time.Millisecond)
						tt.Frame()
						if i == 7 {
							middle = tt.Image()
						}
						saveSharedPreview(t, tt, fmt.Sprintf("%s-%02d.png", prefix, i+1))
					}
					settleRouteTurn(t, a, tt)
					end := tt.Image()
					box := image.Rect(0, 90, 1440, 730)
					total := morphPixelDelta(old, end, box)
					start := morphPixelDelta(old, first, box)
					mixed := morphPixelDelta(old, middle, box)
					t.Logf("collection native old/new=%.2f first=%.2f middle=%.2f", total, start, mixed)
					if total < 2 || start > max(3, total*.30) || mixed < .5 {
						t.Fatal("native collection skipped old faces or turn")
					}
				}
				tt.Key(0, ui.KeyBack)
				tt.Frame()
				if a.route != parent {
					t.Fatal("back didn't restore parent collection route")
				}
				if !reduced && (v.flip == nil || !v.flip.seamOrigin || v.waiting) {
					t.Fatal("reverse did not start at binding")
				}
				for i := 0; i < 24 && v.inFlight; i++ {
					tt.Advance(25 * time.Millisecond)
					tt.Frame()
					saveSharedPreview(t, tt, fmt.Sprintf("%s-back-%02d.png", prefix, i))
				}
				settleRouteTurn(t, a, tt)
				if a.libraryWall.pages[parent] != p || abs32(wallCameraPoint(p).X-at.X)+abs32(wallCameraPoint(p).Y-at.Y) > 1 || abs32(p.zoom-zoom) > .001 || abs32(a.browseShell.seamX-fold.left) > 1 {
					t.Fatalf("back lost original camera/zoom/seam: old %+v now %+v, seam %.1f -> %.1f", at, wallCameraPoint(p), fold.left, a.browseShell.seamX)
				}
				rr := wallScreenRect(p.layout.seam(wallCameraPoint(p)).project(p.layout.homeRaw(picked.slot)), wallCameraPoint(p))
				if !wallFlipSameRect(oldRect, rr) {
					t.Fatal("back did not restore actual clicked card occurrence")
				}
				saveSharedPreview(t, tt, prefix+"-returned.png")
				tt.Key(0, ui.KeyForward)
				tt.Frame()
				settleRouteTurn(t, a, tt)
				if a.route != target || a.libraryWall.pages[target] != child || a.pl.Playing() {
					t.Fatal("forward history or silent playback changed")
				}
			})
		}
	}
}
