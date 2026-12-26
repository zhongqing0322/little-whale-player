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

func TestPosterFocusPacking(t *testing.T) {
	// Exercise every layout/reflection at both signed world addresses.
	for row := -2; row <= 2; row++ {
		for col := -2; col <= 2; col++ {
			for k := range posterSheetSlots {
				slot := homeWorldSlot{col, row, k}
				out := posterFocusRects(slot)
				if out[k].W != 6 || out[k].H != 6 {
					t.Fatal("focus is not square", slot, out[k])
				}
				var grid [posterSheetW][posterSheetH]bool
				for i, r := range out {
					x, y, w, h := int(r.X), int(r.Y), int(r.W), int(r.H)
					if x < 0 || y < 0 || w < 2 || h < 2 || x+w > posterSheetW || y+h > posterSheetH {
						t.Fatal("seat escaped sheet or disappeared", slot, i, r)
					}
					for xx := x; xx < x+w; xx++ {
						for yy := y; yy < y+h; yy++ {
							if grid[xx][yy] {
								t.Fatal("packed focus overlap", slot, i, r)
							}
							grid[xx][yy] = true
						}
					}
				}
				for _, xs := range grid {
					for _, occupied := range xs {
						if !occupied {
							t.Fatal("focus has empty slot", slot)
						}
					}
				}
			}
		}
	}
}
func TestPosterFocusRetarget(t *testing.T) {
	now := time.Unix(20, 0)
	var s posterFocusState
	one, two, three := homeWorldSlot{2, -1, 4}, homeWorldSlot{2, -1, 7}, homeWorldSlot{-1, 4, 8}
	s.change(now, &one, false)
	first := posterBlockOf(one)
	mid := now.Add(90 * time.Millisecond)
	before, moving := s.frame(mid, false)
	if !moving || before[first] == posterBaseRects(first) {
		t.Fatal("no real geometry tween")
	}
	s.change(mid, &two, false)
	after, moving := s.frame(mid, false)
	if !moving || after[first] != before[first] {
		t.Fatal("rapid same-block retarget jumped")
	}
	next := mid.Add(80 * time.Millisecond)
	before, _ = s.frame(next, false)
	s.change(next, &three, false)
	after, _ = s.frame(next, false)
	if after[first] != before[first] || len(after) != 2 {
		t.Fatal("cross-block retarget did not return previous sheet")
	}
	last := next.Add(time.Second)
	settled, moving := s.frame(last, false)
	if moving || len(settled) != 1 || settled[posterBlockOf(three)][three.k].W != 6 {
		t.Fatal("old reflow survived", len(settled))
	}
	s.change(last, nil, false)
	done, moving := s.frame(last.Add(time.Second), false)
	if len(done) != 0 || moving || s.has {
		t.Fatal("collapse did not restore base wall")
	}
}

