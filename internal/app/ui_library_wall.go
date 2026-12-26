package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

type libraryWallItem struct {
	title, sub, cover, badge string
	current, unavailable     bool
	stacked                  bool
}

func (a *app) libraryWallItem(d libraryWallData, i int) libraryWallItem {
	if d.collections {
		item := d.cards[i]
		return libraryWallItem{title: item.title, sub: item.sub, cover: item.cover, stacked: true, badge: fmt.Sprintf("歌单 · %d", item.count)}
	}
	tr := &d.tracks[i]
	current := a.pl.Current()
	on := current != nil && sameSong(current, tr)
	// i is the occurrence's index in the actual ordered collection, not
	// its world slot or filtered view index. Never renumber on pan/reflow
	// or partial page publication; repeated songs remain distinct entries.
	return libraryWallItem{
		title: tr.Name, sub: tr.ArtistNames(), cover: tr.Album.PicURL, badge: fmt.Sprintf("%03d", i+1),
		current: on, unavailable: !a.rowPlayable(tr),
	}
}

func (a *app) libraryWallChoose(c *ui.Context, p *libraryWallPageState, d libraryWallData, i int) {
	if i < 0 || i >= d.len() {
		return
	}
	if d.collections {
		card := d.cards[i]
		if card.open != nil {
			card.open()
		} else {
			a.open(card.target)
		}
	} else {
		p.selectTrack(d, i)
		if p.listOpen {
			p.listScroll.ScrollIntoView(max(0, p.viewIndex(i)))
		}
	}
	c.Invalidate()
}

// drawLibraryWall is the library mode's full-window canvas. Chrome, source
// navigation and playback capsule remain in the shell, not in this canvas.
func (a *app) drawLibraryWall(c *ui.Context, w, h, seamLeft, seamWidth float32) (bool, float32, float32) {
	if a.wallUsesDetail() {
		x, width := a.drawWallDetail(c, w, seamWidth)
		return true, x, width
	}
	p := a.libraryWallPage()
	d := a.libraryWallData(p)
	p.sync(d)
	a.advancePlayingWallLocate(c, p, d)
	x, actual := a.drawLibraryWallData(c, p, d, w, h, seamLeft, seamWidth)
	return true, x, actual
}

