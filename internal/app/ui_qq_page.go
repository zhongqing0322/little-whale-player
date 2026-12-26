package app

import (
	"context"
	"fmt"
	"html"
	"strings"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

// qqLib is QQ Music's own library: the playlists the account keeps, and the
// songs of the one open. Read when the page first shows, as the session
// makes its request.
type qqLib struct {
	edit                               qqPlaylistEdit
	home                               qqHomeBrowse
	collection, artist                 *qqCollection
	qqResults                          qqmusic.SearchResult
	searchLoaded                       bool
	openPrivate                        bool
	daily                              qqDailyRecommendations
	likes                              map[int64]*qqLikeState
	membership                         qqmusic.Membership
	availability                       map[int64]qqAvailability
	query, resultError                 string
	searchRoute                        route
	searchMode, searching              bool
	result                             []netease.Track
	searchOffset, searchTotal          int
	searchSource                       qqmusic.SearchSource
	searchVersion                      uint64
	accountVersion                     uint64
	uid                                int64
	made                               []qqmusic.Playlist
	saved                              []qqmusic.Playlist
	loaded                             bool
	loading                            bool
	err                                string
	libraryRequest                     uint64
	libraryCancel                      context.CancelFunc
	libraryChecking, libraryNeedsLogin bool

	openID                       int64
	openName                     string
	tracks                       []qqmusic.Track
	tracksIn                     bool
	trackErr                     string
	openCover                    string
	openCreator, openDescription string
	request                      uint64
	playlistCache                map[int64]qqPlaylistSnapshot
	playlistLoading              playlistLoadingState
	readCancel                   context.CancelFunc
	renderedTracks               []netease.Track
	renderedSource               *qqmusic.Track
	renderedLength               int
}

// qqPage handles real search/collection features. The provider root is
// a brief shared loading/guide state in classic mode; the poster host
// displays its real collection cards independently.
func (a *app) qqPage(c *ui.Context) {
	if isQQCollection(a.route) {
		a.qqCollectionPage(c)
		return
	}
	if a.qql.searchMode && a.route.query != "" {
		a.qqSearchPage(c)
		return
	}
	a.classicOnlineRoot(c, browseQQ)
}

func (a *app) qqSidebarPlaylists(c *ui.Context, title string, lists []qqmusic.Playlist, collapsed *bool, create ...func()) {
	if qqName == "" || len(lists) == 0 && len(create) == 0 {
		return
	}
	var add func()
	if len(create) > 0 {
		add = create[0]
	}
	a.sidebarPlaylistHeader(c, title, collapsed, add)
	if *collapsed {
		return
	}
	rows := ui.Column(c.Key(title + "-rows")).Gap(sidePlaylistGap)
	if a.motion > motionOff {
		rows.Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}})
	}
	rows.Children(func() {
		for _, list := range lists {
			if a.settings.sidebarPlaylistHidden(a.qqSidebarRef(list.ID, list.Name)) {
				continue
			}
			selected := a.route.page == pageQQPlaylist && a.route.id == list.ID && !a.nowPlaying
			cover := a.whaleCustomCover(fmt.Sprintf("qqmusic:%d", list.ID), qqCover(list))
			b := a.sidebarPlaylistButton(c.Key(list.ID), list.Name, cover, selected, false)
			a.contextMenu(b, false, func() [][]menuAction {
				return append(a.qqPlaylistMenu(list), []menuAction{a.sidebarPlaylistVisibilityAction(a.qqSidebarRef(list.ID, list.Name))})
			}, a.qqPlaylistDetailsHead(list))
			if b.Clicked() {
				a.openQQPlaylist(list)
			}
		}
	})
}

// qqCover is the playlist's picture, whichever field QQ Music filled.
func qqCover(pl qqmusic.Playlist) string {
	if pl.CoverURL != "" {
		return qqmusic.Sized(pl.CoverURL, 200)
	}
	if pl.PicURL != "" {
		return qqmusic.Sized(pl.PicURL, 200)
	}
	return ""
}

// openQQPlaylist reads a playlist's songs and shows them.
func (a *app) openQQPlaylist(pl qqmusic.Playlist) {
	a.startQQPlaylist(pl, false)
	a.open(route{page: pageQQPlaylist, id: pl.ID})
}

func (l *qqLib) playlistInfo(id int64) (qqmusic.Playlist, bool) {
	for _, group := range [][]qqmusic.Playlist{l.made, l.saved} {
		for _, list := range group {
			if list.ID == id {
				return list, true
			}
		}
	}
	return qqmusic.Playlist{}, false
}

func (a *app) showQQPlaylist(id int64) {
	if a.qql.openID == id && a.qql.playlistLoading.loading {
		return
	}
	if list, ok := a.qql.playlistInfo(id); ok {
		a.startQQPlaylist(list, false)
		return
	}
	a.startQQPlaylist(qqmusic.Playlist{ID: id, Name: "QQ 音乐歌单"}, false)
}

func (a *app) loadQQPlaylist(pl qqmusic.Playlist) { a.startQQPlaylist(pl, true) }

var qqDescriptionBreaks = strings.NewReplacer("<br>", "\n", "<br/>", "\n", "<br />", "\n", "<BR>", "\n")

