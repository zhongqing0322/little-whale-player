package app

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The listener customizes the second-level book directory by provider.
// Primary sources, search, statistics, and application actions are fixed.
// The same saved second-level preferences drive both browsing modes.
type sideItem struct {
	id, label string
	icon      *ui.SVG
	source    browseSource
	group     bool
	fixed     bool
}

// IDs stay compatible with earlier settings files. Their default order
// within each source is the existing shared book order, not the flat
// sidebar of the pre-book application.
var sideItems = []sideItem{
	{id: "whale-local", label: "全部歌曲", icon: iconNote, source: browseLocal},
	{id: "whale-favorites", label: "我喜欢的音乐", icon: iconHeart, source: browseLocal},
	{id: "whale-recent", label: "最近播放", icon: iconHistory, source: browseLocal},
	{id: "recent", label: "本机播放记录", icon: iconHistory, source: browseLocal},
	{id: "downloads", label: "下载歌曲", icon: iconDownload, source: browseLocal},
	{id: "local", label: "本地文件夹", icon: iconFolder, source: browseLocal},
	{id: "whale-lists", label: "本地歌单", icon: iconNote, source: browseLocal, group: true},
	// Old saved IDs remain readable, but statistics now has one fixed
	// primary button and cannot be hidden/reordered as a directory row.
	{id: "whale-stats", label: "统计", icon: iconCharts, source: browseLocal, fixed: true},
	{id: "bilibili-folders", label: "bilibili · 收藏夹", icon: iconNote, source: browseBilibili, group: true},
	{id: "qq-mine", label: "QQ 音乐 · 我的歌单", icon: iconNote, source: browseQQ, group: true},
	{id: "qq-saved", label: "QQ 音乐 · 收藏歌单", icon: iconNote, source: browseQQ, group: true},
	{id: "home", label: "为你推荐", icon: iconHome, source: browseNetease},
	{id: "charts", label: "排行榜", icon: iconCharts, source: browseNetease},
	{id: "fm", label: "私人 FM", icon: iconRadio, source: browseNetease},
	{id: "podcasts", label: "播客", icon: iconPodcast, source: browseNetease},
	{id: "cloud", label: "音乐云盘", icon: iconCloud, source: browseNetease},
	{id: "mine", label: "网易云 · 我的歌单", icon: iconNote, source: browseNetease, group: true},
	{id: "saved", label: "网易云 · 收藏歌单", icon: iconNote, source: browseNetease, group: true},
	{id: "albums", label: "我的专辑", icon: iconAlbum, source: browseNetease, group: true},
}

const bookNavVersion = 1

// Before this version the automatic hidden defaults for these six
// entries had no effect on the visible book. Keep that visible default
// on first migration; preserve previously effective and additional
// hidden preferences. Subsequent explicit choices need no migration.
func (s *settings) migrateBookNavigation() {
	if s.BookNavVersion >= bookNavVersion {
		return
	}
	s.SideHidden = slices.DeleteFunc(slices.Clone(s.SideHidden), func(id string) bool {
		switch id {
		case "home", "fm", "charts", "cloud", "downloads", "local", "whale-stats":
			return true
		}
		return false
	})
	s.BookNavVersion = bookNavVersion
}

// bookSideIDs is the actual customizable directory, not the old flat list.
func (s settings) bookSideIDs(src browseSource) []string {
	var ids []string
	for _, id := range s.sideOrder() {
		it, ok := sideItemOf(id)
		if ok && !it.fixed && it.source == src {
			ids = append(ids, id)
		}
	}
	return ids
}

// sideItemOf returns the item of id.
func sideItemOf(id string) (sideItem, bool) {
	for _, it := range sideItems {
		if it.id == id {
			return it, true
		}
	}
	return sideItem{}, false
}

