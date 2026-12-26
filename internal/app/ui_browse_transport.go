package app

import "github.com/egoist/mygo/ui"

// The content transition retains an inert outgoing leaf. Its player must
// not be retained there: this independent sibling owns the only backing
// surface across the entire traditional <-> poster mode morph.
type browseTransportState struct {
	passive, active       bool
	k                     float32
	rect                  ui.Rect
	radius                float32
	classicCore, wallCore browseCoreMemory
}

type browseTransportEnd struct {
	rect                    ui.Rect
	radius                  float32
	full                    bool // native classic full transport
	wall, compact, expanded bool
}

// Folia's viewport anchor and responsive hysteresis. The bar's width and
// controls remain Whale's rather than adopting another framework's UI.
func (a *app) wallDockBottom(w float32) float32 {
	st := &a.browseShell
	if !st.dockLayoutKnown {
		st.dockCompact = w < 960
	} else if w < 944 {
		st.dockCompact = true
	} else if w >= 976 {
		st.dockCompact = false
	}
	st.dockLayoutKnown = true
	if st.dockCompact {
		return 16
	}
	return 32
}

func (a *app) browseDockEndpoint(w, h, seamLeft, seamRight float32, wall bool) browseTransportEnd {
	if wall {
		bottom := a.wallDockBottom(w)
		compact, expanded := a.browseShell.dockCompact, a.browseShell.dockOpen
		dw, dh := foliaPlaybackDockSize(w, compact, expanded)
		radius := dh / 2
		if compact {
			radius = 24
		}
		return browseTransportEnd{rect: ui.Rect{X: (w - dw) / 2, Y: h - bottom - dh, W: dw, H: dh}, radius: radius, wall: true, compact: compact, expanded: expanded}
	}
	// The traditional narrow fallback has not been redesigned.
	lo, hi := seamRight+10, w-10
	if seamLeft > w-seamRight {
		lo, hi = 10, seamLeft-10
	}
	dw, dh := float32(312), float32(classicFallbackDockClosedHeight)
	if a.browseShell.dockOpen {
		dw, dh = 397, classicFallbackDockExpandedHeight
	}
	dw = min(dw, max(1, hi-lo))
	x := max(lo, min((w-dw)/2, hi-dw))
	return browseTransportEnd{rect: ui.Rect{X: x, Y: h - 18 - dh, W: dw, H: dh}, radius: 21}
}

func (a *app) classicTransportEndpoint(w, h, seamWidth float32) browseTransportEnd {
	// Traditional mode mounts its book at the left, and the actual
	// classic player along the remaining leaf. Respect docked preference
	// and the existing narrow-window full-player threshold.
	room := max(1, w-seamWidth)
	if room < 620 || (a.inTogether() && room < 700) {
		return a.browseDockEndpoint(w, h, 0, seamWidth, false)
	}
	if a.settings.barFloats() {
		return browseTransportEnd{rect: ui.Rect{X: seamWidth + glassBarSide, Y: h - playerBarHeight, W: max(1, room-2*glassBarSide), H: playerBarHeight - glassBarFoot}, radius: playerBarRadius, full: true}
	}
	return browseTransportEnd{rect: ui.Rect{X: seamWidth, Y: h - playerBarHeight, W: room, H: playerBarHeight}, full: true}
}

