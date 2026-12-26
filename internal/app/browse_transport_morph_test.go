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

func saveTransportMorph(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("WHALE_TRANSPORT_MORPH_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}
func transportSettle(tt *ui.Tester) {
	tt.Advance(700 * time.Millisecond)
	for range 4 {
		tt.Frame()
	}
}

func morphClose(a, b ui.Rect) float32 {
	return max(abs32(a.X-b.X), abs32(a.Y-b.Y), abs32(a.W-b.W), abs32(a.H-b.H))
}

func TestSharedTransportModeMorph(t *testing.T) {
	a, tt := sharedBrowseFixture(t, false)
	a.settings.Motion = "full"
	if os.Getenv("WHALE_TRANSPORT_MORPH_SHOTS") != "" {
		installSharedPreviewArt(t, a)
	}
	transportSettle(tt)
	const w, h = 1440, 900
	tr := &a.browseShell.transport
	before := a.barBox
	classicEnd := a.classicTransportEndpoint(w, h, a.browseShell.seamNominal)
	wallEnd := a.browseDockEndpoint(w, h, 0, 0, true)
	t.Logf("actual classic=%+v predicted classic=%+v wall predicted=%+v", before, classicEnd.rect, wallEnd.rect)
	if !a.sharedClassicBarDrawn || before.W < 900 {
		t.Fatal("missing wide classic source", before)
	}
	if morphClose(before, classicEnd.rect) > 2 {
		t.Fatal("classic morph source mismatches static actual")
	}
	saveTransportMorph(t, tt, "01-classic.png")
	id := a.pl.Current().ID
	pos := a.pl.Position()
	if err := tt.Click("切换到封面墙模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// A click frame may precede the timeline's first active frame, but the
	// original large surface must remain there until movement actually starts.
	if morphClose(before, a.barBox) > 15 {
		t.Fatalf("jumped on initial click: %v -> %v", before, a.barBox)
	}
	last := before.W
	seen := 0
	for i := 0; i < 5; i++ {
		tt.Advance(58 * time.Millisecond)
		tt.Frame()
		tt.Frame()
		if !tr.active {
			continue
		}
		r := tr.rect
		if morphClose(r, lerpRect(classicEnd.rect, wallEnd.rect, tr.k)) > 1.2 {
			t.Fatalf("transport not synchronized with mode k=%v r=%v", tr.k, r)
		}
		if r.W > last+1 || r.W < classicEnd.rect.W*.15 {
			t.Fatal("wrong shrink", r, last)
		}
		if tr.k > .01 && tr.k < .99 {
			seen++
			if r.W >= before.W-2 || r.W <= wallEnd.rect.W+2 {
				t.Fatalf("shape jumped to endpoint k=%v rect=%v", tr.k, r)
			}
		}
		last = r.W
		if i == 2 {
			saveTransportMorph(t, tt, "02-shrinking.png")
		}
		if a.pl.Playing() || a.pl.Current().ID != id || a.pl.Position() != pos {
			t.Fatal("mode visual changed playback")
		}
	}
	if seen == 0 {
		t.Fatal("no intermediate frame")
	}
	transportSettle(tt)
	if tr.active || a.sharedClassicBarDrawn {
		t.Fatal("wall did not settle")
	}
	final := assertDockAnchor(t, a, w, h, 32)
	t.Logf("actual wall=%+v predicted=%+v", final, wallEnd.rect)
	if morphClose(wallEnd.rect, final) > 2 {
		t.Fatal("wall morph endpoint mismatch")
	}
	saveTransportMorph(t, tt, "03-wall.png")
	if err := tt.Click("切换到常规模式"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(140 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if !tr.active || tr.rect.W <= final.W+2 || tr.rect.W >= before.W-2 {
		t.Fatalf("no reverse intermediate: %+v", tr)
	}
	saveTransportMorph(t, tt, "04-expanding.png")
	// User may reverse before completion, at whatever intermediate size
	// the same animation currently presents.
	mid := tr.rect
	if err := tt.Click("切换到封面墙模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if morphClose(mid, tr.rect) > 90 {
		t.Fatalf("rapid reversal jumped %+v -> %+v", mid, tr.rect)
	}
	transportSettle(tt)
	assertDockAnchor(t, a, w, h, 32)
	if err := tt.Click("切换到常规模式"); err != nil {
		t.Fatal(err)
	}
	transportSettle(tt)
	if !a.sharedClassicBarDrawn || morphClose(before, a.barBox) > 2 {
		t.Fatalf("classic original geometry not restored mode=%v full=%v active=%v k=%v rect=%+v expected=%+v", a.settings.BrowseWall, a.sharedClassicBarDrawn, tr.active, tr.k, a.barBox, before)
	}
	if a.pl.Playing() || a.pl.Current().ID != id || a.pl.Position() != pos {
		t.Fatal("transport state changed")
	}
}

func TestSharedTransportMorphReducedAndExpanded(t *testing.T) {
	for _, reduced := range []bool{true, false} {
		t.Run(fmt.Sprint(reduced), func(t *testing.T) {
			a, tt := sharedBrowseFixture(t, reduced)
			a.settings.Motion = "full"
			a.browseShell.dockOpen = true
			transportSettle(tt)
			if err := tt.Click("切换到封面墙模式"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if reduced && a.browseShell.transport.active {
				t.Fatal("reduced motion still morphing")
			}
			if !reduced {
				tt.Advance(150 * time.Millisecond)
				tt.Frame()
				tt.Frame()
				tr := &a.browseShell.transport
				if !tr.active || !a.browseShell.dockOpen {
					t.Fatal("expanded destination state lost during morph")
				}
			}
			transportSettle(tt)
			// Auto-hover owns the settled capsule. Approach it instead of
			// pinning the prior manual state after the pointer has left.
			tt.Move(720, 897)
			tt.Advance(dockHoverExpand + time.Millisecond)
			transportSettle(tt)
			r := assertDockAnchor(t, a, 1440, 900, 32)
			if r.W < 479 || r.H < 71 || !a.browseShell.dockOpen {
				t.Fatalf("expanded capsule state lost %+v", r)
			}
			// Max width and exact anchor follows window sizing, not the book.
			tt.SetSize(880, 700)
			transportSettle(tt)
			tt.Move(440, 697)
			tt.Advance(dockCompactExpand + time.Millisecond)
			transportSettle(tt)
			r = assertDockAnchor(t, a, 880, 700, 16)
			if r.W < 519 || r.H < 97 {
				t.Fatal("compact expanded wall clipped unexpectedly")
			}
			if _, ok := tt.Find("切换到常规模式"); !ok {
				if err := tt.Click("重新打开导航"); err != nil {
					t.Fatal(err)
				}
				transportSettle(tt)
			}
			modeBtn, _ := tt.Find("切换到常规模式")
			t.Logf("narrow mode button=%+v dock=%+v", modeBtn, a.barBox)
			if err := tt.Click("切换到常规模式"); err != nil {
				t.Fatal(err)
			}
			transportSettle(tt)
			if a.settings.BrowseWall || a.pl.Playing() {
				t.Fatalf("classic return changed state: wall=%v playing=%v dockOpen=%v modeK=%v seamX=%v", a.settings.BrowseWall, a.pl.Playing(), a.browseShell.dockOpen, a.browseShell.transport.k, a.browseShell.seamX)
			}
		})
	}
}
