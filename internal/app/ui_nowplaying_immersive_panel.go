package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A single nonmodal companion sheet, raised above the right hand handle.
// The lyric scene stays exactly where it is. On short windows the tab
// body alone scrolls; the song heading and the three tab controls do not.
func (a *app) drawNpImmersivePanel(c *ui.Context, tr *netease.Track, art *artwork, p npImmersiveChromeLook, geo npImmersiveOverlayGeometry) {
	p = foliaPanelLook(p)
	st := &a.more.npImmersive
	if st.tab < npImmersiveCover || st.tab > npImmersiveLyrics {
		st.tab = npImmersiveControls
	}
	panel := ui.Column(c.Key("surface"))
	open := st.panelOpen || st.appearanceOpen
	k := b2f(open)
	h := float32(596)
	switch st.tab {
	case npImmersiveCover:
		h = geo.panelW - 24 + 116
	case npImmersiveQueue, npImmersiveLyrics:
		h = 465
	}
	if st.appearanceOpen {
		h = 598
	}
	h = min(h, geo.panelMaxH)
	if a.motion != motionOff && !c.Preferences().ReduceMotion {
		m := ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}
		if a.motion == motionLite {
			m.Duration = 110 * time.Millisecond
		}
		k = panel.AnimateTo("presence", k, m)
		h = panel.AnimateTo("height", h, m)
	} else {
		k = panel.Jump("presence", k)
		h = panel.Jump("height", h)
	}
	h = min(h, geo.panelMaxH)
	if k <= .005 {
		st.panelBox, st.appearanceBox = ui.Rect{}, ui.Rect{}
		panel.Absolute().Right(geo.right).Bottom(geo.panelBottom).Size(geo.panelW, 1).Invisible().PassThrough()
		return
	}
	label := "播放面板"
	if st.appearanceOpen {
		label = "外观自定义"
	}
	panel.Absolute().Right(geo.right).Bottom(geo.panelBottom).Size(geo.panelW, h).
		Padding(12).Gap(8).Opacity(k).Translate(0, 8*(1-k)).Clip().Label(label).TextColor(p.ink)
	if !open || k < .88 {
		panel.Inert()
	}
	a.npImmersiveSurface(panel, p, p.panel, 20, true)
	st.panelBox = panel.LayoutBounds()
	w := max(1, geo.panelW-24)
	if st.appearanceOpen {
		st.appearanceBox = st.panelBox
	} else {
		st.appearanceBox = ui.Rect{}
	}
	panel.Children(func() {
		if st.appearanceOpen {
			a.foliaAppearanceContents(c.Key("appearance-subpage"), tr, art, p, w)
			return
		}
		switch st.tab {
		case npImmersiveCover:
			// The square is determined by the available tab room, not a
			// previous window size. Never hide the bottom tabs.
			ui.Column(c.Key("cover-room")).Grow(1).MinHeight(0).Justify(ui.Center).Gap(9).AlignItems(ui.Center).Clip().Children(func() {
				size := max(60, min(w, h-118))
				a.npImmersiveArt(c.Key("large-cover"), tr, art, p, size, 11, true)
				a.npImmersivePanelHeader(c.Key("cover-info"), tr, art, p, w, false)
			})
		case npImmersiveQueue:
			a.npImmersivePanelHeader(c.Key("queue-info"), tr, art, p, w, true)
			ui.Box(c).Height(1).Shrink(0).Background(p.rule)
			body := ui.Column(c.Key("queue-room")).Grow(1).Basis(0).MinHeight(0).Clip()
			body.Children(func() {
				if len(a.pl.Queue()) == 0 {
					ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "还没有要播放的歌曲").FontSize(13).TextColor(p.dim) })
					return
				}
				a.queueRows(c, &st.queueList, &st.queueAt, queueLook{
					text: p.ink, head: p.dim, artist: p.dim, time: p.faint, on: p.accent.Alpha(.12), hover: p.hover, pill: p.hover, dark: p.dark,
				}, 48, 32)
			})
		case npImmersiveLyrics:
			a.npImmersivePanelHeader(c.Key("lyrics-info"), tr, art, p, w, true)
			ui.Box(c).Height(1).Shrink(0).Background(p.rule)
			a.foliaTimeline(c.Key("timeline"), p, tr)
		default:
			a.npImmersivePanelHeader(c.Key("control-info"), tr, art, p, w, true)
			ui.Box(c).Height(1).Shrink(0).Background(p.rule)
			ui.Scroll(c.Key("controls")).Width(w+24).Grow(1).Basis(0).MinHeight(0).Margin(0, -12, 0, -12).Padding(1, 20, 4, 13).ScrollbarInsets(3, 0, 3, 0).Gap(2).TrackScroll(&st.controlScroll).Label("控制中心滚动区").Children(func() {
				a.npImmersiveControlRows(c, tr, p, max(1, w-9))
			})
		}
		a.npImmersiveTabs(c.Key("tabs"), p, w)
	})
}

