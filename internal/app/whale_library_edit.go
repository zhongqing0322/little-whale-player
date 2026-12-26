package app

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

func newWhaleUUID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(err)
	}
	value[6] = value[6]&15 | 64
	value[8] = value[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[0:4], value[4:6], value[6:8], value[8:10], value[10:16])
}

func editWhaleCatalog(profile, key string, edit func(json.RawMessage) (any, error)) error {
	return writeWhaleCatalog(profile, func(root map[string]json.RawMessage) error {
		value, err := edit(root[key])
		if err != nil {
			return err
		}
		root[key], err = json.Marshal(value)
		return err
	})
}

func writeWhaleCatalog(profile string, edit func(map[string]json.RawMessage) error) error {
	path := filepath.Join(profile, "Profile", "catalog.json")
	data, err := os.ReadFile(path)
	root := map[string]json.RawMessage{"version": json.RawMessage("1")}
	if err == nil {
		if err = json.Unmarshal(data, &root); err != nil || root == nil {
			return fmt.Errorf("歌单资料无法读取")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err = edit(root); err != nil {
		return err
	}
	data, err = json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0600)
}

func decodeWhaleField(raw json.RawMessage, target any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, target)
}

func (a *app) editWhalePlaylists(edit func([]whale.Playlist) []whale.Playlist) bool {
	err := editWhaleCatalog(candidateProfile, "playlists", func(raw json.RawMessage) (any, error) {
		var lists []whale.Playlist
		if err := decodeWhaleField(raw, &lists); err != nil {
			return nil, err
		}
		return edit(lists), nil
	})
	if err != nil {
		a.say("whale-edit", err.Error())
		return false
	}
	a.loadWhale(true)
	return true
}

func (a *app) nameWhalePlaylist(id, name string) {
	a.wh.editList, a.wh.editID, a.wh.editName = true, id, name
}

func (a *app) whalePlaylistDialog(c *ui.Context) {
	w := &a.wh
	a.dialog(c, "whale-edit-playlist", .35, &w.editList, func(panel ui.Element) {
		ink := a.inkOn(false)
		a.dialogPane(panel, 26, false)
		panel.Width(400).TextColor(ink.text)
		title, action := "新建歌单", "创建"
		if w.editID != "" {
			title, action = "重命名歌单", "保存"
		}
		dialogHeader(c, ink, title, "", func() { w.editList = false })
		ui.Column(c).Padding(0, 28).Children(func() {
			if ui.TextInput(c.Key("local-playlist-name"), &w.editName).Placeholder("歌单名称").Label("歌单名称").FontSize(14).AutoFocus().Submitted() {
				a.saveWhalePlaylistName()
			}
		})
		dialogFooter(c, func() {
			if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
				w.editList = false
			}
			name := strings.TrimSpace(w.editName)
			if primaryButton(c.Key("ok"), action, nil, a.pal, name == "" || len([]rune(name)) > 100).Clicked() {
				a.saveWhalePlaylistName()
			}
		})
	})
}

func (a *app) saveWhalePlaylistName() {
	w := &a.wh
	name := strings.TrimSpace(w.editName)
	if !w.editList || name == "" || len([]rune(name)) > 100 {
		return
	}
	id := w.editID
	if a.editWhalePlaylists(func(lists []whale.Playlist) []whale.Playlist {
		if id == "" {
			id = newWhaleUUID()
			return append(lists, whale.Playlist{ID: id, Name: name, Created: time.Now().UnixMilli(), TrackIDs: []string{}})
		}
		for i := range lists {
			if lists[i].ID == id {
				lists[i].Name = name
				break
			}
		}
		return lists
	}) {
		w.editList = false
		a.open(route{page: pageWhalePlaylist, text: id})
	}
}

func (a *app) whalePlaylistDetailsHead(pl whale.Playlist) func(*ui.Context, paneInk) {
	return a.playlistDetailsHead(&netease.Playlist{Name: pl.Name, CoverURL: a.playlistCoverURL(pl.ID), TrackCount: len(pl.TrackIDs)})
}

func (a *app) whalePlaylistMenu(pl whale.Playlist) [][]menuAction {
	key := "local:" + pl.ID
	edits := []menuAction{
		{label: "重命名…", icon: iconRename, do: func() { a.nameWhalePlaylist(pl.ID, pl.Name) }},
		{label: "更换封面…", icon: iconImage, do: func() { a.chooseWhaleCover(key) }},
	}
	if a.wh.lib != nil && a.wh.lib.Catalog.Covers[key] != "" {
		edits = append(edits, menuAction{label: "恢复默认封面", icon: iconUndo, do: func() { a.setWhaleCover(key, "") }})
	}
	return [][]menuAction{edits, {{label: "删除歌单…", icon: iconTrash, danger: true, do: func() {
		a.deleting = deleteDialog{open: true, localID: pl.ID, name: pl.Name}
	}}}}
}

