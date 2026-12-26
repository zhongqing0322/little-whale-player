package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

const (
	foliaAppearanceScene = iota
	foliaAppearanceTheme
	foliaAppearanceText
)
const (
	foliaPickerNone = iota
	foliaPickerScene
	foliaPickerStyle
	foliaPickerBackground
)

var foliaAppearanceGlyph = strokeIcon(`<path d="M12 3a9 9 0 1 0 0 18h1.5a2 2 0 0 0 1.3-3.5 1.3 1.3 0 0 1 .9-2.3H18a3 3 0 0 0 3-3c0-5-4-9.2-9-9.2Z"/><circle cx="7.5" cy="11" r="1"/><circle cx="11" cy="7" r="1"/><circle cx="16" cy="8.5" r="1"/>`)

func (a *app) openFoliaAppearance(tab, picker int) {
	a.commitFoliaAppearance()
	st := &a.more.npImmersive
	st.panelOpen, st.appearanceOpen = false, true
	st.appearanceTab, st.appearancePicker = tab, picker
	st.appearanceScroll = ui.ScrollState{}
	st.queueAt = -1
	a.queueAdding = false
	a.npComments = false
	a.redraw()
}

// Appearance is a subpage of the *same* right-hand companion sheet.
// There is no second floating launcher or independent glass surface.
func (a *app) foliaAppearanceContents(c *ui.Context, tr *netease.Track, art *artwork, p npImmersiveChromeLook, contentW float32) {
	st := &a.more.npImmersive
	if st.appearanceTab < 0 || st.appearanceTab > foliaAppearanceText {
		st.appearanceTab = 0
	}
	ui.Row(c.Key("appearance-heading")).Height(34).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
		back := iconButton(c.Key("back-controls"), iconBack, 17, p.dim, "返回控制面板").Size(30, 30).FocusRing(true)
		if back.Clicked() {
			a.openNpImmersivePanel(npImmersiveControls)
		}
		ui.Text(c, "外观自定义").FontSize(14).FontWeight(600).Grow(1)
		reset := ui.ButtonBase(c.Key("reset")).Height(28).PaddingX(7).Radius(7).Center().FocusRing(true).Label("重置外观")
		if reset.Hovered() {
			reset.Background(p.hover)
		}
		reset.Children(func() { ui.Text(c, "重置").FontSize(12).TextColor(p.dim) })
		if reset.Clicked() {
			a.commitFoliaAppearance()
			a.setFoliaLyricScale(1)
			a.resetFoliaVisualizer()
		}
	})
	ui.Box(c).Height(1).Shrink(0).Background(p.rule)
	ui.Scroll(c.Key(fmt.Sprintf("appearance-scroll-%d", st.appearanceTab))).Width(contentW+24).Grow(1).MinHeight(0).Margin(0, -12, 0, -12).Gap(7).Padding(2, 20, 5, 13).ScrollbarInsets(3, 0, 3, 0).Label("外观设置滚动区").
		TrackScroll(&st.appearanceScroll).Children(func() {
		switch st.appearanceTab {
		case foliaAppearanceScene:
			a.foliaAppearanceModes(c, tr, art, p, contentW-9)
		case foliaAppearanceTheme:
			a.foliaAppearanceThemes(c, p, contentW-9)
		case foliaAppearanceText:
			a.foliaAppearanceTypography(c, p, contentW-9)
		}
	})
	a.foliaAppearanceTabs(c.Key("appearance-tabs"), p, contentW)
}

func (a *app) foliaAppearanceTabs(c *ui.Context, p npImmersiveChromeLook, w float32) {
	st := &a.more.npImmersive
	before := st.appearanceTab
	seg := ui.SegmentedBase(c, &st.appearanceTab, 3)
	seg.Track.Width(w).Height(35).Shrink(0).Padding(2).Gap(1).Radius(10).Background(p.hover).
		Label("外观分类").Children(func() {
		for i, label := range []string{"场景样式", "背景主题", "歌词显示"} {
			b := seg.Segment(i).Grow(1).Height(31).MinWidth(0).Radius(8).Center().Label(label).FocusRing(true)
			fg := p.dim
			if st.appearanceTab == i {
				b.Background(foliaPanelRaise(p)).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, .12))
				fg = p.ink
			} else if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() { ui.Text(c, label).FontSize(12.5).FontWeight(450).TextColor(fg).SingleLine() })
		}
	})
	if before != st.appearanceTab {
		a.commitFoliaAppearance()
		st.appearancePicker = 0
		st.appearanceScroll = ui.ScrollState{}
		c.Invalidate()
	}
}

