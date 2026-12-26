package app

import (
	"fmt"
	"math"
	"sort"

	"github.com/egoist/mygo/ui"
)

type homeWallMode uint8

const (
	homeNotProjected homeWallMode = iota
	homeWallLoop
	homeWallSingle
)

func (a *app) homeProjection(d libraryWallData, p *libraryWallPageState) homeWallMode {
	if !a.settings.BrowseWall || !a.libraryWallSupports(a.route) || a.route.isSongSearch() {
		return homeNotProjected
	}
	// With no imported library, blank physical paper is an unbounded stage
	// even when the saved global finite preference is on. It gets no items;
	// the preference applies again when genuine content arrives.
	if d.isLocalEmptyWall(p) && !a.batch.on {
		return homeWallLoop
	}
	if a.settings.BrowseHomeFinite || p.asked != "" || a.batch.on {
		return homeWallSingle
	}
	return homeWallLoop
}

type homeWorldSlot struct{ col, row, k int }
type homeRanked struct {
	slot homeWorldSlot
	d    float64
}
type homeFinitePlan struct {
	count  int
	rank   map[homeWorldSlot]int
	slots  []homeWorldSlot // reverse lookup by visible song or collection index
	extent []ui.Rect       // occupied world units of first N ranks
}

func homeGeom(s homeWorldSlot) ui.Rect { return posterSheetGeometry(s) }

func homeUnion(a, b ui.Rect) ui.Rect {
	if a.W <= 0 || a.H <= 0 {
		return b
	}
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return ui.Rect{X: x, Y: y, W: max(a.X+a.W, b.X+b.W) - x, H: max(a.Y+a.H, b.Y+b.H) - y}
}

// Rank geometric addresses only on a change in available capacity. A narrower
// filter fills a shorter prefix of the SAME layout (no card can appear twice).
func makeHomeFinitePlan(count int) *homeFinitePlan {
	count = max(0, count)
	// Generate a generous world-space square about the binding. The
	// stopping test guarantees no omitted address could outrank the last
	// occupied slot, so pagination keeps all previously loaded slots.
	radius := max(8, int(math.Ceil(math.Sqrt(float64(count)*12))))
	var items []homeRanked
	for {
		cols := (radius + posterSheetW - 1) / posterSheetW
		rows := (radius + posterSheetH - 1) / posterSheetH
		items = make([]homeRanked, 0, (2*cols+1)*(2*rows+1)*posterSheetSlots)
		for y := -rows; y <= rows; y++ {
			for x := -cols; x <= cols; x++ {
				for k := range posterSheetSlots {
					s := homeWorldSlot{x, y, k}
					r := homeGeom(s)
					dx, dy := math.Abs(float64(r.X+r.W/2)-.85), math.Abs(float64(r.Y+r.H/2)-posterSheetH/2)
					// Near the binding, a feature sleeve should precede
					// an equally nearby tiny seat; the rest rank outward.
					score := dx + dy*.9 - math.Sqrt(float64(r.W*r.H))*.46
					items = append(items, homeRanked{s, score})
				}
			}
		}
		// Explicit tie-breakers preserve rank independently of extent.
		sort.Slice(items, func(i, j int) bool {
			a, b := items[i], items[j]
			if a.d != b.d {
				return a.d < b.d
			}
			if a.slot.row != b.slot.row {
				return a.slot.row < b.slot.row
			}
			if a.slot.col != b.slot.col {
				return a.slot.col < b.slot.col
			}
			return a.slot.k < b.slot.k
		})
		outside := float64(min(cols*posterSheetW, rows*posterSheetH))*.88 - 10
		if count == 0 || (len(items) >= count && items[count-1].d < outside) {
			break
		}
		radius = radius*3/2 + 4
	}
	p := &homeFinitePlan{count: count, rank: make(map[homeWorldSlot]int, count), slots: make([]homeWorldSlot, count), extent: make([]ui.Rect, count+1)}
	for i := 0; i < count; i++ {
		s := items[i].slot
		p.rank[s], p.slots[i] = i, s
		p.extent[i+1] = homeUnion(p.extent[i], homeGeom(s))
	}
	return p
}