func (a *app) npImmersivePanelHeader(c *ui.Context, tr *netease.Track, art *artwork, p npImmersiveChromeLook, w float32, small bool) {
	row := ui.Row(c.Key("heading")).Width(w).Height(48).Shrink(0).AlignItems(ui.Center).Gap(8)
	row.Children(func() {
		if small {
			a.npImmersiveArt(c.Key("thumb"), tr, art, p, 48, 8, true)
		}
		ui.Column(c.Key("meta")).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine().Tooltip(tr.Name)
			a.artistLinks(c, tr, p.dim, p.ink, p.dark).FontSize(12).SingleLine()
		})
		if w > 210 {
			a.likeCountButton(c.Key("like"), tr, 16, p.dim)
		}
		// The old playback bar exposed the current song's native comments
		// drawer. Its row menu intentionally omits comments in Now Playing,
		// so preserve that action here without adding another fixed button.
		var extra [][]menuAction
		if commentable(tr) {
			extra = append(extra, []menuAction{{label: "查看评论", icon: iconComment, do: func() {
				if cur := a.pl.Current(); !commentable(cur) {
					return
				}
				a.closeNpImmersivePanel()
				a.openNpComments()
				a.redraw()
			}}})
		}
		a.songMenuLabeled(c.Key("song-menu"), tr, p.dark, 15, p.dim, "歌曲更多操作", extra...).Size(28, 28).FocusRing(true)
	})
}

func (a *app) npImmersiveTabs(c *ui.Context, p npImmersiveChromeLook, w float32) {
	st := &a.more.npImmersive
	before := st.tab
	parts := ui.SegmentedBase(c.Key("choice"), &st.tab, 4)
	parts.Track.Width(w).Height(35).Shrink(0).Padding(2).Gap(1).Radius(10).
		Background(p.hover).Label("播放面板选项").Children(func() {
		for i, label := range []string{"封面", "控制", "队列", "歌词"} {
			b := parts.Segment(i).Grow(1).MinWidth(0).Height(31).Center().Radius(8).Label(label).FocusRing(true)
			fg, bg := p.dim, ui.Transparent
			if st.tab == i {
				fg, bg = p.ink, foliaPanelRaise(p)
				b.Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, .12))
			} else if b.Hovered() {
				fg, bg = p.ink, p.hover
			}
			b.Background(bg).Children(func() { ui.Text(c, label).FontSize(12.5).FontWeight(450).TextColor(fg).SingleLine() })
		}
	})
	if before != st.tab {
		st.queueAt = -1
		a.queueAdding = false
		c.Invalidate()
	}
}