func (a *app) drawLibraryWallData(c *ui.Context, p *libraryWallPageState, d libraryWallData, w, h, left float32, seamWidths ...float32) (float32, float32) {
	seamWidth := float32(0)
	if len(seamWidths) > 0 {
		seamWidth = seamWidths[0]
	}
	preferredX := left + seamWidth/2
	w, h = max(1, w), max(1, h)
	if p.modeSeamHold {
		// An explicit presentation switch is allowed to reposition the
		// binding; a pending cross-source seed must not outlive it.
		p.routeSourceSeam = nil
		p.edgeMarginKnown = false
	}
	sourceHold := p.routeSourceSeam != nil
	if sourceHold {
		seed := p.routeSourceSeam
		preferredX = max(0, min(w, seed.center))
		left = preferredX - seamWidth/2
		p.bookSeamLeft, p.bookSeamKnown = left, true
		p.edgeMargin, p.edgeMarginKnown = seed.margin, true
		p.moveCameraManually()
	}
	reduced := a.motion != motionFull || c.Preferences().ReduceMotion
	viewCount := p.visibleCount(d)
	localEmpty := d.isLocalEmptyWall(p) && !a.batch.on
	home := a.homeProjection(d, p)
	routeFlip := a.browseRouteFlipState()
	if routeFlip != nil && !routeFlip.complete() {
		p.finiteFlip = nil
	}
	finiteRebase := false
	if home == homeWallSingle && (p.homePlan == nil || p.homePlan.count < d.len()) {
		capacity := d.len()
		if p.homePlan != nil {
			capacity = max(capacity, p.homePlan.count*2)
		}
		p.homePlan = makeHomeFinitePlan(capacity)
	}
	if p.initialized && home != p.layout.home {
		// Capture only what actually occupied the previous viewport. A rapid
		// reversal uses whichever partially turned faces were visible then.
		if home != homeNotProjected && p.layout.home != homeNotProjected &&
			!sourceHold && routeFlip == nil && len(p.lastFlipSeats) > 0 && viewCount > 0 {
			oldFold := p.layout.seam(addPoint(p.shown, p.pan))
			if seamWidth > 0 && oldFold.width > 0 && oldFold.left >= 0 && oldFold.left+oldFold.width <= w {
				// The book stays exactly where the user operated its switch.
				left = oldFold.left
				preferredX = left + seamWidth/2
				p.bookSeamLeft, p.bookSeamKnown = left, true
			}
			p.finiteFlip = newWallFlipState(p.lastFlipSeats, ui.Point{X: preferredX, Y: h / 2}, true)
			finiteRebase = true
		} else if p.finiteFlip != nil {
			p.finiteFlip.cancel()
			p.finiteFlip = nil
		}
		p.resetCamera, p.homeSelectionKnown = true, false
		p.focusPending = p.selected >= 0
		p.posterFocus.reset()
		p.focusCameraKnown = false
		// Keep the selected occurrence meaningful without pulling the
		// navigation strip to a new camera location midway through a turn.
		p.focusManual = finiteRebase && p.selected >= 0
	}
	flip := routeFlip
	if flip == nil {
		flip = p.finiteFlip
	}
	if flip != nil {
		if a.settings.Motion == "off" || (p.resetCamera && flip.armed) {
			flip.cancel()
		}
		flip.advance(c.Now())
		if flip.complete() {
			flip = nil
		}
	}
	if viewCount > 0 && p.cols == 0 {
		p.cols = libraryWallColumns(viewCount)
	}
	if p.zoom == 0 {
		p.zoom = 1
	}
	listW := float32(0)
	if localEmpty {
		p.listOpen = false
	}
	if p.listOpen {
		listW = max(0, min(292, (w-left)*.36))
	}
	// A square expanded to six grid cells must still fit clear of the
	// playback capsule and the optional list. At high user zoom / low
	// window height, back the whole camera out rather than clip the card.
	focusTop := max(float32(18), topBar(c)+8)
	// Reserve the largest dock regardless of hover. The selected square's
	// safe area must not depend on a transient playback panel underneath.
	focusBottom := max(float32(98), a.wallDockViewportSafeFoot(w))
	safeChanged := p.focusSafeBottom != focusBottom
	p.focusSafeBottom = focusBottom
	if !p.focusManual && home != homeNotProjected && !d.collections && p.selected >= 0 && p.viewIndex(p.selected) >= 0 {
		pitch := max(float32(66), min(float32(106), w*.094))
		fit := max(float32(.27), min(w-listW-36, h-focusTop-focusBottom)/(6*pitch))
		if p.zoom > fit {
			p.zoom = fit
			p.focusPending = true
		}
	}
	// A filtered or genuinely complete tiny collection may also close its
	// last spread. Never reshuffle provider pages while they are loading.
	completeSheet := !d.loading && (d.collections || p.asked != "" || (viewCount < libraryWallSpread && d.more == nil && d.total <= d.len()))
	newLayout := func(zoom float32) libraryWallLayout {
		// Focus uses the uncluttered central-right part of the window.
		layout := makeLibraryWallLayout(viewCount, p.cols, w, h, left+seamWidth, listW, zoom, completeSheet && home == homeNotProjected)
		layout.home, layout.homePlan, layout.viewportH = home, p.homePlan, h
		layout.homeOffset = p.homeOffset
		layout.homeFiniteFirstRank = p.homeFiniteFirstRank
		layout.edgeMargin, layout.edgeMarginKnown = p.edgeMargin, p.edgeMarginKnown
		if home != homeNotProjected {
			layout.viewportW = w
			layout = layout.posterLayout(zoom)
		}
		return layout
	}
	l := newLayout(p.zoom)
	if seamWidth > 0 && (!p.initialized || p.resetCamera) {
		// The second column fold leaves a useful strip to the left.
		p.seamCol = l.nearestSeam(float32(libraryWallSeamColumn) * l.step)
		if viewCount == 1 && completeSheet && home == homeNotProjected {
			p.seamCol = 0
		}
	}
	if seamWidth > 0 && viewCount == 1 && completeSheet && home == homeNotProjected && p.seamCol == libraryWallSeamColumn {
		p.seamCol = 0
		p.reopenSeam = true
	}
	l = l.withSeam(p.seamCol, seamWidth, w, preferredX)
	at := addPoint(p.shown, p.pan)
	freshCamera := !p.initialized || p.resetCamera
	if freshCamera && (viewCount > 0 || localEmpty) {
		p.off, p.pan = l.start(w, h), ui.Point{}
		p.shown, p.initialized, p.resetCamera = p.off, true, false
		if !sourceHold {
			a.applyWallRouteEnter(p, &l, w, h, seamWidth, preferredX)
		}
		at = addPoint(p.shown, p.pan)
	}
	if viewCount == 0 && (!localEmpty || flip != nil) {
		// Loading/logged-out/empty providers have precisely the same
		// physical opening as their eventual drawable wall. Do not let
		// route-animation expiry send a still-empty provider to g.x.
		fold := l.seam(at)
		if sourceHold {
			fold = p.routeSourceSeam.fold(w, seamWidth)
		} else if freshCamera {
			fold = l.seam(ui.Point{X: preferredX - float32(l.seamCol)*l.step})
		}
		if a.drawWallFlipEmpty(c.Key("empty-wall-turn"), p, flip, reduced) {
			return fold.left, fold.width
		}
		if !localEmpty {
			ui.Box(c.Key("empty-wall-paper")).Absolute().Top(0).Bottom(0).Left(0).Right(0).Background(a.pal.bg).PassThrough()
			a.libraryWallStatus(c, p, d, w, h, fold, 0)
			a.drawPlayingWallLocateButton(c, p, d, h)
			return fold.left, fold.width
		}
		flip = nil

	}
	sourceAligned := sourceHold
	if sourceAligned {
		at = a.applyBrowseSourceSeam(p, &l, at, w, seamWidth, preferredX, freshCamera)
	}
	if p.reopenSeam && seamWidth > 0 {
		world := preferredX - at.X
		if !p.modeSeamHold {
			p.seamCol = l.nearestSeam(world)
		}
		if p.bookSeamKnown || p.modeSeamHold {
			// Recompute bounds with the newly chosen seam column before
			// clamping the left-docked destination.
			l = newLayout(p.zoom).withSeam(p.seamCol, seamWidth, w, preferredX)
		} else {
			l.seamCol = p.seamCol
		}
		goal := l.clamp(ui.Point{X: preferredX - float32(p.seamCol)*l.step, Y: at.Y})
		p.off = p.shown
		p.pan = subPoint(goal, p.shown)
		at = goal
		p.reopenSeam = false
	}
	// The expanded song is a seat on the very same wall, addressed by
	// occurrence rather than track ID (infinite walls repeat tracks).
	var wanted *homeWorldSlot
	if home != homeNotProjected && !d.collections && p.selected >= 0 {
		if i := p.viewIndex(p.selected); i >= 0 && i < viewCount {
			_ = p.selectedRaw(l, i, at)
			slot := p.homeSelection
			wanted = &slot
		}
	}
	// While replacing the seats use their final geometry, not a second
	// changing reflow under the flip. Normal selections still animate.
	focusInstant := reduced || (flip != nil && !flip.complete())
	p.posterFocus.change(c.Now(), wanted, focusInstant)
	var reflowMoving bool
	l.reflow, reflowMoving = p.posterFocus.frame(c.Now(), focusInstant)
	if reflowMoving {
		c.AnimationFrame()
	}
	if p.focusCameraKnown && (wanted != nil || reflowMoving) {
		l = l.allowFocusCamera(p.focusCameraGoal)
	}
	if wanted == nil && !reflowMoving {
		p.focusCameraKnown = false
	}
	resized := !sourceAligned && p.initialized && p.layout.step > 0 && (p.layout.step != l.step || p.layout.center != l.center || p.layout.viewportW != l.viewportW || p.layout.viewportH != l.viewportH)
	if resized && flip != nil && flip.armed {
		flip.cancel()
		flip = nil
	}
	if wanted != nil && p.focusManual {
		// Bounds may grow to admit the expanded square on a finite wall;
		// enlarging bounds never actually moves the user's camera.
		p.focusPending = false
		if home == homeWallSingle && (resized || safeChanged || !p.focusCameraKnown) {
			p.focusCameraGoal = l.revealFocus(l.focusTarget(*wanted, &p.posterFocus), at, listW, focusTop, focusBottom)
			p.focusCameraKnown = true
			l = l.allowFocusCamera(p.focusCameraGoal)
		}
	}
	cameraResized := resized && (p.layout.step != l.step || p.layout.viewportW != l.viewportW || p.layout.viewportH != l.viewportH)
	if wanted != nil && !p.focusManual && !p.modeSeamHold && (p.focusPending || resized || safeChanged || !p.focusCameraKnown) {
		goal := l.revealFocus(l.focusTarget(*wanted, &p.posterFocus), at, listW, focusTop, focusBottom)
		l = l.allowFocusCamera(goal)
		p.focusCameraGoal, p.focusCameraKnown = goal, true
		p.off = subPoint(goal, p.pan)
		if reduced {
			p.shown = p.off
		}
		at = addPoint(p.shown, p.pan)
		p.focusPending = false
	} else if !p.focusManual && p.focusPending && wanted == nil && p.selected >= 0 && viewCount > 0 {
		// Only the legacy, non-poster test path uses the old sheet focus.
		if i := p.viewIndex(p.selected); i >= 0 && i < viewCount {
			goal := l.focusRect(p.selectedRaw(l, i, at))
			p.off = subPoint(goal, p.pan)
			if reduced {
				p.shown = p.off
			}
			at = addPoint(p.shown, p.pan)
		}
		p.focusPending = false
	} else if resized && !freshCamera && (viewCount > 0 || localEmpty) && (wanted == nil || (p.focusManual && cameraResized)) && !p.modeSeamHold {
		ratio := l.step / p.layout.step
		midX := w / 2
		at = l.clamp(ui.Point{X: midX + (at.X-midX)*ratio, Y: l.center.Y + (at.Y-p.layout.center.Y)*ratio})
		p.off = p.shown
		p.pan = subPoint(at, p.shown)
	} else if p.initialized && viewCount > 0 && wanted == nil && !reflowMoving {
		held := l.clamp(at)
		if held != at {
			p.off, p.pan = p.shown, subPoint(held, p.shown)
		}
	}

	p.layout = l
	routeAt := a.route
	walk := func(at ui.Point, inside func(int, homeWorldSlot, ui.Rect)) {
		if home != homeNotProjected {
			l.visibleHomeSlots(at, w, h, inside)
		} else {
			l.visible(at, w, h, func(i int, r ui.Rect) { inside(i, homeWorldSlot{}, r) })
		}
	}
	canvasKey := "library-wall-canvas"
	if home != homeNotProjected {
		canvasKey = "library-wall-canvas/poster"
	}
	canvas := ui.Box(c.Key(canvasKey)).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Clip().Background(a.pal.bg)
	canvas.Children(func() {
		if viewCount == 0 && !localEmpty {
			p.hits = p.hits[:0]
			return
		}
		if _, modeActive := a.browseModeMotion(); !reduced && !modeActive && flip == nil {
			canvas.Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Opacity: .35}})
		}
		canvas.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputScroll && ev.Kind != ui.InputZoom {
				return false
			}
			// A direct camera gesture interrupts the visual turn at once;
			// it never drags a frozen screenshot or leaves a ghost card.
			if flip != nil {
				flip.cancel()
				flip = nil
			}
			at := addPoint(p.shown, p.pan)
			p.off = p.shown
			// Moving the wall is distinct from zoom; Ctrl-wheel or pinch
			// zooms around the cursor in the same world coordinates.
			if ev.Kind == ui.InputScroll && ev.Mods&ui.Ctrl == 0 {
				at = l.clamp(subPoint(at, ui.Point{X: ev.DX, Y: ev.DY}))
				if abs32(ev.DX)+abs32(ev.DY) > 0 {
					p.moveCameraManually()
				}
			} else {
				factor := ev.Scale
				if ev.Kind == ui.InputScroll {
					factor = float32(math.Exp(float64(max(-120, min(120, -ev.DY))) * .002))
				}
				if factor <= 0 {
					return true
				}
				zoom := max(float32(.64), min(float32(1.7), p.zoom*factor))
				ratio := zoom / p.zoom
				next := newLayout(zoom).withSeam(p.seamCol, seamWidth, w, preferredX)
				fold := l.seam(at)
				world := fold.worldX(ev.X, at.X)
				x := ev.X - world*ratio
				// Pinch maintains the same point on the same leaflet.
				for j := 0; j < 3; j++ {
					f := next.seam(ui.Point{X: x})
					shift := f.shift
					if world < fold.world {
						shift = -shift
					}
					x = ev.X - world*ratio - shift
				}
				candidate := ui.Point{X: x, Y: ev.Y + (at.Y-ev.Y)*ratio}
				p.moveCameraManually()
				// Reflow coordinates are in world cells: zoom changes only
				// their scale, not the selected occurrence. Keep finite
				// bounds large enough to revisit it without recentering.
				next.reflow = l.reflow
				if next.home == homeWallSingle && p.selected >= 0 && p.homeSelectionKnown {
					p.focusCameraGoal = next.revealFocus(next.focusTarget(p.homeSelection, &p.posterFocus), candidate, listW, focusTop, focusBottom)
					p.focusCameraKnown = true
					next = next.allowFocusCamera(p.focusCameraGoal)
				}
				at = next.clamp(candidate)
				p.zoom, p.layout = zoom, next
			}
			p.pan = subPoint(at, p.shown)
			c.Invalidate()
			return true
		})
		pad := max(w, h)
		bounds := l.bounds
		bounds.X -= p.pan.X
		bounds.Y -= p.pan.Y
		glide := wallGlide
		if wanted != nil && !p.focusManual {
			glide = ui.Animation{Duration: posterReflowDuration, Ease: ui.EaseOut}
		}
		if reduced || flip != nil {
			glide = ui.Animation{Duration: time.Millisecond}
		}
		origin := ui.Point{}
		planeW, planeH := l.cw+pad*2+seamWidth, l.ch+pad*2
		limit := &bounds
		if home != homeNotProjected {
			// The native hit plane follows the current viewport rather than
			// allocating either a world-sized drawable or an unbounded box.
			origin = ui.Point{X: float32(math.Floor(float64(-at.X/w))) * w, Y: float32(math.Floor(float64(-at.Y/h))) * h}
			planeW, planeH = 4*pad, 4*pad
			if home == homeWallLoop {
				limit = nil
			}
		}
		// Reset just the native drag record when switching projection; the
		// canvas itself remains opaque and the spine never re-enters.
		planeKey := "library-wall-plane"
		if home == homeWallLoop {
			planeKey = "library-wall-plane/loop"
		}
		if home == homeWallSingle {
			planeKey = "library-wall-plane/finite"
		}
		plane := ui.Box(c.Key(struct {
			Kind        string
			SourceEpoch uint64
		}{planeKey, p.sourceCameraEpoch})).Absolute().Top(origin.Y-pad).Left(origin.X-pad).
			Size(planeW, planeH).Translate(p.pan.X, p.pan.Y).
			Draggable(&p.off, ui.DraggableOptions{Bounds: limit, Snap: func(pt ui.Point) ui.Point { return subPoint(l.clamp(addPoint(pt, p.pan)), p.pan) }, Animation: glide})
		p.shown = plane.DragOffset()
		at = addPoint(p.shown, p.pan)
		if localEmpty {
			p.hits = p.hits[:0]
			p.visibleSeats = p.visibleSeats[:0]
			clear(p.lastFlipSeats)
			p.lastFlipSeats = p.lastFlipSeats[:0]
			p.clearSelection()
			if plane.Dragging() {
				p.moveCameraManually()
			}
			// Camera drag, wheel and pinch are the same live native hit
			// plane; the pattern never allocates a poster data/texture.
			a.drawLocalEmptyWall(canvas, l, at, w, h)
			return
		}

		// DragOffset already schedules frames while it moves. Keep
		// one display-paced animation request, not an extra 16ms timer.
		_, modeActive := a.browseModeMotion()
		if modeActive && flip != nil {
			flip.cancel()
			flip = nil
		}
		p.artPolicy.begin(c.Now(), at, l.step, plane.Dragging() || plane.Transitioning() || reflowMoving || modeActive || a.browseRouteVisual.inFlight || flip != nil)
		p.visibleSeats = p.visibleSeats[:0]
		walk(at, func(v int, slot homeWorldSlot, r ui.Rect) {
			i := p.sourceIndex(v)
			if i >= 0 && i < d.len() {
				p.visibleSeats = append(p.visibleSeats, libraryWallVisibleSeat{i, slot, r})
			}
		})
		if plane.Dragging() {
			if flip != nil {
				flip.cancel()
				flip = nil
			}
			p.moveCameraManually()
		}
		if flip != nil && !flip.armed {
			target := make([]wallFlipFace, 0, len(p.visibleSeats))
			for _, seat := range p.visibleSeats {
				selected := wanted != nil && *wanted == seat.slot && p.selected == seat.index
				target = append(target, wallFlipFace{slot: seat.slot, index: seat.index,
					screenRect: wallScreenRect(seat.rect, at), step: l.step, item: a.libraryWallItem(d, seat.index),
					selected: selected, dim: p.selected >= 0 && !selected, motion: uprightWallFlip()})
			}
			flip.begin(c.Now(), target, reduced)
		}
		if flip != nil && flip.complete() {
			flip = nil
		}
		if flip != nil {
			c.AnimationFrame()
		}
		hover := -1
		var hoverRect ui.Rect
		var hoverSlot homeWorldSlot
		// Input and painting use exactly the same sampled seat rectangles
		// and addresses. If moving tiles cross in a transient frame, the
		// expanded card is drawn last and receives the matching hit.
		if x, y, ok := plane.PointerPosition(); ok && plane.Hovered() && !plane.Dragging() && flip == nil {
			x += origin.X - pad
			y += origin.Y - pad
			hitHero := false
			for _, seat := range p.visibleSeats {
				i, s, r := seat.index, seat.slot, seat.rect
				if x < r.X || y < r.Y || x >= r.X+r.W || y >= r.Y+r.H {
					continue
				}
				hero := wanted != nil && *wanted == s && p.selected == i
				if !hitHero || hero {
					hover, hoverRect, hoverSlot, hitHero = i, r, s, hero
				}
			}
		}
		if hover >= 0 && hover < d.len() {
			plane.Cursor(ui.CursorPointer)
			if !d.collections {
				a.songContext(plane, &d.tracks[hover], 0)
			}
			// A control pressed on the chosen card must not create a
			// second selection or restart the expansion.
			same := wanted != nil && p.selected == hover && *wanted == hoverSlot
			if plane.Clicked() && !same {
				var pressedFaces []wallFlipFace
				if d.collections && home != homeNotProjected {
					// Routing snapshots the old page before its visible slice
					// is released. Keep the press frame visually identical.
					pressedFaces = append(pressedFaces, p.lastFlipSeats...)
					a.noteBrowseCollectionOrigin(hoverSlot, wallScreenRect(hoverRect, at), d.cards[hover].target)
				}
				a.libraryWallChoose(c, p, d, hover)
				if !d.collections && home != homeNotProjected {
					p.homeSelection, p.homeSelectionKnown = hoverSlot, true
				}
				if a.route != routeAt {
					for j := range pressedFaces {
						a.drawWallFlipFace(c.Key("pressed-departure").Key(j), &pressedFaces[j], pressedFaces[j].motion)
					}
					return
				}
				c.Invalidate()
			}
		} else if plane.Clicked() && home == homeNotProjected && flip == nil {
			// Empty-space taps on a poster wall are just navigation;
			// close the chosen square with its X or Escape instead.
			p.clearSelection()
			c.Invalidate()
		}
		p.hits = p.hits[:0]
		clear(p.lastFlipSeats)
		p.lastFlipSeats = p.lastFlipSeats[:0]
		plane.Children(func() {
			// Only the actual expanded occurrence belongs to the final
			// paint pass, never a repeated copy or separate modal card.
			type chosenSeat struct {
				present bool
				i       int
				s       homeWorldSlot
				r       ui.Rect
			}
			var chosen chosenSeat
			// Reuse the world-space cull result from picking. The two
			// passes never disagree, nor repeat geometry/record lookup.
			draw := func(i int, slot homeWorldSlot, r ui.Rect, selected, hover bool) {
				tileC := c.Key(i)
				if home != homeNotProjected {
					tileC = c.Key(homeSlotKey(slot))
				}
				var face wallFlipFace
				if flip != nil {
					m, show := flip.liveMotion(slot, c.Now())
					if !show || !wallFlipVisible(m) {
						return
					}
					face = a.drawLibraryWallTile(tileC, pad, origin, at, r, l.step, a.libraryWallItem(d, i), p, d, i, selected, false, reduced, m)
				} else {
					face = a.drawLibraryWallTile(tileC, pad, origin, at, r, l.step, a.libraryWallItem(d, i), p, d, i, selected, hover, reduced)
				}
				if home != homeNotProjected {
					face.slot = slot
					p.lastFlipSeats = append(p.lastFlipSeats, face)
				}
			}
			for _, seat := range p.visibleSeats {
				i, slot, r := seat.index, seat.slot, seat.rect
				if wanted != nil && *wanted == slot && p.selected == i {
					chosen = chosenSeat{true, i, slot, r}
					continue
				}
				draw(i, slot, r, false, hover == i && (home == homeNotProjected || hoverRect == r))
			}
			if chosen.present {
				draw(chosen.i, chosen.s, chosen.r, true, false)
			}
			p.artPolicy.finish(c)
		})
		if flip != nil {
			a.drawWallFlipOld(c.Key("departing-seats"), p, flip)
		}
	})
	fold := l.seam(at)
	if a.route != routeAt {
		return fold.left, fold.width
	}
	clearRight := fold.left + fold.width
	if fold.width <= 0 {
		clearRight = 0
	}
	if seamWidth == 0 {
		clearRight = left
	}
	a.libraryWallTools(c, p, d, w, h, min(clearRight, w*.67), listW)
	if p.listOpen {
		a.libraryWallList(c, p, d, w, h, listW, reduced)
	}
	if localEmpty {
		a.posterLocalEmptyHint(c, w, h, fold)
	} else {
		a.libraryWallStatus(c, p, d, w, h, fold, listW)
	}
	return fold.left, fold.width
}

