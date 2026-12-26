package app

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// Only the main Windows window opts out of the system's title buttons. Its
// resizable frame, system menu, Snap Layouts, and close-to-tray policy remain
// native. Other platforms keep their traffic lights/window-manager buttons.
type windowChromeState struct {
	own, locked, maximized, wallFull                 bool
	shown, keyboard, suppressHover, hover, pointerIn bool
	pointerX, pointerY                               float32
	progress, inset                                  float32
}

const (
	captionCell             = 44
	wallCaptionHeight       = 32
	wallCaptionBlur         = 10
	wallCaptionReveal       = 56
	wallCaptionEdge         = 8
	wallCaptionGap          = 4
	wallCaptionControlsKeep = 96
)

var (
	chromeMinus    = strokeIcon(`<path d="M4 12h16"/>`)
	chromeSquare   = strokeIcon(`<rect x="5" y="5" width="14" height="14" rx="1.8"/>`)
	chromeCopy     = strokeIcon(`<path d="M9 5V3.8h11v11h-1.5"/><rect x="4" y="8" width="12" height="12" rx="1.5"/>`)
	chromeExpand   = strokeIcon(`<path d="M8 4H4v4m12-4h4v4M4 16v4h4m12-4v4h-4"/>`)
	chromeContract = strokeIcon(`<path d="M4 8h4V4m12 4h-4V4M4 16h4v4m12-4h-4v4"/>`)
)

// The strip animates over the full-bleed covers. The book has its own
// fixed, shallow safe line just below the strip, regardless of hover.
// Only a presentation change interpolates it to the original classic
// sidebar padding; moving the pointer cannot reflow any book controls.
func (a *app) wallChromeSafeTop(c *ui.Context) float32 {
	k, _ := a.browseModeMotion()
	if a.chrome.own {
		return lerp(wallCaptionEdge, wallCaptionHeight+wallCaptionGap, k)
	}
	if c.TitleBar().Left > 0 || (k > .001 && c.TitleBar().Right > 0) {
		return topBar(c)
	}
	return lerp(wallCaptionEdge, wallCaptionHeight+wallCaptionGap, k)
}

// Merge the original padding with the single shallow safety line.
// The fixed classic frost now spans the whole window too; do not
// let its hairline cross the first secondary-navigation cell.
func bookChromeContentTop(safeTop, padTop float32) float32 {
	return max(safeTop, wallCaptionEdge+padTop, float32(wallCaptionHeight+2))
}

func (a *app) windowChromeHeight(c *ui.Context) float32 {
	if !a.chrome.own && (c.TitleBar().Left > 0 || c.TitleBar().Right > 0) {
		return topBar(c)
	}
	return wallCaptionHeight
}

// The reference's 56-DIP proximity zone is retained over artwork.
// Over a book or list use its fixed safe blank area, so pointing at
// an already accessible top control doesn't itself wake the strip.
func (a *app) windowChromeControlZone(x float32) bool {
	if a.wallUsesDetail() {
		return true
	}
	b := &a.browseShell
	return !b.hidden && b.seamKnown && x >= b.seamX-1 && x <= b.seamX+b.seamW+1
}