func (a *app) drawSharedBrowseTransport(c *ui.Context, w, h, seamX, seamW, seamNominal float32) {
	st := &a.browseShell.transport
	k, active := a.browseModeMotion()
	wallMode := k >= .5
	if active {
		wallMode = a.browseVisual.modeWall
	}
	st.k, st.active = k, active
	if !active || a.motion == motionOff || c.Preferences().ReduceMotion {
		st.active = false
		if wallMode {
			if a.batch.on {
				return
			}
			a.browseDockMode(c.Key("wall-fixed-dock"), w, 0, 0, true)
			st.rect = a.barBox
			st.radius = a.browseDockEndpoint(w, h, 0, 0, true).radius
			a.rememberBrowseCore(true)
			return
		}
		a.suspendWallDockHover()
		left, right := sharedLeafBounds(w, seamX, seamW)
		room := max(1, w-left-right)
		if room >= 620 && (!a.inTogether() || room >= 700) {
			host := ui.Box(c.Key("classic-transport-host")).Absolute().Top(0).Bottom(0).Left(left).Right(right).PassThrough()
			host.Children(func() {
				old := a.wallDetailRoom
				a.wallDetailRoom = room
				a.playerBar(c.Key("classic-player"), 1)
				a.wallDetailRoom = old
			})
			a.sharedClassicBarDrawn = true
			st.rect = a.barBox
			st.radius = 0
			if a.settings.barFloats() {
				st.radius = playerBarRadius
			}
			a.rememberBrowseCore(false)
			return
		}
		if !a.batch.on {
			a.browseDockMode(c.Key("classic-fallback"), w, max(0, min(w, seamX)), max(0, min(w, seamX+seamW)), false)
			st.rect, st.radius = a.barBox, 21
			a.rememberBrowseCore(false)
		}
		return
	}
	if a.batch.on && wallMode {
		return
	}
	// Both destination boxes are evaluated in the viewport, not against
	// the moving book. The shared continuous mode k can reverse from any
	// frame: geometry, corner radius and material all retrace that path.
	classic := a.classicTransportEndpoint(w, h, max(0, min(w, seamNominal)))
	wall := a.browseDockEndpoint(w, h, 0, 0, true)
	rect := lerpRect(classic.rect, wall.rect, k)
	radius := lerp(classic.radius, wall.radius, k)
	st.rect, st.radius = rect, radius
	a.sharedClassicBarDrawn = !wallMode && classic.full
	if rect.W < 1 || rect.H < 1 {
		return
	}
	shape := ui.Box(c.Key("transport-morph-surface")).Absolute().Left(rect.X).Top(rect.Y).Size(rect.W, rect.H).Radius(radius).Clip().Inert()
	// The stable endpoints and their single moving shell have the same
	// physical material. Only geometry, radius and the deck-reveal
	// strength interpolate; no tint switches or duplicate blur passes.
	originalReveal := b2f(a.browseShell.dockOpen)
	if classic.full {
		originalReveal = 1
	}
	revealStrength := lerp(originalReveal, b2f(wall.expanded), k)
	a.paintTransportSurface(shape, a.pal.dark, a.pal.bg, radius, revealStrength, radius > 0)
	// Paint a single shell; the two endpoint content compositions are
	// surface-free and inert. A clipped/widening body never adds another
	// pill or runs a separate queue/volume overlay.
	a.tickTimes(c)
	st.passive = true
	oldSpot := a.barSpot
	shape.Children(func() {
		// Play/pause, the seek line and times are one moving group, not
		// part of the two fading sets of peripheral controls.
		defer a.drawBrowseMorphCore(c, rect, classic, wall, k)
		reveal := b2f(a.browseShell.dockOpen)
		classicAlpha := 1 - smoothstep(.24, .60, k)
		wallAlpha := smoothstep(.45, .76, k)
		if !classic.full && classicAlpha > .002 {
			// Old narrow classic body retires with its original
			// composition; only the wall endpoint uses new content.
			inner := ui.Column(c.Key("traditional-fallback-body")).Absolute().Left((rect.W-classic.rect.W)*.5+1).Top((rect.H-classic.rect.H)*.5+1).
				Size(classic.rect.W-2, classic.rect.H-2).Opacity(classicAlpha).Clip().Inert()
			a.browseDockContents(c, inner, classic.rect.W, reveal)
		}
		if classic.full && classicAlpha > .002 {
			// Use the exact classic content at the wide endpoint, then
			// gently contract its internal span before fading the tools.
			bw := max(rect.W, min(classic.rect.W, 520))
			bh := classic.rect.H
			inner := ui.Box(c.Key("traditional-body")).Absolute().Left((rect.W-bw)*.5).Top((rect.H-bh)*.5).Size(bw, bh).Opacity(classicAlpha).Clip().Inert()
			inner.Children(func() {
				old := a.wallDetailRoom
				a.wallDetailRoom = bw
				if a.settings.barFloats() {
					a.wallDetailRoom += 2 * glassBarSide
				}
				a.playerBarRender(c.Key("live-traditional"), 1, true)
				a.wallDetailRoom = old
			})
		}
		if wallAlpha > .002 {
			// The compact contents enter within the very same shell.
			// They are positioned at the center and foot of the moving
			// box, so the static handoff has precisely the same layout.
			bw, bh := wall.rect.W, wall.rect.H
			inner := ui.Box(c.Key("poster-body")).Absolute().Left((rect.W-bw)*.5).Top(rect.H-bh).Size(bw, bh).Opacity(wallAlpha).Inert()
			a.wallFoliaContents(c, inner, a.wallFoliaDockLook(), reveal, bw, bh, wall.compact, true)
		}
	})
	st.passive = false
	a.barSpot = oldSpot
	a.barBox = rect
	// The next stable view binds the real controls and popovers to their
	// final geometry. No duplicate playing action is possible mid-flight.
}