var libraryWallTones = [...]ui.Color{
	ui.RGB(122, 163, 202), ui.RGB(224, 167, 171), ui.RGB(100, 161, 165),
	ui.RGB(210, 181, 124), ui.RGB(157, 143, 194), ui.RGB(116, 146, 182),
	ui.RGB(211, 142, 136), ui.RGB(98, 161, 151),
}

// The outer seat remains stable and hit-tests in world coordinates. Collection
// sleeves have two thin backing pages, which retreat on hover; the front
// advances within the allocated gutter. No sheet trespasses on the binding.
func (a *app) drawLibraryWallTile(c *ui.Context, pad float32, origin, at ui.Point, r ui.Rect, step float32, item libraryWallItem, p *libraryWallPageState, d libraryWallData, i int, selected, hover, reduced bool, motions ...wallFlipMotion) wallFlipFace {
	m := uprightWallFlip()
	if len(motions) > 0 {
		m = motions[0]
	}
	return a.drawLibraryWallFace(c, pad, origin, at, r, step, item, p, d, i, selected, hover, reduced, m, nil)
}

func (a *app) drawLibraryWallFace(c *ui.Context, pad float32, origin, at ui.Point, r ui.Rect, step float32, item libraryWallItem, p *libraryWallPageState, d libraryWallData, i int, selected, hover, reduced bool, m wallFlipMotion, frozen *wallFlipFace) wallFlipFace {
	snapshot := wallFlipFace{index: i, screenRect: wallScreenRect(r, at), step: step, item: item, selected: selected, motion: m}
	if p != nil {
		snapshot.dim = p.selected >= 0 && !selected
	}
	if frozen != nil {
		snapshot.dim = frozen.dim
		snapshot.slot = frozen.slot
	}
	gap := max(float32(3.5), min(float32(8), step*.062))
	if p != nil && p.layout.home == homeNotProjected {
		gap = max(float32(2.8), min(float32(7), step*.035))
	}
	if p != nil && !m.locked {
		p.hits = append(p.hits, libraryWallHit{i, r})
	}
	tile := ui.Box(c).Absolute().Left(pad+r.X-origin.X).Top(pad+r.Y-origin.Y).Size(r.W, r.H)
	// During a true perspective turn, a transformed rectangular clip
	// would build a CPU raster mask for each face on every frame. Its
	// paper, artwork, gradient and text already have explicit extents;
	// let D3D project those primitives directly, with only the stationary
	// viewport clip. A flat/resting sleeve retains its original clip.
	turning := abs32(m.angle) > .01
	if !turning {
		tile.Clip()
	}
	if frozen == nil {
		tile.Label(item.title)
	}
	if m.locked || frozen != nil {
		tile.PassThrough()
	}
	alpha, lift := float32(1), float32(0)
	if !m.locked && frozen == nil {
		alpha, lift = a.browseRouteTileEntrance(c, r.X+r.W/2+at.X, r.Y+r.H/2+at.Y)
	}
	if frozen != nil {
		lift = frozen.lift
	}
	tile.Opacity(alpha * m.opacity)
	if abs32(m.angle) > .01 {
		tile.RotateY(m.angle).Perspective(wallFlipPerspective).BackfaceHidden()
	}
	heat := b2f(hover)
	switch {
	case frozen != nil:
		heat = frozen.heat
	case m.locked || p.artPolicy.moving:
		heat = tile.Jump("paper-lift", 0)
	case !reduced:
		heat = tile.AnimateTo("paper-lift", heat, motionHover)
	}
	snapshot.heat, snapshot.lift = heat, lift
	var ink, wash ui.Color
	if a.pal.dark {
		ink, wash = ui.RGB(248, 246, 244), ui.RGB(19, 22, 31)
	} else {
		ink, wash = ui.RGB(27, 35, 50), ui.RGB(246, 247, 249)
	}
	left, top, right, bottom := gap*.5, gap*.5, gap*.5, gap*.5
	if item.stacked {
		left, top, right, bottom = gap*.27, gap*.27, gap*.88, gap*.88
	}
	// Expand slightly inside the printing gutter, retaining immutable
	// physical hit bounds. The active card never pushes onto the seam.
	left *= 1 - .65*heat
	top *= 1 - .65*heat
	right *= 1 - .65*heat
	bottom *= 1 - .65*heat
	faceW, faceH := r.W-left-right, r.H-top-bottom
	tint := librarySleevePalette(i, item.title)
	px := 320
	if max(faceW, faceH) > 345 {
		px = 600
	}
	if max(faceW, faceH) > 620 {
		px = 800
	}
	inset := max(float32(13), min(float32(21), step*.16))
	inset = min(inset, min(faceW, faceH)*.12)
	fs := max(float32(15.5), min(float32(30), faceW*.042+10))
	fs = min(fs, max(float32(13), faceH*.15))
	subSize := max(float32(10), min(float32(14), fs*.59))
	lines := 2
	if faceH < 128 {
		lines = 1
	}
	tile.Children(func() {
		if item.stacked {
			// The backing layers occupy only the right/bottom gutters and
			// are tinted consistently with the page, not the cover image.
			for n := 2; n >= 1; n-- {
				k := float32(n) * gap * .28 * (1 - heat)
				paper := a.pal.bg.Mix(ink, .12+float32(3-n)*.055)
				ui.Box(c.Key(n)).Absolute().Left(left+k).Top(top+k).Size(faceW, faceH).
					Background(paper).Border(.7, ink.Alpha(.27)).PassThrough()
			}
		}
		face := ui.Box(c.Key("sleeve-face")).Absolute().Left(left).Top(top).Size(faceW, faceH).Background(tint)
		if !turning {
			face.Clip()
		}
		var bmp *ui.Bitmap
		reveal := float32(0)
		if frozen != nil {
			bmp, reveal = frozen.bmp, frozen.reveal
		} else {
			bmp = a.libraryWallBitmap(face, p, item.cover, px)
			if p.artPolicy.moving && bmp != nil {
				reveal = face.Jump("art", 1)
			} else {
				reveal = artIn(face, bmp)
			}
			if reduced && bmp != nil {
				reveal = 1
			}
		}
		snapshot.bmp, snapshot.reveal = bmp, reveal
		face.Children(func() {
			ui.Box(c.Key("artwork")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Draw(func(pt *ui.Painter, dst ui.Rect) {
				if bmp == nil || reveal < 1 || wallBitmapAsync(bmp) {
					drawLibraryUnprinted(pt, dst, tint, i)
				}
				if bmp != nil && reveal > 0 {
					bw, bh := bmp.Size()
					sw, sh := float32(bw), float32(bh)
					// Centre-cover composition with only a gentle optical
					// lift; do not crop a second time into a thumbnail.
					ratio := min(sw/max(dst.W, 1), sh/max(dst.H, 1)) / (1 + .012*heat)
					src := ui.Rect{W: dst.W * ratio, H: dst.H * ratio}
					src.X = (sw - src.W) * .5
					src.Y = max(0, min(sh-src.H, (sh-src.H)*.5+lift*ratio))
					pt.ImageRegion(bmp, src, dst, ui.ImageOptions{Tint: white.Alpha(reveal)})
				}
				// A long paper fade, consistent across every sleeve in
				// the current theme. Most of the image remains readable.
				librarySleeveVeil(pt, dst, wash)
			}).PassThrough()
			if selected && !m.locked && frozen == nil && !d.collections && i >= 0 && i < len(d.tracks) {
				a.libraryWallFocusBody(c, p, d, i, faceW, faceH, ink, wash, reduced)
			} else {
				ui.Column(c.Key("caption")).Absolute().Left(inset).Right(inset).Bottom(inset).Gap(4).Children(func() {
					title := ui.Text(c, item.title).FontSize(fs).FontWeight(730).TextColor(ink).LetterSpacing(-.42)
					if lines == 1 {
						title.SingleLine()
					} else {
						title.MaxLines(lines)
					}
					if item.sub != "" {
						ui.Text(c, item.sub).FontSize(subSize).FontWeight(570).TextColor(ink.Alpha(.78)).SingleLine()
					}
				})
			}
			// The same index is printed on the normal poster, the enlarged
			// square and either face of a transition. Use simple pigment
			// rather than backdrop blur for each badge.
			if item.badge != "" && (!item.stacked || faceW >= 90 && faceH >= 100) {
				labelBG, labelFG := wash.Alpha(.78), ink
				font, spacing, weight := max(float32(10), min(float32(12.5), fs*.58)), float32(.2), 690
				px, py := float32(8), float32(4)
				if !item.stacked {
					labelBG = wash.Alpha(.62)
					font = max(float32(8), min(float32(11.5), min(faceW, faceH)*.13))
					spacing, weight = font*.105, 800
					px, py = min(float32(8), faceW*.08), min(float32(5), faceH*.055)
					if item.current {
						labelBG, labelFG = wash.Alpha(.78), a.pal.accent
					}
				}
				ui.Box(c.Key("index")).Absolute().Left(inset).Top(inset).Padding(py, px).Background(labelBG).PassThrough().Children(func() {
					ui.Text(c, item.badge).FontSize(font).FontWeight(weight).LetterSpacing(spacing).TextColor(labelFG).SingleLine()
				})
			}
			if snapshot.dim {
				ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Background(ui.RGB(27, 31, 38).Alpha(.13)).PassThrough()
			}
			if item.unavailable {
				ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Background(wash.Alpha(.17)).PassThrough()
			}
			line, stroke := ui.Transparent, float32(1)
			switch {
			case selected:
				line, stroke = ink.Alpha(.91), 2.2
			case item.current:
				line, stroke = a.pal.accent.Alpha(.9), 2
			case heat > .01:
				line, stroke = ink.Alpha(.86*heat), 1+heat*1.2
			}
			if line.A > 0 {
				ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Border(stroke, line).PassThrough()
			}
		})
	})
	return snapshot
}

func libraryCaptionColors(t ui.Color, dark bool) (ui.Color, ui.Color) {
	y := .2126*float32(t.R) + .7152*float32(t.G) + .0722*float32(t.B)
	threshold := float32(115)
	if dark {
		threshold = 152
	}
	if y < threshold {
		return ui.RGB(253, 251, 246), ui.RGB(19, 26, 38).Mix(t, .12)
	}
	return ui.RGB(24, 34, 49), ui.RGB(252, 250, 245).Mix(t, .065)
}

func librarySleeveVeil(p *ui.Painter, r ui.Rect, wash ui.Color) {
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{At: 0, Color: wash.Alpha(0)}, {At: .31, Color: wash.Alpha(.055)},
		{At: .57, Color: wash.Alpha(.26)}, {At: .78, Color: wash.Alpha(.67)}, {At: 1, Color: wash.Alpha(.96)},
	}}, 0)
}

