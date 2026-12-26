package app

import (
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
)

// A turn changes a physical seat's *face*, not the space reserved by its
// layout. Only faces inside the previous/current cull are retained. Each
// snapshot points to already-decoded artwork; no window readback or second
// cover decode is needed.
type wallFlipFace struct {
	slot               homeWorldSlot
	index              int
	screenRect         ui.Rect
	step               float32
	item               libraryWallItem
	bmp                *ui.Bitmap
	reveal, heat, lift float32
	dim, selected      bool
	motion             wallFlipMotion
}
type wallFlipMotion struct {
	angle, opacity   float32
	outgoing, locked bool
}

func uprightWallFlip() wallFlipMotion { return wallFlipMotion{opacity: 1} }

const (
	wallFlipOut                 = 150 * time.Millisecond
	wallFlipIn                  = 210 * time.Millisecond
	wallFlipReduced             = 180 * time.Millisecond
	wallFlipMaxStagger          = 420 * time.Millisecond
	wallFlipMaxSeats            = 160
	wallFlipPerspective float32 = 1400
)

func wallFlipDelay(distance, pitch float32) time.Duration {
	return min(wallFlipMaxStagger, time.Duration(max(0, distance)/max(1, pitch)*float32(18*time.Millisecond)))
}

// CSS-like easing, independently evaluated on the single frame clock.
// Invert the Bezier's normalized time, rather than approximating the
// perspective by flat width scaling.
func wallFlipCurve(t float32, x1, y1, x2, y2 float32) float32 {
	t = max(0, min(1, t))
	if t <= 0 || t >= 1 {
		return t
	}
	bez := func(u, a, b float32) float32 { n := 1 - u; return 3*n*n*u*a + 3*n*u*u*b + u*u*u }
	lo, hi := float32(0), float32(1)
	for j := 0; j < 10; j++ {
		m := (lo + hi) / 2
		if bez(m, x1, x2) < t {
			lo = m
		} else {
			hi = m
		}
	}
	return bez((lo+hi)/2, y1, y2)
}
func wallFlipLeaving(elapsed time.Duration, dir float32, reduced bool) wallFlipMotion {
	d := wallFlipOut
	if reduced {
		d = wallFlipReduced / 2
	}
	k := max(0, min(1, float32(elapsed)/float32(d)))
	m := wallFlipMotion{opacity: 1, outgoing: true, locked: true}
	if reduced {
		m.opacity = 1 - k
	} else {
		m.angle = 90 * dir * wallFlipCurve(k, .55, 0, .9, .45)
	}
	return m
}
func wallFlipArriving(elapsed time.Duration, dir float32, reduced bool) wallFlipMotion {
	d := wallFlipIn
	if reduced {
		d = wallFlipReduced / 2
	}
	k := max(0, min(1, float32(elapsed)/float32(d)))
	m := wallFlipMotion{opacity: 1, locked: true}
	if reduced {
		m.opacity = k
	} else {
		m.angle = -90 * dir * (1 - wallFlipCurve(k, .2, .7, .25, 1))
	}
	return m
}

// Old content is visible only in the first half; the edge-on midpoint
// switches to the new face before it opens. No mirrored/reversed title.
func wallFlipPhase(elapsed, delay time.Duration, direction float32, reduced bool) (wallFlipMotion, bool, bool) {
	out, in := wallFlipOut, wallFlipIn
	if reduced {
		out, in, delay = wallFlipReduced/2, wallFlipReduced/2, 0
	}
	t := elapsed - delay
	if t < out {
		return wallFlipLeaving(t, direction, reduced), false, false
	}
	if t < out+in {
		return wallFlipArriving(t-out, direction, reduced), true, false
	}
	return uprightWallFlip(), true, true
}

type wallFlipStep struct {
	delay   time.Duration
	dir     float32
	animate bool
}
type wallFlipState struct {
	before                        []wallFlipFace
	origin                        ui.Point
	seamOrigin                    bool
	started                       time.Time
	duration, enterAt             time.Duration
	reduced, reshape, armed, done bool
	oldSteps                      []wallFlipStep
	liveSteps                     map[homeWorldSlot]wallFlipStep
}