func (a *app) deleteWhalePlaylist(id string) {
	err := writeWhaleCatalog(candidateProfile, func(root map[string]json.RawMessage) error {
		var lists []whale.Playlist
		if err := decodeWhaleField(root["playlists"], &lists); err != nil {
			return err
		}
		lists = slices.DeleteFunc(lists, func(p whale.Playlist) bool { return p.ID == id })
		raw, err := json.Marshal(lists)
		if err != nil {
			return err
		}
		root["playlists"] = raw
		var personal map[string]json.RawMessage
		if err := decodeWhaleField(root["personalization"], &personal); err != nil || personal == nil {
			return err
		}
		var covers map[string]string
		if err := decodeWhaleField(personal["covers"], &covers); err != nil {
			return err
		}
		if _, ok := covers["local:"+id]; ok {
			delete(covers, "local:"+id)
			personal["covers"], err = json.Marshal(covers)
			if err != nil {
				return err
			}
		}
		var order []string
		if err := decodeWhaleField(personal["playlistOrder"], &order); err != nil {
			return err
		}
		if slices.Contains(order, id) {
			personal["playlistOrder"], err = json.Marshal(slices.DeleteFunc(order, func(v string) bool { return v == id }))
			if err != nil {
				return err
			}
		}
		root["personalization"], err = json.Marshal(personal)
		return err
	})
	if err != nil {
		a.say("whale-edit", err.Error())
		return
	}
	a.loadWhale(true)
	gone := route{page: pageWhalePlaylist, text: id}
	a.history = slices.DeleteFunc(a.history, func(r route) bool { return r == gone })
	a.forward = slices.DeleteFunc(a.forward, func(r route) bool { return r == gone })
	if a.route == gone {
		a.cancelBatch()
		a.show(route{page: pageWhaleLibrary})
	}
}