// Compute hover before drawing the content. The safe area is stationary.
// Tracking the actual root ancestor receives pointer moves even through a
// different, otherwise non-interactive, cover. A geometry/layout change is
// not a pointer move and must not cause a second reveal during mode switching.
func (a *app) prepareWindowChrome(c *ui.Context) {
	st := &a.chrome
	if !a.settings.BrowseWall || (a.nowPlaying && a.pl.Current() != nil) || a.npK > 0 || a.settings.ModeOnboardPending {
		// Lock and full-screen now belong to both browsing presentations;
		// changing from the poster mode to the fixed toolbar must not
		// immediately undo the listener's window action.
		st.shown, st.keyboard, st.hover, st.pointerIn = false, false, false, false
		st.progress, st.inset = 0, 0
		c.Root().Jump("book-window-chrome-progress", 0)
		return
	}
	x, y, in := c.Root().PointerPosition()
	moved := in != st.pointerIn || x != st.pointerX || y != st.pointerY
	if moved {
		st.suppressHover = false
		trigger := float32(wallCaptionReveal)
		if a.windowChromeControlZone(x) {
			trigger = min(wallCaptionReveal, a.windowChromeHeight(c)+wallCaptionGap)
			if st.shown || st.hover || st.progress > .01 {
				trigger = wallCaptionControlsKeep
			}
		}
		st.hover = in && y >= 0 && y <= trigger
	}
	st.pointerX, st.pointerY, st.pointerIn = x, y, in
	if st.suppressHover || !in {
		st.hover = false
	}
	c.OnShortcut(ui.Alt, ui.KeyW, func() { st.keyboard = !st.keyboard; a.redraw() })
	c.OnShortcut(ui.Alt, ui.KeyP, func() { a.toggleWallDockManual(c, true); a.redraw() })
	st.shown = st.keyboard || st.hover
	target := float32(0)
	if st.shown {
		target = 1
	}
	st.progress = target
	if a.motion != motionOff && !a.settings.PowerSaver && !c.Preferences().ReduceMotion {
		st.progress = c.Root().AnimateTo("book-window-chrome-progress", target, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut})
	} else {
		st.progress = c.Root().Jump("book-window-chrome-progress", target)
	}
	st.inset = a.windowChromeHeight(c) + wallCaptionGap
}

// Native blur/hide/minimize cancels hover and an explicit keyboard reveal,
// without changing position lock.
func (a *app) suspendWindowChrome() {
	a.chrome.shown, a.chrome.keyboard, a.chrome.hover, a.chrome.suppressHover = false, false, false, true
	a.suspendNpMinimalHeader()
	a.redraw()
}

func (a *app) captionInset(c *ui.Context) float32 {
	if a.chrome.own {
		return 3 * captionCell
	}
	return c.TitleBar().Right
}

// The fixed classic group has five cells; the playback header still
// reserves its separate three native cells via captionInset.
func (a *app) classicCaptionReserve(c *ui.Context) float32 {
	if a.chrome.own {
		return 5 * captionCell
	}
	return c.TitleBar().Right + 3*captionCell
}

func (a *app) setWallFullscreen(v bool) {
	a.chrome.wallFull = v && !a.nowPlaying
	a.setNpFull(v)
	a.redraw()
}

func (a *app) lockMainPosition(v bool) {
	a.chrome.locked = v
	if a.win != nil {
		a.win.SetMovable(!v)
	}
	a.redraw()
}

// All three presentations share one native title-strip material, 32-DIP
// dimensions, and action hit geometry. Only classic's fixed visibility and
// the independent playback return affordance differ.
type windowChromeLook struct {
	dark            bool
	bg, ink, accent ui.Color
}

func (a *app) windowChromeLook() windowChromeLook {
	p := a.pal
	if a.npK > 0 && a.pl.Current() != nil {
		if a.npImmersiveActive() {
			l := a.foliaAppearance()
			return windowChromeLook{l.Dark, l.BG, l.Ink, l.Accent}
		}
		return windowChromeLook{true, p.bg, a.npForegroundInk(), p.accent}
	}
	return windowChromeLook{p.dark, p.bg, p.text, p.accent}
}

func (a *app) captionActionWidth(c *ui.Context, showClose bool) float32 {
	if !a.chrome.own {
		return c.TitleBar().Right + 3*captionCell
	}
	cells := float32(5)
	if showClose {
		cells++
	}
	return cells * captionCell
}