func newWallFlipState(before []wallFlipFace, origin ui.Point, seamOrigin bool) *wallFlipState {
	// Preserve displayed faces even when retargeted halfway through a
	// prior flip. The slice is owned by this one animation token.
	return &wallFlipState{before: append([]wallFlipFace(nil), before...), origin: origin, seamOrigin: seamOrigin}
}
func (f *wallFlipState) cancel() {
	if f != nil {
		f.done = true
		f.before = nil
		f.oldSteps = nil
		f.liveSteps = nil
	}
}
func (f *wallFlipState) complete() bool { return f == nil || f.done }
func (f *wallFlipState) distance(r ui.Rect) float32 {
	x, y := r.X+r.W/2-f.origin.X, r.Y+r.H/2-f.origin.Y
	if f.seamOrigin {
		return abs32(x)
	}
	return float32(math.Hypot(float64(x), float64(y)))
}
func (f *wallFlipState) step(s wallFlipFace) wallFlipStep {
	dir := float32(1)
	if s.screenRect.X+s.screenRect.W/2 < f.origin.X {
		dir = -1
	}
	delay := wallFlipDelay(f.distance(s.screenRect), s.step)
	if f.reduced {
		delay = 0
	}
	return wallFlipStep{delay: delay, dir: dir, animate: true}
}

func wallFlipSameRect(a, b ui.Rect) bool {
	return abs32(a.X-b.X) < .6 && abs32(a.Y-b.Y) < .6 && abs32(a.W-b.W) < .6 && abs32(a.H-b.H) < .6
}
func wallFlipOverlap(a, b ui.Rect) bool {
	return min(a.X+a.W, b.X+b.W)-max(a.X, b.X) > .6 &&
		min(a.Y+a.H, b.Y+b.H)-max(a.Y, b.Y) > .6
}
func wallFlipSameFace(a, b wallFlipFace) bool {
	return a.item == b.item && a.selected == b.selected && a.dim == b.dim &&
		abs32(a.motion.angle) < .01 && a.motion.opacity > .995
}

// Build a single bounded schedule on the first *ready* frame. The ordinary
// case pairs stationary physical seats and swaps just their changed faces.
// A camera rebasing or focused-sheet reflow can make partial overlaps across
// layouts: finish turning those old seats edge-on before opening new ones.
// Thus even a long pan across repeated sheets cannot make two different
// posters occupy an incompatible rectangle at once.
func (f *wallFlipState) begin(now time.Time, after []wallFlipFace, reduced bool) {
	if f == nil || f.armed || f.done {
		return
	}
	f.armed, f.started, f.reduced = true, now, reduced
	f.oldSteps = make([]wallFlipStep, len(f.before))
	f.liveSteps = make(map[homeWorldSlot]wallFlipStep, len(after))
	matches := make([]int, len(after))
	for j := range matches {
		matches[j] = -1
	}
	for j, b := range after {
		for i, a := range f.before {
			if wallFlipSameRect(a.screenRect, b.screenRect) {
				matches[j] = i
			} else if wallFlipOverlap(a.screenRect, b.screenRect) {
				f.reshape = true
			}
		}
	}
	type candidate struct {
		old, new int
		distance float32
	}
	candidates := make([]candidate, 0, len(f.before)+len(after))
	used := make([]bool, len(f.before))
	for j, b := range after {
		i := matches[j]
		if f.reshape {
			i = -1
		}
		if i >= 0 {
			used[i] = true
			if wallFlipSameFace(f.before[i], b) {
				continue
			}
		}
		candidates = append(candidates, candidate{i, j, f.distance(b.screenRect)})
	}
	for i, a := range f.before {
		if !used[i] {
			candidates = append(candidates, candidate{i, -1, f.distance(a.screenRect)})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].distance < candidates[j].distance })
	out, in := wallFlipOut, wallFlipIn
	if reduced {
		out, in = wallFlipReduced/2, wallFlipReduced/2
	}
	var oldMax, newMax time.Duration
	// A staged rebase can animate up to one budget in each nonoverlapping
	// half. A same-seat transition consumes one budget for the pair.
	var oldN, newN, pairedN int
	for _, e := range candidates {
		if !f.reshape {
			if pairedN >= wallFlipMaxSeats {
				break
			}
			pairedN++
		}
		var s wallFlipStep
		if e.new >= 0 {
			s = f.step(after[e.new])
		} else {
			s = f.step(f.before[e.old])
		}
		if e.old >= 0 && oldN < wallFlipMaxSeats {
			f.oldSteps[e.old] = s
			oldMax = max(oldMax, s.delay)
			oldN++
		}
		if e.new >= 0 && newN < wallFlipMaxSeats {
			f.liveSteps[after[e.new].slot] = s
			newMax = max(newMax, s.delay)
			newN++
		}
	}
	if oldN == 0 && newN == 0 {
		f.cancel()
		return
	}
	if f.reshape || oldN == 0 {
		// There is no hidden departing face to wait for when the source
		// was truly empty. An empty destination also lands as soon as
		// the last old face disappears, without a gratuitous pause.
		f.reshape = true
		if oldN > 0 {
			f.enterAt = oldMax + out
		}
		f.duration = f.enterAt
		if newN > 0 {
			f.duration += newMax + in
		}
	} else {
		f.duration = oldMax + out
		if newN > 0 {
			f.duration = max(f.duration, newMax+out+in)
		}
	}
}
func (f *wallFlipState) advance(now time.Time) {
	if f != nil && f.armed && !f.done && now.Sub(f.started) >= f.duration {
		f.cancel()
	}
}
func (f *wallFlipState) oldMotion(i int, now time.Time) (wallFlipMotion, bool) {
	if f.complete() || !f.armed || i < 0 || i >= len(f.oldSteps) {
		return wallFlipMotion{}, false
	}
	s := f.oldSteps[i]
	if !s.animate {
		return wallFlipMotion{}, false
	}
	elapsed := now.Sub(f.started) - s.delay
	out := wallFlipOut
	if f.reduced {
		out = wallFlipReduced / 2
	}
	if elapsed >= out {
		return wallFlipMotion{}, false
	}
	m := wallFlipLeaving(elapsed, s.dir, f.reduced)
	// A rapid reversal may start with a partly turned (or faded) face.
	// Start at its actual previous visual value, not abruptly face-on.
	start := f.before[i].motion
	if f.reduced {
		m.opacity *= start.opacity
	} else {
		k := abs32(m.angle) / 90
		m.angle = start.angle*(1-k) + m.angle
		m.opacity = start.opacity + (1-start.opacity)*k
	}
	return m, true
}
func (f *wallFlipState) liveMotion(slot homeWorldSlot, now time.Time) (wallFlipMotion, bool) {
	if f.complete() || !f.armed {
		return uprightWallFlip(), true
	}
	s, ok := f.liveSteps[slot]
	if !ok {
		// On an incompatible rebase an over-budget arriving face must not
		// cover the departing sheet before it has finished its turn.
		return wallFlipMotion{opacity: 1, locked: true}, !f.reshape || now.Sub(f.started) >= f.enterAt
	}
	elapsed := now.Sub(f.started)
	if f.reshape {
		t := elapsed - f.enterAt - s.delay
		if t < 0 {
			return wallFlipMotion{}, false
		}
		return wallFlipArriving(t, s.dir, f.reduced), true
	}
	m, newFace, _ := wallFlipPhase(elapsed, s.delay, s.dir, f.reduced)
	m.locked = true
	return m, newFace
}

