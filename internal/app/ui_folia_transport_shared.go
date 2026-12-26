package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// One native layout serves the two immersive capsule hosts. Each host
// provides its actual actions (browse queue versus playback suite) and
// scrub state; both use the same Player and a single retained seek line.
type foliaTransportContents struct {
	compact, passive           bool
	scrub                      *scrubState
	spot                       *flightSpot
	focus                      func(ui.Element)
	playInk                    ui.Color
	titleLabel                 string
	open, toggle               func()
	cover                      func(*ui.Context) ui.Element
	desktopSlots, compactSlots func(*ui.Context)
}

// The retained inner rectangles are also used for classic-to-poster
// morph endpoints when a saved real layout is not available.
func foliaDockInner(dw, dh, k float32, compact bool) (left, right, seekY, playX, playY, playSize float32) {
	left, right, seekY = lerp(14, 70, k), lerp(14, 85, k), lerp((dh-26)/2, dh-36, k)
	if compact {
		left, right, seekY = 58, 56, lerp(31, dh-32, k)
	}
	if dw < 250 {
		left, right = lerp(8, 48, k), lerp(8, 45, k)
	}
	playX, playSize = 12, 48
	if compact || dw < 300 {
		playSize = 40
	}
	if compact {
		playX = dw - playSize - 8
	}
	playY = lerp((dh-playSize)/2, 12, k)
	return
}