// sideOrder returns the ids of all the sidebar's items in the order the
// listener chose, those it never knew of (added since) where they come
// by default, after the one before them.
func (s settings) sideOrder() []string {
	var out []string
	for _, id := range s.SideOrder {
		if _, ok := sideItemOf(id); ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for i, it := range sideItems {
		if slices.Contains(out, it.id) {
			continue
		}
		at := 0
		if i > 0 {
			at = slices.Index(out, sideItems[i-1].id) + 1
		}
		out = slices.Insert(out, at, it.id)
	}
	return out
}

// sideOn reports whether the sidebar shows id.
func (s settings) sideOn(id string) bool {
	if it, ok := sideItemOf(id); ok && it.fixed {
		return true
	}
	return !slices.Contains(s.SideHidden, id)
}

// sideFolded reports whether the group id starts folded.
func (s settings) sideFolded(id string) bool { return slices.Contains(s.SideFolded, id) }

// sideFold folds the groups as the settings start them.
func (a *app) sideFold() {
	s := &a.settings
	a.mineCollapsed, a.savedCollapsed, a.albumsCollapsed = s.sideFolded("mine"), s.sideFolded("saved"), s.sideFolded("albums")
	a.whaleListsCollapsed = s.sideFolded("whale-lists")
	a.qqMineCollapsed, a.qqSavedCollapsed = s.sideFolded("qq-mine"), s.sideFolded("qq-saved")
	a.bili.collapsed = s.sideFolded("bilibili-folders")
}

// setSideShown shows id in the sidebar, or hides it.
func (a *app) setSideShown(id string, on bool) {
	s := &a.settings
	s.SideHidden = slices.DeleteFunc(slices.Clone(s.SideHidden), func(x string) bool { return x == id })
	if !on {
		if it, ok := sideItemOf(id); ok && it.fixed {
			return
		}
		s.SideHidden = append(s.SideHidden, id)
	}
	a.changed()
}

// setSideFolded has the group id start folded, or open; it folds or opens
// now too.
func (a *app) setSideFolded(id string, folded bool) {
	s := &a.settings
	s.SideFolded = slices.DeleteFunc(slices.Clone(s.SideFolded), func(x string) bool { return x == id })
	if folded {
		s.SideFolded = append(s.SideFolded, id)
	}
	switch id {
	case "bilibili-folders":
		a.bili.collapsed = folded
	case "whale-lists":
		a.whaleListsCollapsed = folded
	case "qq-mine":
		a.qqMineCollapsed = folded
	case "qq-saved":
		a.qqSavedCollapsed = folded
	case "mine":
		a.mineCollapsed = folded
	case "saved":
		a.savedCollapsed = folded
	case "albums":
		a.albumsCollapsed = folded
	}
	a.changed()
}

// Reorder only the visible customizable rows of this source. Hidden
// rows retain their places and another source (or primary control)
// cannot be moved by a malformed or cross-source drag.
func (a *app) sideReorder(src browseSource, shown []string) {
	want := slices.DeleteFunc(a.settings.bookSideIDs(src), func(id string) bool { return !a.settings.sideOn(id) })
	if len(want) != len(shown) {
		return
	}
	for _, id := range want {
		if !slices.Contains(shown, id) {
			return
		}
	}
	order := a.settings.sideOrder()
	k := 0
	for i, id := range order {
		if slices.Contains(want, id) {
			order[i] = shown[k]
			k++
		}
	}
	a.settings.SideOrder = order
	a.changed()
}

// sideList lists the sidebar's entries and groups as the settings have
// them; the search results, while there are some, after the entries before
// the first group.
func (a *app) sideList(c *ui.Context) {
	searched := false
	search := func() {
		if !searched && a.searched.query != "" {
			a.navItem(c, iconSearch, "搜索结果", a.searched)
		}
		searched = true
	}
	for _, id := range a.settings.sideOrder() {
		if !a.settings.sideOn(id) {
			continue
		}
		it, _ := sideItemOf(id)
		if it.group {
			search()
		}
		switch id {
		case "bilibili-folders":
			a.biliSidebar(c.Key(id), it.label)
		case "home":
			a.navItem(c, it.icon, it.label, route{page: pageHome})
		case "fm":
			a.navItem(c, it.icon, it.label, route{page: pageFM})
		case "charts":
			a.navItem(c, it.icon, it.label, route{page: pageCharts})
		case "podcasts":
			a.navItem(c, it.icon, it.label, route{page: pagePodcasts})
		case "downloads":
			a.navItem(c, it.icon, it.label, route{page: pageDownloads})
		case "whale-local":
			a.navItem(c, it.icon, it.label, route{page: pageWhaleLibrary})
		case "whale-favorites":
			a.navItem(c, it.icon, it.label, route{page: pageWhaleFavorites})
		case "whale-recent":
			a.navItem(c, it.icon, it.label, route{page: pageWhaleRecent})
		case "whale-stats":
			a.navItem(c, it.icon, it.label, route{page: pageWhaleStats})
		case "qq-mine":
			a.loadQQPlaylists()
			a.qqSidebarPlaylists(c.Key(id), it.label, a.qql.made, &a.qqMineCollapsed, func() { a.editQQPlaylist(0, "") })
		case "qq-saved":
			a.loadQQPlaylists()
			a.qqSidebarPlaylists(c.Key(id), it.label, a.qql.saved, &a.qqSavedCollapsed)
		case "whale-lists":
			a.whalePlaylistGroup(c, it.label, &a.whaleListsCollapsed)
		case "local":
			a.navItem(c, it.icon, it.label, route{page: pageLocal})
		case "recent":
			a.navItem(c, it.icon, it.label, route{page: pageRecent})
		case "cloud":
			if a.profile != nil {
				a.navItem(c, it.icon, it.label, route{page: pageCloud})
			}
		case "mine":
			a.myPlaylists(c.Key(id), it.label, a.mine, true, &a.mineCollapsed)
		case "saved":
			a.myPlaylists(c.Key(id), it.label, a.saved, false, &a.savedCollapsed)
		case "albums":
			a.myAlbumsSection(c)
		}
	}
	search()
}

// sideMenu is the menu a right press on the sidebar opens: over the entry
// or group label, if any, to hide it, or fold it by default; and to edit
// the sidebar.
func (a *app) sideMenu(label string) [][]menuAction {
	edit := menuAction{label: "编辑侧栏…", icon: iconSettings, do: a.editSidebar}
	var it sideItem
	for _, x := range sideItems {
		if x.label == label || x.id == "whale-local" && label == "本地音乐" ||
			x.id == "cloud" && label == "我的音乐云盘" {
			it = x
		}
	}
	if it.id == "" {
		return [][]menuAction{{edit}}
	}
	var mine []menuAction
	if it.id == "bilibili-folders" {
		mine = append(mine, menuAction{label: "查看全部收藏夹", icon: iconNote, do: func() { a.open(route{page: pageBilibili}) }}, menuAction{label: "刷新收藏夹", icon: iconRefresh, do: func() { a.bili.loaded = false; a.bili.err = ""; a.loadBiliFolders() }})
	}
	if !it.fixed {
		id := it.id
		mine = append(mine, menuAction{label: "从侧栏隐藏「" + it.label + "」", icon: iconEyeOff, do: func() {
			a.setSideShown(id, false)
			a.toast = "已隐藏「" + it.label + "」，可在侧栏右键「编辑侧栏」里加回来"
		}})
	}
	if it.group {
		id, folded := it.id, a.settings.sideFolded(it.id)
		label, icon := "默认收起", iconUp
		if folded {
			label, icon = "默认展开", iconDown
		}
		mine = append(mine, menuAction{label: label, icon: icon, do: func() { a.setSideFolded(id, !folded) }})
	}
	if len(mine) == 0 {
		return [][]menuAction{{edit}}
	}
	return [][]menuAction{mine, {edit}}
}

// editSidebar opens the settings where the sidebar's contents are, their
// list open.
func (a *app) editSidebar() {
	a.sideDrawer = true
	a.sideSort = sideSort{source: browseSourceFor(a.route)}
	a.openSettingsAt(settingsHome)
}

// sideSummary names what the sidebar shows, and how many are hidden.
func (a *app) sideSummary() string {
	var hidden []string
	for _, id := range a.settings.sideOrder() {
		if it, ok := sideItemOf(id); ok && !it.fixed && !a.settings.sideOn(id) {
			hidden = append(hidden, it.label)
		}
	}
	if len(hidden) == 0 {
		return "全部显示 · 按曲库来源隐藏、排序或默认收起分组"
	}
	return "已隐藏：" + strings.Join(hidden, "、")
}

// sideSettings is the sidebar's row in the settings, whose button opens
// the list of what it shows under it, as the calendar's does.
func (a *app) sideSettings(k *settingsKit) {
	c := k.c
	open := a.sideDrawer
	label := "管理"
	if open {
		label = "收起"
	}
	k.opens("side-manage", label+"侧栏内容", "二级导航内容", a.sideSummary(), open, func() {
		a.sideDrawer = !open
		if a.sideDrawer {
			a.sideSort = sideSort{source: browseSourceFor(a.route)}
		}
	})
	if k.probe {
		return
	}
	drawer(c, "side-drawer", open, func() {
		ui.Box(c).Padding(0, 20, 16, 20).Children(func() { a.sideManager(c, k.ink) })
	})
}

// sideSort is a row of the sidebar's list being dragged to a new place.
type sideSort struct {
	source   browseSource
	id       string
	dragging bool
	dy       float32
}

// sideManager is what the sidebar shows: the items shown, in their order,
// each dragged by its row to a new place, the others making room, each
// with a button that hides it (为你推荐 none), the groups a switch that
// folds them at the start; and those hidden, each with a button that shows
// it again, after the rest. As the calendar's (deckManager).
func (a *app) sideManager(c *ui.Context, ink paneInk) {
	s := &a.settings
	d := &a.sideSort
	source := int(d.source)
	if a.segmentedNamed(c.Key("source"), "二级导航来源", &source, "本地", "B站", "QQ音乐", "网易云") {
		*d = sideSort{source: browseSource(source)}
	}
	src := d.source
	var shown, hidden []string
	for _, id := range s.bookSideIDs(src) {
		if s.sideOn(id) {
			shown = append(shown, id)
		} else {
			hidden = append(hidden, id)
		}
	}
	caption := func(words string) {
		ui.Text(c, words).FontSize(12).FontWeight(600).TextColor(ink.muted).Margin(10, 0, 4, 4)
	}
	words := func(it sideItem) {
		ui.Icon(c, it.icon).Size(16, 16).TextColor(ink.muted).Shrink(0)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, it.label).FontSize(13.5).FontWeight(600).TextColor(ink.text).SingleLine()
			desc := "入口"
			switch {
			case it.fixed:
				desc = "入口 · 始终显示"
			case it.group:
				desc = "歌单分组"
			}
			ui.Text(c, desc).FontSize(12).TextColor(ink.muted).SingleLine()
		})
	}
	const rowH, rowGap = float32(52), float32(6)
	const step = rowH + rowGap
	if d.dragging && !slices.Contains(shown, d.id) {
		d.dragging = false
	}
	from, to := -1, -1
	if d.dragging {
		from = slices.Index(shown, d.id)
		to = max(0, min(len(shown)-1, from+int(math.Round(float64(d.dy/step)))))
	}
	slot := func(i int) int {
		switch {
		case from < 0 || i == from:
			return i
		case from < i && i <= to:
			return i - 1
		case to <= i && i < from:
			return i + 1
		}
		return i
	}
	glide := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.15}}
	row := func(i int, id string) {
		it, _ := sideItemOf(id)
		r := ui.Row(c.Key(id)).Absolute().Top(0).Left(0).Right(0).Height(rowH).Gap(10).Padding(6, 8, 6, 8).Radius(14).
			Background(ink.hover).AlignItems(ui.Center).Label("拖动排序 " + it.label).Cursor(ui.CursorGrab)
		dragged := d.dragging && d.id == id
		if _, dy, ok := r.Dragged(); ok {
			if !d.dragging || d.id != id {
				*d = sideSort{source: src, id: id, dragging: true}
			}
			d.dy += dy
			dragged = true
		}
		if _, _, ok := r.DragEnded(); ok && d.dragging && d.id == id {
			start := slices.Index(shown, id)
			end := max(0, min(len(shown)-1, start+int(math.Round(float64(d.dy/step)))))
			if start >= 0 && end != start {
				moved := slices.Delete(slices.Clone(shown), start, start+1)
				moved = slices.Insert(moved, end, id)
				a.sideReorder(src, moved)
			}
			d.dragging, dragged = false, false
		}
		pose := ui.Pose{Y: float32(slot(i)) * step}
		if dragged {
			lo, hi := -float32(i)*step-6, float32(len(shown)-1-i)*step+6
			pose = ui.Pose{Y: float32(i)*step + max(lo, min(hi, d.dy)), Scale: 1.02}
			lifted := ui.Hex("#ffffff")
			if a.pal.dark {
				lifted = ui.Hex("#323238")
			}
			r.Cursor(ui.CursorGrabbing).Shadow(0, 10, 24, -8, ui.RGBA(0, 0, 0, 0.35)).Background(lifted)
			r.AnimatePose(pose, ui.Animation{Spring: ui.SpringOptions{Duration: 70 * time.Millisecond}})
		} else {
			r.AnimatePose(pose, glide)
		}
		r.Children(func() {
			ui.Box(c).Size(14, 20).Shrink(0).Draw(func(p *ui.Painter, b ui.Rect) {
				for x := range 2 {
					for y := range 3 {
						p.Fill(ui.Rect{X: b.X + 3 + float32(x)*6, Y: b.Y + 3 + float32(y)*6, W: 2.5, H: 2.5}, ink.faint, 1.25)
					}
				}
			})
			words(it)
			if it.group {
				folded := s.sideFolded(id)
				ui.Text(c, "默认收起").FontSize(12).TextColor(ink.muted).Shrink(0)
				if settingSwitch(c.Key("fold"), &folded).Label("默认收起 " + it.label).Changed() {
					a.setSideFolded(id, folded)
				}
			}
			if !it.fixed && iconButton(c.Key("hide"), iconEyeOff, 16, ink.muted, "隐藏 "+it.label).Clicked() {
				a.setSideShown(id, false)
			}
		})
	}
	ui.Column(c.Key(src)).Gap(6).Children(func() {
		caption("只调整当前来源的二级导航；一级入口、导入、登录与每日推荐固定")
		caption("显示中 · 拖动调整此来源的顺序")
		ui.Box(c.Key("shown")).Height(max(0, float32(len(shown))*step-rowGap)).Children(func() {
			for i, id := range shown {
				if !(d.dragging && d.id == id) {
					row(i, id)
				}
			}
			if from >= 0 {
				row(from, d.id)
			}
		})
		if src == browseLocal {
			a.whalePlaylistOrder(c, ink, caption)
		}
		if len(hidden) > 0 {
			caption("已隐藏")
			for _, id := range hidden {
				it, _ := sideItemOf(id)
				ui.Row(c.Key(id)).Height(rowH).Gap(10).Padding(6, 8, 6, 8).Radius(14).Background(ink.hover).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(14, 20).Shrink(0)
					words(it)
					if settingButton(c.Key("show"), ink, "显示", iconPlus, false, false).Label("显示 " + it.label).Clicked() {
						a.setSideShown(id, true)
					}
				})
			}
		}
	})
}

var iconEyeOff = strokeIcon(`<path d="M10.7 5.1A10 10 0 0 1 12 5c5 0 9 4.5 10 7-.4 1-1.2 2.3-2.3 3.5"/><path d="M6.6 6.6C4.4 8 2.8 10.1 2 12c1 2.5 5 7 10 7 1.9 0 3.6-.6 5.1-1.5"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/><path d="M3 3l18 18"/>`)
