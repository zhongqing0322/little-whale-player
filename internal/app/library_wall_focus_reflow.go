package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

type posterBlockAddress struct{ col, row int }
type posterSeatRects [posterSheetSlots]ui.Rect

func posterBlockOf(s homeWorldSlot) posterBlockAddress { return posterBlockAddress{s.col, s.row} }

func posterBaseRects(block posterBlockAddress) posterSeatRects {
	var a posterSeatRects
	for k := range a {
		a[k] = posterSheetGeometry(homeWorldSlot{block.col, block.row, k})
		a[k].X -= float32(block.col * posterSheetW)
		a[k].Y -= float32(block.row * posterSheetH)
	}
	return a
}
func posterGlobal(block posterBlockAddress, r ui.Rect) ui.Rect {
	r.X += float32(block.col * posterSheetW)
	r.Y += float32(block.row * posterSheetH)
	return r
}

type posterPair struct {
	a, b  int
	score uint32
}

func posterHash(v uint32) uint32 {
	v ^= v >> 16
	v *= 0x45d9f3b
	v ^= v >> 15
	v *= 0x119de1f3
	return v ^ (v >> 16)
}
func posterRectCost(a, b ui.Rect) float64 {
	dx, dy := float64(a.X+a.W/2-b.X-b.W/2), float64(a.Y+a.H/2-b.Y-b.H/2)
	dw, dh := float64(a.W-b.W), float64(a.H-b.H)
	return dx*dx + dy*dy + .31*(dw*dw+dh*dh)
}

// Score the intermediate geometry as well as final travel. Morphs that
// preserve neighbour relationships leave less exposed paper and fewer
// crossing edges than a minimum-centre-distance match on its own.
func posterMorphCost(from, to posterSeatRects) float64 {
	total := float64(0)
	for _, f := range []float32{.25, .5, .75} {
		var frame posterSeatRects
		area, overlap := float64(0), float64(0)
		for i, a := range from {
			b := to[i]
			r := ui.Rect{X: a.X + (b.X-a.X)*f, Y: a.Y + (b.Y-a.Y)*f, W: a.W + (b.W-a.W)*f, H: a.H + (b.H-a.H)*f}
			frame[i] = r
			area += float64(r.W * r.H)
			for j := 0; j < i; j++ {
				q := frame[j]
				dx := min(r.X+r.W, q.X+q.W) - max(r.X, q.X)
				dy := min(r.Y+r.H, q.Y+q.H) - max(r.Y, q.Y)
				if dx > 0 && dy > 0 {
					overlap += float64(dx * dy)
				}
			}
		}
		total += overlap + max(0, float64(posterSheetW*posterSheetH)-area+overlap)
	}
	return total
}

// Independently choose the twelve seats of a selected sheet. A 6×6 hero
// occupies nine cells of a 6×4 grid of two-unit squares. Four pairs among
// the remaining fifteen squares make four medium rectangles, leaving
// seven smaller seats. Score alternative exact covers, then assign the
// eleven original identities to seats with a minimum-cost assignment.
// The geometry never depends on record count or external artwork.
func posterFocusRects(slot homeWorldSlot) posterSeatRects {
	base := posterBaseRects(posterBlockOf(slot))
	var best posterSeatRects
	bestScore := math.Inf(1)
	const cols, rows = posterSheetW / 2, posterSheetH / 2
	for hy := 0; hy <= rows-3; hy++ {
		for hx := 0; hx <= cols-3; hx++ {
			hero := ui.Rect{X: float32(hx * 2), Y: float32(hy * 2), W: 6, H: 6}
			heroCost := posterRectCost(base[slot.k], hero) * 7.5
			// Try several independent merge priorities. The solver only
			// runs on a discrete change of selected world seat.
			for variant := uint32(0); variant < 10; variant++ {
				used := [cols * rows]bool{}
				for yy := hy; yy < hy+3; yy++ {
					for xx := hx; xx < hx+3; xx++ {
						used[yy*cols+xx] = true
					}
				}
				pairs := make([]posterPair, 0, 32)
				for y := 0; y < rows; y++ {
					for x := 0; x < cols; x++ {
						a := y*cols + x
						if used[a] {
							continue
						}
						if x+1 < cols && !used[a+1] {
							pairs = append(pairs, posterPair{a, a + 1, posterHash(uint32(a)*71 + variant*313 + 17)})
						}
						if y+1 < rows && !used[a+cols] {
							pairs = append(pairs, posterPair{a, a + cols, posterHash(uint32(a)*97 + variant*313 + 53)})
						}
					}
				}
				// Small arrays, deterministic ordering (even on score ties).
				for j := 1; j < len(pairs); j++ {
					for k := j; k > 0 && pairs[k].score < pairs[k-1].score; k-- {
						pairs[k], pairs[k-1] = pairs[k-1], pairs[k]
					}
				}
				seats := make([]ui.Rect, 0, 11)
				for _, v := range pairs {
					if len(seats) == 4 {
						break
					}
					if used[v.a] || used[v.b] {
						continue
					}
					used[v.a], used[v.b] = true, true
					r := ui.Rect{X: float32(v.a % cols * 2), Y: float32(v.a / cols * 2), W: 2, H: 2}
					if v.b == v.a+1 {
						r.W = 4
					} else {
						r.H = 4
					}
					seats = append(seats, r)
				}
				if len(seats) != 4 {
					continue
				}
				for a, occupied := range used {
					if !occupied {
						seats = append(seats, ui.Rect{X: float32(a % cols * 2), Y: float32(a / cols * 2), W: 2, H: 2})
					}
				}
				if len(seats) != 11 {
					continue
				}
				var cost [11][11]float64
				var identity [11]int
				i := 0
				for k := range base {
					if k != slot.k {
						identity[i] = k
						for j, r := range seats {
							cost[i][j] = posterRectCost(base[k], r)
							// Prefer landscape rather than needle-thin covers when
							// displacement is otherwise comparable.
							if r.H > r.W {
								cost[i][j] += .55
							}
						}
						i++
					}
				}
				match, score := posterAssign(cost)
				score += heroCost
				var candidate posterSeatRects
				candidate[slot.k] = hero
				for i, j := range match {
					candidate[identity[i]] = seats[j]
				}
				score += posterMorphCost(base, candidate) * 9
				if score < bestScore {
					bestScore, best = score, candidate
				}
			}
		}
	}
	return best
}

