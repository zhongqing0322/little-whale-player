package app

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

type localMusicRemoval struct {
	open     bool
	tracks   []netease.Track
	playlist string
}

func (a *app) localMusicPathRemoved(path string) bool {
	return a.wh.lib != nil && slices.Contains(a.wh.lib.Catalog.RemovedLocalPaths, downloadPathKey(path))
}

func (a *app) withLocalMusicRemoval(groups [][]menuAction, track *netease.Track) [][]menuAction {
	if track.LocalPath == "" || a.wh.lib == nil {
		return groups
	}
	imported := a.wh.uuidByID[track.ID] != ""
	if !imported && !slices.ContainsFunc(a.lib.items, func(it download.Item) bool {
		return downloadPathKey(it.Path) == downloadPathKey(track.LocalPath)
	}) {
		return groups
	}
	listID, label := "", "从曲库移除…"
	if a.route.page == pageWhalePlaylist {
		if !imported {
			return groups
		}
		listID, label = a.route.text, "从歌单中移除…"
	}
	song := *track
	return append(groups, []menuAction{{label: label, icon: iconTrash, danger: true, do: func() {
		a.confirmLocalMusicRemoval([]netease.Track{song}, listID)
	}}})
}

func (a *app) confirmLocalMusicRemoval(tracks []netease.Track, playlist string) {
	if len(tracks) == 0 {
		return
	}
	a.wh.removal = localMusicRemoval{open: true, tracks: slices.Clone(tracks), playlist: playlist}
	a.redraw()
}

// removeLocalMusic records exclusions, never deletes audio, artwork, lyrics or statistics.
// Folder scans and restarts read the same exclusions, so removed songs stay removed.
func (a *app) removeLocalMusic(tracks []netease.Track) error {
	var ids, paths []string
	for _, tr := range tracks {
		if id := a.wh.uuidByID[tr.ID]; id != "" {
			ids = append(ids, id)
		} else if tr.LocalPath != "" {
			paths = append(paths, downloadPathKey(tr.LocalPath))
		}
	}
	if len(ids)+len(paths) == 0 {
		return fmt.Errorf("没有找到可移除的本地歌曲")
	}
	err := writeWhaleCatalog(candidateProfile, func(root map[string]json.RawMessage) error {
		for key, additions := range map[string][]string{"removedTrackIds": ids, "removedLocalPaths": paths} {
			var have []string
			if err := decodeWhaleField(root[key], &have); err != nil {
				return err
			}
			for _, item := range additions {
				if !slices.Contains(have, item) {
					have = append(have, item)
				}
			}
			raw, err := json.Marshal(have)
			if err != nil {
				return err
			}
			root[key] = raw
		}
		return nil
	})
	if err != nil {
		return err
	}
	a.loadWhale(true)
	a.setLibrary(a.lib.items)
	// Invalidate a scan already in flight before it can reintroduce removed files.
	if a.lib.scanning != 0 {
		a.scanLibraryLater()
	}
	return nil
}

func (a *app) applyLocalMusicRemoval() {
	d := &a.wh.removal
	if !d.open {
		return
	}
	if d.playlist != "" {
		if !a.editWhalePlaylistTracks(d.playlist, a.whaleTrackIDs(d.tracks), false) {
			return
		}
	} else if err := a.removeLocalMusic(d.tracks); err != nil {
		a.say("local-remove", err.Error())
		return
	}
	d.open = false
	a.cancelBatch()
	a.say("local-remove", fmt.Sprintf("已移除 %d 首歌曲，原文件已保留", len(d.tracks)))
}

func (a *app) localMusicRemoveDialog(c *ui.Context) {
	d := &a.wh.removal
	a.dialog(c, "local-music-remove", 0.35, &d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Width(400).TextColor(ink.text)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			title, body := "从曲库移除", fmt.Sprintf("将选中的 %d 首歌曲移出播放器曲库，保留原音乐文件和听歌统计。", len(d.tracks))
			if d.playlist != "" {
				title, body = "从歌单中移除", fmt.Sprintf("将选中的 %d 首歌曲移出这个歌单，曲库、其他歌单和原音乐文件保持不变。", len(d.tracks))
			}
			dialogHeader(c, ink, title, body, func() { d.open = false })
			dialogFooter(c, func() {
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					d.open = false
				}
				if dangerButton(c.Key("remove"), "移除", iconTrash, false).Clicked() {
					a.applyLocalMusicRemoval()
				}
			})
		})
	})
}