func librarySleevePalette(i int, title string) ui.Color {
	var h uint32 = 2166136261
	for _, r := range title {
		h = (h ^ uint32(r)) * 16777619
	}
	return libraryWallTones[(int(h%uint32(len(libraryWallTones)))+i)%len(libraryWallTones)]
}

// An unprinted sleeve: fine contour lines, deliberately not an album cover.
// At most thirteen vector strokes; no remote art, idle animation, blur or
// additional image surface is needed for missing art.
func drawLibraryUnprinted(p *ui.Painter, d ui.Rect, t ui.Color, _ int) {
	if bmp := wallUnprinted(t); bmp != nil {
		p.ImageRegion(bmp, ui.Rect{}, d, ui.ImageOptions{})
		return
	}
	p.FillGradient(d, ui.LinearGradient{From: ui.RGB(249, 245, 230).Mix(t, .42), To: ui.RGB(40, 53, 64).Mix(t, .61), Angle: 126}, 0)
}

func (a *app) libraryWallTools(c *ui.Context, p *libraryWallPageState, d libraryWallData, w, h, left, listW float32) {
	ink := a.pal
	start := min(left+14, w*.70)
	room := max(1, w-start-14)
	// The expanded navigation already exposes filtering and the list.
	// Keep artwork clear: just a small recenter control in the lower corner.
	bare := a.settings.BrowseWall && !a.browseShell.folded && !p.filterOpen
	if bare {
		a.drawPlayingWallLocateButton(c, p, d, h)
		return
	}
	panelW := min(room, float32(294))
	if p.filterOpen {
		panelW = min(room, float32(360))
	}
	panel := ui.Column(c.Key("library-wall-tools")).Absolute().Top(topBar(c)+9).Right(15).Width(panelW).
		Radius(7).Padding(7, 9).Gap(6).Background(ink.bg.Alpha(.95)).Border(1, ink.text.Alpha(.12))
	panel.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, d.title).FontSize(13).FontWeight(680).TextColor(ink.text).SingleLine()
				unit := "首"
				if d.collections {
					unit = "个"
				}
				label := fmt.Sprintf("%s · %d%s", d.sub, d.total, unit)
				if d.sub == "" {
					label = fmt.Sprintf("%d%s", d.total, unit)
				}
				if p.asked != "" {
					label = fmt.Sprintf("匹配 %d / %d", p.visibleCount(d), d.len())
				}
				if d.loading {
					label += fmt.Sprintf(" · 已读 %d", d.len())
				}
				ui.Text(c, label).FontSize(11).TextColor(ink.muted).SingleLine()
			})
			if b := iconButton(c.Key("filter"), iconSearch, 16, ink.text, "过滤当前页"); b.Size(29, 29).Tooltip("过滤当前页 (Ctrl+F)").Clicked() {
				p.filterOpen, p.filterFocus = true, true
			}
			label := "展开曲库列表"
			if p.listOpen {
				label = "收起曲库列表"
			}
			if b := iconButton(c.Key("list"), iconListPlus, 16, ink.text, label); b.Size(29, 29).Tooltip(label).Clicked() {
				p.listOpen = !p.listOpen
				p.focusPending = p.selected >= 0
			}
			if b := iconButton(c.Key("locate"), iconLocate, 16, ink.text, "定位正在播放的歌曲"); b.Size(29, 29).Tooltip("定位正在播放的歌曲").Disabled(a.pl.Current() == nil).Clicked() {
				a.requestPlayingWallLocate(c, p, d)
			}
		})
		if p.filterOpen {
			ui.Row(c.Key("filter-row")).Gap(6).AlignItems(ui.Center).Children(func() {
				field := ui.TextInput(c.Key("filter"), &p.query).Bind(&p.filterBox).Grow(1).MinWidth(0).
					Placeholder("搜索本页歌名、歌单、歌手")
				if p.filterFocus {
					p.filterBox.Focus(c)
					p.filterFocus = false
				}
				if field.Submitted() && p.visibleCount(d) > 0 {
					a.libraryWallChoose(c, p, d, p.sourceIndex(0))
				}
				if iconButton(c.Key("clear"), iconX, 14, ink.muted, "关闭当前页过滤").Clicked() {
					p.filterOpen, p.filterFocus, p.query = false, false, ""
				}
			})
		}
	})
}

