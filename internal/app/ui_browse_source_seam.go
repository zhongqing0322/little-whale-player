package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// A route's own camera is a world-space memory. The binding that the
// listener actually touched belongs to the window instead. A source
// replacement transfers only that screen anchor, not another provider's
// saved offset, zoom, horizontal sheet address or vertical scroll.
type wallSourceSeamAnchor struct {
	center, margin float32
}

func (l libraryWallLayout) bindingMargin() float32 {
	if l.edgeMarginKnown {
		return l.edgeMargin
	}
	return min(float32(14), max(0, l.preferredSeamX-l.seamW/2))
}

func (a *app) visibleSourceSeam() wallSourceSeamAnchor {
	s := &a.browseShell
	center := s.seamX + s.seamW/2
	margin := min(float32(14), max(0, s.seamX))
	// Near either viewport edge the actual gap may be much narrower than
	// its nominal opening. Invert the *displayed* gap to recover its edge
	// policy, including the flush-left classic-to-poster exception.
	if s.seamW+.5 < s.seamNominal && s.seamWindowW > 0 {
		margin = max(0, min(float32(14), min(center, s.seamWindowW-center)-s.seamW/2))
	}
	return wallSourceSeamAnchor{center: center, margin: margin}
}

func (s wallSourceSeamAnchor) fold(w, seamWidth float32) libraryWallSeam {
	l := libraryWallLayout{viewportW: w, seamW: seamWidth, edgeMargin: s.margin, edgeMarginKnown: true}
	return l.seam(ui.Point{X: max(0, min(w, s.center))})
}

// This deliberately does not participate in collection clicks or explicit
// history navigation. Those retain their own saved page-camera semantics.
func (a *app) stageBrowseSourceSeam(to route, intent browseRouteIntent) {
	st := &a.browseShell
	if !a.settings.BrowseWall || !st.seamKnown || !st.modeWall || st.hidden || a.browseVisual.modeActive ||
		!a.libraryWallSupports(to) || to.isSongSearch() {
		return
	}
	if intent.kind != browseTurnAutomaticSource && (intent.kind != browseTurnReplace || browseSourceFor(a.route) == browseSourceFor(to)) {
		return
	}
	pages := a.libraryWall.pages
	if pages == nil {
		pages = make(map[route]*libraryWallPageState)
		a.libraryWall.pages = pages
	}
	p := pages[to]
	account := a.libraryWallAccount(to)
	if p == nil || p.account != account {
		p = &libraryWallPageState{account: account, zoom: 1, selected: -1}
		pages[to] = p
	}
	seed := a.visibleSourceSeam()
	p.routeSourceSeam = &seed
	p.routeEnter = nil
	p.bookSeamLeft, p.bookSeamKnown = seed.center-st.seamNominal/2, true
	p.edgeMargin, p.edgeMarginKnown = seed.margin, true
	p.reopenSeam = false
	// Leaving a previously enlarged song visible in its real world slot
	// is fine. It must not automatically move the binding on source entry.
	p.moveCameraManually()
}

// Install on a ready target's first drawable frame, before any projected
// seat is painted or paired by a route flip. A finite sheet may be tiny;
// withSeam's finite bounds explicitly include this binding position.
func (a *app) applyBrowseSourceSeam(p *libraryWallPageState, l *libraryWallLayout, at ui.Point, w, seamWidth, center float32, fresh bool) ui.Point {
	if p.routeSourceSeam == nil {
		return at
	}
	seed := p.routeSourceSeam
	col := p.seamCol
	if !fresh {
		// Preserve the current target scenery as closely as possible; use a
		// valid nearby world sheet boundary rather than translating a stale
		// far-off binding across many screens.
		col = l.nearestSeam(center - at.X)
		if l.home == homeWallSingle && l.homePlan != nil && l.n > 0 {
			b := l.homePlan.extent[min(l.n, l.homePlan.count)]
			first := int(math.Floor(float64(b.X)/posterSheetW)) * posterSheetW
			last := int(math.Ceil(float64(b.X+b.W)/posterSheetW)) * posterSheetW
			col = max(first, min(last, col))
		}
	}
	p.seamCol = col
	l.edgeMargin, l.edgeMarginKnown = seed.margin, true
	*l = l.withSeam(col, seamWidth, w, center)
	goal := ui.Point{X: center - float32(l.seamCol)*l.step, Y: at.Y}
	goal = l.clamp(goal)
	p.off, p.shown, p.pan = goal, goal, ui.Point{}
	p.bookSeamLeft, p.bookSeamKnown = center-seamWidth/2, true
	p.edgeMargin, p.edgeMarginKnown = seed.margin, true
	p.routeSourceSeam = nil
	p.reopenSeam = false
	p.moveCameraManually()
	p.sourceCameraEpoch++ // do not replay a hidden target's previous drag spring
	return goal
}

// Data arriving for the default Bilibili folder is still the completion of
// the source entry, not an explicit collection push or Back gesture.
func (a *app) noteBrowseAutomaticSourceLanding(to route) {
	a.browseRouteVisual.intent = browseRouteIntent{from: a.route, to: to, kind: browseTurnAutomaticSource, known: true}
}
