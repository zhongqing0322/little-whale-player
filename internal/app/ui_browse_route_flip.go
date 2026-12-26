package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type browseRouteTurnKind uint8

const (
	browseTurnReplace browseRouteTurnKind = iota
	browseTurnPush
	browseTurnBack
	browseTurnForward
	browseTurnAutomaticSource
)

// The clicked world occurrence and old camera carry across a first
// collection entry; returning pages retain their own independent state.
type wallRouteEnterAnchor struct {
	slot             homeWorldSlot
	screen           ui.Point
	seamCol          int
	centerX, step, y float32
}

type browseRouteIntent struct {
	from, to       route
	kind           browseRouteTurnKind
	origin         ui.Point
	slot           homeWorldSlot
	clicked, known bool
}

// Called at the actual selected collection occurrence, before the
// provider changes the route. The screen origin doesn't depend on a
// later camera frame or on another repeated copy of this collection.
func (a *app) noteBrowseCollectionOrigin(slot homeWorldSlot, screen ui.Rect, target route) {
	v := &a.browseRouteVisual
	v.intent = browseRouteIntent{from: a.route, to: target, kind: browseTurnPush, origin: ui.Point{X: screen.X + screen.W/2, Y: screen.Y + screen.H/2}, slot: slot, clicked: true, known: true}
}

func (a *app) noteBrowseHistoryTurn(r route, back bool) {
	kind := browseTurnForward
	if back {
		kind = browseTurnBack
	}
	a.browseRouteVisual.intent = browseRouteIntent{from: a.route, to: r, kind: kind, known: true}
}

func (a *app) noteBrowseRouteDeparture(to route) {
	if q := a.playingWallLocate; q != nil && q.route != to {
		a.playingWallLocate = nil
	}
	if to == a.route {
		return
	}
	v := &a.browseRouteVisual
	if !v.intent.known || v.intent.from != a.route || v.intent.to != to {
		v.intent = browseRouteIntent{from: a.route, to: to, kind: browseTurnReplace, known: true}
	}
	a.stageBrowseSourceSeam(to, v.intent)
	if !a.settings.BrowseWall || a.wallUsesDetail() {
		return
	}
	if p := a.libraryWall.pages[a.route]; p != nil && p.initialized {
		// Leave the parent at the frame the listener actually saw, not at a
		// still-in-flight inertial target. On return this camera is restored.
		p.off = p.shown
		p.moveCameraManually()
		if a.browseShell.seamKnown && a.browseShell.seamW > 0 {
			seed := a.visibleSourceSeam()
			p.bookSeamLeft, p.bookSeamKnown = seed.center-a.browseShell.seamNominal/2, true
			p.edgeMargin, p.edgeMarginKnown = seed.margin, true
		}
		if v.intent.clicked && p.layout.home != homeNotProjected && a.libraryWallSupports(to) {
			// Install the seed before the first target frame (which may be empty
			// while a provider reads metadata). No additional load is initiated.
			next := a.libraryWall.pages[to]
			account := a.libraryWallAccount(to)
			if next == nil || next.account != account {
				next = &libraryWallPageState{account: account, zoom: p.zoom, selected: -1}
				a.libraryWall.pages[to] = next
			}
			if !next.initialized {
				next.routeSourceSeam = nil
				cam := addPoint(p.shown, p.pan)
				next.zoom = p.zoom
				next.routeEnter = &wallRouteEnterAnchor{slot: v.intent.slot, screen: v.intent.origin, seamCol: p.layout.seamCol, centerX: float32(p.layout.seamCol)*p.layout.step + cam.X, step: p.layout.step, y: cam.Y}
				next.bookSeamLeft, next.bookSeamKnown = p.bookSeamLeft, p.bookSeamKnown
				next.edgeMargin, next.edgeMarginKnown = p.edgeMargin, p.edgeMarginKnown
			}
		}
	}
}