func foliaSectionTitle(c *ui.Context, p npImmersiveChromeLook, title string) {
	ui.Text(c, title).FontSize(11.5).FontWeight(540).TextColor(p.faint).Padding(2, 3).Shrink(0)
}

func (a *app) foliaAppearanceModes(c *ui.Context, tr *netease.Track, art *artwork, p npImmersiveChromeLook, w float32) {
	v := &a.settings.Visualizer
	st := &a.more.npImmersive
	foliaSectionTitle(c, p, "场景")
	a.foliaModeStepper(c.Key("scene"), p, "场景", v.Scene, foliaSceneOptions, foliaPickerScene, st.appearancePicker == foliaPickerScene, func(id string) {
		a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Scene = id })
	}, func() { a.toggleFoliaPicker(foliaPickerScene) })
	if st.appearancePicker == foliaPickerScene {
		a.foliaPreviewGrid(c.Key("scene-pics"), p, w, foliaSceneOptions, v.Scene, foliaPickerScene, func(id string) {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Scene = id })
		})
	}
	foliaSectionTitle(c, p, "歌词样式")
	a.foliaModeStepper(c.Key("style"), p, "歌词样式", a.foliaStyle(), foliaStyleOptions, foliaPickerStyle, st.appearancePicker == foliaPickerStyle, a.setFoliaStyle, func() { a.toggleFoliaPicker(foliaPickerStyle) })
	if st.appearancePicker == foliaPickerStyle {
		a.foliaPreviewGrid(c.Key("style-pics"), p, w, foliaStyleOptions, a.foliaStyle(), foliaPickerStyle, a.setFoliaStyle)
	}
	a.foliaMonetStyleQuick(c.Key("monet-style-quick"), p)
	a.foliaToggle(c.Key("random"), p, "随机歌词样式", v.RandomStyle, func() { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.RandomStyle = !v.RandomStyle }) })
	a.foliaToggle(c.Key("lyrics-on"), p, "显示歌词", v.ShowLyrics, func() { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ShowLyrics = !v.ShowLyrics }) })
	style := a.foliaStyle()
	switch style {
	case "monet", "claddagh", "pendolo":
		a.foliaToggle(c.Key("mirror"), p, "镜像布局", v.Mirror, func() { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Mirror = !v.Mirror }) })
	}
	if style == "monet" {
		a.foliaChoices(c.Key("portrait-shape"), p, "立绘形状", v.MonetPortraitStyle, []foliaChoice{{"square", "方形"}, {"rectangular", "竖幅"}}, func(id string) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.MonetPortraitStyle = id }) })
		a.foliaValueSlider(c.Key("monet-font"), p, "莫奈字号", v.MonetFontScale, .7, 1.5, .05, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.MonetFontScale = x }) })
		a.foliaValueSlider(c.Key("monet-offset"), p, "立绘横向偏移", v.MonetOffset, -150, 0, 1, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.MonetOffset = x }) })
		a.foliaChoices(c.Key("portrait"), p, "封面", v.Portrait, []foliaChoice{{"cover", "显示"}, {"none", "关闭"}}, func(id string) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Portrait = id }) })
		a.foliaChoices(c.Key("description"), p, "歌曲简介", v.Description, []foliaChoice{{"auto", "自动"}, {"always", "常显"}, {"never", "关闭"}}, func(id string) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Description = id }) })
	}
	if style == "claddagh" {
		foliaSectionTitle(c, p, "回环 · 环形文字")
		a.foliaToggle(c.Key("axis"), p, "显示环轴", v.OrbitAxis, func() { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.OrbitAxis = !v.OrbitAxis }) })
		a.foliaValueSlider(c.Key("orbit-radius"), p, "环半径", v.OrbitRadius, .5, 1.6, .05, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.OrbitRadius = x }) })
		a.foliaValueSlider(c.Key("orbit-focus"), p, "当前行聚焦", v.OrbitFocus, 0, 1.3, .05, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.OrbitFocus = x }) })
		a.foliaValueSlider(c.Key("orbit-tilt"), p, "环倾角", v.OrbitTilt, 0, 75, 1, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.OrbitTilt = x }) })
	}
	if style == "pendolo" {
		foliaSectionTitle(c, p, "擒纵 · 钟表")
		a.foliaToggle(c.Key("clock-cover"), p, "时钟封面", v.ClockworkCover, func() { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ClockworkCover = !v.ClockworkCover }) })
		a.foliaChoices(c.Key("gears"), p, "齿轮", v.ClockworkGears, []foliaChoice{{"none", "关闭"}, {"subtle", "轻描"}, {"full", "完整"}}, func(id string) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ClockworkGears = id }) })
		a.foliaToggle(c.Key("clock-gradient"), p, "刻度渐变", v.ClockworkGradient, func() {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ClockworkGradient = !v.ClockworkGradient })
		})
		a.foliaValueSlider(c.Key("clock-radius"), p, "钟盘半径", v.ClockworkRadius, .25, .72, .01, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ClockworkRadius = x }) })
		a.foliaValueSlider(c.Key("clock-arc"), p, "弧线范围", v.ClockworkArc, 55, 145, 1, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ClockworkArc = x }) })
		a.foliaValueSlider(c.Key("clock-focus"), p, "焦点大小", v.ClockworkFocus, 1, 2, .05, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ClockworkFocus = x }) })
	}
}

