package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// Hold the native outgoing scene while its destination is loading. A ready
// poster-to-poster route then switches to per-seat, perspective face turns
// in a single wall canvas. Traditional/non-wall routes keep the lightweight
// native pane transition. Neither path runs a second live loader.
const (
	browseRouteWaitLimit = 1250 * time.Millisecond
	browseRouteHold      = 2500 * time.Millisecond
	browseRouteFull      = 300 * time.Millisecond
	browseRouteLite      = 145 * time.Millisecond
)

type routeMorphSlot struct {
	gen    uint64
	alpha  float32
	heldAt time.Time
}
type browseRouteVisualState struct {
	known, wall, animate     bool
	route, from              route
	active                   int
	slots                    [3]routeMorphSlot
	stack                    []int // back to front; one live, at most two immutable exit copies
	requested, started, held time.Time
	alpha                    float32
	inFlight, waiting, wave  bool
	elapsed                  time.Duration
	seamFrom                 float32
	flip                     *wallFlipState
	turn                     bool
	intent                   browseRouteIntent
}

func routeMorphEligible(r route) bool {
	if r.isSongSearch() {
		return false
	}
	switch r.page {
	case pageWhaleLibrary, pageWhalePlaylist, pageWhaleFavorites, pageWhaleRecent, pageLocal, pageRecent, pageDownloads, pageWhaleStats,
		pageHome, pageCharts, pagePlaylist, pageBiliFolder, pageBilibili, pageQQPlaylist, pageQQ, pageDaily, pageCloud, pageFM, pageArtist, pageAlbum, pagePodcasts, pagePodcast:
		return true
	}
	return false
}

// A first usable result, or a confirmed empty/error state, can be shown.
// The entire pagination never needs to finish. Only inspect existing
// metadata and loader state; never issue a second network request here.
func (a *app) browseRouteReady(r route) bool {
	switch r.page {
	case pageBiliFolder:
		l := &a.bili
		return !l.profile.LoggedIn || (l.openID == r.id && (len(l.tracks) > 0 || l.tracksLoaded || l.trackErr != "" || !l.tracksLoading))
	case pageBilibili:
		l := &a.bili
		return !l.profile.LoggedIn || len(l.folders) > 0 || l.loaded || l.err != ""
	case pageQQPlaylist:
		l := &a.qql
		return l.openID == r.id && (len(l.tracks) > 0 || l.tracksIn || l.trackErr != "" || l.playlistLoading.err != "" || !l.playlistLoading.loading || (l.openPrivate && qqName == ""))
	case pageQQ:
		l := &a.qql
		if isQQCollection(r) {
			v := l.collection
			return v != nil && v.at == r && (!v.loading || len(v.tracks) > 0)
		}
		return qqName == "" || len(l.made)+len(l.saved) > 0 || l.loaded || l.err != ""
	case pagePlaylist:
		p := a.playlists[r.id]
		if a.plErr[r.id] != "" {
			return true
		}
		if p != nil && len(p.Tracks) > 0 {
			return true
		}
		loading := a.loadingPl[r.id]
		if s := a.playlistLoads[r.id]; s != nil {
			loading = loading || s.loading
			if s.err != "" {
				return true
			}
		}
		return !loading
	case pageHome:
		if r.text == wallCollections {
			return a.profile == nil || len(a.mine)+len(a.saved) > 0 || !a.librarySync.busy
		}
		return len(a.featured)+len(a.charts) > 0 || !a.homeLoading || a.homeErr != ""
	case pageCharts:
		return len(a.charts) > 0 || !a.homeLoading || a.homeErr != ""
	}
	return true
}

func (v *browseRouteVisualState) releaseHeldPlanes() {
	for i := range v.slots {
		if i != v.active {
			v.slots[i].gen++
			v.slots[i].alpha = 0
			v.slots[i].heldAt = time.Time{}
		}
	}
	v.stack = append(v.stack[:0], v.active)
}

func (v *browseRouteVisualState) clearOld() {
	v.releaseHeldPlanes()
	v.inFlight, v.waiting, v.wave = false, false, false
	v.requested, v.started, v.held = time.Time{}, time.Time{}, time.Time{}
	v.alpha, v.elapsed = 1, 0
	v.flip, v.turn = nil, false
}