func (l libraryWallLayout) homeBounds() ui.Rect {
	if l.homePlan == nil || l.n <= 0 {
		return ui.Rect{}
	}
	b := l.homePlan.extent[min(l.n, l.homePlan.count)]
	pad := min(float32(60), l.step*.30)
	openL := l.preferredSeamX - l.seamW/2
	homeX, homeY := l.preferredSeamX-float32(l.seamCol)*l.step, l.viewportH/2-(posterSheetH/2)*l.step
	x0 := l.viewportW - (b.X+b.W)*l.step - l.seamW/2 - pad
	x1 := -b.X*l.step + l.seamW/2 + pad
	y0 := l.viewportH - (b.Y+b.H)*l.step - pad
	y1 := -b.Y*l.step + pad
	if b.W*l.step <= l.viewportW-l.seamW {
		x0, x1 = homeX, homeX
	}
	if b.H*l.step <= l.viewportH {
		y0, y1 = homeY, homeY
	}
	x0, x1 = min(x0, homeX), max(x1, homeX)
	y0, y1 = min(y0, homeY), max(y1, homeY)
	// Leave room to reveal the entire in-plane binding, even at a narrow size.
	if openL < 0 {
		x1 = max(x1, homeX-openL)
	}
	return ui.Rect{X: x0, Y: y0, W: max(0, x1-x0), H: max(0, y1-y0)}
}

func homeMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

// Canonical record index and occurrence identity are deliberately separate.
// Negative addresses wrap in both directions without producing invalid IDs.
func (l libraryWallLayout) homeIndex(s homeWorldSlot) (int, bool) {
	if l.n <= 0 {
		return 0, false
	}
	if l.home == homeWallSingle {
		if l.homePlan == nil {
			return 0, false
		}
		i, ok := l.homePlan.rank[s]
		if !ok || i >= l.n {
			return 0, false
		}
		return l.homeFiniteRank(i), true
	}
	cols, rows := posterPeriod(l.n)
	seat := (homeMod(s.row, rows)*cols+homeMod(s.col, cols))*posterSheetSlots + s.k
	return homeMod(seat+l.homeOffset, l.n), true
}

func (l libraryWallLayout) homeRaw(s homeWorldSlot) ui.Rect {
	r := homeGeom(s)
	if sheet, ok := l.reflow[posterBlockOf(s)]; ok {
		r = posterGlobal(posterBlockOf(s), sheet[s.k])
	}
	return ui.Rect{X: r.X * l.step, Y: r.Y * l.step, W: r.W * l.step, H: r.H * l.step}
}

// A first collection entry may put its first song in the clicked finite
// seat. Only swap the two actual ranks; the rest of the finite plan and
// all occupied spatial bounds remain stable even while pages append.
func (l libraryWallLayout) homeFiniteRank(i int) int {
	r := l.homeFiniteFirstRank
	if r > 0 && r < l.n {
		if i == 0 {
			return r
		}
		if i == r {
			return 0
		}
	}
	return i
}

// Invert the sheet projection exactly. Picking a repeated track must focus
// the copy under the pointer, not another copy many screens away.
func (l libraryWallLayout) homeAddress(r ui.Rect, f libraryWallSeam) (homeWorldSlot, bool) {
	if r.X >= f.world+f.shift {
		r.X -= f.shift
	} else {
		r.X += f.shift
	}
	// Use the seat centre to locate its sheet: during reflow the
	// corners need not be integral, but the entire seat stays inside.
	col := int(math.Floor(float64((r.X+r.W/2)/l.step) / posterSheetW))
	row := int(math.Floor(float64((r.Y+r.H/2)/l.step) / posterSheetH))
	for k := range posterSheetSlots {
		slot := homeWorldSlot{col, row, k}
		raw := l.homeRaw(slot)
		if abs32(raw.X-r.X) < .08 && abs32(raw.Y-r.Y) < .08 && abs32(raw.W-r.W) < .08 && abs32(raw.H-r.H) < .08 {
			return slot, true
		}
	}
	return homeWorldSlot{}, false
}

