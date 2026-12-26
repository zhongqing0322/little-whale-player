package app

import (
	"fmt"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

// A wall is a view of the selected library, not the current playback queue.
// The provider loaders continue to own pagination and account/request guards.
type libraryWallCollection struct {
	title, sub, cover string
	count             int
	target            route
	open              func()
}

type libraryWallData struct {
	localLandingEmpty       bool
	title, sub, cover       string
	collections             bool
	cards                   []libraryWallCollection
	tracks                  []netease.Track
	loading                 bool
	total                   int
	err, empty, actionLabel string
	loadingLabel            string
	action                  func()
	more                    func()
	retry                   func()
	play                    func(int)
}

func (d libraryWallData) len() int {
	if d.collections {
		return len(d.cards)
	}
	return len(d.tracks)
}

func (a *app) libraryWallSupports(r route) bool {
	switch r.page {
	case pageHome, pageCharts, pagePlaylist, pageWhaleLibrary, pageWhaleFavorites,
		pageWhaleRecent, pageWhalePlaylist, pageLocal, pageBiliFolder, pageBilibili, pageQQPlaylist:
		return true
	case pageQQ:
		return !isQQCollection(r) && (r.query == "" || r.kind == netease.SearchSongs)
	case pageSearch:
		return r.kind == netease.SearchSongs
	}
	return false
}

func (a *app) libraryWallAvailable() bool { return a.libraryWallSupports(a.route) }

func wallFirstCover(tracks []netease.Track) string {
	if len(tracks) > 0 {
		return tracks[0].Album.PicURL
	}
	return ""
}

func (a *app) libraryWallData(s *libraryWallPageState) (d libraryWallData) {
	r := a.route
	real := a.win != nil
	localLoad := func() {
		if real {
			a.loadWhale(false)
		}
	}
	login := func() { a.openSettingsAt(settingsAccount) }

	switch r.page {
	case pageHome, pageCharts:
		d.collections = true
		d.title, d.sub, d.empty = "网易云音乐", "推荐与排行榜", "还没有读取到歌单"
		groups := [][]netease.Playlist{a.featured, a.charts}
		switch {
		case r.text == "wall-collections":
			d.sub, d.empty = "我的歌单", "还没有歌单"
			if a.profile == nil {
				d.empty, d.actionLabel, d.action = "登录网易云音乐后查看收藏", "账号登录", login
			} else {
				d.loading = a.librarySync.busy

			}
			if a.profile != nil {
				groups = [][]netease.Playlist{a.mine, a.saved}
			} else {
				groups = nil
			}
		case r.page == pageCharts:
			d.sub = "排行榜"
			groups = [][]netease.Playlist{a.charts}
			d.loading, d.err = a.homeLoading, a.homeErr
			d.retry = a.loadHome
		default:
			d.loading, d.err = a.homeLoading, a.homeErr
			d.retry = a.loadHome
		}
		seen := make(map[int64]bool)
		for _, group := range groups {
			for _, pl := range group {
				if pl.ID == 0 || seen[pl.ID] {
					continue
				}
				seen[pl.ID] = true
				sub := pl.Creator.Nickname
				if sub == "" {
					sub = "网易云歌单"
				}
				d.cards = append(d.cards, libraryWallCollection{title: pl.Name, sub: sub, cover: pl.Cover(), count: pl.TrackCount, target: route{page: pagePlaylist, id: pl.ID}})
			}
		}
	case pagePlaylist:
		d.title, d.sub, d.empty = "网易云歌单", "歌单", "歌单暂时没有歌曲"
		if pl := a.playlists[r.id]; pl != nil {
			d.title, d.cover, d.tracks, d.total = pl.Name, pl.Cover(), pl.Tracks, pl.TrackCount
			d.sub = pl.Creator.Nickname
		}
		d.loading, d.err = a.loadingPl[r.id], a.plErr[r.id]
		if st := a.playlistLoads[r.id]; st != nil {
			d.loading = d.loading || st.loading
			d.total = max(d.total, st.total)
			if st.err != "" {
				d.err = st.err
			}
		}
		d.retry = func() { a.loadPlaylist(r.id, false) }
	case pageBilibili:
		l := &a.bili
		if r.query != "" {
			d.title, d.sub, d.empty = r.query, "bilibili 视频搜索", "没有找到相关视频"
			if l.searchQuery == r.query {
				d.tracks, d.total, d.loading, d.err = l.search, l.total, l.searching, l.searchErr
				if l.searchLoaded && len(l.search) < l.total {
					d.more = func() { a.searchBili(r.query, l.searchPage > 0) }
				}
			} else {
				d.loading = true
			}
			d.retry = func() { a.searchBili(r.query, l.searchPage > 0) }
			break
		}
		d.collections = true
		d.title, d.sub, d.empty = "bilibili", "我的收藏夹", "还没有收藏夹"
		if !l.profile.LoggedIn {
			d.empty, d.actionLabel, d.action = "登录 bilibili 后查看收藏夹", "账号登录", login
			break
		}
		if real {
			a.loadBiliFolders()
		}
		d.loading, d.err = l.loading, l.err
		d.retry = func() { l.err = ""; a.loadBiliFolders() }
		for _, f := range l.folders {
			folder := f
			d.cards = append(d.cards, libraryWallCollection{title: folder.Name, sub: "收藏夹", cover: folder.Cover, count: folder.Count,
				target: route{page: pageBiliFolder, id: folder.ID}, open: func() { a.openBiliFolder(folder) }})
		}
	case pageBiliFolder:
		l := &a.bili
		d.title, d.sub, d.empty = "收藏夹", "bilibili", "这个收藏夹还没有歌曲"
		if l.openID == r.id {
			d.title, d.cover, d.tracks, d.total = l.openName, l.openCover, l.tracks, l.folderTotal
			d.loading, d.err = l.tracksLoading, l.trackErr
		} else {
			d.loading = true
		}
		d.retry = func() { a.loadBiliFolder(r.id) }
	case pageQQ:
		l := &a.qql
		if r.query != "" {
			d.title, d.sub, d.empty = r.query, "QQ 音乐搜索", "没有找到相关歌曲"
			if l.searchRoute == r {
				d.tracks, d.total, d.loading, d.err = l.result, l.searchTotal, l.searching, l.resultError
				if l.searchOffset > 0 {
					d.more = func() { a.searchQQ(r.query, true) }
				}
			} else {
				d.loading = true
			}
			d.retry = func() { a.searchQQ(r.query, l.searchOffset > 0) }
			break
		}
		d.collections = true
		d.title, d.sub, d.empty = "QQ 音乐", "我的歌单", "还没有歌单"
		if qqName == "" {
			d.empty, d.actionLabel, d.action = "登录 QQ 音乐后查看歌单", "账号登录", login
			break
		}
		if real {
			a.loadQQPlaylists()
		}
		d.loading, d.err = a.qq.busy || l.loading || !l.loaded && l.err == "", l.err
		d.loadingLabel = a.qqLibraryLoadingLabel()
		d.retry = a.retryQQPlaylists
		seen := map[int64]bool{}
		for _, group := range [][]qqmusic.Playlist{l.made, l.saved} {
			for _, pl := range group {
				if seen[pl.ID] {
					continue
				}
				seen[pl.ID] = true
				list := pl
				cover := a.whaleCustomCover(fmt.Sprintf("qqmusic:%d", list.ID), qqCover(list))
				d.cards = append(d.cards, libraryWallCollection{title: list.Name, sub: "QQ 音乐歌单", cover: cover, count: list.TrackCount,
					target: route{page: pageQQPlaylist, id: list.ID}, open: func() { a.openQQPlaylist(list) }})
			}
		}
	case pageQQPlaylist:
		l := &a.qql
		d.title, d.sub, d.empty = "QQ 音乐歌单", "QQ 音乐", "歌单还没有歌曲"
		if l.openID == r.id {
			if qqName == "" && l.openPrivate {
				d.empty, d.actionLabel, d.action = "登录 QQ 音乐后查看歌单", "账号登录", login
				break
			}
			d.title, d.sub, d.cover = l.openName, l.openCreator, l.openCover
			d.tracks = a.qqDisplayedTracks()
			d.total, d.loading, d.err = l.playlistLoading.total, l.playlistLoading.loading, l.playlistLoading.err
			if d.err == "" {
				d.err = l.trackErr
			}
		} else {
			d.loading = true
		}
		d.retry = func() { a.loadQQPlaylist(qqmusic.Playlist{ID: r.id, Name: l.openName, CoverURL: l.openCover}) }
	case pageSearch:
		d.title, d.sub, d.empty = r.query, "网易云音乐搜索", "没有找到相关歌曲"
		if q := a.searches[r]; q != nil {
			d.tracks, d.total, d.loading, d.err = q.res.Songs, q.res.Total, q.page.loading, q.page.err
			if q.page.more {
				d.more = func() { a.moreResults(r, q) }
			}
			d.retry = func() { a.moreResults(r, q) }
		} else {
			d.loading = true
		}
	case pageWhaleLibrary:
		localLoad()
		if real {
			a.loadLibrary(false)
		}
		all := a.whaleLibraryTracks()
		d.title, d.sub, d.empty = "本地音乐", "全部歌曲", "曲库里还没有歌曲"
		d.err = a.wh.err
		d.tracks = all
		d.actionLabel, d.action = "导入歌曲", a.importWhaleSongs
		if r.text != "wall-collections" {
			if scanning, _, _ := a.scanningLibrary(); scanning {
				d.loading = true
			}
			break
		}
		d.title, d.sub, d.collections = "本地曲库", "浏览歌单", true
		d.tracks = nil
		// On the poster home, online listening history is not local music.
		// Wait for both stores to settle; show the source-native empty paper
		// only with no imported songs and no configured watched folders.
		emptyPosterCandidate := a.settings.BrowseWall && len(all) == 0 && len(a.settings.LocalFolders) == 0
		if emptyPosterCandidate {
			scanning, _, _ := a.scanningLibrary()
			d.loading = a.wh.loading || a.wh.dataBusy || !a.wh.loaded || !a.lib.loaded || scanning
			if d.err == "" {
				d.err = a.lib.err
			}
			if d.loading || d.err != "" {
				break
			}
			if a.localPosterLibraryUnconfigured() && !a.localPosterHasUserCollections() {
				d.localLandingEmpty = true
				d.empty = "还没有导入本地音乐"
				d.actionLabel, d.action = "导入文件夹", a.pickLibraryFolder
				break
			}
		}
		if a.virginLocalCollection(len(all)) {
			d.loading, _, _ = a.scanningLibrary()
			if d.err == "" {
				d.err = a.lib.err
			}
			break
		}
		if !emptyPosterCandidate {
			d.cards = append(d.cards, libraryWallCollection{title: "全部歌曲", sub: "本机曲库", cover: wallFirstCover(all), count: len(all), target: route{page: pageWhaleLibrary}})
			if !s.localReady || s.localRev != a.wh.rev {
				s.localTracks = a.whaleFavorites()
				s.localReady, s.localRev = true, a.wh.rev
			}
			favs := s.localTracks
			d.cards = append(d.cards, libraryWallCollection{title: "我喜欢的音乐", sub: "收藏", cover: wallFirstCover(favs), count: len(favs), target: route{page: pageWhaleFavorites}})
			d.cards = append(d.cards, libraryWallCollection{title: "最近播放", sub: "播放记录", count: len(a.recent.played), target: route{page: pageWhaleRecent}})
		}
		if a.wh.lib != nil {
			for _, pl := range a.wh.lib.Playlists() {
				cover := a.playlistCoverURL(pl.ID)
				if cover == "" {
					for _, id := range pl.TrackIDs {
						if song, ok := a.wh.lib.ByID[id]; ok && song.Cover != "" {
							cover = song.Cover
							break
						}
					}
				}
				d.cards = append(d.cards, libraryWallCollection{title: pl.Name, sub: "本地歌单", cover: cover, count: len(pl.TrackIDs), target: route{page: pageWhalePlaylist, text: pl.ID}})
			}
		}
		d.actionLabel, d.action = "新建歌单", func() { a.nameWhalePlaylist("", "") }
	case pageLocal:
		if real {
			a.loadLibrary(false)
		}
		d.title, d.sub, d.empty = "本地文件夹", "已扫描歌曲", "还没有添加音乐文件夹"
		d.tracks, d.err = a.lib.tracks, a.lib.err
		d.loading, _, _ = a.scanningLibrary()
		d.actionLabel, d.action = "添加文件夹", a.pickLibraryFolder
	case pageWhaleFavorites, pageWhaleRecent, pageWhalePlaylist:
		localLoad()
		d.title, d.sub, d.empty = "我喜欢的音乐", "本地曲库", "还没有收藏的歌曲"
		d.err = a.wh.err
		var recentAt int64
		if len(a.recent.played) > 0 {
			recentAt = a.recent.played[0].At
		}
		if !s.localReady || s.localRev != a.wh.rev || s.localRecentAt != recentAt || s.localRecentN != len(a.recent.played) {
			switch r.page {
			case pageWhaleFavorites:
				s.localTracks = a.whaleFavorites()
			case pageWhaleRecent:
				s.localTracks = a.whaleRecent()
			case pageWhalePlaylist:
				s.localTracks = a.whalePlaylistTracks(r.text)
			}
			s.localReady, s.localRev, s.localRecentAt, s.localRecentN = true, a.wh.rev, recentAt, len(a.recent.played)
		}
		d.tracks = s.localTracks
		switch r.page {
		case pageWhaleRecent:
			d.title, d.empty = "最近播放", "还没有播放记录"
		case pageWhalePlaylist:
			d.title, d.empty = "本地歌单", "这个歌单没有歌曲"
			if a.wh.lib != nil {
				if pl, ok := a.wh.lib.Playlist(r.text); ok {
					d.title, d.cover = pl.Name, a.playlistCoverURL(pl.ID)
				}
			}
		}
	}
	if d.title == "" {
		d.title = "曲库"
	}
	if d.cover == "" {
		d.cover = wallFirstCover(d.tracks)
	}
	d.total = max(d.total, d.len())
	// Preserve search's immediate-play semantics instead of turning a search
	// into an unexpected replacement of the current queue.
	if !d.collections {
		tracks := d.tracks
		d.play = func(i int) {
			if a.route != r || i < 0 || i >= len(tracks) || !a.rowPlayable(&tracks[i]) {
				return
			}
			if r.isSongSearch() {
				a.setWhaleQueueSource()
				a.pl.PlayNow(tracks[i])
			} else {
				a.playPicked(tracks, i)
			}
		}
	}
	return d
}