func (a *app) toggleFoliaPicker(picker int) {
	a.commitFoliaAppearance()
	st := &a.more.npImmersive
	if st.appearancePicker == picker {
		st.appearancePicker = 0
	} else {
		st.appearancePicker = picker
	}
	a.redraw()
}

func (a *app) foliaAppearanceThemes(c *ui.Context, p npImmersiveChromeLook, w float32) {
	v := &a.settings.Visualizer
	st := &a.more.npImmersive
	foliaSectionTitle(c, p, "背景")
	a.foliaModeStepper(c.Key("backdrop"), p, "背景", v.Background, foliaBackgroundOptions, foliaPickerBackground, st.appearancePicker == foliaPickerBackground, func(id string) {
		a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Background = id })
	}, func() { a.toggleFoliaPicker(foliaPickerBackground) })
	if st.appearancePicker == foliaPickerBackground {
		a.foliaPreviewGrid(c.Key("background-pics"), p, w, foliaBackgroundOptions, v.Background, foliaPickerBackground, func(id string) {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Background = id })
		})
	}
	a.foliaMonetBackgroundQuick(c.Key("monet-background-quick"), p)
	if v.Background == "url" || v.Background == "monet" {
		choose := a.npImmersiveControlLink(c.Key("custom-image"), p, iconAlbum, "选择本地图片", a.foliaCustomImageStatus())
		if choose.Clicked() {
			a.pickFoliaBackgroundImage()
		}
		if v.BackgroundImage != "" {
			clear := a.npImmersiveControlLink(c.Key("clear-custom-image"), p, iconX, "清除图片", "")
			if clear.Clicked() {
				a.clearFoliaBackgroundImage()
			}
		}
	}
	a.foliaValueSlider(c.Key("bg-opacity"), p, "背景不透明度", v.BackgroundOpacity, 0, 1, .01, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.BackgroundOpacity = x }) })
	a.foliaToggle(c.Key("transparent"), p, "透明播放背景", v.Transparent, func() { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Transparent = !v.Transparent }) })
	a.foliaToggle(c.Key("static"), p, "静态背景", v.Static, func() { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Static = !v.Static }) })
	a.foliaToggle(c.Key("vignette"), p, "关闭暗角", v.DisableVignette, func() {
		a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.DisableVignette = !v.DisableVignette })
	})
	a.foliaToggle(c.Key("geometry"), p, "关闭几何纹理", v.DisableGeometry, func() {
		a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.DisableGeometry = !v.DisableGeometry })
	})
	ui.Box(c).Height(1).Background(p.rule).Shrink(0)
	foliaSectionTitle(c, p, "主题")
	a.foliaChoices(c.Key("theme-source"), p, "主题来源", v.ThemeSource, []foliaChoice{{"default", "预设"}, {"cover", "封面取色"}, {"custom", "自定义"}}, func(id string) {
		a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ThemeSource = id })
	})
	a.foliaChoices(c.Key("appearance"), p, "亮暗外观", v.Appearance, foliaAppearanceOptions, func(id string) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Appearance = id }) })
	if v.ThemeSource == "default" {
		a.foliaModeStepper(c.Key("theme"), p, "预设主题", v.ThemePreset, foliaThemeOptions, foliaPickerNone, false, func(id string) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ThemePreset = id }) }, nil)
	}
	if v.ThemeSource == "custom" {
		for i, row := range []struct{ label, color string }{
			{"主文字", v.CustomPrimary}, {"次文字", v.CustomSecondary}, {"强调色", v.CustomAccent}, {"背景色", v.CustomBackground},
		} {
			b := ui.ButtonBase(c.Key(fmt.Sprintf("color-%d", i))).Height(31).Radius(7).PaddingX(5).Gap(8).AlignItems(ui.Center).Label(row.label + "颜色").FocusRing(true)
			if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				ui.Text(c, row.label).Grow(1).FontSize(12.5)
				ui.Text(c, row.color).FontSize(11).TextColor(p.dim).FontFeatures("tnum")
				ui.Box(c).Size(25, 20).Radius(5).Background(ui.Hex(row.color)).Border(1, p.rule)
			})
			if b.Clicked() {
				a.toggleFoliaPicker(10 + i)
			}
			if st.appearancePicker == 10+i {
				value := ui.Hex(row.color)
				picker := ui.ColorPicker(c.Key(fmt.Sprintf("picker-%d", i)), &value)
				if picker.Changed() {
					hex := hexOf(value)
					a.setFoliaVisualizer(func(v *foliaPlaybackSettings) {
						switch i {
						case 0:
							v.CustomPrimary = hex
						case 1:
							v.CustomSecondary = hex
						case 2:
							v.CustomAccent = hex
						case 3:
							v.CustomBackground = hex
						}
					})
				}
			}
		}
	}
}

