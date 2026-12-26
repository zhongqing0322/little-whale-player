package app

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The Still playback page owns one set of overlays, independent of the
// classic/list or poster/gallery presentation from which it was opened.
// It uses the same Player, scrubber, queue and preferences as the rest of
// Whale. No playback state is copied into this UI-only state.
type npImmersiveChromeState struct {
	appearanceDrag                                     string
	initialized, dockKnown, compact                    bool
	dockOpen, hot, pending, want, suppressed, keyFocus bool
	due, manualUntil                                   time.Time
	panelOpen, appearanceOpen                          bool
	tab, appearanceTab, appearancePicker               int
	queueList                                          ui.ListState
	queueAt                                            int
	dockBox, panelBox, handleBox, appearanceBox        ui.Rect
	appearanceScroll, controlScroll                    ui.ScrollState
	appearanceDirty                                    bool
}

const (
	npImmersiveCover = iota
	npImmersiveControls
	npImmersiveQueue
	npImmersiveLyrics
)

type npImmersiveChromeLook struct {
	dark                                        bool
	ink, dim, faint, accent, track, rule, hover ui.Color
	closed, expanded, panel, opaque             ui.Color
}

func (a *app) npImmersiveLook() npImmersiveChromeLook {
	look := a.foliaAppearance()
	dark, ink := look.Dark, look.Ink
	// The reference distinguishes the soft pill glass from the clearer
	// side sheets. Neutral panel tones maintain contrast over any stage.
	p := npImmersiveChromeLook{
		dark: dark, ink: ink, dim: look.Secondary, faint: ink.Alpha(.48),
		accent: look.Accent, track: ink.Alpha(.18), rule: ink.Alpha(.075), hover: ink.Alpha(.06),
		closed: ui.RGBA(255, 255, 255, .40), expanded: ui.RGBA(255, 255, 255, .60),
		panel: ui.RGBA(244, 244, 245, .80), opaque: ui.Hex("#f4f4f5"),
	}
	if dark {
		p.closed = ui.RGBA(0, 0, 0, .20)
		p.expanded = ui.RGBA(0, 0, 0, .40)
		p.panel = ui.RGBA(28, 28, 31, .80)
		p.opaque = ui.Hex("#1c1c1f")
	}
	return p
}

// Compact widths use the same hysteresis and vertical anchors as the
// browsing capsule, but this state is not shared with the browsing page.
func (st *npImmersiveChromeState) bottom(w float32) float32 {
	if !st.dockKnown {
		st.compact = w < 960
	} else if w < 944 {
		st.compact = true
	} else if w >= 976 {
		st.compact = false
	}
	st.dockKnown = true
	if st.compact {
		return 16
	}
	return 32
}

func (a *app) commitFoliaAppearance() {
	st := &a.more.npImmersive
	if st.appearanceDirty {
		a.settings.save()
		st.appearanceDirty = false
		st.appearanceDrag = ""
	}
}

func (a *app) resetNpImmersiveChrome() {
	a.commitFoliaAppearance()
	if !a.nowPlaying {
		a.more.npRequestedPanel = 0
	}
	st := &a.more.npImmersive
	if !st.initialized {
		st.tab = npImmersiveControls
		st.initialized = true
	}
	// Retain the last chosen panel tab but never a transient panel/focus.
	st.panelOpen, st.dockOpen, st.hot, st.pending, st.suppressed, st.keyFocus = false, false, false, false, false, false
	st.due, st.manualUntil = time.Time{}, time.Time{}
	st.appearanceOpen, st.appearancePicker = false, 0
	st.controlScroll = ui.ScrollState{}
	st.queueAt = -1
	st.dockBox, st.panelBox, st.handleBox = ui.Rect{}, ui.Rect{}, ui.Rect{}
	a.queueAdding = false
}

func (a *app) closeNpImmersivePanel() bool {
	st := &a.more.npImmersive
	if st.appearanceOpen {
		st.appearanceOpen, st.appearancePicker = false, 0
		a.commitFoliaAppearance()
		a.redraw()
		return true
	}
	if !st.panelOpen {
		return false
	}
	st.panelOpen = false
	st.queueAt = -1
	a.queueAdding = false
	a.redraw()
	return true
}

// Escape unwinds the optional right sheet before leaving playback.
func (a *app) backOrCloseNpImmersivePanel() bool {
	if a.more.npImmersive.appearanceOpen {
		a.openNpImmersivePanel(npImmersiveControls)
		return true
	}
	return a.closeNpImmersivePanel()
}