func (a *app) libraryWallList(c *ui.Context, p *libraryWallPageState, d libraryWallData, w, h, listW float32, reduced bool) {
	if listW < 130 {
		return
	}
	ink := a.pal
	top := topBar(c) + 86
	if p.filterOpen {
		top += 42
	}
	panel := ui.Column(c.Key("library-wall-list")).Absolute().Right(14).Top(top).Bottom(min(float32(112), h*.20)).
		Width(listW).Radius(15).Background(ink.bg.Alpha(.98)).Padding(8).Gap(6).Shadow(0, 5, 18, 0, ink.cardShade)
	if !reduced {
		panel.Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{X: 20}, Exit: &ui.Motion{X: 20}})
	}
	panel.Children(func() {
		ui.Row(c).Padding(4, 6).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "当前曲库").FontWeight(750).FontSize(13).Grow(1).TextColor(ink.text)
			ui.Textf(c, "%d 项", p.visibleCount(d)).TextColor(ink.muted).FontSize(11)
			if iconButton(c.Key("fold"), iconX, 13, ink.muted, "折叠列表").Size(25, 25).Clicked() {
				p.listOpen = false
			}
		})
		ui.List(c.Key("songs"), &p.listScroll, p.visibleCount(d), func(view int) {
			i := p.sourceIndex(view)
			if i < 0 || i >= d.len() {
				return
			}
			item := a.libraryWallItem(d, i)
			row := ui.ButtonBase(c.Key(i)).Height(53).Radius(7).Gap(8).Padding(5, 6).AlignItems(ui.Center).Label("定位 " + item.title)
			if p.selected == i || row.Hovered() {
				row.Background(ink.hover)
			}
			row.Children(func() {
				a.cover(c, item.cover, 96, 38, 5).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					fg := ink.text
					if item.current || p.selected == i {
						fg = ink.accent
					}
					ui.Text(c, item.title).FontWeight(650).FontSize(13).TextColor(fg).SingleLine()
					ui.Text(c, item.sub).FontSize(11).TextColor(ink.muted).SingleLine()
				})
				if item.current {
					ui.Icon(c, iconNote).Size(15, 15).TextColor(ink.accent)
				}
			})
			if row.Clicked() {
				a.libraryWallChoose(c, p, d, i)
			}
		}).Grow(1).MinHeight(0).Gap(2)
	})
}