func (a *app) foliaAppearanceTypography(c *ui.Context, p npImmersiveChromeLook, w float32) {
	v := &a.settings.Visualizer
	foliaSectionTitle(c, p, "歌词与字幕")
	a.foliaValueSlider(c.Key("lyric-scale"), p, "歌词字号", float64(a.lyricScale()), .6, 2, .05, a.setFoliaLyricScale)
	a.foliaValueSlider(c.Key("visualizer-opacity"), p, "歌词不透明度", v.VisualizerOpacity, .2, 1, .01, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.VisualizerOpacity = x }) })
	a.foliaChoices(c.Key("subtitles"), p, "字幕内容", v.SubtitleMode, foliaSubtitleOptions, func(id string) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.SubtitleMode = id }) })
	a.foliaValueSlider(c.Key("subtitle-scale"), p, "字幕字号", v.SubtitleScale, .5, 2, .05, func(x float64) { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.SubtitleScale = x }) })
	a.foliaToggle(c.Key("back-button"), p, "始终显示返回按钮", v.AlwaysBack, func() { a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.AlwaysBack = !v.AlwaysBack }) })
	b := a.npImmersiveControlLink(c.Key("advanced-lyrics"), p, iconLyrics, "更多歌词设置", "")
	if b.Clicked() {
		a.growFrom("settings", b, 10)
		a.openSettingsAt(settingsLyrics)
	}
}

