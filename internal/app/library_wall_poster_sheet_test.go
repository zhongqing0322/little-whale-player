package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestPosterSheetImposition(t *testing.T) {
	var sizes = map[[2]int]bool{}
	for row := -8; row <= 8; row++ {
		for col := -8; col <= 8; col++ {
			if posterSheetVariant(col, row) == posterSheetVariant(col+1, row) || posterSheetVariant(col, row) == posterSheetVariant(col, row+1) {
				t.Fatal("adjacent sheet repeated composition", col, row)
			}
			var seats [posterSheetW][posterSheetH]bool
			hero := false
			for k := range posterSheetSlots {
				addr := homeWorldSlot{col, row, k}
				r := posterSheetGeometry(addr)
				if r != posterSheetGeometry(addr) {
					t.Fatal("unstable geometry")
				}
				x, y := int(r.X)-col*posterSheetW, int(r.Y)-row*posterSheetH
				w, h := int(r.W), int(r.H)
				if x < 0 || y < 0 || x+w > posterSheetW || y+h > posterSheetH || w < 2 || h < 2 || w > 2*h || h > 2*w {
					t.Fatal("bad cover seat", addr, r)
				}
				if w*h >= 16 {
					hero = true
				}
				sizes[[2]int{w, h}] = true
				for xx := x; xx < x+w; xx++ {
					for yy := y; yy < y+h; yy++ {
						if seats[xx][yy] {
							t.Fatal("seat overlaps", addr, r)
						}
						seats[xx][yy] = true
					}
				}
			}
			for _, column := range seats {
				for _, on := range column {
					if !on {
						t.Fatal("imposition has hole", col, row)
					}
				}
			}
			if !hero {
				t.Fatal("no feature cover", col, row)
			}
		}
	}
	if len(sizes) < 6 {
		t.Fatal("too little size variety", sizes)
	}
}

func TestPosterSheetPeriodAndSeam(t *testing.T) {
	for _, n := range []int{1, 11, 16, 400, 10000} {
		cols, rows := posterPeriod(n)
		l := makeLibraryWallLayout(n, cols, 1440, 900, 370, 0, 1)
		l.home, l.viewportW, l.viewportH = homeWallLoop, 1440, 900
		l = l.posterLayout(1).withSeam(0, 270, 1440, 330)
		seen := map[int]bool{}
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				for k := range posterSheetSlots {
					i, ok := l.homeIndex(homeWorldSlot{x, y, k})
					j, ok2 := l.homeIndex(homeWorldSlot{x - cols, y + rows, k})
					if !ok || !ok2 || i != j || i < 0 || i >= n {
						t.Fatal("two-axis repeat lost source", n, i, j)
					}
					seen[i] = true
				}
			}
		}
		if len(seen) != n {
			t.Fatal("period skipped source", n, len(seen))
		}
		for _, i := range []int{0, n / 2, n - 1} {
			at := ui.Point{X: 120000, Y: -5000}
			slot := l.homeSlotNear(i, at)
			if found, _ := l.homeIndex(slot); found != i {
				t.Fatal("incorrect nearest source", n, i, found)
			}
		}
		for _, zoom := range []float32{.64, 1, 1.7} {
			for _, seam := range []int{-posterSheetW, 0, posterSheetW, posterSheetW * 3} {
				raw := l.posterLayout(zoom).withSeam(seam, 270, 1440, 330)
				for _, screen := range []float32{12, 140, 540, 1130, 1428} {
					at := ui.Point{X: screen - float32(seam)*raw.step, Y: -1234}
					fold := raw.seam(at)
					count := 0
					raw.visible(at, 1440, 900, func(i int, r ui.Rect) {
						count++
						if fold.width > 0 && r.X+at.X < fold.left+fold.width-.03 && r.X+r.W+at.X > fold.left+.03 {
							t.Fatal("poster crossed seam", n, seam, zoom, fold, r)
						}
						addr, ok := raw.homeAddress(r, fold)
						if want, valid := raw.homeIndex(addr); !ok || !valid || want != i {
							t.Fatal("visible seat inverse failed", addr, i, want)
						}
					})
					if count < 3 || count > 120 {
						t.Fatal("culling invalid", n, zoom, count)
					}
				}
			}
		}
	}
}