func (a *app) npImmersiveControlRows(c *ui.Context, tr *netease.Track, p npImmersiveChromeLook, w float32) {
	// Like Folia, start with the actual volume, then three compact
	// sound tiles. The control surface has no redundant sound heading.
	a.foliaControlVolume(c.Key("volume-line"), p)
	quality := a.qualityAction(tr)
	note := quality.note
	if tr.LocalPath != "" {
		note = "本地原音质"
	}
	if note == "" {
		note = "当前音质"
	}
	mode := a.pl.Mode()
	ui.Row(c.Key("sound-tiles")).Height(62).Shrink(0).Gap(7).Margin(3, 0, 2, 0).AlignItems(ui.Stretch).Children(func() {
		modeBtn := a.foliaSoundTile(c.Key("mode"), p, modeIcon(mode), mode.Name(), "播放顺序："+mode.Name(), "播放顺序："+mode.Name(), mode.Name() != "顺序播放", false)
		if modeBtn.Clicked() {
			a.say("mode", a.pl.CycleMode().Name())
		}
		// The existing transition setting (including native crossfade)
		// is Folia's middle sound tile; do not download optional models.
		modes := []string{"关闭", "淡入淡出", "智能混音"}
		at := a.settings.transition()
		transitionLabel := "歌曲过渡"
		if at != 0 {
			transitionLabel = modes[at]
		}
		transition := a.foliaSoundTile(c.Key("transition"), p, foliaPanelBlend, transitionLabel, "歌曲过渡："+modes[at], "歌曲过渡", at != 0, true)
		if transition.Clicked() {
			var actions []menuAction
			for i, label := range modes {
				actions = append(actions, menuAction{label: label, checked: i == at, do: func() {
					a.settings.setTransition(i)
					a.changed()
					a.useAutomix()
					a.settings.save()
					a.redraw()
				}})
			}
			a.menuBelow(transition, p.dark, [][]menuAction{actions}, nil)
		}
		fx := a.foliaSoundTile(c.Key("effects"), p, npImmersivePanelIcon, "音频效果器", "音频效果器："+a.effectsNote(), "音效", a.settings.Effects.On, true)
		if fx.Clicked() {
			a.openEffects()
		}
	})
	q := a.npImmersiveControlLink(c.Key("quality"), p, iconHeadset, "音质", note)
	if q.Clicked() {
		switch {
		case tr.LocalPath != "":
			a.growFrom("settings", q, 10)
			a.openSettingsAt(settingsPlayback)
		case quality.locked != "":
			a.say("quality", quality.locked)
		case len(quality.sub) > 0:
			a.menuBelow(q, p.dark, quality.sub, nil)
		default:
			a.growFrom("settings", q, 10)
			a.openSettingsAt(settingsPlayback)
		}
	}

	ui.Box(c).Height(1).Shrink(0).Background(p.rule).Margin(5, 3, 4, 3)
	ui.Row(c.Key("appearance-section")).Height(21).Shrink(0).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "外观").FontSize(11.5).FontWeight(520).TextColor(p.faint).Grow(1)
		more := ui.ButtonBase(c.Key("appearance")).Height(21).PaddingX(4).Gap(2).Radius(6).AlignItems(ui.Center).Label("更多外观设置").FocusRing(true)
		if more.Hovered() {
			more.Background(p.hover)
		}
		more.Children(func() {
			ui.Text(c, "更多外观设置").FontSize(11.5).TextColor(p.dim).SingleLine()
			ui.Icon(c, iconForward).Size(13, 13).TextColor(p.dim)
		})
		if more.Clicked() {
			a.openFoliaAppearance(foliaAppearanceScene, foliaPickerNone)
		}
	})
	v := &a.settings.Visualizer
	a.foliaModeStepper(c.Key("scene"), p, "场景", v.Scene, foliaSceneOptions, foliaPickerScene, false, func(id string) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Scene = id }) }, func() { a.openFoliaAppearance(foliaAppearanceScene, foliaPickerScene) })
	a.foliaModeStepper(c.Key("style"), p, "歌词样式", a.foliaStyle(), foliaStyleOptions, foliaPickerStyle, false, a.setFoliaStyle, func() { a.openFoliaAppearance(foliaAppearanceScene, foliaPickerStyle) })
	a.foliaMonetStyleQuick(c.Key("monet-style-quick"), p)
	a.foliaModeStepper(c.Key("background"), p, "背景", v.Background, foliaBackgroundOptions, foliaPickerBackground, false, func(id string) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Background = id }) }, func() { a.openFoliaAppearance(foliaAppearanceTheme, foliaPickerBackground) })
	a.foliaMonetBackgroundQuick(c.Key("monet-background-quick"), p)
	a.foliaToggle(c.Key("transparent"), p, "透明播放背景", v.Transparent, func() { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Transparent = !v.Transparent }) })
	ui.Box(c).Height(1).Shrink(0).Background(p.rule).Margin(5, 3, 4, 3)
	source := foliaChoiceLabel([]foliaChoice{{"default", "预设"}, {"cover", "封面取色"}, {"custom", "自定义"}}, v.ThemeSource)
	theme := a.npImmersiveControlLink(c.Key("theme"), p, foliaAppearanceGlyph, "主题来源", source)
	if theme.Clicked() {
		a.openFoliaAppearance(foliaAppearanceTheme, foliaPickerNone)
	}
	lyric := a.npImmersiveControlLink(c.Key("lyrics"), p, iconLyrics, "歌词设置", "")
	if lyric.Clicked() {
		a.growFrom("settings", lyric, 10)
		a.openSettingsAt(settingsLyrics)
	}
}

