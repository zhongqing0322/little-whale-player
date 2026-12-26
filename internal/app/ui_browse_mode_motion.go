package app

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

const browseMorphFull = 420 * time.Millisecond
const browseMorphLite = 225 * time.Millisecond

func (a *app) browseMorphDuration() time.Duration {
	if a.motion == motionLite {
		return browseMorphLite
	}
	return browseMorphFull
}

type browseVisualState struct {
	modeKnown, modeActive, modeWall, modeFinished    bool
	modeK, modeFrom, modeGoal                        float32
	modePrime, modeStarted                           time.Time
	modeLength                                       time.Duration
	modeSeamFrom, modeSeamTo, seamNow, wallGhostSeam float32
	gen                                              [2]uint64
	retainedRoutes                                   [2]*browseRouteVisualState
	clipRight, opacity                               float32
	chromeFromProgress, chromeFromInset              float32
	leafRect                                         ui.Rect
}

// The only presentation clock. Its normalized position survives reversing
// direction, with the same seam, reveal edge and playback capsule geometry.
func (a *app) browseModeMotion() (float32, bool) {
	v := &a.browseVisual
	if !v.modeKnown {
		return b2f(a.settings.BrowseWall), false
	}
	return v.modeK, v.modeActive
}

func browseModeEase(k float32) float32 {
	return .5 - .5*float32(math.Cos(float64(clamp01(k))*math.Pi))
}

func (a *app) advanceBrowseModeMotion(c *ui.Context) {
	v, st := &a.browseVisual, &a.browseShell
	wall := a.settings.BrowseWall
	goal := b2f(wall)
	now := c.Now()
	w, h := c.Size()
	g := browseNavGeometry(w, h)
	v.modeFinished = false
	animate := a.motion != motionOff && !c.Preferences().ReduceMotion
	if !v.modeKnown || !st.seamKnown || a.settings.ModeOnboardPending {
		v.modeKnown, v.modeWall, v.modeK = true, wall, goal
		v.opacity = 1
		v.modeGoal = goal
		v.modeActive = false
		return
	}
	if v.modeWall != wall {
		// If leaving the wall, retain its already-painted content and remember
		// where that image's genuine fold lies. Its outgoing plate can follow
		// the moving binding without opening a second live page.
		if !wall {
			v.wallGhostSeam = st.seamX
			v.chromeFromProgress, v.chromeFromInset = a.chrome.progress, a.chrome.inset
		}
		a.switchBrowseRoutePlate(v.modeWall, wall)
		v.modeWall = wall
		v.modeFrom, v.modeGoal = v.modeK, goal
		v.modeSeamFrom, v.modeSeamTo = st.seamX, 0
		if wall && !a.wallUsesDetail() {
			v.modeSeamTo = g.x
		}
		v.modePrime, v.modeStarted = now, time.Time{}
		v.modeLength = a.browseMorphDuration()
		// A reversal starts at the current visual progress, rather than
		// snapping through the endpoint of an interrupted transition.
		if dist := abs32(v.modeGoal - v.modeFrom); dist < .999 {
			v.modeLength = time.Duration(float64(v.modeLength) * max(.38, math.Sqrt(float64(dist))))
		}
		v.modeActive = animate
		v.seamNow = v.modeSeamFrom
		if !animate {
			v.modeFinished = true
			v.modeK, v.seamNow, v.opacity = goal, v.modeSeamTo, 1
			v.discardOtherMode()
			return
		}
	}
	if !v.modeActive {
		v.modeK, v.opacity = goal, 1
		return
	}
	if !animate {
		v.modeK, v.seamNow, v.opacity = goal, v.modeSeamTo, 1
		v.modeActive, v.modeFinished = false, true
		v.discardOtherMode()
		return
	}
	// The first target surface lays out while the outgoing one remains
	// intact. Start upon the next displayed-frame time, not before an
	// expensive cold wall has even constructed the visible posters.
	if v.modeStarted.IsZero() {
		if now.After(v.modePrime) && (a.browseRouteReady(a.route) || now.Sub(v.modePrime) >= 250*time.Millisecond) {
			// A normally paced first frame uses its first 16ms, while a slow
			// first build can't silently eat the rest of the transition.
			v.modeStarted = now.Add(-min(16*time.Millisecond, now.Sub(v.modePrime)))
		} else {
			v.opacity = 0
			c.AnimationFrame()
			return
		}
	}
	t := clamp01(float32(now.Sub(v.modeStarted)) / float32(max(time.Millisecond, v.modeLength)))
	ease := browseModeEase(t)
	v.modeK = lerp(v.modeFrom, v.modeGoal, ease)
	v.seamNow = lerp(v.modeSeamFrom, v.modeSeamTo, ease)
	v.opacity = ease
	if t >= 1 {
		v.modeK, v.seamNow, v.opacity = goal, v.modeSeamTo, 1
		v.modeActive, v.modeFinished = false, true
		v.discardOtherMode()
	} else {
		c.AnimationFrame()
	}
}
func (v *browseVisualState) discardOtherMode() {
	i := 1
	if v.modeWall {
		i = 0
	}
	v.gen[i]++
	v.retainedRoutes[i] = nil
}