func (a *app) foliaToggle(c *ui.Context, p npImmersiveChromeLook, label string, on bool, change func()) {
	b := ui.ButtonBase(c).Height(31).Shrink(0).PaddingX(5).Gap(8).Radius(7).AlignItems(ui.Center).Label(label).FocusRing(true)
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(12.5).Grow(1).TextColor(p.ink).SingleLine()
		fill := p.ink.Alpha(.16)
		if on {
			fill = p.accent
		}
		ui.Box(c).Size(34, 20).Radius(10).Background(fill).Padding(2).Children(func() {
			x := float32(0)
			if on {
				x = 14
			}
			ui.Box(c).Absolute().Top(2).Left(2+x).Size(16, 16).Radius(8).Background(ui.RGB(255, 255, 255))
		})
	})
	if b.Clicked() {
		change()
	}
}

func (a *app) foliaValueSlider(c *ui.Context, p npImmersiveChromeLook, label string, value, lo, hi, step float64, change func(float64)) {
	ui.Column(c).Gap(3).Shrink(0).Children(func() {
		ui.Row(c.Key("slider-head")).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(12.5).Grow(1).TextColor(p.ink)
			read := fmt.Sprintf("%d%%", int(value*100+.5))
			if lo < 0 && hi <= 0 {
				read = fmt.Sprintf("%.0f px", value)
			} else if hi > 3 {
				read = fmt.Sprintf("%.0f°", value)
			}
			ui.Text(c, read).FontSize(11.5).TextColor(p.dim).FontFeatures("tnum")
		})
		v := max(lo, min(hi, value))
		b := ui.SliderBase(c.Key("slider"), &v, lo, hi).Step(step).Height(22).AlignSelf(ui.Stretch).Label(label + "调节").FocusRing(true).Cursor(ui.CursorPointer)
		st := &a.more.npImmersive
		if b.Changed() {
			// Native preview, one persisted commit at release/unmount.
			st.appearanceDirty, st.appearanceDrag = true, label
			change(v)
		}
		if st.appearanceDirty && st.appearanceDrag == label && !b.Pressed() {
			a.commitFoliaAppearance()
		}
		at := float32((v - lo) / (hi - lo))
		b.Draw(func(draw *ui.Painter, r ui.Rect) {
			rail := ui.Rect{X: r.X, Y: r.Y + r.H/2 - 2, W: r.W, H: 4}
			draw.Fill(rail, p.track, 2)
			rail.W = max(4, rail.W*at)
			draw.Fill(rail, p.accent, 2)
			thumb := ui.Rect{X: r.X + (r.W-14)*at, Y: r.Y + r.H/2 - 7, W: 14, H: 14}
			draw.Shadow(thumb, 7, 0, 1, 3, 0, ui.RGBA(0, 0, 0, .2))
			draw.Fill(thumb, white, 7)
			draw.Stroke(thumb, ui.RGBA(0, 0, 0, .12), 7, .7)
		})
	})
}

func (a *app) foliaChoices(c *ui.Context, p npImmersiveChromeLook, label, current string, options []foliaChoice, change func(string)) {
	ui.Column(c).Gap(4).Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(p.dim)
		ui.Row(c.Key("choices")).Height(32).Gap(2).Padding(2).Background(p.hover).Radius(8).Children(func() {
			for _, opt := range options {
				b := ui.ButtonBase(c.Key(opt.id)).Grow(1).MinWidth(0).Center().Radius(6).FocusRing(true).Label(label + "：" + opt.label)
				fg := p.dim
				if current == opt.id {
					b.Background(p.opaque)
					fg = p.ink
				} else if b.Hovered() {
					b.Background(p.rule)
				}
				b.Children(func() { ui.Text(c, opt.label).FontSize(11.5).TextColor(fg).SingleLine() })
				if b.Clicked() {
					change(opt.id)
				}
			}
		})
	})
}