func (a *app) whaleTrackIDs(tracks []netease.Track) []string {
	var ids []string
	for _, track := range tracks {
		if id := a.wh.uuidByID[track.ID]; id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func (a *app) editWhalePlaylistTracks(listID string, ids []string, add bool) bool {
	if len(ids) == 0 {
		return false
	}
	return a.editWhalePlaylists(func(lists []whale.Playlist) []whale.Playlist {
		for i := range lists {
			list := &lists[i]
			if list.ID != listID {
				continue
			}
			if add {
				for _, id := range ids {
					if !slices.Contains(list.TrackIDs, id) {
						list.TrackIDs = append(list.TrackIDs, id)
					}
				}
			} else {
				list.TrackIDs = slices.DeleteFunc(list.TrackIDs, func(id string) bool { return slices.Contains(ids, id) })
			}
			break
		}
		return lists
	})
}

func (a *app) whalePlaylistTargets(ids []string, after func()) []menuAction {
	if len(ids) == 0 || a.wh.lib == nil {
		return nil
	}
	var targets []menuAction
	for _, list := range a.wh.lib.Playlists() {
		if !slices.ContainsFunc(ids, func(id string) bool { return !slices.Contains(list.TrackIDs, id) }) {
			continue
		}
		targets = append(targets, menuAction{label: list.Name, icon: iconNote, do: func() {
			if a.editWhalePlaylistTracks(list.ID, ids, true) && after != nil {
				after()
			}
		}})
	}
	return targets
}

func (a *app) whaleLocalSongActions(track *netease.Track) [][]menuAction {
	id := a.wh.uuidByID[track.ID]
	if id == "" || a.wh.lib == nil {
		return nil
	}
	ids := []string{id}
	var actions []menuAction
	if targets := a.whalePlaylistTargets(ids, nil); len(targets) > 0 {
		actions = append(actions, menuAction{label: "加入歌单", icon: iconPlus, sub: [][]menuAction{targets}})
	}
	return [][]menuAction{actions}
}

func (a *app) chooseWhaleCover(key string) {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择歌单封面", Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		data, ext, err := ownCoverImage(paths[0])
		if err == nil {
			mime := "image/jpeg"
			if strings.Contains(ext, "png") {
				mime = "image/png"
			}
			url := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
			a.post(func() { a.setWhaleCover(key, url) })
		} else {
			a.post(func() { a.say("whale-cover", err.Error()) })
		}
	}()
}

func (a *app) whaleListCount(source, id string) string {
	w := &a.wh
	if w.playlistCounts == nil || w.playlistCountsStats != w.stats {
		w.playlistCounts, w.playlistCountsStats = make(map[string]string), w.stats
	}
	key := source + ":" + id
	if count, ok := w.playlistCounts[key]; ok {
		return count
	}
	count := "0"
	if a.wh.stats != nil {
		if value, ok := a.wh.stats.PlaylistPlays(source, id); ok {
			count = whale.FormatPlays(value)
		}
	}
	w.playlistCounts[key] = count
	return count
}

func (a *app) whaleCustomCover(key, fallback string) string {
	if a.wh.lib != nil {
		if custom := a.wh.lib.Catalog.Covers[key]; custom != "" {
			return custom
		}
	}
	return fallback
}

func (a *app) whaleListCover(c *ui.Context, key, url, count string) {
	url = a.whaleCustomCover(key, url)
	box := ui.Box(c.Key("cover-"+key)).Size(176, 176).Shrink(0)
	box.Children(func() {
		a.cover(c, url, 300, 176, 14)
		ui.Box(c).Absolute().Top(8).Right(8).Radius(8).Background(a.pal.bg).Padding(4, 8).Children(func() { ui.Text(c, count+" 次").FontSize(11) })
		controls := ui.Row(c).Absolute().Bottom(8).Right(8).Radius(8).Background(a.pal.bg)
		controls.Children(func() {
			b := iconButton(c.Key("edit"), iconRename, 15, a.pal.text, "编辑歌单封面")
			if b.Clicked() {
				a.menuBelow(b, false, [][]menuAction{{{label: "更换封面…", icon: iconRename, do: func() { a.chooseWhaleCover(key) }}, {label: "恢复默认封面", icon: iconRefresh, do: func() { a.setWhaleCover(key, "") }}}}, nil)
			}
		})
	})
}

func (a *app) setWhaleCover(key, url string) {
	a.editWhalePersonalization(func(p map[string]json.RawMessage) error {
		covers := map[string]string{}
		if err := decodeWhaleField(p["covers"], &covers); err != nil {
			return err
		}
		if covers == nil {
			covers = map[string]string{}
		}
		if url == "" {
			delete(covers, key)
		} else {
			covers[key] = url
		}
		var err error
		p["covers"], err = json.Marshal(covers)
		return err
	})
}

func (a *app) editWhalePersonalization(edit func(map[string]json.RawMessage) error) {
	err := editWhaleCatalog(candidateProfile, "personalization", func(raw json.RawMessage) (any, error) {
		p := map[string]json.RawMessage{}
		if err := decodeWhaleField(raw, &p); err != nil {
			return nil, err
		}
		if p == nil {
			p = map[string]json.RawMessage{}
		}
		return p, edit(p)
	})
	if err != nil {
		a.say("whale-cover", err.Error())
		return
	}
	a.loadWhale(true)
}

// The native picker is also the seam for an offline UI interaction test;
// the actual import path remains unchanged.
var chooseWhaleSongFiles = func(win *mygo.Window) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "导入歌曲", Multiple: true, Filters: []mygo.FileFilter{{Name: "音频", Extensions: []string{"mp3", "wav", "flac", "m4a", "ogg", "aiff", "wma"}}}})
}

func (a *app) importWhaleSongs() {
	win, choose := a.win, chooseWhaleSongFiles
	go func() {
		paths, err := choose(win)
		if err != nil || len(paths) == 0 {
			return
		}
		var songs, matched, failed, skippedLyrics int
		var firstImportErr, firstLyricsErr error
		for _, path := range paths {
			hasLyrics, lyricErr, importErr := importWhaleSong(path)
			if importErr != nil {
				failed++
				if firstImportErr == nil {
					firstImportErr = fmt.Errorf("%s：%w", filepath.Base(path), importErr)
				}
				continue
			}
			songs++
			if hasLyrics {
				matched++
			}
			if lyricErr != nil {
				skippedLyrics++
				if firstLyricsErr == nil {
					firstLyricsErr = lyricErr
				}
			}
		}
		a.post(func() {
			a.loadWhale(true)
			message := fmt.Sprintf("已导入 %d 首歌曲", songs)
			if matched > 0 {
				message += fmt.Sprintf("，匹配 %d 首歌词", matched)
			}
			if failed > 0 {
				message += fmt.Sprintf(" · %d 首导入失败：%v", failed, firstImportErr)
			}
			if skippedLyrics > 0 {
				message += fmt.Sprintf(" · %d 份歌词未导入：%v", skippedLyrics, firstLyricsErr)
			}
			a.say("whale-import", message)
		})
	}()
}