func (a *app) libraryWallFocusBody(c *ui.Context, p *libraryWallPageState, d libraryWallData, i int, w, h float32, ink, paper ui.Color, reduced bool) {
	tr := &d.tracks[i]
	inset := max(float32(15), min(float32(30), w*.048))
	if iconButton(c.Key("close"), iconX, 17, ink, "收起所选歌曲").Absolute().Top(inset).Right(inset).Size(34, 34).Radius(10).Background(paper.Alpha(.90)).Clicked() {
		p.clearSelection()
		c.Invalidate()
	}
	if w < 150 || h < 145 {
		return
	}
	// The title and commands share the square's full-bleed artwork:
	// no inset card, extra backdrop or independent popup surface.
	reveal := p.posterFocus.controls(c.Now(), reduced)
	if reveal < 1 {
		c.AnimationFrame()
	}
	size := max(float32(19), min(float32(54), w*.084))
	if h < 250 {
		size = min(size, float32(25))
	}
	block := ui.Column(c.Key("focus-body")).Absolute().Left(inset).Right(inset).Bottom(inset).Gap(9)
	if !reduced {
		block.Opacity(max(.15, reveal)).Translate(0, 7*(1-reveal))
	}
	block.Children(func() {
		ui.Text(c, tr.Name).FontSize(size).FontWeight(800).TextColor(ink).LetterSpacing(-.85).MaxLines(2)
		sub := tr.ArtistNames()
		if tr.Album.Name != "" {
			if sub != "" {
				sub += "  ·  "
			}
			sub += tr.Album.Name
		}
		if tr.Duration > 0 {
			if sub != "" {
				sub += "  /  "
			}
			sub += clock(tr.Length())
		}
		if sub != "" {
			ui.Text(c, sub).FontSize(max(float32(11), min(float32(16), w*.03))).FontWeight(610).TextColor(ink.Alpha(.83)).SingleLine()
		}
		queued := false
		for j := range a.pl.Queue() {
			if sameSong(&a.pl.Queue()[j], tr) {
				queued = true
				break
			}
		}
		can := a.rowPlayable(tr)
		label := "加入队列"
		icon := iconListPlus
		if queued {
			label, icon = "已在队列", iconCheck
		}
		ui.Row(c.Key("commands")).AlignItems(ui.Center).Gap(8).Wrap().Margin(5, 0, 0, 0).Children(func() {
			// The only action that starts audio is the explicit play.
			if b := pillButton(c.Key("play"), iconPlay, "播放", ink.Alpha(.12), ink); b.Disabled(!can).Clicked() && can && d.play != nil {
				d.play(i)
			}
			if b := pillButton(c.Key("enqueue"), icon, label, paper.Mix(ink, .10), ink); b.Disabled(queued || !can).Clicked() && !queued && can {
				if queued := a.annotatePickedLibrary(d.tracks); a.pl.AddForLater([]netease.Track{queued[i]}) > 0 {
					a.toast = "已加入播放队列"
				}
			}
			if a.pl.Current() != nil && iconButton(c.Key("stage"), iconExpand, 17, ink, "进入播放页").Tooltip("进入播放页").Size(34, 34).Clicked() {
				a.nowPlaying = true
			}
			if !can {
				ui.Text(c, "暂不可播放").TextColor(ink.Alpha(.68)).FontSize(11)
			}
		})
	})
}