// Folia presents both a stepper and a visual picker. The controls share a
// single value and directly update the native scene; the preview is only
// instantiated while one picker is open.
func (a *app) foliaModeStepper(c *ui.Context, p npImmersiveChromeLook, label, id string, list []foliaChoice, kind int, open bool, change func(string), toggle func()) {
	// Folia's true hierarchy: small caption above the current mode,
	// dropdown chevron next to the value, not floating at the far edge.
	ui.Row(c).Height(46).PaddingX(1).Gap(3).AlignItems(ui.Center).Shrink(0).Children(func() {
		prev := iconButton(c.Key("prev"), iconBack, 14, p.faint, label+"：上一项").Size(27, 28).FocusRing(true)
		if prev.Clicked() {
			change(foliaChoiceCycle(list, id, -1))
		}
		mid := ui.ButtonBase(c.Key("mid")).Grow(1).MinWidth(0).Height(44).AlignItems(ui.Center).Gap(9).PaddingX(5).Radius(9).Label(label + "：" + foliaChoiceLabel(list, id)).FocusRing(true)
		if mid.Hovered() || open {
			mid.Background(p.hover)
		}
		mid.Children(func() {
			a.foliaPreview(c.Key("glyph"), p, id, kind, 48, 30)
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, label).FontSize(11).FontWeight(400).TextColor(p.faint).SingleLine()
				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Text(c, foliaChoiceLabel(list, id)).FontSize(13.5).FontWeight(480).TextColor(p.ink).SingleLine()
					if toggle != nil {
						glyph := iconDown
						if open {
							glyph = iconUp
						}
						ui.Icon(c, glyph).Size(12, 12).TextColor(p.faint)
					}
				})
			})
		})
		if mid.Clicked() && toggle != nil {
			toggle()
		}
		next := iconButton(c.Key("next"), iconForward, 14, p.faint, label+"：下一项").Size(27, 28).FocusRing(true)
		if next.Clicked() {
			change(foliaChoiceCycle(list, id, 1))
		}
	})
}

func (a *app) foliaPreviewGrid(c *ui.Context, p npImmersiveChromeLook, w float32, list []foliaChoice, current string, kind int, change func(string)) {
	cols := 3
	if kind == foliaPickerScene {
		cols = 2
	}
	if w < 220 {
		cols = 2
	}
	span := max(36, (w-12-float32(cols-1)*6)/float32(cols))
	ui.Column(c).Gap(7).Shrink(0).Children(func() {
		for base := 0; base < len(list); base += cols {
			ui.Row(c.Key(fmt.Sprintf("preview-row-%d", base))).Gap(6).Children(func() {
				for i := base; i < min(base+cols, len(list)); i++ {
					opt := list[i]
					selected := current == opt.id
					b := ui.ButtonBase(c.Key(opt.id)).Column().Width(span).Height(83).Padding(3).Gap(4).AlignItems(ui.Center).Radius(9).Label("选择" + opt.label).FocusRing(true)
					if selected {
						b.Background(p.accent.Alpha(.14)).Border(1, p.accent.Alpha(.7))
					} else if b.Hovered() {
						b.Background(p.hover)
					}
					b.Children(func() {
						a.foliaPreview(c.Key("pic"), p, opt.id, kind, span-8, 52)
						ui.Text(c, opt.label).FontSize(11.5).FontWeight(550).SingleLine().TextColor(p.ink)
					})
					if b.Clicked() {
						change(opt.id)
					}
				}
			})
		}
	})
}

