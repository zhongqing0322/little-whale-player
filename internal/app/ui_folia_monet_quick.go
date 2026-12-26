package app

import "github.com/egoist/mygo/ui"

// The reference attaches these compact affordances to the selected
// Monet visualizer and background only. Each button controls a real
// renderer setting; none simulates a waveform or requests a theme AI.
var (
	foliaMonetDescriptionIcon = strokeIcon(`<path d="M4 5h16M4 10h10M4 15h16M4 20h10"/>`)
	foliaMonetMoveIcon        = strokeIcon(`<path d="M12 2v20M2 12h20m-13-7 3-3 3 3m-6 14 3 3 3-3M5 9l-3 3 3 3m14-6 3 3-3 3"/>`)
	foliaMonetColumnsIcon     = strokeIcon(`<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M9 4v16M15 4v16"/>`)
	foliaMonetWindIcon        = strokeIcon(`<path d="M3 8h12a3 3 0 1 0-3-3M3 12h16a2.5 2.5 0 1 0-2.5-2.5M3 16h9a3 3 0 1 1-3 3"/>`)
)

var foliaMonetVisibility = []foliaChoice{{"auto", "自动"}, {"always", "常显"}, {"never", "隐藏"}}

func foliaQuickToggle(c *ui.Context, p npImmersiveChromeLook, glyph *ui.SVG, tip string, active bool) ui.Element {
	b := ui.ButtonBase(c).Size(27, 27).Center().Radius(7).Label(tip).Tooltip(tip).FocusRing(true)
	fg := p.dim
	b.Background(p.hover)
	if active {
		b.Background(p.accent.Alpha(.08)).Border(.75, p.accent.Alpha(.52))
		fg = p.accent
	}
	if b.Hovered() {
		b.Background(p.ink.Alpha(.12))
	}
	b.Children(func() { ui.Icon(c, glyph).Size(14, 14).TextColor(fg) })
	return b
}

func foliaQuickChip(c *ui.Context, p npImmersiveChromeLook, text, tip string, disabled bool) ui.Element {
	b := ui.ButtonBase(c).Height(27).PaddingX(8).Radius(7).Center().Label(tip).Tooltip(tip).
		Disabled(disabled).FocusRing(!disabled).Background(p.hover)
	fg := p.dim
	if disabled {
		b.Opacity(.48)
	} else if b.Hovered() {
		b.Background(p.ink.Alpha(.12))
		fg = p.ink
	}
	b.Children(func() { ui.Text(c, text).FontSize(11.5).TextColor(fg).SingleLine() })
	return b
}

func (a *app) foliaMonetStyleQuick(c *ui.Context, p npImmersiveChromeLook) {
	if a.foliaStyle() != "monet" {
		return
	}
	v := &a.settings.Visualizer
	ui.Row(c).Height(28).Shrink(0).Gap(4).PaddingX(2).Justify(ui.End).AlignItems(ui.Center).Children(func() {
		desc := v.Description
		if b := foliaQuickToggle(c.Key("monet-description"), p, foliaMonetDescriptionIcon, "歌曲简介："+foliaChoiceLabel(foliaMonetVisibility, desc), desc != "never"); b.Clicked() {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Description = foliaChoiceCycle(foliaMonetVisibility, desc, 1) })
		}
		hanger := v.MonetHanger
		if b := foliaQuickToggle(c.Key("monet-hanger"), p, foliaMonetMoveIcon, "立绘拖动条："+foliaChoiceLabel(foliaMonetVisibility, hanger), hanger != "never"); b.Clicked() {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.MonetHanger = foliaChoiceCycle(foliaMonetVisibility, hanger, 1) })
		}
		label := "音频可视化：关闭"
		if v.MonetAudio {
			label = "音频可视化：开启"
		}
		if b := foliaQuickToggle(c.Key("monet-audio"), p, iconWave, label, v.MonetAudio); b.Clicked() {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.MonetAudio = !v.MonetAudio })
		}
	})
}

func (a *app) foliaMonetBackgroundQuick(c *ui.Context, p npImmersiveChromeLook) {
	v := &a.settings.Visualizer
	if v.Background != "monet" {
		return
	}
	ui.Row(c).Height(28).Shrink(0).Gap(4).PaddingX(2).Justify(ui.End).AlignItems(ui.Center).Children(func() {
		full := v.MonetBGLayout == "full-overlay"
		layout := "半屏渐变"
		if full {
			layout = "全屏叠色"
		}
		if b := foliaQuickChip(c.Key("monet-layout"), p, layout, "背景布局："+layout, false); b.Clicked() {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) {
				if full {
					v.MonetBGLayout = "half-pane-gradient"
				} else {
					v.MonetBGLayout = "full-overlay"
				}
			})
		}
		custom := v.MonetBGSource == "custom" && v.BackgroundImage != ""
		source := "封面"
		if custom {
			source = "自定义图片"
		}
		if b := foliaQuickChip(c.Key("monet-source"), p, source, "莫奈背景来源："+source, v.BackgroundImage == ""); b.Clicked() {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) {
				if custom {
					v.MonetBGSource = "cover"
				} else if v.BackgroundImage != "" {
					v.MonetBGSource = "custom"
				}
			})
		}
		streakLabel := "背景光柱：关闭"
		if v.MonetStreaks {
			streakLabel = "背景光柱：开启"
		}
		if b := foliaQuickToggle(c.Key("monet-streak"), p, foliaMonetColumnsIcon, streakLabel, v.MonetStreaks); b.Clicked() {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.MonetStreaks = !v.MonetStreaks })
		}
		driftLabel := "背景漂移：关闭"
		if v.MonetDrift {
			driftLabel = "背景漂移：开启"
		}
		if b := foliaQuickToggle(c.Key("monet-drift"), p, foliaMonetWindIcon, driftLabel, v.MonetDrift); b.Clicked() {
			a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.MonetDrift = !v.MonetDrift })
		}
	})
}