func (v *browseRouteVisualState) nextRoute(r route, now time.Time, poster bool) {
	v.from, v.route = v.route, r
	// A still-hidden pending page does not deserve another retained copy.
	// Replace it in place with the latest requested destination.
	if !v.inFlight || v.alpha > .035 {
		v.slots[v.active].alpha = v.alpha
		v.slots[v.active].heldAt = now
		next := -1
		for i := range v.slots {
			if !slices.Contains(v.stack, i) {
				next = i
				break
			}
		}
		if next < 0 {
			// Hard cap of two old pages. Drop only the least visible
			// retained plane if the listener hammers 4+ choices at once.
			// Its exposed contribution accounts for all planes above it.
			best, covered := float32(2), float32(1)
			for j := len(v.stack) - 1; j >= 0; j-- {
				i := v.stack[j]
				alpha := v.slots[i].alpha
				contrib := covered * alpha
				if i != v.active && contrib < best {
					best, next = contrib, i
				}
				covered *= 1 - alpha
			}
			v.stack = slices.DeleteFunc(v.stack, func(i int) bool { return i == next })
			v.slots[next].gen++
		}
		v.active = next
		v.stack = append(v.stack, next)
	}
	v.slots[v.active].alpha = 0
	v.slots[v.active].heldAt = time.Time{}
	v.held = now
	for _, i := range v.stack {
		if at := v.slots[i].heldAt; i != v.active && !at.IsZero() && at.Before(v.held) {
			v.held = at
		}
	}
	v.requested = now
	v.started = time.Time{}
	v.alpha, v.elapsed = 0, 0
	v.inFlight, v.waiting, v.wave = true, true, poster
}

func (a *app) browseRouteTransition(c *ui.Context, content func()) {
	v := &a.browseRouteVisual
	animate := a.motion != motionOff && !c.Preferences().ReduceMotion
	now := c.Now()
	mode := a.settings.BrowseWall
	poster := !a.wallUsesDetail()
	r := a.route
	if !v.known || v.wall != mode || v.animate != animate {
		v.clearOld()
		v.known, v.wall, v.animate, v.route = true, mode, animate, r
	} else if v.route != r {
		if animate && routeMorphEligible(v.route) && routeMorphEligible(r) && !a.batch.on {
			v.seamFrom = a.browseShell.seamX
			a.prepareBrowseRouteFlip(v.route, r, poster)
			v.nextRoute(r, now, poster)
			if v.flip != nil {
				v.wave = false
			}
		} else {
			a.releaseBrowseRouteFaces(v.route)
			v.route = r
			v.clearOld()
		}
	}
	// Mode transitions remain owned by the surrounding presentation clock.
	// No additional route wave is scheduled for a mere mode toggle.
	dur := browseRouteFull
	if a.motion == motionLite {
		dur = browseRouteLite
		v.wave = false
	}
	if v.turn && a.motion == motionFull {
		dur = 400 * time.Millisecond
	}
	if v.inFlight {
		if v.started.IsZero() {
			if a.browseRouteReady(r) || now.Sub(v.held) >= browseRouteWaitLimit {
				v.started = now
				v.waiting = false
			} else {
				v.waiting = true
				v.alpha = 0
				v.elapsed = 0
				c.After(min(100*time.Millisecond, max(time.Millisecond, browseRouteWaitLimit-now.Sub(v.held))))
			}
		}
		if !v.started.IsZero() {
			v.elapsed = now.Sub(v.started)
			if v.flip != nil {
				// The ready flip has its own retained actual visible faces;
				// another fully-covered live ghost is neither needed nor
				// helpful on the CPU render path. It was essential only
				// while the provider had no usable frame.
				if v.alpha == 0 {
					v.releaseHeldPlanes()
				}
				v.alpha = 1
				// The new opaque plane draws the retained visible old faces and
				// new faces in one bounded native flip pass. Keep the shared
				// clock alive for the seam, then until the last card settles.
				if (v.flip.complete() && v.elapsed >= 400*time.Millisecond) || v.elapsed >= 1250*time.Millisecond {
					v.flip.cancel()
					v.clearOld()
				} else {
					c.AnimationFrame()
				}
			} else {
				k := clamp01(float32(v.elapsed) / float32(dur))
				v.alpha = ui.EaseInOut(k)
				if k >= 1 {
					v.clearOld()
				} else {
					c.AnimationFrame()
				}
			}
		}
	}
	v.slots[v.active].alpha = v.alpha
	a.drawBrowseRoutePlanes(c, v, true, poster, animate, content)
}

