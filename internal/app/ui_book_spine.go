package app

import (
	_ "embed"
	"github.com/egoist/mygo/ui"
)

// Embedded provider marks, not generic symbols and never network resources at
// runtime. See brand/providers/SOURCES.md for source and trademark information.
//
//go:embed brand/providers/bilibili.svg
var bookBiliSVG []byte

//go:embed brand/providers/qqmusic.svg
var bookQQSVG []byte

//go:embed brand/providers/netease.svg
var bookNetSVG []byte

var (
	bookBili    = ui.MustParseSVG(bookBiliSVG)
	bookQQ      = ui.MustParseSVG(bookQQSVG)
	bookNet     = ui.MustParseSVG(bookNetSVG)
	bookSidebar = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16M5.7 9h.2m-.2 3h.2"/>`)
	bookHide    = strokeIcon(`<path d="M3.5 5v14m7.5-11-4 4 4 4M8 12h12.5"/>`)
	bookFold    = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16m7.5-10.5-2.5 2.5 2.5 2.5"/>`)
	bookUnfold  = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16m4.4-10.5 2.5 2.5-2.5 2.5"/>`)
	bookFilter  = strokeIcon(`<path d="M4 6h16M7 12h10m-7 6h4"/>`)
)

func (a *app) bookSourceButton(c *ui.Context, src browseSource, selected bool, g browseNavLayout, tight bool) {
	st, k := &a.browseShell, a.browsePaper()
	s := browseSources[src]
	captions := !a.settings.BrowseIconsOnly
	height := bookPrimaryHeight(tight, !captions)
	size := bookPrimaryIconSize(tight, !captions)
	bw := min(g.rail-8, float32(55))
	tip := s.name
	if src == browseBilibili && selected && a.route.page == pageBiliFolder {
		tip = "哔哩哔哩 · 查看全部收藏夹"
	}
	online := src == browseQQ || src == browseNetease
	personal := false
	if online && selected && !a.settings.BrowseWall {
		_, personal = a.personalOnlinePlaylist(a.route)
	}
	// From a provider's search/recommendation/feature, the primary
	// entry is a return to its personal library, not an unrelated
	// collapse. From a real classic playlist re-click still folds.
	returnLibrary := online && selected && a.route != browseLanding(src) &&
		(a.settings.BrowseWall || !personal)
	if src == browseLocal && selected && a.route != browseLanding(src) {
		returnLibrary = a.settings.BrowseWall || a.route != (route{page: pageWhaleLibrary})
	}
	if returnLibrary {
		tip = s.name + " · 返回我的歌单"
		if a.settings.BrowseWall {
			tip = s.name + " · 查看全部歌单"
		}
		if src == browseLocal && !a.settings.BrowseWall {
			tip = s.name + " · 返回全部歌曲"
		}
	}
	// A native element can have only one tooltip attachment. Resolve
	// the action's current hint before attaching it once.
	b := ui.ButtonBase(c).Width(bw).Height(height).Shrink(0).Center().Radius(8).
		Label("曲库来源：" + s.name).Tooltip(tip)
	bg, ink := ui.Transparent, k.graphite
	if selected {
		bg, ink = k.accent.Alpha(.095), k.ink
	} else if b.Hovered() {
		bg, ink = k.wash, k.ink
	}
	b.Background(b.AnimateColor("source", bg, motionHover))
	b.Children(func() {
		if selected {
			ui.Box(c).Absolute().Left(0).Top((height-16)/2).Size(2, 16).Radius(1).Background(k.accent)
		}
		ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
			if src == browseLocal {
				// Use the exact light/dark Whale mark already used by
				// sidebarBrand, not the installer icon or a redrawn glyph.
				logo := sidebarLightIcon
				if a.pal.dark {
					logo = sidebarDarkIcon
				}
				ui.Image(c, logo()).Size(size, size).Fit(ui.Contain)
			} else {
				ui.Image(c, s.icon).Size(size, size)
			}
			if captions && !tight {
				ui.Text(c, s.short).FontSize(10).FontWeight(610).SingleLine().TextColor(ink)
			}
		})
	})
	if b.Clicked() {
		// During a slow route preflight an old source remains displayed
		// and operable. Tapping it cancels the pending provider change;
		// it is not a fold action for the provider already being loaded.
		selected = selected && (st.turn.phase != 3 || src == browseSourceFor(a.route))
		if src == browseBilibili {
			a.openBiliBookSource(selected)
			return
		}
		if selected && !returnLibrary {
			st.folded = !st.folded
		} else {
			if !returnLibrary && !a.settings.BrowseWall && !a.wallSearchRouteActive() {
				st.folded = false
			}
			st.scroll = ui.ScrollState{}
			a.open(browseLanding(src))
		}
	}
}