// Actual native entrypoint, synthetic artwork and metadata only. The
// fixture never starts music or accesses a provider account.
func TestPosterFocusNativeEntry(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.BrowseWall = true
	a.motion = motionFull
	a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
	a.route = route{page: pageBiliFolder, id: 100}
	a.bili.openID = 100
	a.bili.openName = "Synthetic focus wall"
	a.bili.tracks = testLibraryWallTracks(16)
	a.bili.folderTotal = len(a.bili.tracks)
	for i := range 8 {
		url := fmt.Sprintf("focus-sleeve-%d", i)
		a.art.art[url] = &artwork{bmp: fixtureWallArt(i), tint: libraryWallTones[i]}
	}
	for i := range a.bili.tracks {
		a.bili.tracks[i].Album.PicURL = fmt.Sprintf("focus-sleeve-%d", i%8)
		a.bili.tracks[i].Name = fmt.Sprintf("Whale Studio · %02d", i+1)
		a.bili.tracks[i].Album.Name = "Original geometric art"
	}
	const w, h = float32(1440), float32(900)
	tt := ui.NewTester(a.view, int(w), int(h))
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	p := a.libraryWallPage()
	write := func(name string) {
		dir := os.Getenv("WHALE_FOCUS_FRAMES")
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	write("focus-00-before.png")
	clickOther := func() int {
		at := addPoint(p.shown, p.pan)
		for j := len(p.hits) - 1; j >= 0; j-- {
			hit := p.hits[j]
			r := hit.rect
			if hit.index == p.selected {
				continue
			}
			l, rgt := max(float32(28), at.X+r.X+8), min(w-28, at.X+r.X+r.W-8)
			top, bot := max(float32(85), at.Y+r.Y+8), min(h-135, at.Y+r.Y+r.H-8)
			if l+8 >= rgt || top+8 >= bot {
				continue
			}
			x, y := (l+rgt)/2, (top+bot)/2
			// Moving neighbours may cross briefly, so don't dispatch
			// a hit through any foreground tile.
			covered := false
			for k := j + 1; k < len(p.hits); k++ {
				q := p.hits[k].rect
				if x >= q.X+at.X && x < q.X+q.W+at.X && y >= q.Y+at.Y && y < q.Y+q.H+at.Y {
					covered = true
					break
				}
			}
			if covered {
				continue
			}
			tt.ClickAt(x, y)
			return hit.index
		}
		t.Fatal("no accessible neighbouring poster")
		return -1
	}
	clicked := clickOther()
	tt.Frame()
	tt.Advance(130 * time.Millisecond)
	tt.Frame()
	write("focus-01-growing.png")
	tt.Advance(170 * time.Millisecond)
	tt.Frame()
	write("focus-02-growing.png")
	tt.Advance(time.Second)
	tt.Frame()
	write("focus-03-settled.png")
	validate := func() {
		if p.selected < 0 || !p.posterFocus.has || !p.homeSelectionKnown {
			t.Fatal("no focused occurrence")
		}
		raw := p.layout.homeRaw(p.homeSelection)
		if abs32(raw.W-raw.H) > .02 || abs32(raw.W-6*p.layout.step) > .02 {
			t.Fatal("selected hit isn't six-cell square", raw)
		}
		at := addPoint(p.pan, p.shown)
		rect := p.layout.seam(at).project(raw)
		if rect.X+at.X < 10 || rect.X+rect.W+at.X > w-10 || rect.Y+at.Y < 10 || rect.Y+rect.H+at.Y > h-86 {
			t.Fatal("focus camera clipped poster or capsule", rect, at)
		}
		found := false
		for _, hit := range p.hits {
			if hit.index == p.selected && hit.rect == rect {
				found = true
			}
		}
		if !found {
			t.Fatal("selected square is not a hit on actual wall")
		}
		if a.pl.Playing() {
			t.Fatal("selection started audio")
		}
		if _, ok := tt.Find("收起所选歌曲"); !ok {
			t.Fatal("close control missing from hero")
		}
	}
	if p.selected != clicked {
		t.Fatal("clicked wrong track", clicked, p.selected)
	}
	validate()
	// Explicit queue command, not music playback. It is part of the
	// embedded square, and doesn't restart the focus or change selection.
	if err := tt.Click("加入队列"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.pl.Queue()) != 1 || a.pl.Playing() || p.selected != clicked {
		t.Fatal("enqueue changed selection/audio")
	}
	second := clickOther()
	tt.Frame()
	tt.Advance(75 * time.Millisecond)
	tt.Frame()
	write("focus-04-retarget.png")
	third := clickOther()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if p.selected != third || p.selected == second {
		t.Fatal("rapid retarget picked wrong destination", third, p.selected)
	}
	validate()
	if err := tt.Click("收起所选歌曲"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(130 * time.Millisecond)
	tt.Frame()
	write("focus-05-closing.png")
	tt.Advance(time.Second)
	tt.Frame()
	write("focus-06-restored.png")
	if p.selected >= 0 || p.posterFocus.has || len(p.layout.reflow) != 0 {
		t.Fatal("collapse retained expanded tiles")
	}
	// Finite walls contain only a single copy, including the 1-track
	// edge case. Focus still uses the same square and camera reveal.
	a.settings.BrowseHomeFinite = true
	a.bili.tracks = a.bili.tracks[:1]
	a.bili.folderTotal = 1
	p.resetCamera = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	p.selectTrack(a.libraryWallData(p), 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	validate()
	write("focus-07-finite-one.png")
	if len(p.hits) != 1 {
		t.Fatal("finite focus created duplicate entries", len(p.hits))
	}
}