func modePlateIndex(wall bool) int {
	if wall {
		return 1
	}
	return 0
}
func (a *app) switchBrowseRoutePlate(from, to bool) {
	v := &a.browseVisual
	old := a.browseRouteVisual
	old.stack = slices.Clone(old.stack)
	v.retainedRoutes[modePlateIndex(from)] = &old
	target := modePlateIndex(to)
	if prev := v.retainedRoutes[target]; prev != nil && prev.route == a.route {
		a.browseRouteVisual = *prev
		a.browseRouteVisual.stack = slices.Clone(prev.stack)
	} else {
		a.browseRouteVisual = browseRouteVisualState{}
	}
	v.retainedRoutes[target] = nil
}

// The classic sheet stays below one expanding wall plate. This single,
// spatial reveal replaces two overlapping, readable full-screen ghost
// interfaces. Old nodes are MyGo's immutable exit copies; only the current
// route/page is built. Its original render and hit positions survive
// rapid reversal because the order of the two plates never changes.
func (a *app) browseContentTransition(c *ui.Context, w, seamX, seamWidth float32, content func()) {
	v := &a.browseVisual
	wall := v.modeWall
	v.leafRect = ui.Rect{}
	a.sharedClassicBarDrawn = false
	animate := a.motion != motionOff && !c.Preferences().ReduceMotion
	seamRight := max(0, min(w, seamX+seamWidth))
	v.clipRight = lerp(seamRight, w, v.modeK)
	if !v.modeActive {
		v.clipRight = 0
		if wall {
			v.clipRight = w
		}
	}
	host := ui.Box(c.Key(struct{ ModeHost bool }{animate})).Absolute().Top(0).Bottom(0).Left(0).Right(0).Clip()
	host.Children(func() {
		for i := 0; i < 2; i++ {
			poster := i == 1
			planeW := w
			if poster {
				planeW = v.clipRight
			}
			plane := ui.Box(c.Key(struct {
				ModeSlot   int
				Generation uint64
			}{i, v.gen[i]})).Absolute().Top(0).Bottom(0).Left(0).Width(planeW).Clip().PassThrough()
			if !poster {
				plane.Opacity(1 - easeRange(v.modeK, .09, .89))
			}
			plane.Children(func() {
				// Layout the active and retained child in the full original window,
				// even as the visible plate is clipped. Only a departing wall's
				// immutable scene is translated, so its physical fold follows the
				// shared navigation while the classic sheet fills from the right.
				dx := float32(0)
				if poster && !wall && v.modeActive {
					dx = seamX - v.wallGhostSeam
				}
				carrier := ui.Box(c.Key("mode-carrier")).Absolute().Left(0).Top(0).Bottom(0).Width(w).Translate(dx, 0).PassThrough()
				carrier.Children(func() {
					leaf := ui.Box(c.Key("mode-leaf")).Absolute().Top(0).Bottom(0).Left(0).Right(0).Clip()
					if v.modeActive || poster != wall {
						leaf.Inert()
					}
					leaf.Children(func() {
						if poster == wall {
							a.browseRouteTransition(c.Key("route-transitions"), content)
						} else if retained := v.retainedRoutes[i]; retained != nil && v.modeActive {
							a.drawBrowseRoutePlanes(c.Key("route-transitions"), retained, false, poster, animate, nil)
						}
					})
				})
			})
		}
		// A soft, narrow edge makes the opening read as a continuous sheet
		// rather than a coarse cut, without duplicating text or blurring a
		// full window. Both content layers remain opaque on their own side.
		if v.modeActive && v.clipRight > seamRight+8 && v.clipRight < w-1 {
			shade := a.pal.text.Alpha(.09)
			ui.Box(c.Key("sheet-opening-edge")).Absolute().Top(0).Bottom(0).Left(max(0, v.clipRight-2)).Width(24).Gradient(shade, ui.Transparent, 90).PassThrough()
		}
	})
}
