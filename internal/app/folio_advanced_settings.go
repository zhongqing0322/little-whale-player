package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

func foliaSettingsPercent(v float64) string {
	if v <= 0 {
		v = 1
	}
	return fmt.Sprintf("%.0f%%", v*100)
}
func foliaSettingsPercentChoices(lo, hi, step int) (labels []string, values []float64) {
	for i := lo; i <= hi; i += step {
		labels = append(labels, fmt.Sprintf("%d%%", i))
		values = append(values, float64(i)/100)
	}
	return
}

// Both the settings dialog and the right-side playback control page edit
// the same normalized, persisted visualizer fields. No legacy duplicate
// scene toggles or second copies of these preferences remain.
func (a *app) foliaAdvancedSettings(k *settingsKit) {
	c, p := k.c, &a.settings.Visualizer
	mode := a.foliaStyle()
	choice := func(key, label, desc, id string, options []foliaChoice, set func(*foliaPlaybackSettings, string)) {
		values := make([]string, len(options))
		for i, o := range options {
			values[i] = o.label
		}
		k.row(label, desc, func() {
			k.choose(key, label, foliaChoiceLabel(options, id), values, func(i int) {
				if i >= 0 && i < len(options) {
					a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { set(v, options[i].id) })
				}
			})
		})
	}
	// A native range control keeps precisely the same numeric limits as
	// the player panel and saves on release, not once per drag frame.
	rangeRow := func(key, label, desc string, value *float64, lo, hi, step float64, unit string) {
		k.row(label, desc, func() {
			ui.Row(c.Key(key)).Gap(8).AlignItems(ui.Center).Children(func() {
				slider := ui.Slider(c.Key("value"), value, lo, hi).Width(156).Step(step).Label(label + "滑杆")
				a.commitSettingsSlider(slider, label)
				display := fmt.Sprintf("%.0f%s", math.Round(*value), unit)
				if unit == "%" {
					display = fmt.Sprintf("%.0f%%", *value*100)
				}
				ui.Text(c, display).FontSize(12).TextColor(k.ink.muted).Width(50).TextAlign(ui.End)
			})
		})
	}
	k.group("播放页专属背景", func() {
		if p.Background == "monet" || k.searching {
			choice("folio-monet-bg-layout", "莫奈背景布局", "背景选择莫奈时使用", p.MonetBGLayout, []foliaChoice{{"full-overlay", "全面叠加"}, {"half-pane-gradient", "半幅渐变"}}, func(v *foliaPlaybackSettings, id string) { v.MonetBGLayout = id })
			k.row("莫奈背景来源", "默认跟随当前曲目封面，也可导入自己的本地静态图片", func() {
				if p.Background != "monet" && p.BackgroundImage == "" {
					k.button("folio-monet-source-unavailable", "先选择莫奈背景", nil, true, false)
					return
				}
				k.choose("folio-monet-bg-source", "莫奈背景来源", foliaChoiceLabel([]foliaChoice{{"cover", "歌曲封面"}, {"custom", "本地图片"}}, p.MonetBGSource), []string{"歌曲封面", "本地图片"}, func(i int) {
					if i == 0 {
						a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.MonetBGSource = "cover" })
					} else if p.BackgroundImage != "" {
						a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.MonetBGSource = "custom" })
					} else {
						a.pickFoliaBackgroundImage()
					}
				})
			})
			k.row("莫奈背景光带", "背景选择莫奈时显示光带", func() { k.toggle("folio-monet-streak", "莫奈背景光带", &p.MonetStreaks, false, nil) })
			k.row("莫奈背景流动", "背景选择莫奈且完整动效开启时生效", func() { k.toggle("folio-monet-drift", "莫奈背景流动", &p.MonetDrift, false, nil) })
		}
		active := p.Background == "url" || p.Background == "monet"
		if active || k.searching {
			k.row("播放页自定义图片", "在莫奈或自定义图片背景中选择本地静态图片，不改变选歌背景。"+a.foliaCustomImageStatus(), func() {
				if k.button("folio-local-image", "选择本地图片", iconAlbum, !active, false).Clicked() {
					a.pickFoliaBackgroundImage()
				}
				if p.BackgroundImage != "" && k.button("folio-clear-image", "清除图片", iconX, false, false).Clicked() {
					a.clearFoliaBackgroundImage()
				}
			})
		}
		if p.ThemeSource == "custom" || k.searching {
			// Custom theme colors are real, independent of the browse
			// accent. A native ColorPicker is available in either host.
			for i, row := range []struct {
				label string
				value *string
			}{{"主文字颜色", &p.CustomPrimary}, {"次文字颜色", &p.CustomSecondary}, {"强调颜色", &p.CustomAccent}, {"背景颜色", &p.CustomBackground}} {
				k.row("播放页"+row.label, "主题来源选择自定义时使用", func() {
					color := ui.Hex(*row.value)
					picker := ui.ColorPicker(c.Key(fmt.Sprintf("folio-custom-color-%d", i)), &color)
					if picker.Changed() {
						hex := hexOf(color)
						a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { *row.value = hex })
					}
				})
			}
		}
	})
	if mode == "monet" || mode == "claddagh" || mode == "pendolo" || k.searching {
		k.group("播放页样式细节", func() {
			k.row("镜像布局", "莫奈、回环、擒纵左右镜像显示", func() { k.toggle("folio-mirror", "启用镜像布局", &p.Mirror, false, nil) })
			if mode == "monet" || k.searching {
				choice("folio-monet-portrait-shape", "莫奈立绘形状", "莫奈样式使用", p.MonetPortraitStyle, []foliaChoice{{"square", "方形"}, {"rectangular", "竖幅"}}, func(v *foliaPlaybackSettings, id string) { v.MonetPortraitStyle = id })
				choice("folio-monet-portrait", "莫奈封面", "莫奈样式中的真实封面", p.Portrait, []foliaChoice{{"cover", "显示"}, {"none", "关闭"}}, func(v *foliaPlaybackSettings, id string) { v.Portrait = id })
				choice("folio-monet-description", "莫奈歌曲简介", "莫奈样式底部歌曲介绍", p.Description, []foliaChoice{{"auto", "自动"}, {"always", "常显"}, {"never", "关闭"}}, func(v *foliaPlaybackSettings, id string) { v.Description = id })
				choice("folio-monet-hanger", "莫奈悬挂装饰", "莫奈立绘的悬挂装饰", p.MonetHanger, []foliaChoice{{"auto", "自动"}, {"always", "常显"}, {"never", "关闭"}}, func(v *foliaPlaybackSettings, id string) { v.MonetHanger = id })
				rangeRow("folio-monet-font", "莫奈字号", "仅莫奈样式", &p.MonetFontScale, .7, 1.5, .05, "%")
				rangeRow("folio-monet-offset", "莫奈立绘横向偏移", "仅莫奈样式", &p.MonetOffset, -150, 0, 1, " px")
				k.row("莫奈声音条动效", "播放中根据实际声音数据显示声波条", func() { k.toggle("folio-monet-audio", "莫奈声音条动效", &p.MonetAudio, false, nil) })
			}
			if mode == "claddagh" || k.searching {
				k.row("回环环轴", "回环样式显示环轴", func() { k.toggle("folio-orbit-axis", "回环环轴", &p.OrbitAxis, false, nil) })
				rangeRow("folio-orbit-radius", "回环半径", "回环样式", &p.OrbitRadius, .5, 1.6, .05, "%")
				rangeRow("folio-orbit-focus", "回环当前行聚焦", "回环样式", &p.OrbitFocus, 0, 1.3, .05, "%")
				rangeRow("folio-orbit-tilt", "回环倾角", "回环样式", &p.OrbitTilt, 0, 75, 1, "°")
			}
			if mode == "pendolo" || k.searching {
				k.row("擒纵时钟封面", "擒纵样式显示封面", func() { k.toggle("folio-clock-cover", "擒纵时钟封面", &p.ClockworkCover, false, nil) })
				choice("folio-clock-gears", "擒纵齿轮", "擒纵样式", p.ClockworkGears, []foliaChoice{{"none", "关闭"}, {"subtle", "微弱"}, {"full", "完整"}}, func(v *foliaPlaybackSettings, id string) { v.ClockworkGears = id })
				k.row("擒纵刻度渐变", "擒纵样式淡化刻度", func() { k.toggle("folio-clock-gradient", "擒纵刻度渐变", &p.ClockworkGradient, false, nil) })
				rangeRow("folio-clock-radius", "擒纵钟盘半径", "擒纵样式", &p.ClockworkRadius, .25, .72, .01, "%")
				rangeRow("folio-clock-arc", "擒纵弧线范围", "擒纵样式", &p.ClockworkArc, 55, 145, 1, "°")
				rangeRow("folio-clock-focus", "擒纵焦点大小", "擒纵样式", &p.ClockworkFocus, 1, 2, .05, "%")
			}
		})
	}
}