func qqBrowseDescription(text string) string {
	return strings.TrimSpace(qqDescriptionBreaks.Replace(html.UnescapeString(text)))
}

// qqPlaylistPage lists one QQ Music playlist's songs.
func (a *app) qqPlaylistPage(c *ui.Context) {
	l := &a.qql
	if qqName == "" && l.openPrivate {
		a.centered(c, "登录 QQ 音乐后查看歌单", func() { a.openSettingsAt(settingsAccount) })
		return
	}
	tracks := a.qqDisplayedTracks()
	header := func(c *ui.Context) {
		meta := playlistProgressMeta(l.playlistLoading.total, len(tracks), l.playlistLoading)
		if l.openCreator != "" {
			meta = l.openCreator + " · " + meta
		}
		a.playlistDetailHeader(c, "歌单", l.openName, meta, l.openDescription, func() {
			a.whaleListCover(c, fmt.Sprintf("qqmusic:%d", l.openID), l.openCover, a.whaleListCount("qqmusic", fmt.Sprint(l.openID)))
		}, func() {
			var groups [][]menuAction
			var head func(*ui.Context, paneInk)
			if list, ok := l.playlistInfo(l.openID); ok {
				groups, head = a.qqPlaylistMenu(list), a.qqPlaylistDetailsHead(list)
			}
			groups = append(groups, []menuAction{{label: "刷新歌单", icon: iconRefresh, do: func() { a.loadQQPlaylist(qqmusic.Playlist{ID: l.openID, Name: l.openName, CoverURL: l.openCover}) }}})
			a.providerPlaylistControls(c, tracks, groups, head)
		}, nil)
	}
	a.toolRows(c, tracks, true, header, func(c *ui.Context) {
		a.playlistLoadingFooter(c, l.playlistLoading, "歌单", func() { a.loadQQPlaylist(qqmusic.Playlist{ID: l.openID, Name: l.openName, CoverURL: l.openCover}) })
	})
}

func qqTracks(songs []qqmusic.Track) []netease.Track {
	tracks := make([]netease.Track, 0, len(songs))
	for _, song := range songs {
		if song.ID <= 0 {
			continue
		}
		tracks = append(tracks, netease.Track{ID: whale.ID(fmt.Sprintf("qq:%d", song.ID)), QQID: song.ID, QQMID: song.MID, QQAvailability: string(song.PlayStatus), Name: song.Name, Duration: song.Duration,
			Artists: qqArtists(song.Artists), Album: netease.Album{Name: song.Album.Name, PicURL: qqCoverOf(song)}})
	}
	return tracks
}

func (a *app) openQQSearch(query string) {
	a.openQQSearchKind(query, netease.SearchSongs)
}

func (a *app) openQQSearchKind(query string, kind netease.SearchType) {
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}
	a.rememberSearch(query)
	a.dismissSuggestions()
	r := route{page: pageQQ, query: query, kind: qqSearchKind(kind)}
	if a.route == r {
		a.nowPlaying = false
		a.searchQQ(query, false)
		return
	}
	a.open(r)
}

var searchQQResults = qqmusic.SearchPageSource

func (a *app) searchQQ(query string, more bool) {
	a.fetchQQSearch(route{page: pageQQ, query: query, kind: qqSearchKind(a.route.kind)}, more)
}
func (a *app) fetchQQSearch(r route, more bool) {
	query := r.query
	l := &a.qql
	if more && l.searching {
		return
	}
	l.searchVersion++
	version := l.searchVersion
	if !more {
		l.searchRoute = r
		l.result, l.qqResults, l.searchLoaded = nil, qqmusic.SearchResult{}, false
		l.searchOffset, l.searchTotal, l.searchSource = 0, 0, qqmusic.SearchAuto
	}
	offset, source := l.searchOffset, l.searchSource
	kind := qqmusic.SearchType(qqSearchKind(r.kind))
	l.searchMode, l.searching, l.resultError = a.route.page == pageQQ && a.route.query != "", true, ""
	go func() {
		data, err := searchQQResults(query, kind, 20, offset, source)
		a.post(func() {
			if version != l.searchVersion {
				return
			}
			l.searching = false
			if err != nil {
				l.resultError = "搜索失败，请稍后再试"
				return
			}
			l.searchLoaded = true
			l.qqResults.Append(data)
			l.searchTotal = max(data.Total, l.qqResults.Len())
			l.result = append(l.result, qqTracks(data.Songs)...)
			l.searchSource = data.Source
			l.searchOffset = 0
			if data.NextOffset > offset && data.NextOffset < data.Total {
				l.searchOffset = data.NextOffset
			}
		})
	}()
}

func qqCoverOf(t qqmusic.Track) string {
	if t.Album.PicURL != "" {
		return t.Album.PicURL
	}
	return ""
}

func qqArtists(credits []qqmusic.Artist) []netease.Artist {
	artists := make([]netease.Artist, 0, len(credits))
	for _, credit := range credits {
		if credit.Name != "" {
			artists = append(artists, netease.Artist{ID: credit.ID, QQMID: credit.MID, Name: credit.Name})
		}
	}
	if len(artists) == 0 {
		return []netease.Artist{{Name: "未知歌手"}}
	}
	return artists
}