func (a *app) drawFoliaTransportContents(c *ui.Context, pill ui.Element, tr *netease.Track, p npImmersiveChromeLook, k, dw, dh float32, cfg foliaTransportContents) {
	pl := a.pl
	focus := cfg.focus
	if focus == nil {
		focus = func(ui.Element) {}
	}
	if cfg.spot != nil && !cfg.passive {
		cfg.spot.cover, cfg.spot.title, cfg.spot.play = ui.Rect{}, ui.Rect{}, ui.Rect{}
	}
	pill.Children(func() {
		if tr == nil {
			ui.Row(c.Key("no-current")).Absolute().Left(14).Right(14).Top(0).Bottom(0).Center().Gap(6).Children(func() {
				ui.Icon(c, iconAlbum).Size(15, 15).TextColor(p.dim)
				ui.Text(c, "选择一首歌曲").FontSize(12).TextColor(p.dim).SingleLine()
			})
			return
		}
		// The desktop folded form contains only time and seek. A narrow
		// edge accepts an accessible/touch expansion without drawing an
		// old-style arrow into the reference capsule.
		if k < .9 && !cfg.compact && !cfg.passive && cfg.toggle != nil {
			tap := ui.ButtonBase(c.Key("tap-open")).Absolute().Left(0).Top(0).Bottom(0).Width(14).
				Label("展开播放控件").Tooltip("展开播放控件").FocusRing(true)
			if tap.Clicked() {
				cfg.toggle()
			}
		}
		left, right, seekY, playX, playY, playSize := foliaDockInner(dw, dh, k, cfg.compact)
		playK := k
		if cfg.compact {
			playK = 1
		}
		if playK > .005 && !cfg.passive {
			b := ui.ButtonBase(c.Key("play")).Absolute().Left(playX).Top(playY).Size(playSize, playSize).
				Center().Radius(playSize / 2).Opacity(playK).FocusRing(true)
			glyph, label := iconPlay, "播放"
			if pl.Playing() {
				glyph, label = iconPause, "暂停"
			}
			b.Label(label).Tooltip(label)
			if playK < .9 {
				b.Inert()
			}
			fill := p.ink
			if b.Hovered() {
				fill = fill.Mix(p.accent, .22)
			}
			b.Background(fill).Children(func() { ui.Icon(c, glyph).Size(20, 20).TextColor(cfg.playInk) })
			focus(b)
			if cfg.spot != nil {
				cfg.spot.play = b.LayoutBounds()
			}
			if b.Clicked() {
				pl.TogglePlay()
			}
		}
		if cfg.compact && cfg.cover != nil {
			art := cfg.cover(c.Key("mini-cover")).Absolute().Left(8).Top(8)
			if cfg.spot != nil && !cfg.passive {
				cfg.spot.cover = art.LayoutBounds()
			}
		}
		if k > .005 || cfg.compact {
			alpha := k
			if cfg.compact {
				alpha = 1
			}
			name := ui.Row(c.Key("track-head")).Absolute().Left(left).Right(right).Top(7).Height(26).
				AlignItems(ui.Center).Gap(4).Opacity(alpha)
			if alpha < .9 || cfg.passive {
				name.Inert()
			}
			name.Children(func() {
				if dw > 290 && k > .92 {
					prev := iconButton(c.Key("prev"), iconPrev, 14, p.dim, "上一首").Size(24, 24).FocusRing(true)
					focus(prev)
					if prev.Clicked() && !cfg.passive {
						pl.Prev()
					}
				}
				title := ui.ButtonBase(c.Key("song")).Grow(1).MinWidth(0).Height(26).Center().Label(cfg.titleLabel).Description(tr.Name).FocusRing(true)
				// The stage inherits the exact capsule position. A newly mounted
				// title under the pointer must not create a tooltip that consumes
				// Escape before the shared stage's back action. The visible title
				// and accessibility description still expose the song name.
				if !a.nowPlaying && !cfg.passive {
					title.Tooltip(tr.Name)
				}
				focus(title)
				title.Children(func() {
					txt := ui.Text(c, tr.Name).FontSize(13.5).FontWeight(650).TextColor(p.ink).SingleLine()
					if cfg.spot != nil && !cfg.passive {
						cfg.spot.title = txt.LayoutBounds()
					}
				})
				if title.Clicked() && !cfg.passive && cfg.open != nil {
					cfg.open()
				}
				if dw > 290 && k > .92 {
					next := iconButton(c.Key("next"), iconNext, 14, p.dim, "下一首").Size(24, 24).FocusRing(true)
					focus(next)
					if next.Clicked() && !cfg.passive {
						pl.Next()
					}
				}
			})
		}
		if k > .005 && !cfg.compact && dw > 280 && cfg.desktopSlots != nil {
			slots := ui.Row(c.Key("slots")).Absolute().Right(10).Top(12).Height(48).
				AlignItems(ui.Center).Gap(4).Opacity(k)
			if k < .92 || cfg.passive {
				slots.Inert()
			}
			slots.Children(func() { cfg.desktopSlots(c) })
		}
		if cfg.compact && k > .005 && cfg.compactSlots != nil {
			quick := ui.Row(c.Key("compact-quick")).Absolute().Left(12).Right(12).Top(46).Height(22).
				Justify(ui.Center).Gap(10).AlignItems(ui.Center).Opacity(k)
			if k < .92 || cfg.passive {
				quick.Inert()
			}
			quick.Children(func() { cfg.compactSlots(c) })
		}
		// During the classic↔wall mode morph the one interpolated core
		// draws play + seek + times. Peripheral preview content here is
		// inert and never builds another slider or seeks a track.
		if cfg.passive {
			return
		}
		ui.Row(c.Key("transport")).Absolute().Left(left).Right(right).Top(seekY).Height(26).AlignItems(ui.Center).Gap(7).Children(func() {
			stamp := func(v string) {
				ui.Text(c, v).FontSize(10.5).FontFeatures("tnum").TextColor(p.dim).SingleLine().Shrink(0)
			}
			if dw >= 175 {
				stamp(clock(pl.Position()))
			}
			scrub := a.scrubber(c.Key("seek"), cfg.scrub, p.track, p.ink, 6, ui.Transparent).Grow(1).MinWidth(0).FocusRing(true)
			focus(scrub)
			if cfg.spot != nil {
				cfg.spot.scrub = scrub.LayoutBounds()
				cfg.spot.track, cfg.spot.fill, cfg.spot.radius = p.track, p.ink, 6
				cfg.spot.smoke = ui.Transparent
			}
			if dw >= 175 {
				label := clock(pl.Duration())
				if pl.Loading() {
					label = "缓冲"
				}
				stamp(label)
			}
		})
	})
}

func (a *app) wallFoliaDockLook() npImmersiveChromeLook {
	// Same physical material and shapes as Now Playing. The wall uses
	// its own appearance instead of leaking the playback page's custom
	// theme into the library.
	paper := a.browsePaper()
	p := npImmersiveChromeLook{
		dark: a.pal.dark, ink: paper.ink, dim: paper.graphite, faint: paper.ink.Alpha(.48),
		accent: paper.accent, track: paper.ink.Alpha(.18), rule: paper.ink.Alpha(.075), hover: paper.ink.Alpha(.06),
		closed: ui.RGBA(255, 255, 255, .40), expanded: ui.RGBA(255, 255, 255, .60),
		panel: ui.RGBA(244, 244, 245, .80), opaque: paper.sheet,
	}
	if p.dark {
		p.closed = ui.RGBA(0, 0, 0, .20)
		p.expanded = ui.RGBA(0, 0, 0, .40)
		p.panel = ui.RGBA(28, 28, 31, .80)
	}
	return p
}