// Find a nearby repeat in constant work. Whole-sheet periods contain
// every track; the absolute world coordinates choose the imposition, so
// examine the neighbouring repeat cells rather than assuming that their
// corresponding covers are identical rectangles.
func (l libraryWallLayout) homeSlotNear(i int, at ui.Point) homeWorldSlot {
	if l.home == homeWallSingle {
		return l.homePlan.slots[l.homeFiniteRank(i)]
	}
	cols, rows := posterPeriod(l.n)
	pointX := float64((l.center.X - at.X) / l.step)
	pointY := float64((l.center.Y - at.Y) / l.step)
	best, bestD := homeWorldSlot{}, math.Inf(1)
	for pos := homeMod(i-l.homeOffset, l.n); pos < cols*rows*posterSheetSlots; pos += l.n {
		c, r, k := (pos/posterSheetSlots)%cols, pos/posterSheetSlots/cols, pos%posterSheetSlots
		cx := int(math.Round((pointX/float64(posterSheetW) - float64(c) - .5) / float64(cols)))
		cy := int(math.Round((pointY/float64(posterSheetH) - float64(r) - .5) / float64(rows)))
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				slot := homeWorldSlot{c + (cx+dx)*cols, r + (cy+dy)*rows, k}
				box := homeGeom(slot)
				ex, ey := float64(box.X+box.W/2)-pointX, float64(box.Y+box.H/2)-pointY
				if dist := ex*ex + ey*ey; dist < bestD {
					best, bestD = slot, dist
				}
			}
		}
	}
	return best
}

func (p *libraryWallPageState) selectedRaw(l libraryWallLayout, i int, at ui.Point) ui.Rect {
	if l.home == homeNotProjected {
		return l.slot(i)
	}
	if !p.homeSelectionKnown {
		p.homeSelection = l.homeSlotNear(i, at)
		p.homeSelectionKnown = true
	} else if v, ok := l.homeIndex(p.homeSelection); !ok || v != i {
		p.homeSelection = l.homeSlotNear(i, at)
	}
	return l.homeRaw(p.homeSelection)
}

// Only intersecting sheets are projected. Infinite instances reuse source
// records, not UI element identity: a repeated sleeve has its own world key.
func (l libraryWallLayout) visibleHome(at ui.Point, w, h float32, inside func(int, ui.Rect)) {
	l.visibleHomeSlots(at, w, h, func(i int, _ homeWorldSlot, r ui.Rect) { inside(i, r) })
}
func (l libraryWallLayout) visibleHomeSlots(at ui.Point, w, h float32, inside func(int, homeWorldSlot, ui.Rect)) {
	if l.n == 0 || l.step <= 0 {
		return
	}
	f := l.seam(at)
	const m = float32(24)
	dx, dy := float64(l.step*posterSheetW), float64(l.step*posterSheetH)
	x0, x1 := int(math.Floor(float64(-at.X-m-f.shift)/dx)), int(math.Floor(float64(w-at.X+m+f.shift)/dx))
	y0, y1 := int(math.Floor(float64(-at.Y-m)/dy)), int(math.Floor(float64(h-at.Y+m)/dy))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for k := range posterSheetSlots {
				s := homeWorldSlot{x, y, k}
				i, ok := l.homeIndex(s)
				if !ok {
					continue
				}
				r := l.homeRaw(s)
				r = f.project(r)
				if r.X+r.W >= -at.X-m && r.X <= w-at.X+m && r.Y+r.H >= -at.Y-m && r.Y <= h-at.Y+m {
					inside(i, s, r)
				}
			}
		}
	}
}

func homeSlotKey(s homeWorldSlot) string { return fmt.Sprintf("sleeve:%d:%d:%d", s.col, s.row, s.k) }
func homeOccurrenceKey(r ui.Rect, l libraryWallLayout, f libraryWallSeam) string {
	if s, ok := l.homeAddress(r, f); ok {
		return homeSlotKey(s)
	}
	return fmt.Sprintf("sleeve:%f:%f", r.X, r.Y)
}

func homeNearestSeam(world, step float32) int {
	if step <= 0 {
		return 0
	}
	return int(math.Round(float64(world/step)/float64(posterSheetW))) * posterSheetW
}
