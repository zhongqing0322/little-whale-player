package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The reserved physical band, its paper, camera, caption and transport do
// not turn. Only the two-column printed face takes a real projective turn
// around its vertical center. An outgoing native scene becomes an inert
// MyGo exit ghost: no re-render of an old account/route, no duplicate
// inputs, no reread of album art, and no full-window snapshot.
const (
	bookTurnOut                 = 160 * time.Millisecond
	bookTurnIn                  = 240 * time.Millisecond
	bookTurnLite                = 90 * time.Millisecond
	bookTurnHold                = 3 * time.Second
	bookTurnPerspective float32 = 1400
	bookTurnEdge        float32 = 89.95
)

var bookTurnOutEase = ui.CubicBezier(.42, 0, 1, 1)
var bookTurnInEase = ui.CubicBezier(.2, .7, .25, 1)

type bookFaceIdentity struct {
	source                  browseSource
	layer                   route
	search, results, folded bool
}

func (a *app) bookFaceIdentity(src browseSource, search, results bool) bookFaceIdentity {
	r := a.route
	// Search is a separate face, not a route. Switching between tabs of
	// the already open unified results should not turn the book again.
	if search || results {
		r = route{page: pageWallSearch}
		src = browseLocal
	}
	return bookFaceIdentity{src, r, search, results, a.browseShell.folded && !search && !results}
}

type bookSpineMotion struct {
	known, wall, lite                                                 bool
	rendered, pending                                                 bookFaceIdentity
	generation                                                        uint64
	phase                                                             uint8 // 0 settled, 1 outgoing ghost, 2 incoming native face, 3 preflight waiting
	anchor                                                            time.Time
	elapsed                                                           time.Duration
	fromAngle, fromOpacity, sign, angle, opacity, width, viewW, viewH float32
	routeClock                                                        bool
}

func bookFaceDirection(from, to bookFaceIdentity) float32 {
	if from.search != to.search {
		if to.search {
			return 1
		}
		return -1
	}
	if from.source != to.source {
		if to.source > from.source {
			return 1
		}
		return -1
	}
	if from.folded != to.folded {
		if to.folded {
			return -1
		}
		return 1
	}
	if from.results != to.results {
		if to.results {
			return 1
		}
		return -1
	}
	if delta := pageLevel(to.layer) - pageLevel(from.layer); delta != 0 {
		if delta > 0 {
			return 1
		}
		return -1
	}
	// Within a provider, two real collections can still change layers.
	// Use the same direction as their stable order rather than a random
	// direction (back to the old collection reads as the reverse).
	if to.layer.id < from.layer.id || (to.layer.id == from.layer.id && to.layer.text < from.layer.text) {
		return -1
	}
	return 1
}

func (m *bookSpineMotion) settle(target bookFaceIdentity, width, w, h float32, wall, lite bool) {
	// If an outgoing face is still a ghost, its parent may not be reused
	// by a newly interactive face after a cancellation.
	if m.phase == 1 {
		m.generation++
	}
	m.known, m.wall, m.lite = true, wall, lite
	m.rendered, m.pending = target, target
	m.phase, m.angle, m.opacity = 0, 0, 1
	m.width, m.viewW, m.viewH = width, w, h
	m.anchor, m.elapsed = time.Time{}, 0
	m.routeClock = false
}

func (m *bookSpineMotion) begin(target bookFaceIdentity, now time.Time, routeClock bool) {
	m.pending = target
	m.sign = bookFaceDirection(m.rendered, target)
	m.fromAngle, m.fromOpacity = m.angle, m.opacity
	m.phase, m.anchor, m.elapsed = 1, now, 0
	m.routeClock = routeClock
}