func (a *app) npImmersivePanelBusy() bool {
	st := &a.more.npImmersive
	return st.panelOpen || st.appearanceOpen || st.hot || st.keyFocus
}

func (a *app) openNpImmersivePanel(tab int) {
	a.commitFoliaAppearance()
	st := &a.more.npImmersive
	if !st.initialized {
		st.initialized = true
		st.queueAt = -1
	}
	if tab != st.tab {
		st.queueAt = -1
		a.queueAdding = false
	}
	st.tab = tab
	st.appearanceOpen, st.appearancePicker = false, 0
	st.panelOpen = true
	// Comments remains an available native drawer, but two right-hand
	// sheets must never overlap or fight over input.
	a.npComments = false
	a.more.queue.open = false
	a.volumeOpen = false
	a.redraw()
}

// Folia's desktop pill is 60% of the expanded layout and its compact
// form uses a single width. This is playback-only; the browse wall
// retains the separately approved gallery dock geometry.
func foliaPlaybackDockSize(w float32, compact, expanded bool) (dw, dh float32) {
	if compact {
		dw, dh = min(520, max(1, w-24)), 56
		if expanded {
			dh = 98
		}
		return
	}
	dw = min(480, max(1, w-32))
	dh = 48
	if expanded {
		dh = 72
	} else {
		dw *= .60
	}
	return
}

func (a *app) npImmersiveDockHover(c *ui.Context, w, h, bottom float32) {
	st := &a.more.npImmersive
	x, y, in := c.Root().PointerPosition()
	width, _ := foliaPlaybackDockSize(w, st.compact, true)
	_, tall := foliaPlaybackDockSize(w, st.compact, st.dockOpen)
	prevHot := st.hot
	over := in && x >= (w-width)/2 && x <= (w+width)/2 && y >= h-bottom-tall && y <= h
	st.hot = over
	if st.suppressed && over && !prevHot {
		st.suppressed = false
	}
	now := c.Now()

	// A retained seek element never changes its hit area mid-drag.
	if a.npScrub.held || a.npScrub.active {
		st.pending = false
		if !a.npScrub.held {
			c.After(time.Millisecond)
		}
		return
	}
	if st.keyFocus && !st.suppressed {
		st.dockOpen, st.pending = true, false
		return
	}
	if remain := st.manualUntil.Sub(now); remain > 0 && !st.suppressed {
		st.dockOpen, st.pending = true, false
		c.After(remain)
		return
	}
	// Like the reference playback page, pauses surface all transport
	// controls automatically; while playing use proximity alone.
	if !a.pl.Playing() && !st.suppressed {
		st.dockOpen, st.pending = true, false
		return
	}
	if st.suppressed {
		over = false
	}
	if over == st.dockOpen {
		st.pending = false
		return
	}
	if !st.pending || st.want != over {
		delay := dockHoverCollapse
		if over {
			delay = dockHoverExpand
		}
		if st.compact {
			delay = dockCompactCollapse
			if over {
				delay = dockCompactExpand
			}
		}
		st.pending, st.want, st.due = true, over, now.Add(delay)
	}
	if left := st.due.Sub(now); left > 0 {
		c.After(left)
		return
	}
	st.dockOpen, st.pending = st.want, false
}

func (st *npImmersiveChromeState) focus(e ui.Element) {
	if e.FocusVisible() {
		st.keyFocus = true
	}
}

func (a *app) toggleNpImmersiveDock(c *ui.Context) {
	st := &a.more.npImmersive
	st.dockOpen = !st.dockOpen
	st.pending = false
	st.manualUntil = time.Time{}
	if st.dockOpen {
		st.suppressed = false
		st.manualUntil = c.Now().Add(dockManualRevealFor)
	} else {
		st.suppressed = true
		st.keyFocus = false
	}
}

func (a *app) npImmersiveSurface(e ui.Element, p npImmersiveChromeLook, tint ui.Color, radius float32, panel bool) {
	if a.settings.PowerSaver || a.settings.opaque {
		e.Background(p.opaque)
	} else {
		blur := float32(17)
		if panel {
			blur = 34
		}
		e.Material(glass.Blur{Radius: blur})
		if panel {
			// Draw the neutral tint *behind* the panel contents. A
			// positioned child would otherwise wash over the text/controls.
			e.Draw(func(draw *ui.Painter, r ui.Rect) { draw.Fill(r, tint, radius) })
		} else {
			e.Background(tint)
		}
	}
	e.Radius(radius).Border(.75, p.rule)
	if panel {
		alpha := float32(.24)
		if p.dark {
			alpha = .48
		}
		e.Shadow(0, 22, 55, -6, ui.RGBA(0, 0, 0, alpha))
	} else {
		e.Shadow(0, 9, 24, -3, ui.RGBA(0, 0, 0, .19))
	}
}