// Keep the five primary entries airy on taller windows while always
// reserving room for the independent controls anchored at the bottom.
func bookRailGap(h float32, iconsOnly bool) float32 {
	tight := h < 625
	padTop, buttonH, toolH := float32(21), float32(55), float32(33)
	if tight {
		padTop, toolH = 8, 28
	}
	if tight || iconsOnly {
		buttonH = 38
	}
	if !iconsOnly && h >= 680 {
		toolH = 39
	}
	gap := min(float32(18), max(5, (h-420)*.04))
	if h >= 480 {
		// Fold button incl margins (38), two rules incl margins (26),
		// 12px bottom inset, and 12px minimum breathing room before tools.
		reserved := padTop + 12 + 38 + 26 + 5*buttonH + 4*toolH + 12
		gap = min(gap, max(0, (h-reserved)/4))
	}
	return gap
}

// Search is an independent top-level destination, on equal footing with
// the music providers. The secondary rail never repeats this entry.
func (a *app) bookSearchButton(c *ui.Context, g browseNavLayout, tight, selected bool) {
	k := a.browsePaper()
	captions := !a.settings.BrowseIconsOnly
	height := bookPrimaryHeight(tight, !captions)
	size := bookPrimaryIconSize(tight, !captions)
	b := ui.ButtonBase(c).Width(min(g.rail-8, float32(55))).Height(height).Shrink(0).Radius(8).Center().
		Label("搜索歌曲").Tooltip("搜索歌曲 · Ctrl+F")
	ink, bg := k.graphite, ui.Transparent
	if selected {
		ink, bg = k.accent, k.accent.Alpha(.095)
	} else if b.Hovered() {
		ink, bg = k.ink, k.wash
	}
	b.Background(b.AnimateColor("source", bg, motionHover))
	b.Children(func() {
		if selected {
			ui.Box(c).Absolute().Left(0).Top((height-16)/2).Size(2, 16).Radius(1).Background(k.accent)
		}
		ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
			ui.Icon(c, iconSearch).Size(size, size).TextColor(ink)
			if captions && !tight {
				ui.Text(c, "搜索").FontSize(10).FontWeight(610).SingleLine().TextColor(ink)
			}
		})
	})
	if b.Clicked() {
		a.openWallSongSearch()
	}
}

func bookPrimaryHeight(tight, iconsOnly bool) float32 {
	if tight || iconsOnly {
		return 38
	}
	return 55
}

// Refine the visual scale, not the rail geometry: the existing 38/55
// DIP hit targets and spacing stay exactly the same. All provider art,
// search and statistics use a common 20% larger compact glyph.
func bookPrimaryIconSize(tight, iconsOnly bool) float32 {
	if tight || iconsOnly {
		return 24
	}
	return 28
}

const bookRailControlIconSize float32 = 20
const bookRailCaptionIconSize float32 = 19