// Single label, left-aligned icon, and a quiet selected elevation.
// No three centered lines fighting inside a 100-DIP-wide button.
var foliaPanelBlend = strokeIcon(`<circle cx="9" cy="12" r="6"/><circle cx="15" cy="12" r="6"/>`)

func (a *app) foliaSoundTile(c *ui.Context, p npImmersiveChromeLook, glyph *ui.SVG, label, tip, ax string, lit, opens bool) ui.Element {
	b := ui.ButtonBase(c).Column().Grow(1).MinWidth(0).Radius(10).Padding(8, 9, 7, 9).
		Gap(6).Justify(ui.SpaceBetween).AlignItems(ui.Stretch).Label(ax).Tooltip(tip).FocusRing(true).Background(p.hover)
	ink, iconInk := p.dim, p.faint
	if lit {
		b.Background(foliaPanelRaise(p)).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, .14))
		ink, iconInk = p.ink, p.accent
	} else if b.Hovered() {
		b.Background(p.ink.Alpha(.12))
		ink = p.ink
	}
	b.Children(func() {
		ui.Row(c).AlignItems(ui.Center).AlignSelf(ui.Stretch).Justify(ui.SpaceBetween).Children(func() {
			ui.Icon(c, glyph).Size(18, 18).TextColor(iconInk)
			if opens {
				ui.Icon(c, iconForward).Size(13, 13).TextColor(p.faint)
			}
		})
		ui.Text(c, label).AlignSelf(ui.Stretch).FontSize(12).FontWeight(450).TextAlign(ui.Start).TextColor(ink).SingleLine()
	})
	return b
}

func foliaPanelRaise(p npImmersiveChromeLook) ui.Color {
	if p.dark {
		return ui.Hex("#45454c")
	}
	return white
}

