package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

type qqPlaylistEdit struct {
	open, busy bool
	id         int64
	name, err  string
	remove     *netease.Track
	removeList bool
	unfavorite bool
}

func (l *qqLib) editablePlaylist(id int64) bool {
	for _, list := range l.made {
		if list.ID == id {
			return list.Editable
		}
	}
	return false
}

func (a *app) editQQPlaylist(id int64, name string) {
	if qqName == "" || a.qql.edit.busy || id != 0 && !a.qql.editablePlaylist(id) {
		return
	}
	a.qql.edit = qqPlaylistEdit{open: true, id: id, name: name}
}

func (a *app) qqPlaylistEditDialog(c *ui.Context) {
	e := &a.qql.edit
	a.dialog(c, "qq-playlist-edit", .35, &e.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(400)
		title, action := "新建 QQ 音乐歌单", "保存"
		switch {
		case e.unfavorite:
			title, action = "取消收藏 QQ 音乐歌单", "取消收藏"
		case e.removeList:
			title, action = "删除 QQ 音乐歌单", "删除歌单"
		case e.remove != nil:
			title, action = "从 QQ 音乐歌单移出", "移出"
		case e.id != 0:
			title = "重命名 QQ 音乐歌单"
		}
		dialogHeader(c, a.inkOn(false), title, "", func() { e.open = false })
		name := strings.TrimSpace(e.name)
		ui.Column(c).Padding(0, 24).Gap(8).Children(func() {
			if e.removeList || e.unfavorite {
				ui.Text(c, "确定"+action+"「"+name+"」？").FontSize(14)
			} else if e.remove != nil {
				ui.Text(c, "从「"+name+"」移出《"+e.remove.Name+"》？").FontSize(14)
			} else {
				ui.TextInput(c.Key("qq-playlist-name"), &e.name).Placeholder("歌单名称（最多 20 字）").AutoFocus().Disabled(e.busy)
			}
			if e.err != "" {
				ui.Text(c, e.err).FontSize(12).TextColor(a.pal.muted)
			}
		})
		dialogFooter(c, func() {
			if ui.Button(c.Key("qq-playlist-cancel"), "取消").Clicked() {
				e.open = false
			}
			if e.removeList || e.unfavorite {
				if dangerButton(c.Key("remove-playlist"), action, iconTrash, e.busy).Clicked() {
					a.removeQQPlaylist(e.id, e.unfavorite)
				}
				return
			}
			if primaryButton(c, action, nil, a.pal, e.busy || name == "" || e.remove == nil && utf8.RuneCountInString(name) > 20).Clicked() {
				id, remove := e.id, e.remove
				e.err = ""
				a.runQQPlaylistEdit(id, func() (qqmusic.Playlist, error) {
					if remove != nil {
						return qqmusic.Playlist{}, qqmusic.RemoveFromPlaylist(id, remove.QQID)
					}
					if id != 0 {
						err := qqmusic.RenamePlaylist(id, name)
						return qqmusic.Playlist{ID: id, Name: name}, err
					}
					created, err := qqmusic.CreatePlaylist(name)
					if err != nil {
						return qqmusic.Playlist{}, err
					}
					return *created, nil
				})
			}
		})
	})
}

func (a *app) runQQPlaylistEdit(id int64, write func() (qqmusic.Playlist, error)) {
	l := &a.qql
	if qqName == "" || l.edit.busy || id != 0 && !l.editablePlaylist(id) {
		return
	}
	l.edit.busy = true
	account := l.accountVersion
	go func() {
		changed, err := write()
		a.post(func() {
			if account != l.accountVersion {
				return
			}
			l.edit.busy = false
			if err != nil {
				if l.edit.open {
					l.edit.err = err.Error()
				} else {
					a.say("qq-playlist", err.Error())
				}
				return
			}
			l.edit = qqPlaylistEdit{}
			delete(l.playlistCache, id)
			if changed.ID != 0 {
				found := false
				for i := range l.made {
					if l.made[i].ID == changed.ID {
						l.made[i].Name = changed.Name
						found = true
					}
				}
				if !found {
					l.made = append(l.made, changed)
				}
			}
			switch {
			case id == 0 && changed.ID > 0:
				a.openQQPlaylist(changed)
			case a.route.page == pageQQPlaylist && a.route.id == id:
				name := l.openName
				if changed.Name != "" {
					name = changed.Name
				}
				a.loadQQPlaylist(qqmusic.Playlist{ID: id, Name: name, CoverURL: l.openCover})
			case id != 0 && l.openID == id:
				l.openID, l.tracksIn = 0, false
				l.tracks = nil
				l.request++
			}
			a.say("qq-playlist", "QQ 音乐歌单已更新")
		})
	}()
}

func (a *app) rowAddToQQ(b ui.Element, song netease.Track) {
	if qqName == "" {
		a.openSettingsAt(settingsAccount)
		return
	}
	targets := a.qqAddTargets(song)
	if len(targets) == 0 {
		a.say("qq-playlist", "暂无其他可编辑的 QQ 音乐歌单")
		return
	}
	a.more.rowActs = song.ID
	a.menuBelow(b, false, [][]menuAction{targets}, a.songHead(&song))
}

