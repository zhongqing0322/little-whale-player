package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

// The pages of 小鲸鱼播放器's own music: the songs the installed client
// saved, the playlists it kept, and what it counted of listening. They sit
// beside NetEase's pages and share the player, the list and the settings.

// whaleReady loads the profile and says whether a page can show it: nil when
// it can, else what to show in its place.
func (a *app) whaleReady(c *ui.Context) bool {
	a.loadWhale(false)
	w := &a.wh
	if !w.loaded {
		a.centered(c, "还没有读取曲库", func() { a.loadWhale(true) })
		return false
	}
	if w.err != "" {
		a.centered(c, w.err, func() { a.loadWhale(true) })
		return false
	}
	if w.lib == nil {
		a.centered(c, "还没有读到曲库", func() { a.loadWhale(true) })
		return false
	}
	return true
}

// whaleSongCount names how many songs a page lists.
func whaleSongCount(n int) string { return fmt.Sprintf("%d 首歌曲", n) }

func (a *app) whaleSongPage(c *ui.Context, title, empty string, tracks []netease.Track, library bool) {
	covers := listCovers(tracks)
	cover := ""
	if len(covers) > 0 {
		cover = covers[0]
	}
	head := listHead{kind: "本地", title: title, meta: whaleSongCount(len(tracks)), cover: cover, covers: covers, tracks: tracks}
	if library {
		head.warn = a.lib.err
		if n := len(a.settings.LocalFolders); n > 0 {
			head.meta += fmt.Sprintf(" · %d 个文件夹", n)
		}
		if scanning, _, _ := a.scanningLibrary(); scanning {
			head.meta += " · " + a.libraryScanText(c)
		}
		head.buttons = func(c *ui.Context, words bool) {
			if len(a.settings.LocalFolders) > 0 {
				a.localFoldersButton(c, words)
			} else if a.wordPill(c.Key("add-local-folder"), iconFolder, "添加文件夹", words).Clicked() {
				a.pickLibraryFolder()
			}
			if a.wordPill(c.Key("import-local"), iconPlus, "导入歌曲", words).Clicked() {
				a.importWhaleSongs()
			}
		}
		head.more = func() [][]menuAction {
			return [][]menuAction{{
				{label: "添加文件夹…", icon: iconFolder, do: a.pickLibraryFolder},
				{label: "重新读取", icon: iconRefresh, do: func() {
					a.loadWhale(true)
					a.loadLibrary(true)
				}},
			}}
		}
	}
	if a.songsBatchActive() {
		head.hint = "选择要批量操作的歌曲"
	}
	var footer []func(*ui.Context)
	if len(tracks) == 0 {
		footer = append(footer, func(c *ui.Context) { a.empty(c, empty) })
	}
	a.toolRows(c, tracks, true, func(c *ui.Context) { a.listHeader(c, head) }, footer...)
}

func (a *app) whaleLibraryPage(c *ui.Context) {
	if a.whaleReady(c) {
		a.loadLibrary(false)
		tracks := a.whaleLibraryTracks()
		if scanning, _, _ := a.scanningLibrary(); len(tracks) == 0 && !scanning && a.lib.err == "" {
			if notice, ok := a.emptyLibraryLanding(); ok {
				a.classicLibraryLanding(c, notice)
				return
			}
		}
		a.whaleSongPage(c, "本地音乐", "曲库里还没有歌曲", tracks, true)
	}
}

func (a *app) whaleFavoritesPage(c *ui.Context) {
	if a.whaleReady(c) {
		a.whaleSongPage(c, "我喜欢的音乐", "还没有喜欢的歌曲", a.whaleFavorites(), false)
	}
}

func (a *app) whaleRecentPage(c *ui.Context) {
	if a.whaleReady(c) {
		a.whaleSongPage(c, "最近播放", "还没有播放记录", a.whaleRecent(), false)
	}
}

func (a *app) whalePlaylistPage(c *ui.Context) {
	if !a.whaleReady(c) {
		return
	}
	pl, ok := a.wh.Lib().Playlist(a.route.text)
	if !ok {
		a.centered(c, "这个歌单已经不在曲库里了", nil)
		return
	}
	tracks := a.whalePlaylistTracks(pl.ID)
	header := func(c *ui.Context) {
		a.playlistDetailHeader(c, "歌单", pl.Name, whaleSongCount(len(tracks)), "", func() {
			a.whaleListCover(c, "local:"+pl.ID, a.playlistCoverURL(pl.ID), a.whaleListCount(whale.SourceLocal, pl.ID))
		}, func() {
			a.providerPlaylistControls(c, tracks, a.whalePlaylistMenu(pl), a.whalePlaylistDetailsHead(pl))
		}, nil)
	}
	var footer []func(*ui.Context)
	if len(tracks) == 0 {
		footer = append(footer, func(c *ui.Context) { a.empty(c, "这个歌单还没有歌曲") })
	}
	a.toolRows(c, tracks, true, header, footer...)
}

// playlistCoverURL is the playlist's own cover, a data: URL, which the
// cover cache takes as it takes a file or an address.
func (a *app) playlistCoverURL(id string) string {
	if a.wh.lib == nil {
		return ""
	}
	return a.wh.lib.CoverOf(id)
}

// whalePlaylistGroup lists the profile's playlists in the sidebar, under a
// title that folds them, as NetEase's own playlists are listed beside.
func (a *app) whalePlaylistGroup(c *ui.Context, title string, collapsed *bool) {
	if a.wh.lib == nil {
		return
	}
	lists := a.wh.lib.Playlists()
	c = c.Key("whale-lists")
	a.sidebarPlaylistHeader(c, title, collapsed, func() {
		a.nameWhalePlaylist("", "")
	})
	if *collapsed {
		return
	}
	rows := ui.Column(c.Key("whale-lists-rows")).Gap(sidePlaylistGap)
	if a.motion > motionOff {
		rows.Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}})
	}
	rows.Children(func() {
		for _, pl := range lists {
			if a.settings.sidebarPlaylistHidden(localSidebarRef(pl.ID, pl.Name)) {
				continue
			}
			a.whalePlaylistRow(c, pl)
		}
	})
}

func (a *app) whalePlaylistRow(c *ui.Context, pl whale.Playlist) {
	selected := a.route.page == pageWhalePlaylist && a.route.text == pl.ID && !a.nowPlaying
	b := a.sidebarPlaylistButton(c.Key(pl.ID), pl.Name, a.playlistCoverURL(pl.ID), selected, false)
	a.contextMenu(b, false, func() [][]menuAction {
		return append(a.whalePlaylistMenu(pl), []menuAction{a.sidebarPlaylistVisibilityAction(localSidebarRef(pl.ID, pl.Name))})
	}, a.whalePlaylistDetailsHead(pl))
	if b.Clicked() {
		a.open(route{page: pageWhalePlaylist, text: pl.ID})
	}
}