// Sample both halves from the same clock as a graphical route reveal.
// During an account's first load the outgoing page is held still (and
// inert); when new metadata is ready both clocks start together. A new
// destination during the first half replaces the pending destination,
// rather than remounting or restarting the outgoing scene.
func (a *app) bookSpineFrame(c *ui.Context, target bookFaceIdentity, width, w, h float32, visible bool) *bookSpineMotion {
	m := &a.browseShell.turn
	lite := a.motion == motionLite
	wall := a.settings.BrowseWall
	animate := wall && a.motion != motionOff && !c.Preferences().ReduceMotion && !a.browseVisual.modeActive && visible
	if !m.known || !animate || m.wall != wall || m.lite != lite || abs32(m.viewW-w) > 1 || abs32(m.viewH-h) > 1 {
		m.settle(target, width, w, h, wall, lite)
		return m
	}
	now := c.Now()
	routeElapsed, routeActive, routeWaiting := a.browseRouteTurn()
	// A tile can change route in the middle of painting the old gallery,
	// one frame before its route host sees the new identity. Prime the
	// clock without advancing it; the next frame provides the shared time.
	routePending := target.layer != m.rendered.layer && !target.search && !target.results &&
		a.browseRouteVisual.known && a.browseRouteVisual.route != a.route &&
		!a.wallUsesDetail() && a.libraryWallSupports(m.rendered.layer)
	if routePending {
		routeActive, routeWaiting = true, true
		c.AnimationFrame()
	}
	syncRoute := routeActive && !target.search && !target.results && target.layer == a.route && target.layer != m.rendered.layer
	if m.phase == 3 {
		prev := m.pending
		explicitSeamChange := target.layer == prev.layer && (target.search != prev.search || target.folded != prev.folded)
		m.pending = target
		if target == m.rendered {
			m.settle(target, width, w, h, wall, lite)
			return m
		}
		if syncRoute && routeWaiting && !explicitSeamChange {
			// The route has not started its first animation frame. Its
			// old, still flat source index remains truly operable here
			// (including the mode and other folder buttons).
			return m
		}
		m.begin(target, now, syncRoute && !explicitSeamChange)
	} else if m.phase == 0 {
		if m.rendered == target {
			m.width = width
			return m
		}
		if syncRoute && routeWaiting {
			m.pending, m.phase, m.routeClock = target, 3, true
			return m
		}
		m.begin(target, now, syncRoute)
	} else if m.phase == 1 {
		if target.search != m.pending.search || target.folded != m.pending.folded {
			// An explicit seam action (Ctrl+F, fold) must not wait for a
			// separate network route's metadata before taking effect.
			m.routeClock = false
			m.anchor = now.Add(-m.elapsed)
		}
		m.pending = target
	} else if m.rendered != target {
		// The new face has appeared and then another navigation arrived.
		// Turn that exact current face out from its actual angle.
		m.begin(target, now, syncRoute)
	}
	if m.routeClock && routeActive {
		if !routeWaiting {
			m.elapsed = max(m.elapsed, routeElapsed)
		}
		m.anchor = now.Add(-m.elapsed)
	} else {
		m.elapsed = max(m.elapsed, now.Sub(m.anchor))
	}

	out, in := bookTurnOut, bookTurnIn
	if lite {
		out, in = bookTurnLite, bookTurnLite
	}
	if m.phase == 1 && m.elapsed >= out && !(m.routeClock && routeActive && routeWaiting) {
		m.generation++
		m.rendered = m.pending
		m.width = width
		m.phase = 2
	}
	if m.phase == 1 {
		k := clamp01(float32(m.elapsed) / float32(out))
		if lite {
			m.angle, m.opacity = 0, lerp(m.fromOpacity, 0, ui.EaseIn(k))
		} else {
			m.angle, m.opacity = lerp(m.fromAngle, m.sign*bookTurnEdge, bookTurnOutEase(k)), 1
		}
	} else {
		k := clamp01(float32(m.elapsed-out) / float32(in))
		if k >= 1 {
			m.settle(target, width, w, h, wall, lite)
			return m
		}
		if lite {
			m.angle, m.opacity = 0, ui.EaseOut(k)
		} else {
			m.angle, m.opacity = -m.sign*bookTurnEdge*(1-bookTurnInEase(k)), 1
		}
	}
	if !(m.routeClock && routeActive && routeWaiting) {
		c.AnimationFrame()
	}
	return m
}

// The same single face host stays alive until its immutable exit ghost
// has reached edge-on. Renewing its generation discards it immediately
// and mounts the new face only once. The host uses the layout width of
// the face being shown, clipped by the actual moving seam opening.
func (a *app) drawBookSpineFace(c *ui.Context, m *bookSpineMotion, actualW float32, draw func(*ui.Context, float32)) {
	host := ui.Box(c.Key(struct{ Face uint64 }{m.generation})).
		Absolute().Top(0).Bottom(0).Left((actualW - m.width) / 2).Width(m.width).
		Opacity(m.opacity)
	if m.angle != 0 {
		host.RotateY(m.angle).Perspective(bookTurnPerspective).BackfaceHidden()
	}
	if m.phase == 1 {
		host.Inert()
		// MyGo retains last frame's immutable child under this host.
		// It no longer executes any old callbacks or app code.
		return
	}
	host.Children(func() {
		// The seam-track owns the physical clip outside this transformed
		// subtree. Repeating that mask on the full printed face forces
		// a costly projective CPU coverage pass on every turn frame
		// without adding a useful viewport boundary. The child scroll
		// regions still own their individual clips.
		face := ui.Box(c.Key("book-live-face")).Absolute().Top(0).Bottom(0).Left(0).Right(0)
		// Registration is part of the live face's identity, not just
		// its poster appearance. MyGo treats a previously registered
		// Transition omitted from this frame as an exiting element even
		// when the same keyed node was rebuilt. That would copy the
		// entire poster sidebar over the one live classic sidebar for
		// bookTurnHold. Refresh the record in both presentations, while
		// arming an exit only for an eligible real poster face. A mode
		// slide keeps this host and its input identities exactly once.
		// The outgoing phase above deliberately omits the child; only
		// that real book turn can retain the armed poster copy. settle
		// renews its parent if such a turn is interrupted.
		anim := ui.Animation{Duration: bookTurnHold, Ease: ui.EaseOut}
		transition := ui.ElementTransition{Animation: &anim, Colors: true}
		if a.settings.BrowseWall && a.motion != motionOff && !c.Preferences().ReduceMotion {
			transition.Exit = &ui.Motion{Opacity: .995}
		}
		face.Transition(transition)
		face.Children(func() { draw(c.Key("book-face-body"), m.width) })
	})
}
