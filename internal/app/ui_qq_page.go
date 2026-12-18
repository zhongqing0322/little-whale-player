package app

import (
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
	edit                      qqPlaylistEdit
	home                      qqHomeBrowse
	collection, artist        *qqCollection
	qqResults                 qqmusic.SearchResult
	searchLoaded              bool
	openPrivate               bool
	daily                     qqDailyRecommendations
	likes                     map[int64]*qqLikeState
	availability              map[int64]qqAvailability
	query, resultError        string
	searchMode, searching     bool
	result                    []netease.Track
	searchOffset, searchTotal int
	searchSource              qqmusic.SearchSource
	searchVersion             uint64
	accountVersion            uint64
	uid                       int64
	made                      []qqmusic.Playlist
	saved                     []qqmusic.Playlist
	loaded                    bool
	loading                   bool
	err                       string

	openID                       int64
	openName                     string
	tracks                       []qqmusic.Track
	tracksIn                     bool
	trackErr                     string
	openCover                    string
	openCreator, openDescription string
	request                      uint64
}

// qqPage lists the account's playlists: those it made, then those it saved.
func (a *app) qqPage(c *ui.Context) {
	l := &a.qql
	if isQQCollection(a.route) {
		a.qqCollectionPage(c)
		return
	}
	if l.searchMode && a.route.query != "" {
		a.qqSearchPage(c)
		return
	}
	a.loadQQPlaylists()
	p := a.pal
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("qq")).TrackScroll(&a.pageScroll).Grow(1).
		Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.heading(c, "QQ 音乐", qqName)
		a.qqSearchBar(c)
		if qqName == "" {
			if ui.Button(c.Key("qq-login"), "扫码登录").Clicked() {
				a.openSettingsAt(settingsAccount)
			}
			return
		}
		if l.err != "" {
			ui.Text(c, l.err).FontSize(12.5).TextColor(p.muted)
			if ui.Button(c.Key("qq-retry"), "重试").Clicked() {
				l.err = ""
			}
			return
		}
		if !l.loaded {
			ui.Text(c, "正在读取歌单…").FontSize(12.5).TextColor(p.muted)
			return
		}
		fill, edge := a.cardColors()
		for _, group := range []struct {
			title string
			list  []qqmusic.Playlist
		}{{"创建的歌单", l.made}, {"收藏的歌单", l.saved}} {
			if len(group.list) == 0 {
				continue
			}
			a.section(c, group.title)
			ui.Column(c).Gap(0).Radius(14).Background(fill).Border(1, edge).Clip().Children(func() {
				for _, pl := range group.list {
					playlist := pl
					row := ui.ButtonBase(c.Key("qq-pl-"+fmt.Sprint(playlist.ID))).Height(52).Padding(0, 14).Gap(12).AlignItems(ui.Center)
					if row.Hovered() {
						row.Background(p.hover)
					}
					row.Children(func() {
						a.cover(c, qqCover(playlist), 80, 36, 6)
						ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, playlist.Name).FontSize(13).FontWeight(500)
							ui.Text(c, fmt.Sprintf("%d 首歌曲", playlist.TrackCount)).FontSize(11.5).TextColor(p.muted)
						})
					})
					if row.Clicked() {
						a.openQQPlaylist(playlist)
					}
				}
			})
		}
		if len(l.made)+len(l.saved) == 0 {
			a.empty(c, "这个 QQ 音乐账号里还没有歌单")
		}
	})
}

func (a *app) loadQQPlaylists() {
	l := &a.qql
	if qqName != "" && !l.loaded && !l.loading && l.err == "" {
		l.loading = true
		version := l.accountVersion
		go func() {
			profile, err := qqmusic.Account()
			if err != nil || profile == nil {
				a.post(func() {
					if version == l.accountVersion {
						l.loading, l.err = false, "QQ 音乐账号资料读取失败"
					}
				})
				return
			}
			made, saved, err := qqmusic.UserPlaylists(profile.UserID)
			a.post(func() {
				if version != l.accountVersion {
					return
				}
				l.loading = false
				if err != nil {
					l.err = "QQ 音乐歌单读取失败，可稍后重试"
					return
				}
				a.applyQQProfile(profile)
				l.uid, l.made, l.saved, l.loaded, l.err = profile.UserID, made, saved, true, ""
			})
		}()
	}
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
	if a.qql.openID != pl.ID || a.qql.trackErr != "" {
		a.loadQQPlaylist(pl)
	}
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
	if a.qql.openID == id {
		return
	}
	if list, ok := a.qql.playlistInfo(id); ok {
		a.loadQQPlaylist(list)
		return
	}
	a.loadQQPlaylist(qqmusic.Playlist{ID: id, Name: "QQ 音乐歌单"})
}