// The already-approved poster frost: a thin, bounded blur, a subtle
// neutral wash, and only a local veil beneath the right-side glyphs.
func (a *app) drawChromeFrost(c *ui.Context, alpha, height, actionWidth float32, interactive bool, draw func()) {
	visibleH := height * alpha
	if visibleH <= .005 {
		return
	}
	viewport := ui.Box(c.Key("window-reveal")).Absolute().Top(0).Left(0).Right(0).Height(visibleH).Clip().PassThrough()
	viewport.Children(func() {
		p := a.windowChromeLook()
		strip := ui.Box(c.Key("window-frost")).Absolute().Top(visibleH - height).Left(0).Right(0).Height(height).Opacity(alpha).PassThrough()
		if !interactive || alpha < .9 {
			strip.Inert()
		}
		tint := ui.RGBA(249, 249, 247, .13)
		controlVeil := ui.RGBA(249, 249, 247, .40)
		edge := ui.RGBA(255, 255, 255, .26)
		if p.dark {
			tint = ui.RGBA(20, 24, 31, .14)
			controlVeil = ui.RGBA(20, 24, 31, .48)
			edge = ui.RGBA(233, 241, 244, .12)
		}
		frosted := !a.settings.PowerSaver && !a.settings.opaque
		if !frosted {
			strip.Background(p.bg)
		} else {
			strip.Material(glass.Blur{Radius: wallCaptionBlur})
		}
		strip.Children(func() {
			if frosted {
				ui.Box(c.Key("frost-neutral-tint")).Absolute().Top(0).Bottom(0).Left(0).Right(0).Background(tint).PassThrough()
				ui.Box(c.Key("frost-control-tint")).Absolute().Top(0).Bottom(0).Right(0).Width(actionWidth).Background(controlVeil).PassThrough()
				ui.Box(c.Key("frost-veil-fade")).Absolute().Top(0).Bottom(0).Right(actionWidth).Width(64).Gradient(controlVeil.Alpha(0), controlVeil, 90).PassThrough()
			}
			ui.Box(c.Key("window-hairline")).Absolute().Bottom(0).Left(0).Right(0).Height(.7).Background(edge).PassThrough()
			if draw != nil {
				draw()
			}
		})
	})
}

// Classic draws the same frost below its existing real search/navigation
// controls, never over the input. Its native actions are mounted at root.
func (a *app) drawClassicFrostBase(c *ui.Context) {
	a.drawChromeFrost(c, 1, a.windowChromeHeight(c), a.captionActionWidth(c, false), false, nil)
}

func (a *app) chromeActionsRow(c *ui.Context, key string, h float32, showClose bool, alpha float32) {
	right := float32(0)
	if !a.chrome.own {
		right = c.TitleBar().Right
	}
	row := ui.Row(c.Key(key)).Absolute().Top(0).Right(right).Height(h).AlignItems(ui.Stretch).Opacity(alpha)
	if alpha < .9 {
		row.Inert()
	}
	row.Children(func() { a.browseCaptionButtons(c, true, showClose) })
}

func (a *app) drawChromeGrip(c *ui.Context, height float32) {
	drag := ui.Box(c.Key("window-grip")).Absolute().Top(0).Left(0).Right(0).Height(max(float32(wallCaptionEdge), height))
	if !a.chrome.locked && !a.npFull {
		drag.DragWindow()
	} else {
		drag.HandleInput(func(ev ui.InputEvent) bool { return ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputPointerUp })
	}
}

func (a *app) drawWindowChrome(c *ui.Context) {
	// The shared strip is mounted only here, on the real root. Playback
	// must never stack its old detached circles/native caption on it.
	if a.npOpen || a.npK > 0 {
		a.drawNpMinimalHeader(c)
		return
	}
	st := &a.chrome
	h := a.windowChromeHeight(c)
	if k, moving := a.browseModeMotion(); moving && st.own && !a.nowPlaying {
		classicAlpha := 1 - easeRange(k, .06, .56)
		wallAlpha := st.progress * easeRange(k, .45, 1)
		if !a.browseVisual.modeWall {
			wallAlpha = a.browseVisual.chromeFromProgress * easeRange(k, .45, 1)
		}
		alpha := max(classicAlpha, wallAlpha)
		if alpha > .005 {
			a.drawChromeFrost(c.Key("mode-strip"), alpha, h, a.captionActionWidth(c, false), false, nil)
			a.chromeActionsRow(c.Key("mode-buttons"), "mode-system-window-controls", h, false, alpha)
		}
		return
	}
	wall := a.settings.BrowseWall
	if a.browseVisual.modeKnown {
		wall = a.browseVisual.modeWall
	}
	if a.settings.ModeOnboardPending {
		if st.own && !a.npFull {
			ui.Row(c.Key("system-window-controls")).Absolute().Top(0).Right(0).Height(topBar(c)).AlignItems(ui.Stretch).Children(func() { a.systemCaptionButtons(c, false) })
		}
		return
	}
	if !wall || a.nowPlaying {
		// The fixed search and history controls remain under their shared
		// material, while these five aligned cells own the actual window.
		a.chromeActionsRow(c, "classic-window-actions", h, false, 1)
		return
	}
	alpha := st.progress
	a.drawChromeGrip(c, h*alpha)
	a.drawChromeFrost(c, alpha, h, a.captionActionWidth(c, true), st.shown, func() {
		a.chromeActionsRow(c, "wall-window-actions", h, true, 1)
	})
}