func (a *app) npImmersiveArt(c *ui.Context, tr *netease.Track, art *artwork, p npImmersiveChromeLook, size, radius float32, contextMenu bool) ui.Element {
	b := ui.Box(c).Size(size, size).Radius(radius).Center().Shrink(0).Label("专辑封面")
	if contextMenu {
		a.coverContext(b, tr)
	}
	bmp := bitmap(art)
	in := artIn(b, bmp)
	if in < 1 {
		b.Background(p.hover)
	}
	b.Children(func() {
		if in < 1 {
			ui.Icon(c, iconNote).Size(size*.3, size*.3).TextColor(p.faint).Opacity(1 - in)
		}
		artImage(c, bmp, radius, in)
	})
	return b
}

func (a *app) npImmersiveChrome(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h, calm float32) {
	if tr == nil {
		return
	}
	st := &a.more.npImmersive
	if !st.initialized {
		a.resetNpImmersiveChrome()
	}
	if a.nowPlaying && a.more.npRequestedPanel > 0 {
		tab := a.more.npRequestedPanel - 1
		a.more.npRequestedPanel = 0
		a.openNpImmersivePanel(tab)
	}
	if a.npCommentsOut() && (st.panelOpen || st.appearanceOpen) {
		a.closeNpImmersivePanel()
	}
	p := a.npImmersiveLook()
	bottom := st.bottom(w)
	a.tickTimes(c)
	a.npImmersiveDockHover(c, w, h, bottom)
	a.drawNpImmersiveDock(c.Key("still-dock"), tr, art, p, w, h, bottom)
	geo := npImmersiveGeometry(w, h, bottom, st.compact)
	a.drawNpImmersivePanel(c.Key("still-panel"), tr, art, p, geo)
	a.drawNpImmersiveHandle(c.Key("still-panel-toggle"), p, geo, calm)
}

// Positioning of the outer pill is stable and independent of its contents.
// Only the deck reveal and width animate; the bottom progress row never
// leaves the physical viewport-center anchor that the user approved.
func (a *app) drawNpImmersiveDock(c *ui.Context, tr *netease.Track, art *artwork, p npImmersiveChromeLook, w, h, bottom float32) {
	st, pl := &a.more.npImmersive, a.pl
	pill := ui.Box(c.Key("pill"))
	open := b2f(st.dockOpen)
	tw, th := foliaPlaybackDockSize(w, st.compact, st.dockOpen)
	k, dw, dh := open, tw, th
	if a.motion != motionOff && !c.Preferences().ReduceMotion && !a.settings.PowerSaver {
		move := ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut}
		if a.motion == motionLite {
			move.Duration = 130 * time.Millisecond
		}
		k, dw, dh = pill.AnimateTo("open", open, move), pill.AnimateTo("width", tw, move), pill.AnimateTo("height", th, move)
	} else {
		k, dw, dh = pill.Jump("open", open), pill.Jump("width", tw), pill.Jump("height", th)
	}
	dw = min(dw, max(1, w-24))
	pill.Absolute().Left((w-dw)/2).Bottom(bottom).Size(dw, dh).Label("播放控制").TextColor(p.ink).Clip()
	radius := dh / 2
	if st.compact {
		radius = 24
	}
	a.paintTransportSurface(pill, p.dark, a.foliaAppearance().BG, radius, k, true)
	st.dockBox = pill.LayoutBounds()
	prevFocus := st.keyFocus
	st.keyFocus = false
	a.drawFoliaTransportContents(c, pill, tr, p, k, dw, dh, foliaTransportContents{
		compact: st.compact, scrub: &a.npScrub, spot: &a.npSpot, focus: st.focus,
		playInk: a.foliaAppearance().BG, titleLabel: "查看当前歌曲封面",
		open:   func() { a.openNpImmersivePanel(npImmersiveCover) },
		toggle: func() { a.toggleNpImmersiveDock(c) },
		cover:  func(c *ui.Context) ui.Element { return a.npImmersiveArt(c, tr, art, p, 40, 20, false) },
		desktopSlots: func(c *ui.Context) {
			mode := iconButton(c.Key("mode"), modeIcon(pl.Mode()), 18, p.dim, "播放顺序："+pl.Mode().Name()).Size(32, 32).FocusRing(true)
			st.focus(mode)
			if mode.Clicked() {
				a.say("mode", pl.CycleMode().Name())
			}
			lyrics := iconButton(c.Key("lyrics-timeline"), iconLyrics, 18, p.dim, "歌词时间轴").Size(32, 32).FocusRing(true)
			st.focus(lyrics)
			if lyrics.Clicked() {
				a.openNpImmersivePanel(npImmersiveLyrics)
			}
		},
		compactSlots: func(c *ui.Context) {
			for _, act := range []struct {
				key, label string
				glyph      *ui.SVG
				do         func()
			}{
				{"prev", "上一首", iconPrev, func() { pl.Prev() }},
				{"mode", "播放顺序：" + pl.Mode().Name(), modeIcon(pl.Mode()), func() { a.say("mode", pl.CycleMode().Name()) }},
				{"volume", "音量与播放控制", volumeIcon(a.volume), func() { a.openNpImmersivePanel(npImmersiveControls) }},
				{"queue", "打开播放队列", iconQueue, func() { a.openNpImmersivePanel(npImmersiveQueue) }},
				{"next", "下一首", iconNext, func() { pl.Next() }},
			} {
				b := iconButton(c.Key(act.key), act.glyph, 14, p.dim, act.label).Size(26, 22).FocusRing(true)
				st.focus(b)
				if b.Clicked() {
					act.do()
				}
			}
		},
	})
	if prevFocus && !st.keyFocus {
		c.After(time.Millisecond)
	}

}