// The inactive mode keeps these exact parent keys. Its already-displayed
// route ghosts can remain while the mode sheet opens/closes; nesting them
// inside another exit snapshot would lose the ghosts that were leaving.
func (a *app) drawBrowseRoutePlanes(c *ui.Context, v *browseRouteVisualState, live, poster, animate bool, content func()) {
	now := c.Now()
	host := ui.Box(c.Key("route-morph-host")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Clip()
	host.Children(func() {
		// Empty parents stay alive so MyGo can retain the old rendered
		// leaf under the next one. Renew an inactive parent's generation
		// after settlement to discard its exit copy immediately.
		order := make([]int, 0, len(v.slots))
		for i := range v.slots {
			if !slices.Contains(v.stack, i) {
				order = append(order, i)
			}
		}
		order = append(order, v.stack...)
		for _, i := range order {
			p := ui.Box(c.Key(struct {
				Slot int
				Gen  uint64
			}{i, v.slots[i].gen})).Absolute().Left(0).Right(0).Top(0).Bottom(0).Clip().PassThrough()
			if !live || i != v.active {
				continue
			}
			p.Children(func() {
				y := float32(0)
				if v.inFlight && !poster && a.motion == motionFull {
					y = 6 * (1 - v.alpha)
				}
				leaf := ui.Box(c.Key("live-route")).Absolute().Left(0).Right(0).Top(y).Bottom(-y).Clip().Opacity(v.alpha)
				// A painted flip has its own action lock but deliberately permits
				// camera gestures to finish the turn early. Only hidden/fading
				// fallback layers are inert here.
				if v.inFlight && v.alpha < .68 {
					leaf.Inert()
				}
				if animate {
					// Native ghost copies retain the element's own current
					// alpha; a tiny absolutely bounded exit drift holds
					// its pixels until the incoming frame covers it.
					anim := ui.Animation{Duration: browseRouteHold, Ease: ui.EaseOut}
					leaf.Transition(ui.ElementTransition{Animation: &anim, Colors: true, Exit: &ui.Motion{Opacity: .995}})
				}
				leaf.Children(content)
			})
		}
		if live && v.inFlight && v.waiting && now.Sub(v.requested) > 180*time.Millisecond {
			k := a.browsePaper()
			ui.Row(c.Key("route-loading")).Absolute().Bottom(100).Right(22).Padding(7, 12).Gap(7).AlignItems(ui.Center).Radius(14).Background(k.sheet).Border(1, k.rule).PassThrough().Children(func() {
				ui.Text(c, "正在读取歌单…").FontSize(11.5).TextColor(k.caption)
			})
		}
	})
}

// Compatibility landing for a route without a paired poster surface.
// Direct poster-to-poster routes use wallFlipState instead. Out-of-view
// items never acquire timers.
func (a *app) browseRouteTileEntrance(c *ui.Context, screenX, screenY float32) (alpha, lift float32) {
	v := &a.browseRouteVisual
	if !v.inFlight || !v.wave || v.waiting || v.started.IsZero() || a.motion != motionFull || c.Preferences().ReduceMotion {
		return 1, 0
	}
	w, h := c.Size()
	d := max(0, screenX)/max(1, w) + max(0, screenY)/max(1, h)
	// A playlist opens from the navigation fold; source switches radiate
	// diagonally from the viewport's corner instead.
	if browseSourceFor(v.from) == browseSourceFor(v.route) {
		d = abs32(screenX-a.browseShell.seamX)/max(1, w) + max(0, screenY)/max(1, h)*.7
	}
	delay := time.Duration(min(1, d*.65) * float32(85*time.Millisecond))
	k := clamp01(float32(v.elapsed-delay) / float32(210*time.Millisecond))
	land := ui.EaseOut(k)
	return land, -8 * (1 - land)
}
