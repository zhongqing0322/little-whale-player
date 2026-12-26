package app

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// The stage and poster use the same top proximity and strip. The
// independently revealed return key follows Folia's top-left 120px
// zone, not a permanent round button on top of the artwork.
type npMinimalHeaderState struct {
	known, shown, keyboard, hover, pointerIn, menuHeld, keyFocus, suppressHover bool
	x, y, progress                                                              float32
}

const npHeaderProximity = wallCaptionReveal
const npReturnProximity = 120

func (a *app) prepareNpMinimalHeader(c *ui.Context) {
	st := &a.more.npMinimalHeader
	if !a.nowPlaying || a.pl.Current() == nil {
		*st = npMinimalHeaderState{}
		c.Root().Jump("np-minimal-header", 0)
		return
	}
	x, y, in := c.Root().PointerPosition()
	if !st.known || in != st.pointerIn || x != st.x || y != st.y {
		st.suppressHover = false
	}
	st.known, st.pointerIn, st.x, st.y = true, in, x, y
	st.hover = !st.suppressHover && in && y >= 0 && y <= npHeaderProximity
	if !a.menu.open {
		st.menuHeld = false
	}
	c.OnShortcut(ui.Alt, ui.KeyW, func() { st.keyboard = !st.keyboard; a.redraw() })
	if a.npImmersiveActive() {
		c.OnShortcut(ui.Alt, ui.KeyP, func() { a.toggleNpImmersiveDock(c); a.redraw() })
	}
	st.shown = st.hover || st.keyboard || st.menuHeld || st.keyFocus
	target := b2f(st.shown)
	if a.motion == motionOff || c.Preferences().ReduceMotion || a.settings.PowerSaver {
		st.progress = c.Root().Jump("np-minimal-header", target)
		return
	}
	st.progress = c.Root().AnimateTo("np-minimal-header", target, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut})
}

func (a *app) suspendNpMinimalHeader() {
	st := &a.more.npMinimalHeader
	st.shown, st.keyboard, st.hover, st.menuHeld, st.keyFocus = false, false, false, false, false
	st.suppressHover = true
}

// Mounted once at the same root level as the browse title strip.
// Returning/dragging and revealing it cannot resize the lyric scene.
func (a *app) drawNpMinimalHeader(c *ui.Context) {
	st := &a.more.npMinimalHeader
	if !a.nowPlaying || a.pl.Current() == nil {
		return
	}
	h := a.windowChromeHeight(c)
	left := float32(0)
	if !a.chrome.own && !a.npFull {
		left = c.TitleBar().Left
	}
	a.drawChromeGrip(c.Key("np-shared-grip"), h*st.progress)
	wasFocus := st.keyFocus
	st.keyFocus = false

	a.drawChromeFrost(c.Key("np-shared-frost"), st.progress, h, a.captionActionWidth(c, true), st.shown, func() {
		a.chromeActionsRow(c, "np-window-actions", h, true, 1)
		if !a.npImmersiveActive() {
			a.drawNpLegacyHeaderMenu(c.Key("legacy"), h)
		}
	})

	backVisible := a.settings.Visualizer.AlwaysBack || st.keyboard || wasFocus ||
		(!st.suppressHover && st.pointerIn && st.x >= 0 && st.x <= npReturnProximity && st.y >= 0 && st.y <= npReturnProximity)
	if backVisible {
		row := ui.Row(c.Key("np-return-cell")).Absolute().Top(0).Left(left).Width(captionCell).Height(h).AlignItems(ui.Stretch)
		// If the independent left proximity (or chosen AlwaysBack) shows
		// only the return key, its small local frost retains legibility.
		// The full strip behind it already provides the same material.
		if st.progress <= .005 {
			p := a.windowChromeLook()
			row.Children(func() {
				face := ui.Box(c.Key("return-frost")).Absolute().Top((h-26)/2).Left((captionCell-35)/2).Size(35, 26).Radius(6).PassThrough()
				if a.settings.PowerSaver || a.settings.opaque {
					face.Background(p.bg)
				} else {
					face.Material(glass.Blur{Radius: wallCaptionBlur})
					// MyGo's material paints instead of Background; the
					// local tint is a separate primitive like the strip.
					face.Draw(func(draw *ui.Painter, r ui.Rect) { draw.Fill(r, p.bg.Alpha(.22), 6) })
				}
				if a.captionKey(c, "np-return", "返回", iconBack, false, false, false, false, true) {
					a.nowPlaying = false
					a.redraw()
				}
			})
		} else {
			row.Children(func() {
				if a.captionKey(c, "np-return", "返回", iconBack, false, false, false, false, true) {
					a.nowPlaying = false
					a.redraw()
				}
			})
		}
	}
	if st.keyFocus != wasFocus {
		c.After(time.Millisecond)
	}
}

// Old explicit programme/stage modes can still open their own valid
// controls from a single compact menu in the same strip. No permanent
// gear, duplicated fullscreen control, or tabs are painted.
func (a *app) drawNpLegacyHeaderMenu(c *ui.Context, h float32) {
	st := &a.more.npMinimalHeader
	p := a.windowChromeLook()
	row := ui.Row(c.Key("legacy-row")).Absolute().Top(0).Right(a.captionActionWidth(c, true)).Height(h).AlignItems(ui.Stretch)
	row.Children(func() {
		style := ui.ButtonBase(c.Key("legacy-style")).Width(captionCell).Center().Label("播放样式").Tooltip("播放样式").FocusRing(true)
		if style.FocusVisible() {
			st.keyFocus = true
		}
		bg := ui.Transparent
		if style.Hovered() {
			bg = p.ink.Alpha(.12)
		}
		style.Children(func() {
			ui.Box(c.Key("face")).Size(35, 26).Radius(6).Center().Background(bg).PassThrough().Children(func() { ui.Icon(c, iconViewGrid).Size(16, 16).TextColor(p.ink) })
		})
		if !style.Clicked() {
			return
		}
		var actions []menuAction
		for _, tab := range a.npTabs() {
			label := tab.label
			switch tab.pane {
			case paneLyrics:
				label = "静止"
			case paneStage:
				label = "律动舞台"
			}
			actions = append(actions, menuAction{label: label, checked: a.npPane == tab.pane, do: func() { a.choosePane(tab.pane); a.redraw() }})
		}
		groups := [][]menuAction{actions}
		if a.npPane == paneStage {
			var modes []menuAction
			for _, mode := range stageStyles {
				modes = append(modes, menuAction{label: mode.label, checked: a.settings.StageStyle == mode.id, do: func() { a.settings.StageStyle = mode.id; a.settings.save(); a.redraw() }})
			}
			modes = append(modes, menuAction{label: "星火", checked: a.settings.StageSparks, do: func() { a.settings.StageSparks = !a.settings.StageSparks; a.settings.save(); a.redraw() }})
			groups = append(groups, []menuAction{{label: "律动效果", sub: [][]menuAction{modes}}})
		}
		groups = append(groups, []menuAction{{label: "设置", icon: iconSettings, do: func() { a.openSettingsAt(npSettingsFor(a.npPane)); a.redraw() }}})
		a.menuBelow(style, p.dark, groups, nil)
		st.menuHeld = a.menu.open
	})
}