func (a *app) loadQQPlaylist(pl qqmusic.Playlist) {
	l := &a.qql
	l.openPrivate = pl.Privacy == 10
	l.openID, l.openName, l.tracks, l.tracksIn = pl.ID, pl.Name, nil, false
	l.openCover, l.trackErr = qqCover(pl), ""
	l.openCreator, l.openDescription = pl.Creator.Nickname, qqBrowseDescription(pl.Description)
	l.request++
	request := l.request
	if len(pl.Tracks) > 0 {
		l.tracks, l.tracksIn = pl.Tracks, true
	}
	if l.tracksIn {
		return
	}
	go func() {
		detail, err := qqmusic.PlaylistDetail(pl.ID)
		a.post(func() {
			if request != l.request {
				return
			}
			if err != nil || detail == nil {
				l.trackErr = "这个歌单暂时读不到"
				return
			}
			if detail.Name != "" {
				l.openName = detail.Name
			}
			if detail.Creator.Nickname != "" {
				l.openCreator = detail.Creator.Nickname
			}
			if detail.Description != "" {
				l.openDescription = qqBrowseDescription(detail.Description)
			}
			if cover := qqCover(*detail); cover != "" {
				l.openCover = cover
			}
			l.tracks, l.tracksIn = detail.Tracks, len(detail.Tracks) > 0 || len(detail.TrackIDs) == 0
			if len(detail.Tracks) == 0 && len(detail.TrackIDs) > 0 {
				ids := make([]int64, 0, len(detail.TrackIDs))
				for _, entry := range detail.TrackIDs {
					ids = append(ids, entry.ID)
				}
				go func() {
					tracks, err := qqmusic.SongDetails(ids)
					a.post(func() {
						if request != l.request {
							return
						}
						if err == nil {
							l.tracks, l.tracksIn = tracks, true
						} else {
							l.trackErr = "歌曲读取失败，请重试"
						}
					})
				}()
			}
		})
	}()
}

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
	if l.trackErr != "" {
		a.centered(c, l.trackErr, func() { a.openQQPlaylist(qqmusic.Playlist{ID: l.openID, Name: l.openName, CoverURL: l.openCover}) })
		return
	}
	if !l.tracksIn {
		a.centered(c, "正在读取歌曲…", nil)
		return
	}
	tracks := qqTracks(l.tracks)
	header := func(c *ui.Context) {
		meta := whaleSongCount(len(tracks))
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
			a.providerPlaylistControls(c, tracks, groups, head)
		}, nil)
	}
	a.toolRows(c, tracks, true, header)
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

func (a *app) qqSearchBar(c *ui.Context) {
	l := &a.qql
	ui.Row(c.Key("qq-search-bar")).AlignItems(ui.Center).Gap(8).Children(func() {
		field := ui.TextInput(c.Key("qq-query"), &l.query).Placeholder("搜索 QQ 音乐歌曲").Grow(1)
		submit := ui.Button(c.Key("qq-submit"), "搜索")
		if query := strings.TrimSpace(l.query); query != "" && (field.Submitted() || submit.Clicked()) {
			a.openQQSearch(query)
		}
		if qqName != "" && ui.Button(c.Key("qq-daily"), "每日推荐").Clicked() {
			a.open(route{page: pageDaily, text: dailyQQSource})
		}
		if l.searchMode && ui.Button(c.Key("qq-library"), "返回歌单").Clicked() {
			l.searchMode = false
			l.searchVersion++
			a.pageScroll.Y = 0
			a.trackList.ScrollTo(0, ui.Start)
		}
	})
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
	l := &a.qql
	if more && l.searching {
		return
	}
	l.searchVersion++
	version := l.searchVersion
	if !more {
		l.result, l.qqResults, l.searchLoaded = nil, qqmusic.SearchResult{}, false
		l.searchOffset, l.searchTotal, l.searchSource = 0, 0, qqmusic.SearchAuto
	}
	offset, source := l.searchOffset, l.searchSource
	kind := qqmusic.SearchType(qqSearchKind(a.route.kind))
	l.searchMode, l.searching, l.resultError = true, true, ""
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