func (a *app) qqPlaylistDetailsHead(list qqmusic.Playlist) func(*ui.Context, paneInk) {
	cover := a.whaleCustomCover(fmt.Sprintf("qqmusic:%d", list.ID), qqCover(list))
	preview := &netease.Playlist{ID: list.ID, Name: list.Name, CoverURL: cover, TrackCount: list.TrackCount}
	preview.Creator.Nickname = list.Creator.Nickname
	return a.playlistDetailsHead(preview)
}

func (a *app) qqPlaylistMenu(list qqmusic.Playlist) [][]menuAction {
	id, name := list.ID, list.Name
	key := fmt.Sprintf("qqmusic:%d", id)
	var groups [][]menuAction
	if list.Editable {
		looks := []menuAction{
			{label: "重命名…", icon: iconRename, do: func() { a.editQQPlaylist(id, name) }},
			{label: "更换封面…", icon: iconImage, do: func() { a.chooseWhaleCover(key) }},
		}
		if a.wh.lib != nil && a.wh.lib.Catalog.Covers[key] != "" {
			looks = append(looks, menuAction{label: "恢复原封面", icon: iconUndo, do: func() { a.setWhaleCover(key, "") }})
		}
		groups = append(groups, looks)
	}
	if list.Privacy != 10 {
		url := fmt.Sprintf("https://y.qq.com/n/ryqq/playlist/%d", id)
		groups = append(groups, []menuAction{{label: "分享", icon: iconLink, sub: [][]menuAction{a.linkActions("歌单", name, url)}}})
	}
	saved := slices.ContainsFunc(a.qql.saved, func(p qqmusic.Playlist) bool { return p.ID == id })
	if saved || list.Editable {
		label := "删除歌单…"
		if saved {
			label = "取消收藏…"
		}
		groups = append(groups, []menuAction{{label: label, icon: iconTrash, danger: true, do: func() {
			if a.qql.edit.busy {
				return
			}
			a.qql.edit = qqPlaylistEdit{open: true, id: id, name: name, removeList: !saved, unfavorite: saved}
		}}})
	}
	return groups
}

func (a *app) removeQQPlaylist(id int64, saved bool) {
	l := &a.qql
	if qqName == "" || l.edit.busy || id <= 0 {
		return
	}
	lists, remove := &l.made, qqmusic.DeletePlaylist
	if saved {
		lists, remove = &l.saved, qqmusic.UnfavoritePlaylist
	} else if !l.editablePlaylist(id) {
		return
	}
	matches := func(p qqmusic.Playlist) bool { return p.ID == id }
	if !slices.ContainsFunc(*lists, matches) {
		return
	}
	l.edit.busy = true
	account := l.accountVersion
	go func() {
		err := remove(id)
		a.post(func() {
			if account != l.accountVersion {
				return
			}
			l.edit.busy = false
			if err != nil {
				l.edit.err = err.Error()
				if !l.edit.open {
					a.say("qq-playlist", err.Error())
				}
				return
			}
			l.edit = qqPlaylistEdit{}
			delete(l.playlistCache, id)
			*lists = slices.DeleteFunc(*lists, matches)
			if l.openID == id {
				l.openID, l.tracksIn, l.tracks = 0, false, nil
				l.request++
			}
			if a.route.page == pageQQPlaylist && a.route.id == id {
				a.open(route{page: pageQQ})
			}
			a.say("qq-playlist", "QQ 音乐歌单已更新")
		})
	}()
}

func (a *app) qqAddTargets(song netease.Track) []menuAction {
	if qqName == "" || song.QQID <= 0 {
		return nil
	}
	l := &a.qql
	var targets []menuAction
	for _, list := range l.made {
		if !list.Editable || a.route.page == pageQQPlaylist && a.route.id == list.ID {
			continue
		}
		targets = append(targets, menuAction{label: list.Name, icon: iconNote, do: func() {
			a.runQQPlaylistEdit(list.ID, func() (qqmusic.Playlist, error) {
				return qqmusic.Playlist{}, qqmusic.AddToPlaylist(list.ID, song.QQID)
			})
		}})
	}
	return targets
}

func (a *app) qqPlaylistSongActions(song netease.Track) [][]menuAction {
	if qqName == "" || song.QQID <= 0 {
		return nil
	}
	l := &a.qql
	var actions []menuAction
	if targets := a.qqAddTargets(song); len(targets) != 0 {
		actions = append(actions, menuAction{label: "加入 QQ 音乐歌单…", icon: iconPlus, sub: [][]menuAction{targets}})
	}
	if a.route.page == pageQQPlaylist && l.editablePlaylist(a.route.id) {
		id, name := a.route.id, l.openName
		actions = append(actions, menuAction{label: "从当前 QQ 歌单移出…", icon: iconTrash, do: func() {
			if !l.edit.busy {
				l.edit = qqPlaylistEdit{open: true, id: id, name: name, remove: &song}
			}
		}})
	}
	if len(actions) == 0 {
		return nil
	}
	return [][]menuAction{actions}
}