// Source-style panel volume: a white, persistently visible thumb and
// accent track, one percentage, and the existing real player binding.
func (a *app) foliaControlVolume(c *ui.Context, p npImmersiveChromeLook) {
	row := ui.Row(c).Height(36).Shrink(0).AlignItems(ui.Center).Gap(7)
	row.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	row.Children(func() {
		mute := iconButton(c.Key("mute"), volumeIcon(a.volume), 17, p.dim, "静音 / 取消静音").Size(28, 28).FocusRing(true)
		if mute.Clicked() {
			a.toggleMute()
		}
		s := ui.SliderBase(c.Key("slider"), &a.volume, 0, 1).Step(.01).Grow(1).MinWidth(18).Height(28).FocusRing(true).Label("音量").Cursor(ui.CursorPointer)
		if s.Changed() {
			a.pl.SetVolume(a.volume)
			a.keepVolume()
			a.more.volumeAt = c.Now()
		}
		v := clamp01(float32(a.volume))
		s.Draw(func(pa *ui.Painter, r ui.Rect) {
			cy := r.Y + r.H/2
			rail := ui.Rect{X: r.X + 7, Y: cy - 2, W: max(1, r.W-14), H: 4}
			pa.Fill(rail, p.track, 2)
			active := rail
			active.W *= v
			if active.W > 0 {
				pa.Fill(active, p.accent, min(2, active.W/2))
			}
			k := float32(16)
			cx := rail.X + rail.W*v
			thumb := ui.Rect{X: cx - k/2, Y: cy - k/2, W: k, H: k}
			pa.Shadow(thumb, 8, 0, 1, 3, 0, ui.RGBA(0, 0, 0, .26))
			pa.Fill(thumb, white, 8)
			pa.Stroke(thumb, ui.RGBA(0, 0, 0, .13), 8, .7)
		})
		ui.Text(c, fmt.Sprintf("%d%%", int(a.volume*100+.5))).Width(37).TextAlign(ui.End).FontSize(12).FontFeatures("tnum").TextColor(p.dim).SingleLine()
	})
}

// Use a coherent set of alpha-ink roles inside the panel only.
// The underlying player, transport and browser keep their own skin.
func foliaPanelLook(p npImmersiveChromeLook) npImmersiveChromeLook {
	p.dim, p.faint = p.ink.Alpha(.62), p.ink.Alpha(.43)
	p.rule, p.hover, p.track = p.ink.Alpha(.08), p.ink.Alpha(.07), p.ink.Alpha(.17)
	if p.dark {
		p.panel = ui.RGBA(28, 28, 31, .74)
	} else {
		p.panel = ui.RGBA(244, 244, 245, .70)
	}
	return p
}

// The timeline rows are real lyrics. A timed click seeks the existing
// transport, not a copy of the playback state, without starting audio.
func (a *app) foliaTimeline(c *ui.Context, p npImmersiveChromeLook, tr *netease.Track) {
	lines, loaded := a.shownLyrics()
	ui.Scroll(c.Key("timeline-list")).Grow(1).MinHeight(0).Gap(3).Padding(2, 2, 4, 2).Children(func() {
		if len(lines) == 0 {
			text := "暂无歌词"
			if !loaded {
				text = "正在加载歌词"
			}
			ui.Text(c, text).FontSize(13).TextColor(p.dim).Padding(16)
			return
		}
		for i, line := range lines {
			if i >= 1000 {
				break
			}
			b := ui.ButtonBase(c.Key(i)).Height(36).Shrink(0).AlignItems(ui.Center).Gap(8).PaddingX(6).Radius(6).Label("歌词行：" + line.Text)
			if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				if line.Timed {
					ui.Text(c, clock(line.At)).Width(40).FontSize(10.5).TextColor(p.dim).FontFeatures("tnum")
				}
				ui.Text(c, line.Text).Grow(1).MinWidth(0).FontSize(12).TextColor(p.ink).SingleLine()
			})
			if b.Clicked() && line.Timed {
				a.pl.Seek(max(0, line.At-a.lyricShift(tr.ID)))
			}
		}
	})
}

func (a *app) npImmersiveControlLink(c *ui.Context, p npImmersiveChromeLook, glyph *ui.SVG, label, note string) ui.Element {
	row := ui.ButtonBase(c).Height(30).Shrink(0).PaddingX(4).Gap(8).Radius(7).AlignItems(ui.Center).Label(label).FocusRing(true)
	if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		ui.Icon(c, glyph).Size(17, 17).TextColor(p.dim)
		ui.Text(c, label).FontSize(12.5).FontWeight(450).TextColor(p.ink).Grow(1).MinWidth(0).SingleLine()
		if note != "" {
			ui.Text(c, note).FontSize(11.5).TextColor(p.dim).SingleLine()
		}
		ui.Icon(c, iconForward).Size(13, 13).TextColor(p.faint)
	})
	return row
}