// Hungarian assignment on a tiny fixed matrix. This keeps the original
// identities closest to their old seat, and avoids a moving collage being
// arbitrarily shuffled whenever a record is picked.
func posterAssign(cost [11][11]float64) (result [11]int, total float64) {
	const n = 11
	var u, v [n + 1]float64
	var p, way [n + 1]int
	for i := 1; i <= n; i++ {
		p[0] = i
		j0 := 0
		var minv [n + 1]float64
		var done [n + 1]bool
		for j := 1; j <= n; j++ {
			minv[j] = math.Inf(1)
		}
		for {
			done[j0] = true
			i0, j1 := p[j0], 0
			delta := math.Inf(1)
			for j := 1; j <= n; j++ {
				if !done[j] {
					cur := cost[i0-1][j-1] - u[i0] - v[j]
					if cur < minv[j] {
						minv[j], way[j] = cur, j0
					}
					if minv[j] < delta {
						delta, j1 = minv[j], j
					}
				}
			}
			for j := 0; j <= n; j++ {
				if done[j] {
					u[p[j]] += delta
					v[j] -= delta
				} else {
					minv[j] -= delta
				}
			}
			j0 = j1
			if p[j0] == 0 {
				break
			}
		}
		for {
			j1 := way[j0]
			p[j0] = p[j1]
			j0 = j1
			if j0 == 0 {
				break
			}
		}
	}
	for j := 1; j <= n; j++ {
		result[p[j]-1] = j - 1
		total += cost[p[j]-1][j-1]
	}
	return
}

const posterReflowDuration = 420 * time.Millisecond

type posterBlockTween struct {
	from, to posterSeatRects
	start    time.Time
	closing  bool
}

func posterReflowEase(t float32) float32 {
	t = max(0, min(1, t))
	// Smooth almost critically damped response, normalized to land exactly
	// on the target. No overshoot when a user picks another cover quickly.
	x := float64(t) * 7.8
	end := 1 - (1+7.8)*math.Exp(-7.8)
	return float32((1 - (1+x)*math.Exp(-x)) / end)
}
func (t posterBlockTween) sample(now time.Time, reduced bool) (posterSeatRects, bool) {
	if reduced || now.Sub(t.start) >= posterReflowDuration {
		return t.to, false
	}
	f := posterReflowEase(float32(now.Sub(t.start)) / float32(posterReflowDuration))
	var r posterSeatRects
	for k := range r {
		a, b := t.from[k], t.to[k]
		r[k] = ui.Rect{X: a.X + (b.X-a.X)*f, Y: a.Y + (b.Y-a.Y)*f, W: a.W + (b.W-a.W)*f, H: a.H + (b.H-a.H)*f}
	}
	return r, true
}

type posterFocusState struct {
	has    bool
	slot   homeWorldSlot
	blocks map[posterBlockAddress]posterBlockTween
	opened time.Time
}