// Small static, native pictures of the actual arrangements; they avoid
// instantiating a second renderer, media backend or animation clock for
// every choice. The lyric snippets are original placeholder words.
func (a *app) foliaPreview(c *ui.Context, p npImmersiveChromeLook, id string, kind int, w, h float32) {
	bg := p.opaque.Mix(p.accent, .08)
	if kind == foliaPickerBackground {
		bg = p.opaque.Mix(p.accent, .18)
	}
	b := ui.Box(c).Size(w, h).Shrink(0).Radius(5).Background(bg).Clip()
	if w <= 48 && h <= 30 {
		b.Background(p.hover).Border(.6, p.rule)
	}
	b.Draw(func(d *ui.Painter, r ui.Rect) {
		fill := func(x, y, ww, hh float32, color ui.Color) {
			d.Fill(ui.Rect{X: r.X + x*r.W, Y: r.Y + y*r.H, W: ww * r.W, H: hh * r.H}, color, min(3, hh*r.H/2))
		}
		line := func(x, y, x2, y2 float32, color ui.Color) {
			d.Line(r.X+x*r.W, r.Y+y*r.H, r.X+x2*r.W, r.Y+y2*r.H, 1, color)
		}
		text := p.ink.Alpha(.55)
		bright := p.ink.Alpha(.94)
		accent := p.accent
		switch kind {
		case foliaPickerBackground:
			switch id {
			case "common":
				fill(.12, .12, .76, .76, accent.Alpha(.18))
				line(.1, .8, .88, .2, accent.Alpha(.4))
			case "latent":
				for j := range 4 {
					for i := range 5 {
						fill(float32(i)*.2, float32(j)*.25, .2, .25, accent.Alpha(.06+float32((i+j*2)%5)*.09))
					}
				}
			case "monet":
				fill(0, 0, .45, 1, accent.Alpha(.32))
				fill(.47, .02, .53, .96, p.ink.Alpha(.13))
				line(.08, .92, .8, .04, accent)
			case "nomand":
				for j := range 6 {
					for i := range 9 {
						fill(float32(i)/9, float32(j)/6, .06, .09, accent.Alpha(.12+float32((i*3+j*7)%5)*.12))
					}
				}
			case "url":
				fill(.1, .12, .8, .76, accent.Alpha(.3))
				line(.14, .78, .42, .35, text)
				line(.42, .35, .62, .66, text)
				line(.62, .66, .85, .27, text)
				fill(.63, .20, .12, .13, accent)
			case "sora":
				for i := range 12 {
					fill(float32((i*31)%89)/100, float32((i*17)%83)/100, .025, .035, accent.Alpha(.5))
				}
			}
		case foliaPickerScene:
			if id == "cinema" {
				fill(.09, .12, .82, .52, p.ink.Alpha(.22))
				fill(.16, .18, .68, .4, accent.Alpha(.42))
				for j := range 2 {
					for i := range 5 {
						fill(.12+float32(i)*.16, .73+float32(j)*.12, .11, .08, p.ink.Alpha(.40))
					}
				}
			} else {
				fill(.25, .45, .50, .09, bright)
			}
		case foliaPickerStyle:
			switch id {
			case "classic":
				fill(.12, .32, .24, .13, text)
				fill(.37, .43, .29, .19, bright)
				fill(.69, .30, .19, .1, text)
			case "still":
				fill(.28, .22, .44, .08, text)
				fill(.17, .43, .66, .14, bright)
				fill(.31, .68, .38, .08, text)
			case "partita":
				for i := range 3 {
					for j := range 3 {
						fill(.19+float32(i)*.23, .13+float32(j)*.23, .14, float32((i+j)%2)*.07+.11, bright.Alpha(.9-float32(i)*.18))
					}
				}
			case "tilt":
				fill(.12, .22, .68, .12, text)
				line(.13, .69, .88, .30, accent)
				fill(.25, .70, .62, .12, bright)
			case "monet":
				fill(.63, .12, .29, .76, accent.Alpha(.42))
				fill(.10, .18, .37, .08, text)
				fill(.10, .38, .44, .13, bright)
				fill(.10, .64, .35, .06, text)
			case "cappella":
				fill(.09, .15, .14, .20, accent.Alpha(.60))
				fill(.28, .15, .48, .18, bright.Alpha(.5))
				fill(.37, .44, .49, .18, accent.Alpha(.38))
				fill(.09, .72, .54, .14, text)
			case "fume":
				for i := range 6 {
					color := text
					if i == 3 {
						color = bright
					}
					fill(.18, .12+float32(i)*.13, .45+float32(i%3)*.11, .065, color)
				}
			case "claddagh":
				for i := range 18 {
					angle := float64(i) * math.Pi / 9
					fill(.48+float32(math.Cos(angle))*.32, .47+float32(math.Sin(angle))*.30, .065, .08, bright.Alpha(.3+float32(i%4)*.18))
				}
			case "pendolo":
				for i := range 11 {
					ang := float64(i-5) * math.Pi / 16
					line(.26, .5, .26+.23*float32(math.Cos(ang)), .5+.38*float32(math.Sin(ang)), text)
				}
				fill(.50, .28, .34, .08, text)
				fill(.44, .46, .49, .13, bright)
				fill(.50, .69, .37, .07, text)
			}
		default:
			fill(.10, .10, .25, .80, p.ink)
			fill(.39, .10, .24, .80, p.accent)
			fill(.67, .1, .23, .8, p.dim)
		}
	})
}