func (a *app) libraryWallStatus(c *ui.Context, p *libraryWallPageState, d libraryWallData, w, h float32, fold libraryWallSeam, listW float32) {
	n := p.visibleCount(d)
	if n == 0 {
		listW = 0
	}
	leaf := libraryNoticeLeaf(w, fold, listW)
	if leaf.W < 1 {
		return
	}
	if n == 0 {
		if notice, ok := a.libraryLandingFromData(d, p); ok {
			a.posterLibraryLanding(c, w, h, leaf, notice)
			return
		}
	}
	// The poster wall's existing covers remain usable while providers append
	// pages in the background. Do not cover them with a progress card.
	// Keep first-load / no-match feedback, usable manual pagination and errors.
	if n > 0 && d.err == "" && (d.loading || d.more == nil) {
		return
	}
	ink := a.pal
	label := d.empty
	switch {
	case p.asked != "" && n == 0 && d.loading:
		label = "正在读取更多歌曲，已加载内容暂未匹配"
	case p.asked != "" && n == 0:
		label = "没有匹配当前过滤条件的歌曲或歌单"
	case d.loading && n == 0:
		label = d.loadingLabel
		if label == "" {
			label = "正在读取曲库…"
		}
	}
	if d.err != "" {
		label = d.err
	}
	if label == "" {
		label = "曲库还没有内容"
	}
	if n > 0 && !d.loading && d.err == "" && d.more != nil {
		label = fmt.Sprintf("已显示 %d 项", d.len())
	}
	draw := func(room float32) {
		pw, pad := libraryNoticeCardMeasure(room)
		cw := max(1, pw-2*pad)
		ui.Column(c.Key("library-wall-status")).Width(pw).MinWidth(0).Label("曲库提示").
			Radius(15).Padding(12, pad).Gap(8).Background(ink.bg.Alpha(.97)).Shadow(0, 4, 16, 0, ink.cardShade).
			AlignItems(ui.Center).Children(func() {
			if n == 0 && !d.loading && d.err == "" {
				sz := min(float32(32), max(12, pw*.24))
				ui.Icon(c, iconNote).Size(sz, sz).TextColor(ink.faint)
			}
			ui.Text(c, label).FontSize(13).TextColor(ink.muted).MaxWidth(cw).MaxLines(3).TextAlign(ui.Center)
			ui.Row(c).MaxWidth(cw).Gap(8).Wrap().Center().Children(func() {
				switch {
				case d.err != "" && d.retry != nil:
					if libraryNoticePill(c.Key("retry"), iconRefresh, "重试", ink.accent, ink.onAccent, cw).Clicked() {
						d.retry()
					}
				case d.more != nil && !d.loading:
					if libraryNoticePill(c.Key("more"), iconPlus, "加载更多", ink.accent, ink.onAccent, cw).Clicked() {
						d.more()
					}
				case n == 0 && p.asked != "" && !d.loading:
					if libraryNoticePill(c.Key("clear"), iconX, "清除过滤", ink.hover.Over(ink.bg), ink.text, cw).Clicked() {
						p.query = ""
					}
				case n == 0 && d.action != nil && !d.loading:
					if libraryNoticePill(c.Key("action"), nil, d.actionLabel, ink.accent, ink.onAccent, cw).Clicked() {
						d.action()
					}
				}
			})
		})
	}
	if n == 0 || h < 370 {
		a.posterNoticeRegion(c, "library-status-region", w, h, leaf, draw)
		return
	}
	// On a populated wall keep the notice near the foot, still on a
	// real leaf and above the fixed expanded transport.
	bottom := max(float32(98), a.wallDockViewportSafeFoot(w))
	ui.Box(c.Key("library-status-foot")).Absolute().Left(leaf.X).Width(leaf.W).Bottom(bottom).AlignItems(ui.Center).Children(func() { draw(leaf.W) })
}