type browseCoreMemory struct{ frame, play, scrub ui.Rect }

func (a *app) rememberBrowseCore(wall bool) {
	if a.pl.Current() == nil {
		return
	}
	r, spot := a.barBox, a.barSpot
	fits := func(b ui.Rect) bool {
		return b.W > 0 && b.H > 0 && b.X >= r.X-8 && b.Y >= r.Y-8 && b.X+b.W <= r.X+r.W+8 && b.Y+b.H <= r.Y+r.H+8
	}
	if r.W <= 0 || !fits(spot.scrub) || (!wall && !fits(spot.play)) {
		return
	}
	play := spot.play
	if wall && !fits(play) {
		// Folded desktop capsule intentionally has no play button.
		// Keep its zero-sized geometric destination for morphing.
		play = ui.Rect{X: r.X + 24, Y: r.Y + r.H/2}
	}
	m := browseCoreMemory{frame: r, play: play, scrub: spot.scrub}
	if wall {
		a.browseShell.transport.wallCore = m
	} else {
		a.browseShell.transport.classicCore = m
	}
}

func browseCoreRects(e browseTransportEnd, m browseCoreMemory) (play, scrub ui.Rect) {
	r := e.rect
	// Retained true endpoint bounds give pixel-continuous reversals.
	// If the window changed materially, use the normalized native layout
	// rather than a stale screen-space absolute coordinate.
	if m.frame.W > 0 && m.frame.H > 0 && abs32(r.W-m.frame.W) < 2 && abs32(r.H-m.frame.H) < 2 {
		play, scrub = m.play, m.scrub
		play.X += r.X - m.frame.X
		play.Y += r.Y - m.frame.Y
		scrub.X += r.X - m.frame.X
		scrub.Y += r.Y - m.frame.Y
		return
	}
	if e.wall {
		k := b2f(e.expanded)
		left, right, sy, px, py, size := foliaDockInner(r.W, r.H, k, e.compact)
		if e.expanded || e.compact {
			play = ui.Rect{X: r.X + px, Y: r.Y + py, W: size, H: size}
		} else {
			play = ui.Rect{X: r.X + 24, Y: r.Y + r.H/2}
		}
		stampWidth := float32(25)
		if r.W < 175 {
			stampWidth = 0
		}
		scrub = ui.Rect{X: r.X + left + stampWidth + 7, Y: r.Y + sy, W: max(1, r.W-left-right-2*(stampWidth+7)), H: 26}
	} else if e.full {
		play = ui.Rect{X: r.X + r.W/2 - 21, Y: r.Y + r.H*.37 - 21, W: 42, H: 42}
		scrub = ui.Rect{X: r.X + r.W*.32, Y: r.Y + r.H - 22, W: r.W * .36, H: 26}
	} else {
		// The capsule's native bottom row is 29 DIPs, after its
		// 1-DIP border and 5-DIP padding. Play sits at its leading edge.
		play = ui.Rect{X: r.X + 15, Y: r.Y + r.H - 32.5, W: 24, H: 24}
		scrub = ui.Rect{X: r.X + 78, Y: r.Y + r.H - 30, W: max(1, r.W-156), H: 20}
	}
	return
}