func (s *posterFocusState) reset() { *s = posterFocusState{} }
func (s *posterFocusState) change(now time.Time, want *homeWorldSlot, reduced bool) {
	if (want == nil && !s.has) || (want != nil && s.has && *want == s.slot) {
		return
	}
	if s.blocks == nil {
		s.blocks = map[posterBlockAddress]posterBlockTween{}
	}
	set := func(b posterBlockAddress, to posterSeatRects, closing bool) {
		from := posterBaseRects(b)
		if old, ok := s.blocks[b]; ok {
			from, _ = old.sample(now, reduced)
		}
		s.blocks[b] = posterBlockTween{from: from, to: to, start: now, closing: closing}
	}
	if s.has && (want == nil || posterBlockOf(s.slot) != posterBlockOf(*want)) {
		b := posterBlockOf(s.slot)
		set(b, posterBaseRects(b), true)
	}
	s.has = want != nil
	if want != nil {
		s.slot, s.opened = *want, now
		set(posterBlockOf(*want), posterFocusRects(*want), false)
	}
}
func (s *posterFocusState) frame(now time.Time, reduced bool) (map[posterBlockAddress]posterSeatRects, bool) {
	if len(s.blocks) == 0 {
		return nil, false
	}
	m := make(map[posterBlockAddress]posterSeatRects, len(s.blocks))
	animate := false
	for b, t := range s.blocks {
		rects, moving := t.sample(now, reduced)
		if !moving && t.closing {
			delete(s.blocks, b)
			continue
		}
		m[b] = rects
		animate = animate || moving
	}
	return m, animate
}
func (s *posterFocusState) target(slot homeWorldSlot) ui.Rect {
	b := posterBlockOf(slot)
	if t, ok := s.blocks[b]; ok {
		return posterGlobal(b, t.to[slot.k])
	}
	return posterSheetGeometry(slot)
}
func (s *posterFocusState) controls(now time.Time, reduced bool) float32 {
	if reduced {
		return 1
	}
	return clamp01(float32(now.Sub(s.opened)-115*time.Millisecond) / float32(210*time.Millisecond))
}
func (l libraryWallLayout) focusTarget(s homeWorldSlot, state *posterFocusState) ui.Rect {
	r := state.target(s)
	return ui.Rect{X: r.X * l.step, Y: r.Y * l.step, W: r.W * l.step, H: r.H * l.step}
}

// Project the selected square's horizontal interval through the actual
// narrowing binding. The left edge is monotonic in camera X, so find the
// exact range that reveals the square, and use the minimum camera move.
// Keep a visible binding open whenever the same viewport can fit both.
func (l libraryWallLayout) revealFocus(r ui.Rect, at ui.Point, listW, top, bottom float32) ui.Point {
	left, right := float32(18), max(float32(19), l.viewportW-listW-18)
	minY, maxY := top, l.viewportH-bottom
	projected := func(x float32) float32 { return x + l.seam(ui.Point{X: x}).project(r).X }
	solve := func(target float32) float32 {
		lo, hi := -r.X-l.viewportW-l.seamW, l.viewportW-r.X+l.seamW
		for j := 0; j < 27; j++ {
			mid := (lo + hi) / 2
			if projected(mid) < target {
				lo = mid
			} else {
				hi = mid
			}
		}
		return (lo + hi) / 2
	}
	x0, x1 := solve(left), solve(right-r.W)
	if x0 > x1 {
		x0, x1 = solve((left+right-r.W)/2), solve((left+right-r.W)/2)
	}
	if l.seam(at).width > 1 && l.seamW > 0 {
		world := float32(l.seamCol) * l.step
		lo, hi := max(x0, l.seamW/2+14-world), min(x1, l.viewportW-l.seamW/2-14-world)
		if lo <= hi {
			x0, x1 = lo, hi
		}
	}
	y0, y1 := minY-r.Y, maxY-r.Y-r.H
	if y0 > y1 {
		mid := (y0 + y1) / 2
		y0, y1 = mid, mid
	}
	return ui.Point{X: max(x0, min(x1, at.X)), Y: max(y0, min(y1, at.Y))}
}

func (l libraryWallLayout) allowFocusCamera(goal ui.Point) libraryWallLayout {
	if l.home != homeWallSingle {
		return l
	}
	x0, x1 := min(l.bounds.X, goal.X), max(l.bounds.X+l.bounds.W, goal.X)
	y0, y1 := min(l.bounds.Y, goal.Y), max(l.bounds.Y+l.bounds.H, goal.Y)
	l.bounds = ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	return l
}