type npImmersiveOverlayGeometry struct {
	handle                                ui.Rect
	panelW, panelBottom, panelMaxH, right float32
	h                                     float32
}

func npImmersiveGeometry(w, h, bottom float32, compact bool) npImmersiveOverlayGeometry {
	margin, handleSize := float32(32), float32(48)
	if compact || w < 760 {
		margin, handleSize = 12, 44
	}
	width := min(float32(360), max(1, w-2*margin))
	expWidth, expH := foliaPlaybackDockSize(w, compact, true)
	maxRight := (w + expWidth) / 2
	handleBottom := bottom
	handleX := w - margin - handleSize
	if handleX < maxRight+8 {
		handleBottom = bottom + expH + wallDockSafeGap
	}
	panelBottom := handleBottom + handleSize + 12
	// Reserve the largest capsule, not the current hover size. Narrowing
	// the window may make their horizontal spans overlap: the sheet then
	// stands above the maximum deck even when it is collapsed.
	if w-margin-width < maxRight+8 {
		panelBottom = max(panelBottom, bottom+expH+wallDockSafeGap)
	}
	return npImmersiveOverlayGeometry{
		handle: ui.Rect{X: handleX, Y: h - handleBottom - handleSize, W: handleSize, H: handleSize},
		panelW: width, panelBottom: panelBottom, panelMaxH: max(1, h-panelBottom-56), right: margin, h: h,
	}
}

// A compact sliders glyph denotes the playback companion, rather than
// the app-wide settings gear or the queue alone.
var npImmersivePanelIcon = strokeIcon(`<path d="M4 7h16M4 17h16"/><circle cx="9" cy="7" r="2"/><circle cx="15" cy="17" r="2"/>`)

func (a *app) drawNpImmersiveHandle(c *ui.Context, p npImmersiveChromeLook, geo npImmersiveOverlayGeometry, calm float32) {
	st := &a.more.npImmersive
	r := geo.handle
	st.handleBox = r
	icon, label := npImmersivePanelIcon, "展开播放面板"
	if st.panelOpen || st.appearanceOpen {
		icon, label = iconX, "收起播放面板"
	}
	button := ui.ButtonBase(c.Key("handle")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).
		Center().Label(label).Tooltip(label).FocusRing(true).TextColor(p.ink)
	tint := p.expanded
	if button.Hovered() {
		tint = tint.Mix(p.opaque, .65)
	}
	if st.panelOpen || st.appearanceOpen {
		tint = p.panel
	}
	a.npImmersiveSurface(button, p, tint, r.W/2, false)
	if !st.panelOpen && !st.appearanceOpen && !button.Hovered() && !button.FocusVisible() {
		button.Opacity(lerp(1, .84, clamp01(calm)))
	}
	button.Children(func() { ui.Icon(c, icon).Size(20, 20).TextColor(p.ink) })
	if button.Clicked() {
		if st.panelOpen || st.appearanceOpen {
			a.closeNpImmersivePanel()
		} else {
			a.openNpImmersivePanel(st.tab)
		}
	}
}