func (a *app) openWallFoliaPanel(tab int) {
	if a.pl.Current() == nil {
		return
	}
	a.more.npRequestedPanel = tab + 1
	a.nowPlaying = true
	a.redraw()
}

func (a *app) wallFoliaContents(c *ui.Context, pill ui.Element, p npImmersiveChromeLook, k, dw, dh float32, compact, passive bool) {
	st, pl := &a.browseShell, a.pl
	tr := pl.Current()
	focus := a.noteDockKeyFocus
	if passive {
		focus = func(ui.Element) {}
	}
	slotLyrics := func(c *ui.Context, size float32) {
		b := iconButton(c.Key("lyrics-timeline"), iconLyrics, size, p.dim, "歌词时间轴").Size(32, 32).FocusRing(true)
		focus(b)
		if b.Clicked() && !passive {
			a.openWallFoliaPanel(npImmersiveLyrics)
		}
	}
	a.drawFoliaTransportContents(c, pill, tr, p, k, dw, dh, foliaTransportContents{
		compact: compact, passive: passive, scrub: &st.scrub, spot: &a.barSpot, focus: focus,
		playInk: p.opaque, titleLabel: "打开正在播放",
		open:   func() { a.nowPlaying = true; a.redraw() },
		toggle: func() { a.toggleWallDockManual(c, true); a.redraw() },
		cover: func(c *ui.Context) ui.Element {
			if tr == nil {
				return ui.Box(c).Size(40, 40)
			}
			return a.cover(c, tr.Album.PicURL, 96, 40, 20)
		},
		desktopSlots: func(c *ui.Context) {
			a.queueButtonSized(c, p.dim, 18, 32, 32)
			slotLyrics(c, 18)
		},
		compactSlots: func(c *ui.Context) {
			prev := iconButton(c.Key("prev"), iconPrev, 14, p.dim, "上一首").Size(26, 22).FocusRing(true)
			focus(prev)
			if prev.Clicked() && !passive {
				pl.Prev()
			}
			mode := iconButton(c.Key("mode"), modeIcon(pl.Mode()), 14, p.dim, "播放顺序："+pl.Mode().Name()).Size(26, 22).FocusRing(true)
			focus(mode)
			if mode.Clicked() && !passive {
				a.say("mode", pl.CycleMode().Name())
			}
			vol := iconButton(c.Key("volume"), volumeIcon(a.volume), 14, p.dim, "音量与播放控制").Size(26, 22).FocusRing(true)
			focus(vol)
			if vol.Clicked() && !passive {
				a.openWallFoliaPanel(npImmersiveControls)
			}
			a.queueButtonSized(c, p.dim, 14, 26, 22)
			next := iconButton(c.Key("next"), iconNext, 14, p.dim, "下一首").Size(26, 22).FocusRing(true)
			focus(next)
			if next.Clicked() && !passive {
				pl.Next()
			}
		},
	})
}

func (a *app) drawWallFoliaDock(c *ui.Context, w float32) {
	st := &a.browseShell
	bottom := a.wallDockBottom(w)
	a.updateWallDockHover(c, w, bottom)
	h := &st.dockHover
	prevFocus := h.keyFocus
	h.building, h.keyFocus = true, false
	defer func() {
		h.building = false
		if prevFocus && !h.keyFocus {
			c.After(time.Millisecond)
		}
	}()
	pill := ui.Box(c.Key("folio-poster-capsule"))
	open := b2f(st.dockOpen)
	tw, th := foliaPlaybackDockSize(w, st.dockCompact, st.dockOpen)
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
	p := a.wallFoliaDockLook()
	radius := dh / 2
	if st.dockCompact {
		radius = 24
	}
	pill.Absolute().Left((w-dw)/2).Bottom(bottom).Size(dw, dh).TextColor(p.ink).Clip().Label("播放控制")
	a.paintTransportSurface(pill, p.dark, a.pal.bg, radius, k, true)
	// The wide desktop reference has two visible slots, not the old
	// volume/arrow deck. Wheel still directly adjusts real volume, and
	// the native context menu reaches its larger control sheet.
	pill.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	if a.pl.Current() != nil {
		a.contextMenu(pill, false, func() [][]menuAction {
			return [][]menuAction{{
				{label: "音量与播放控制", icon: volumeIcon(a.volume), do: func() { a.openWallFoliaPanel(npImmersiveControls) }},
				{label: "歌词时间轴", icon: iconLyrics, do: func() { a.openWallFoliaPanel(npImmersiveLyrics) }},
			}}
		}, nil)
	}
	a.barBox = pill.LayoutBounds()
	a.wallFoliaContents(c, pill, p, k, dw, dh, st.dockCompact, false)
}