// Consume on the first usable target frame. A loop offsets the canonical
// index, and a finite sheet swaps two ranks where possible. Both preserve
// the actual clicked world occurrence without generating duplicate songs.
func (a *app) applyWallRouteEnter(p *libraryWallPageState, l *libraryWallLayout, w, h, seamWidth, preferredX float32) {
	seed := p.routeEnter
	if seed == nil {
		return
	}
	p.routeEnter = nil
	if l.home == homeNotProjected || l.n <= 0 || seed.step <= 0 {
		return
	}
	if l.home == homeWallSingle {
		if l.homePlan == nil {
			return
		}
		// A small destination may not contain the clicked finite rank.
		// In that case its genuine finite arrangement takes precedence.
		rank, ok := l.homePlan.rank[seed.slot]
		if !ok || rank >= l.n {
			return
		}
		p.homeFiniteFirstRank, l.homeFiniteFirstRank = rank, rank
	} else {
		l.homeOffset = 0
		i, _ := l.homeIndex(seed.slot)
		p.homeOffset = homeMod(-i, l.n)
		l.homeOffset = p.homeOffset
	}
	p.seamCol = seed.seamCol
	*l = l.withSeam(p.seamCol, seamWidth, w, preferredX)
	cam := ui.Point{X: seed.centerX - float32(p.seamCol)*l.step, Y: seed.y}
	raw := l.homeRaw(seed.slot)
	cam.Y = seed.screen.Y - raw.Y - raw.H/2
	cam = l.clamp(cam)
	p.off, p.shown, p.pan = cam, cam, ui.Point{}
	p.reopenSeam = false
}

func (a *app) releaseBrowseRouteFaces(r route) {
	if p := a.libraryWall.pages[r]; p != nil {
		clear(p.lastFlipSeats)
		p.lastFlipSeats = p.lastFlipSeats[:0]
	}
}

// The real seam and both face sets start only when the existing target
// loader has a usable first frame (or reaches its bounded timeout).
func (a *app) browseRouteTurn() (elapsed time.Duration, active, waiting bool) {
	v := &a.browseRouteVisual
	return v.elapsed, v.turn && v.inFlight, v.turn && v.inFlight && v.waiting
}

func (a *app) browseRouteFlipState() *wallFlipState {
	v := &a.browseRouteVisual
	if v.flip == nil || !v.turn || !v.inFlight || v.waiting || v.started.IsZero() || v.route != a.route {
		return nil
	}
	return v.flip
}

func (a *app) prepareBrowseRouteFlip(from, to route, poster bool) {
	v := &a.browseRouteVisual
	intent := v.intent
	v.intent = browseRouteIntent{}
	defer a.releaseBrowseRouteFaces(from)
	if !intent.known || intent.from != from || intent.to != to {
		intent = browseRouteIntent{from: from, to: to, kind: browseTurnReplace}
	}
	prior := v.flip
	waiting := v.inFlight && v.waiting
	interrupted := v.inFlight && !v.waiting
	v.flip = nil
	v.turn = poster && a.settings.BrowseWall && a.libraryWallSupports(from) && a.libraryWallSupports(to) && !from.isSongSearch()
	if !v.turn || a.motion != motionFull || (interrupted && prior == nil) {
		return
	}
	var old []wallFlipFace
	if waiting && prior != nil {
		// The earlier request never became visible. Keep its original screen,
		// not a snap of the hidden loading target.
		old = prior.before
	} else if p := a.libraryWall.pages[from]; p != nil {
		old = p.lastFlipSeats
	}
	// A legitimately empty old collection can still turn into a new
	// wall, with no overlapping text from a transparent dual page.
	// Same-source visits, clicks and reverse navigation use the actual
	// vertical split flap. A source-level replacement shares the same
	// readiness/clock but may fall back to the existing spatial wave until
	// its target wall has real slots.
	seam := !intent.clicked
	origin := intent.origin
	if seam {
		origin = ui.Point{X: a.browseShell.seamX + a.browseShell.seamW/2, Y: float32(0)}
	}
	v.flip = newWallFlipState(old, origin, seam)
}