func importWhaleSong(path string) (matched bool, lyricErr, importErr error) {
	meta, err := local.Read(path)
	if err != nil {
		return false, nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return false, nil, err
	}
	defer f.Close()
	root := filepath.Join(candidateProfile, "Profile", "Library")
	id := newWhaleUUID()
	dir, err := os.MkdirTemp(root, ".import-")
	if err != nil {
		return false, nil, err
	}
	defer os.RemoveAll(dir)
	out, err := os.Create(filepath.Join(dir, "audio.bin"))
	if err != nil {
		return false, nil, err
	}
	_, err = io.Copy(out, f)
	closeErr := out.Close()
	if err != nil {
		return false, nil, err
	}
	if closeErr != nil {
		return false, nil, closeErr
	}
	record := map[string]any{"id": id, "created": time.Now().UnixMilli(), "filename": filepath.Base(path), "title": meta.Title, "tagArtist": meta.Artist, "album": meta.Album, "duration": meta.Duration.Seconds()}
	if len(meta.Picture) > 0 {
		if err := os.WriteFile(filepath.Join(dir, "cover.bin"), meta.Picture, 0600); err != nil {
			return false, nil, err
		}
	}
	data, err := json.Marshal(record)
	if err != nil {
		return false, nil, err
	}
	if err = os.WriteFile(filepath.Join(dir, "metadata.json"), data, 0600); err != nil {
		return false, nil, err
	}
	matched, lyricErr = copyWhaleSidecar(path, dir)
	if err := os.Rename(dir, filepath.Join(root, id)); err != nil {
		return false, nil, err
	}
	return matched, lyricErr, nil
}

func (a *app) whalePlaylistOrder(c *ui.Context, ink paneInk, caption func(string)) {
	if a.wh.lib == nil {
		return
	}
	lists := a.wh.lib.Playlists()
	if len(lists) < 2 {
		return
	}
	caption("本地歌单 · 拖动调整顺序")
	const step = float32(42)
	drag := &a.wh.playlistSort
	ids := make([]string, len(lists))
	for i, list := range lists {
		ids[i] = list.ID
	}
	from := slices.Index(ids, drag.id)
	target := from
	if from >= 0 {
		target = max(0, min(len(lists)-1, from+int(math.Round(float64(drag.dy/step)))))
	}
	ui.Box(c.Key("whale-list-order")).Height(step * float32(len(lists))).Children(func() {
		row := func(i int) {
			list := lists[i]
			position := i
			switch {
			case from < i && i <= target && from >= 0:
				position--
			case target <= i && i < from:
				position++
			}
			y := float32(position) * step
			if i == from {
				y += max(-float32(i)*step, min(float32(len(lists)-1-i)*step, drag.dy))
			}
			r := ui.Row(c.Key(list.ID)).Absolute().Top(0).Left(0).Right(0).Height(step-5).Padding(0, 12).Radius(10).
				Cursor(ui.CursorGrab).AlignItems(ui.Center).Gap(8).Background(ink.hover).Label("拖动排序 " + list.Name)
			r.AnimatePose(ui.Pose{Y: y}, motionFast)
			if _, dy, ok := r.Dragged(); ok {
				if drag.id != list.ID {
					*drag = sideSort{id: list.ID, dragging: true}
				}
				drag.dy += dy
			}
			if _, _, ok := r.DragEnded(); ok && drag.id == list.ID {
				to := max(0, min(len(ids)-1, i+int(math.Round(float64(drag.dy/step)))))
				*drag = sideSort{}
				if to != i {
					order := slices.Insert(slices.Delete(slices.Clone(ids), i, i+1), to, list.ID)
					a.editWhalePersonalization(func(p map[string]json.RawMessage) error {
						var err error
						p["playlistOrder"], err = json.Marshal(order)
						return err
					})
				}
			}
			r.Children(func() {
				ui.Text(c, "⠿").TextColor(ink.faint)
				ui.Text(c, list.Name).FontSize(13).TextColor(ink.text).SingleLine()
			})
		}
		for i := range lists {
			if i != from {
				row(i)
			}
		}
		if from >= 0 {
			row(from)
		}
	})
}

func (a *app) rememberWhaleLocal(id string, at time.Time) {
	if a.wh.lib == nil || a.wh.lastRecent == id {
		return
	}
	recent := append([]whale.Recent{{ID: id, PlayedAt: at.UnixMilli()}}, slices.DeleteFunc(slices.Clone(a.wh.lib.Catalog.Recent), func(item whale.Recent) bool {
		return item.ID == id
	})...)
	err := editWhaleCatalog(candidateProfile, "recent", func(_ json.RawMessage) (any, error) { return recent, nil })
	if err == nil {
		a.wh.lib.Catalog.Recent = recent
		a.wh.lastRecent = id
	}
}