func (a *app) bookStatsButton(c *ui.Context, g browseNavLayout, tight, selected bool) {
	k := a.browsePaper()
	captions := !a.settings.BrowseIconsOnly && !tight
	height := bookPrimaryHeight(tight, a.settings.BrowseIconsOnly)
	size := bookPrimaryIconSize(tight, a.settings.BrowseIconsOnly)
	b := ui.ButtonBase(c).Width(min(g.rail-8, float32(55))).Height(height).Shrink(0).Radius(8).Center().
		Label("统计").Tooltip("听歌统计")
	ink, bg := k.graphite, ui.Transparent
	if selected {
		ink, bg = k.accent, k.accent.Alpha(.095)
	} else if b.Hovered() {
		ink, bg = k.ink, k.wash
	}
	b.Background(b.AnimateColor("source", bg, motionHover))
	b.Children(func() {
		if selected {
			ui.Box(c).Absolute().Left(0).Top((height-16)/2).Size(2, 16).Radius(1).Background(k.accent)
		}
		ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
			ui.Icon(c, iconCharts).Size(size, size).TextColor(ink)
			if captions {
				ui.Text(c, "统计").FontSize(10).FontWeight(610).SingleLine().TextColor(ink)
			}
		})
	})
	if b.Clicked() {
		dst := route{page: pageWhaleStats}
		if a.route != dst {
			a.open(dst)
		}
	}
}

// The primary and secondary footer share the actual icon height, even
// when the user opts into captions or uses a short window.
func bookToolHeight(compact bool, h float32, iconsOnly bool) float32 {
	if h >= 680 && !iconsOnly {
		return 39
	}
	if compact {
		return 28
	}
	return 33
}

// Label visibility remains a compatible saved presentation preference,
// not another menu in the primary navigation.
func (a *app) setBookIconsOnly(v bool) {
	s := &a.settings
	s.BrowseIconsOnly = v
	if err := s.save(); err != nil {
		a.say("browse-rail", "侧栏样式已切换，但无法保存偏好")
	}
	a.redraw()
}
func (a *app) bookTools(c *ui.Context, compact bool, h float32) {
	k := a.browsePaper()
	captions := h >= 680 && !a.settings.BrowseIconsOnly
	tool := func(key, label, short, tip string, icon *ui.SVG) ui.Element {
		if !captions {
			return iconButton(c.Key(key), icon, bookRailControlIconSize, k.graphite, label).Size(35, bookToolHeight(compact, h, a.settings.BrowseIconsOnly)).Tooltip(tip)
		}
		b := ui.ButtonBase(c.Key(key)).Size(43, 39).Shrink(0).Radius(6).Center().Label(label).Tooltip(tip)
		if b.Hovered() {
			b.Background(k.wash)
		}
		b.Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(1).Children(func() {
				ui.Icon(c, icon).Size(bookRailCaptionIconSize, bookRailCaptionIconSize).TextColor(k.graphite)
				ui.Text(c, short).FontSize(9).FontWeight(550).TextColor(k.caption).SingleLine()
			})
		})
		return b
	}
	theme := tool("color", "外观与主题色", "配色", "外观与主题色", appearanceIcon(a.settings.Appearance))
	if theme.Clicked() {
		a.showAppearanceMenu(c, theme)
	}
	label := "切换到封面墙模式"
	if a.settings.BrowseWall {
		label = "切换到常规模式"
	}
	mode := tool("rail-mode", label, "视图", label, bookSidebar)
	if mode.Clicked() {
		a.chooseBrowseMode(!a.settings.BrowseWall)
	}
	gear := tool("tools", "书脊设置", "设置", "设置", iconSettings)
	a.mk.gear = gear.Bounds()
	if gear.Clicked() {
		a.growFrom("settings", gear, 14)
		a.openSettings()
	}
	hide := tool("hide", "完全收起书脊", "隐藏", "完全收起书脊 · 从窗口边缘可恢复", bookHide)
	if hide.Clicked() {
		a.browseShell.hidden = true
		a.redraw()
	}
}