func wallScreenRect(r ui.Rect, at ui.Point) ui.Rect {
	r.X += at.X
	r.Y += at.Y
	return r
}
func wallFlipVisible(m wallFlipMotion) bool {
	// Avoid degenerate projective geometry at exactly edge-on and
	// transparent commands while there is physically nothing to draw.
	return m.opacity > .002 && abs32(m.angle) < 89.7
}

// This is an actual native tile, painted with the frozen bitmap and
// metadata from the preceding frame. No original source loader, focus
// action, pointer action, or image decoding is called by this path.
func (a *app) drawWallFlipFace(c *ui.Context, f *wallFlipFace, m wallFlipMotion) wallFlipFace {
	m.outgoing, m.locked = true, true
	return a.drawLibraryWallFace(c, 0, ui.Point{}, ui.Point{}, f.screenRect, f.step, f.item, nil, libraryWallData{}, f.index, f.selected, false, true, m, f)
}
func (a *app) drawWallFlipOld(c *ui.Context, p *libraryWallPageState, f *wallFlipState) {
	if f.complete() {
		return
	}
	for i := range f.before {
		m, show := f.oldMotion(i, c.Now())
		if !show || !wallFlipVisible(m) {
			continue
		}
		old := a.drawWallFlipFace(c.Key(i), &f.before[i], m)
		p.lastFlipSeats = append(p.lastFlipSeats, old)
	}
}
func (a *app) drawWallFlipEmpty(c *ui.Context, p *libraryWallPageState, f *wallFlipState, reduced bool) bool {
	p.hits = p.hits[:0]
	clear(p.lastFlipSeats)
	p.lastFlipSeats = p.lastFlipSeats[:0]
	if f.complete() {
		return false
	}
	f.begin(c.Now(), nil, reduced)
	f.advance(c.Now())
	if f.complete() {
		return false
	}
	ui.Box(c.Key("empty-wall-flip-plane")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().Background(a.pal.bg).PassThrough().Children(func() {
		a.drawWallFlipOld(c.Key("faces"), p, f)
	})
	c.AnimationFrame()
	return true
}
