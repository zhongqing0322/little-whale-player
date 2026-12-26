package app

import (
	"github.com/egoist/mygo/ui"
	"time"
)

// Folia tracks the full-width hover wrapper, including its deliberate
// padding to the window's bottom. Timers are cancellable on reversal.
const (
	dockHoverExpand     = 20 * time.Millisecond
	dockHoverCollapse   = 100 * time.Millisecond
	dockCompactExpand   = 70 * time.Millisecond
	dockCompactCollapse = 180 * time.Millisecond
	dockManualRevealFor = 4 * time.Second
)

type browseDockHoverState struct {
	pending, want, suppressed bool
	due, manualUntil          time.Time
	// A real focused control reached via keyboard may hold its deck; a
	// clicked mouse button's retained focus must not pin it forever.
	building, keyFocus bool
}

const (
	wallDockClosedHeight              = 48 // wide reference, shared with Now Playing
	wallDockExpandedHeight            = 72
	classicFallbackDockClosedHeight   = 41
	classicFallbackDockExpandedHeight = 82
	wallDockSafeGap                   = 8
)

// The book's footer has a stable safety line above the largest dock,
// just like Folia's seam safe area. It is independent of the seam's x,
// the player's hover/deck state and the current song. Only actual window
// sizing or a classic/poster presentation transition changes this line.
func (a *app) wallDockSafeFoot(w, classicBase float32) float32 {
	k, _ := a.browseModeMotion()
	if k <= 0 {
		return classicBase
	}
	return lerp(classicBase, a.wallDockViewportSafeFoot(w), k)
}

func (a *app) wallDockViewportSafeFoot(w float32) float32 {
	bottom := a.wallDockBottom(w)
	_, maxH := foliaPlaybackDockSize(w, a.browseShell.dockCompact, true)
	return bottom + maxH + wallDockSafeGap
}

// The expanded-width wrapper reaches downward through the otherwise dead
// margin. Approaching the small bar from below or either side will wake it.
// While it expands, accept the expanded top boundary so the pointer can
// travel up to the new controls without a spurious leave.
func (a *app) wallDockHot(c *ui.Context, w, bottom float32) bool {
	st := &a.browseShell
	x, y, in := c.Root().PointerPosition()
	_, h := c.Size()
	width, _ := foliaPlaybackDockSize(w, st.dockCompact, true)
	_, tall := foliaPlaybackDockSize(w, st.dockCompact, st.dockOpen)
	return in && x >= (w-width)/2 && x <= (w+width)/2 && y >= h-bottom-tall && y <= h
}

func (a *app) updateWallDockHover(c *ui.Context, w, bottom float32) {
	st := &a.browseShell
	h := &st.dockHover
	now := c.Now()
	over := a.wallDockHot(c, w, bottom)
	if h.suppressed && !over {
		h.suppressed = false
	}
	if a.more.queue.open || a.volumeOpen || (h.keyFocus && !h.suppressed) {
		st.dockOpen = true
		h.pending = false
		return
	}
	if st.scrub.held || st.scrub.active {
		// Do not resize the range under a pressed seek thumb, even if
		// the mouse strays outside the hover area. On release, the
		// scrubber commits its seek later in this very render. Recheck
		// after that commit even when the pointer no longer moves.
		h.pending = false
		if !st.scrub.held {
			c.After(time.Millisecond)
		}
		return
	}
	if remain := h.manualUntil.Sub(now); remain > 0 && !h.suppressed {
		st.dockOpen = true
		h.pending = false
		c.After(remain)
		return
	}
	if h.suppressed {
		over = false
	}
	if over == st.dockOpen {
		h.pending = false
		return
	}
	if !h.pending || h.want != over {
		delay := dockHoverCollapse
		if over {
			delay = dockHoverExpand
		}
		if st.dockCompact {
			delay = dockCompactCollapse
			if over {
				delay = dockCompactExpand
			}
		}
		h.due, h.want, h.pending = now.Add(delay), over, true
	}
	if remain := h.due.Sub(now); remain > 0 {
		c.After(remain)
		return
	}
	st.dockOpen = h.want
	h.pending = false
}

func (a *app) toggleWallDockManual(c *ui.Context, fixed bool) {
	st := &a.browseShell
	if !fixed {
		st.dockOpen = !st.dockOpen
		return
	}
	h := &st.dockHover
	st.dockOpen = !st.dockOpen
	h.pending = false
	h.manualUntil = time.Time{}
	if st.dockOpen {
		h.suppressed = false
		h.manualUntil = c.Now().Add(dockManualRevealFor)
	} else {
		// Clicking the arrow shut (keyboard/touch backup) does not
		// immediately reopen from the same stationary pointer.
		h.suppressed = true
		h.keyFocus = false
	}
}

// This is called only by the dock's own controls as they build.
// FocusVisible distinguishes a Tab/keyboard target from a pointer press.
func (a *app) noteDockKeyFocus(e ui.Element) {
	h := &a.browseShell.dockHover
	if h.building && e.FocusVisible() {
		h.keyFocus = true
	}
}

func (a *app) suspendWallDockHover() {
	h := &a.browseShell.dockHover
	h.pending, h.keyFocus, h.suppressed = false, false, false
	h.manualUntil = time.Time{}
}