// The real shared actions used by both browsing titlebars. The poster
// still retains its existing close control; classic can close normally
// with the native window/menu/Alt+F4 without another visible toolbar key.
func (a *app) browseCaptionButtons(c *ui.Context, glassStrip, showClose bool) {
	st := &a.chrome
	tip, glyph := "锁定窗口位置", iconUnlock
	if st.locked {
		tip, glyph = "解锁窗口位置", iconLock
	}
	if a.captionKey(c, "position", tip, glyph, st.locked, false, false, false, glassStrip) {
		a.lockMainPosition(!st.locked)
	}
	if a.captionKey(c, "mini", "迷你窗口", iconMiniWin, false, false, false, false, glassStrip) {
		if a.npFull {
			a.setWallFullscreen(false)
		}
		st.keyboard = false
		a.showMini()
	}
	tip, glyph = "全屏 (F11)", chromeExpand
	if a.npFull {
		tip, glyph = "退出全屏 (Esc)", chromeContract
	}
	if a.captionKey(c, "fullscreen", tip, glyph, a.npFull, false, false, false, glassStrip) {
		a.setWallFullscreen(!a.npFull)
	}
	if st.own {
		a.systemCaptionButtonsWithClose(c, glassStrip, showClose)
	}
}

func (a *app) systemCaptionButtons(c *ui.Context, glassStrip bool) {
	a.systemCaptionButtonsWithClose(c, glassStrip, true)
}
func (a *app) systemCaptionButtonsWithClose(c *ui.Context, glassStrip, showClose bool) {
	if a.captionKey(c, "minimize", "最小化", chromeMinus, false, false, false, false, glassStrip) && a.win != nil {
		a.win.Minimize()
	}
	zoomed := a.chrome.maximized || a.npFull
	tip, glyph := "最大化", chromeSquare
	if zoomed {
		tip, glyph = "还原窗口", chromeCopy
	}
	if a.captionKey(c, "maximize", tip, glyph, false, false, true, a.npFull, glassStrip) {
		if a.npFull {
			a.setWallFullscreen(false)
		} else if a.win != nil {
			a.win.ToggleMaximize()
		}
	}
	if showClose && a.captionKey(c, "close", "关闭窗口", iconX, false, true, false, false, glassStrip) && a.win != nil {
		a.win.Close()
	}
}

func (a *app) captionKey(c *ui.Context, key, label string, glyph *ui.SVG, active, danger, snap, noSnap, glassStrip bool) bool {
	p := a.windowChromeLook()
	ink := p.ink
	hit := ui.ButtonBase(c.Key("window-" + key)).Width(captionCell).Center().Tooltip(label).Label(label).FocusRing(true)
	if a.nowPlaying && hit.FocusVisible() {
		a.more.npMinimalHeader.keyFocus = true
	}
	if snap && !noSnap {
		hit.MaximizeButton()
	}
	hot := hit.Hovered() || hit.Pressed()
	bg := ui.Transparent
	if active {
		bg = p.accent.Alpha(.16)
		ink = p.accent
	}
	if hot {
		bg = ink.Alpha(.12)
	}
	if danger && hot {
		bg = ui.RGB(196, 43, 56)
		ink = white
	}
	hit.Children(func() {
		face := ui.Box(c.Key("face")).Size(35, 26).Radius(6).Center().Background(bg).PassThrough()
		if !glassStrip {
			face.Width(captionCell).Height(buttonsHeight).Radius(0)
		}
		face.Children(func() { ui.Icon(c, glyph).Size(16, 16).TextColor(ink) })
	})
	return hit.Clicked()
}