func (a *app) drawBrowseMorphCore(c *ui.Context, frame ui.Rect, classic, wall browseTransportEnd, k float32) {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	st := &a.browseShell.transport
	p0, s0 := browseCoreRects(classic, st.classicCore)
	p1, s1 := browseCoreRects(wall, st.wallCore)
	play, scrub := lerpRect(p0, p1, k), lerpRect(s0, s1, k)
	play.X -= frame.X
	play.Y -= frame.Y
	scrub.X -= frame.X
	scrub.Y -= frame.Y
	p, paper := a.pal, a.browsePaper()
	wallLook := a.wallFoliaDockLook()
	ink := p.text.Mix(wallLook.ink, k)
	glyph := iconPlay
	if a.pl.Playing() {
		glyph = iconPause
	}
	size := float32(12)
	if classic.full {
		size = lerp(26.25, 20, k)
	}
	// The classic play icon starts in a separate row above the seek
	// line. As it moves to the wall's leading edge, the play glyph must
	// stay above the line until it has passed the leading time stamp.
	// A mild continuous arc keeps the two live readouts from colliding.
	y := scrub.Y + scrub.H/2
	labelSize := lerp(10.5, 10, k)
	gap := lerp(10, 8, k)
	timeWidth := float32(24)
	if classic.full {
		timeWidth = lerp(34, 24, k)
	}
	leadingStamp := scrub.X - gap - timeWidth
	overlap := play.X + play.W/2 + size/2 + 3 - leadingStamp
	clearance := y - (play.Y + play.H/2)
	lift := smoothstep(0, 8, overlap) * max(0, size/2+9-clearance)
	play.Y -= lift
	playAlpha := float32(1)
	if !wall.expanded && !wall.compact {
		playAlpha = 1 - smoothstep(.52, .97, k)
	}
	if play.W > 1 && play.H > 1 && playAlpha > .005 {
		b := ui.Box(c.Key("morph-play")).Absolute().Left(play.X).Top(play.Y).Size(play.W, play.H).
			Center().PassThrough().Opacity(playAlpha)
		bgK := smoothstep(.45, .92, k)
		if wall.expanded || wall.compact {
			b.Radius(play.H / 2).Background(ink.Alpha(bgK))
		}
		glyphInk := ink.Mix(wallLook.opaque, bgK)
		b.Children(func() { ui.Icon(c, glyph).Size(min(size, play.W*.5), min(size, play.H*.5)).TextColor(glyphInk) })
	}
	ui.Box(c.Key("morph-seek-track")).Absolute().Left(scrub.X).Top(y-2).Size(max(1, scrub.W), 4).Radius(2).Background(p.press.Mix(wallLook.track, k)).PassThrough().Children(func() {
		progress := float32(0)
		if d := a.pl.Duration(); d > 0 {
			progress = clamp01(float32(a.pl.Position()) / float32(d))
		}
		if progress > 0 {
			ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Width(scrub.W * progress).Radius(2).Background(p.text.Alpha(.75).Mix(wallLook.ink, k))
		}
	})
	ui.Text(c.Key("morph-time-left"), clock(a.pl.Position())).Absolute().Left(scrub.X-gap-timeWidth).Top(y-9).Size(timeWidth, 18).TextAlign(ui.End).FontSize(labelSize).FontFeatures("tnum").TextColor(p.muted.Mix(paper.graphite, k)).SingleLine().PassThrough()
	ui.Text(c.Key("morph-time-right"), clock(a.pl.Duration())).Absolute().Left(scrub.X+scrub.W+gap).Top(y-9).Size(timeWidth, 18).FontSize(labelSize).FontFeatures("tnum").TextColor(p.muted.Mix(paper.graphite, k)).SingleLine().PassThrough()
}
