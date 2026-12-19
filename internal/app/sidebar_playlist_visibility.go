package app

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

type sidebarPlaylistRef struct {
	Provider string `json:"provider"`
	Account  string `json:"account"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    string `json:"group,omitempty"`
}

func (r sidebarPlaylistRef) key() string { return r.Provider + ":" + r.Account + ":" + r.ID }
func (s settings) sidebarPlaylistHidden(r sidebarPlaylistRef) bool {
	_, hidden := s.HiddenSidebarPlaylists[r.key()]
	return hidden
}
func (a *app) neteaseSidebarRef(id int64, name string) sidebarPlaylistRef {
	uid := int64(0)
	if a.profile != nil {
		uid = a.profile.UserID
	}
	return sidebarPlaylistRef{Provider: "netease", Account: strconv.FormatInt(uid, 10), ID: strconv.FormatInt(id, 10), Name: name}
}
func (a *app) qqSidebarRef(id int64, name string) sidebarPlaylistRef {
	return sidebarPlaylistRef{Provider: "qqmusic", Account: strconv.FormatInt(a.qql.uid, 10), ID: strconv.FormatInt(id, 10), Name: name}
}
func (a *app) biliSidebarRef(id int64, name string) sidebarPlaylistRef {
	return sidebarPlaylistRef{Provider: "bilibili", Account: strconv.FormatInt(a.bili.profile.UID, 10), ID: strconv.FormatInt(id, 10), Name: name}
}
func localSidebarRef(id, name string) sidebarPlaylistRef {
	return sidebarPlaylistRef{Provider: "local", Account: "profile", ID: id, Name: name}
}
func (a *app) currentSidebarAccount(provider string) string {
	switch provider {
	case "netease":
		return a.neteaseSidebarRef(0, "").Account
	case "qqmusic":
		return a.qqSidebarRef(0, "").Account
	case "bilibili":
		return a.biliSidebarRef(0, "").Account
	default:
		return "profile"
	}
}

// Save before changing the view. A failed write must not pretend the setting persisted.
func (a *app) setSidebarPlaylistVisible(r sidebarPlaylistRef, visible bool) error {
	next := maps.Clone(a.settings.HiddenSidebarPlaylists)
	if next == nil {
		next = map[string]sidebarPlaylistRef{}
	}
	if visible {
		delete(next, r.key())
	} else {
		if r.Group == "" {
			r.Group = "歌单"
			if r.Provider == "bilibili" {
				r.Group = "收藏夹"
			}
		}
		next[r.key()] = r
	}
	candidate := a.settings
	candidate.HiddenSidebarPlaylists = next
	if err := candidate.save(); err != nil {
		a.say("sidebar-list-save", "未能保存侧栏显示设置，请重试")
		return err
	}
	a.settings.HiddenSidebarPlaylists = next
	a.mineSidebar.drag = 0
	a.redraw()
	return nil
}
func (a *app) sidebarPlaylistVisibilityAction(r sidebarPlaylistRef) menuAction {
	return menuAction{label: "从侧栏隐藏", icon: iconEyeOff, do: func() { a.setSidebarPlaylistVisible(r, false) }}
}
func (a *app) visibleNeteaseSidebar(lists []netease.Playlist) []netease.Playlist {
	if len(a.settings.HiddenSidebarPlaylists) == 0 {
		return lists
	}
	out := make([]netease.Playlist, 0, len(lists))
	for _, p := range lists {
		if !a.settings.sidebarPlaylistHidden(a.neteaseSidebarRef(p.ID, p.Name)) {
			out = append(out, p)
		}
	}
	return out
}

type sidebarPlaylistManager struct {
	open                 bool
	query                string
	provider, visibility int
	scroll               ui.ScrollState
}

func sidebarProviderName(provider string) string {
	switch provider {
	case "netease":
		return "网易云音乐"
	case "qqmusic":
		return "QQ 音乐"
	case "bilibili":
		return "bilibili"
	default:
		return "本地歌单"
	}
}
func (a *app) sidebarPlaylistEntries() []sidebarPlaylistRef {
	var entries []sidebarPlaylistRef
	known := map[string]bool{}
	add := func(r sidebarPlaylistRef, group string) {
		r.Group = group
		if !known[r.key()] {
			known[r.key()] = true
			entries = append(entries, r)
		}
	}
	for _, p := range a.mine {
		add(a.neteaseSidebarRef(p.ID, p.Name), "创建的歌单")
	}
	for _, p := range a.saved {
		add(a.neteaseSidebarRef(p.ID, p.Name), "收藏的歌单")
	}
	for _, p := range a.qql.made {
		add(a.qqSidebarRef(p.ID, p.Name), "创建的歌单")
	}
	for _, p := range a.qql.saved {
		add(a.qqSidebarRef(p.ID, p.Name), "收藏的歌单")
	}
	for _, p := range a.bili.folders {
		add(a.biliSidebarRef(p.ID, p.Name), "收藏夹")
	}
	if a.wh.lib != nil {
		for _, p := range a.wh.lib.Playlists() {
			add(localSidebarRef(p.ID, p.Name), "本地歌单")
		}
	}
	// Hidden entries remain recoverable even if that account is signed out or a
	// platform request fails. A fresh loaded entry supplies its current name.
	var missing []sidebarPlaylistRef
	for key, r := range a.settings.HiddenSidebarPlaylists {
		if !known[key] {
			missing = append(missing, r)
		}
	}
	slices.SortFunc(missing, func(a, b sidebarPlaylistRef) int { return strings.Compare(a.key(), b.key()) })
	return append(entries, missing...)
}
func (a *app) openSidebarPlaylistManager() {
	a.sidebarLists.open = true
	a.openSettingsAt(settingsHome)
}
func (a *app) sidebarPlaylistManagement(k *settingsKit) {
	m := &a.sidebarLists
	k.opens("sidebar-playlist-manage", "歌单与收藏夹管理", "歌单与收藏夹管理", "网易云、QQ 音乐、bilibili 和本地歌单；只影响左侧显示，隐藏后可随时恢复", m.open, func() { m.open = !m.open })
	if k.probe {
		return
	}
	drawer(k.c, "sidebar-playlist-manager", m.open, func() {
		a.loadQQPlaylists()
		a.loadBiliFolders()
		c := k.c
		ink := k.ink
		ui.Column(c).Padding(8, 16, 16, 16).Gap(10).Children(func() {
			ui.Text(c, "选择左侧显示的歌单与收藏夹；隐藏不会删除内容，也不影响新建和添加。").FontSize(12).TextColor(ink.muted)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				field := ui.Row(c.Key("list-manager-search")).Height(32).Grow(1).PaddingX(10).Gap(6).Radius(8).Background(ink.hover).AlignItems(ui.Center)
				field.Children(func() {
					ui.Icon(c, iconSearch).Size(14, 14).TextColor(ink.muted)
					if ui.TextInputBase(c.Key("list-manager-query"), &m.query).Grow(1).MinWidth(0).Label("搜索歌单与收藏夹").Placeholder("搜索歌单与收藏夹").FontSize(13).Changed() {
						m.scroll.Y = 0
					}
				})
				if a.segmentedNamed(c.Key("list-manager-visibility"), "显示状态", &m.visibility, "全部", "已显示", "已隐藏") {
					m.scroll.Y = 0
				}
			})
			if a.segmentedNamed(c.Key("list-manager-provider"), "平台筛选", &m.provider, "全部平台", "网易云", "QQ 音乐", "bilibili", "本地") {
				m.scroll.Y = 0
			}
			providers := []string{"", "netease", "qqmusic", "bilibili", "local"}
			provider := providers[min(max(m.provider, 0), len(providers)-1)]
			entries := a.sidebarPlaylistEntries()
			var shown []sidebarPlaylistRef
			query := strings.ToLower(strings.TrimSpace(m.query))
			hiddenN := 0
			for _, r := range entries {
				hidden := a.settings.sidebarPlaylistHidden(r)
				if hidden {
					hiddenN++
				}
				if provider != "" && r.Provider != provider {
					continue
				}
				if m.visibility == 1 && hidden || m.visibility == 2 && !hidden {
					continue
				}
				if query != "" && !strings.Contains(strings.ToLower(r.Name+" "+sidebarProviderName(r.Provider)), query) {
					continue
				}
				shown = append(shown, r)
			}
			ui.Textf(c, "共 %d 项 · 已隐藏 %d 项", len(entries), hiddenN).FontSize(11.5).TextColor(ink.muted)
			ui.Scroll(c.Key("list-manager-items")).Height(320).TrackScroll(&m.scroll).Gap(0).Radius(10).Background(ink.hover.Alpha(0.35)).Children(func() {
				if len(shown) == 0 {
					ui.Text(c, "没有符合条件的歌单或收藏夹").FontSize(12).TextColor(ink.muted).Padding(24, 12)
				}
				for _, entry := range shown {
					r := entry
					hidden := a.settings.sidebarPlaylistHidden(r)
					ui.Row(c.Key(r.key())).MinHeight(58).Padding(8, 12).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							ui.Text(c, r.Name).FontSize(13).FontWeight(500).MaxLines(2)
							detail := sidebarProviderName(r.Provider) + " · " + r.Group
							if r.Account != a.currentSidebarAccount(r.Provider) {
								detail += " · 其他账号 " + r.Account
							}
							if hidden {
								detail += " · 已隐藏"
							}
							ui.Text(c, detail).FontSize(11).TextColor(ink.muted).SingleLine()
						})
						label := "隐藏"
						if hidden {
							label = "恢复显示"
						}
						if settingButton(c.Key("visibility"), ink, label, nil, false, false).Label(label + "：" + r.Name).Clicked() {
							a.setSidebarPlaylistVisible(r, hidden)
						}
					})
				}
			})
			ui.Text(c, "未登录的平台可到「账号与数据」登录；侧栏分组折叠或关闭时，需展开或开启分组查看。").FontSize(11.5).TextColor(ink.muted)
		})
	})
}

// Merge visible-list moves into the full order so hidden playlists keep their slots.
func mergeSidebarPlaylistOrder(full, visible []int64) []int64 {
	wanted := map[int64]bool{}
	for _, id := range visible {
		wanted[id] = true
	}
	out := slices.Clone(full)
	at := 0
	for i, id := range out {
		if wanted[id] && at < len(visible) {
			out[i] = visible[at]
			at++
		}
	}
	if at == len(visible) {
		return out
	}
	return visible
}
