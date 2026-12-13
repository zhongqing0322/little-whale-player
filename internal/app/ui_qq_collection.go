package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

type qqCollection struct {
	at                                  route
	title, subtitle, cover, description string
	tracks, latest                      []netease.Track
	albums                              []qqmusic.AlbumProfile
	credits                             []qqmusic.Artist
	tab                                 int
	loading, failed                     bool
	tabLoading, tabFailed               [3]bool
	tabLoaded                           [3]bool
	albumsMore                          bool
	albumOffset                         int
}

func isQQCollection(r route) bool {
	return r.text == "artist" || r.text == "album" || r.text == "credits"
}

var (
	fetchQQArtist       = qqmusic.ArtistDetail
	fetchQQSongArtists  = qqmusic.SongArtists
	fetchQQArtistLatest = qqmusic.ArtistLatestSongs
	fetchQQArtistAlbums = qqmusic.ArtistAlbums
)

func (a *app) openQQArtist(artist qqmusic.Artist) {
	qqmusic.RememberArtist(artist)
	a.openPage(route{page: pageQQ, text: "artist", id: artist.ID})
}

func (a *app) loadQQCollection(r route) {
	l := &a.qql
	if view := l.collection; r.id <= 0 || view != nil && view.at == r && !view.failed {
		return
	}
	if view := l.artist; r.text == "artist" && view != nil && view.at == r && !view.failed {
		l.collection = view
		return
	}
	view := &qqCollection{at: r, loading: true}
	l.collection = view
	if r.text == "artist" {
		l.artist = view
	}
	go func() {
		out := qqCollection{at: r, failed: true}
		switch r.text {
		case "album":
			if album, err := qqmusic.AlbumDetail(r.id); err == nil && album != nil {
				out.title, out.subtitle, out.cover = album.Name, album.ArtistNames(), album.PicURL
				out.tracks, out.failed = qqTracks(album.Songs), false
			}
		case "artist":
			if artist, err := fetchQQArtist(r.id); err == nil && artist != nil {
				out.title, out.cover, out.description = artist.Name, artist.Avatar, artist.BriefDesc
				var meta []string
				if artist.MusicSize > 0 {
					meta = append(meta, whaleSongCount(artist.MusicSize))
				}
				if artist.AlbumSize > 0 {
					meta = append(meta, fmt.Sprintf("%d 张专辑", artist.AlbumSize))
				}
				out.subtitle = strings.Join(meta, " · ")
				out.tracks, out.failed = qqTracks(artist.Songs), false
			}
		case "credits":
			artists, err := fetchQQSongArtists(r.id, r.media)
			for _, artist := range artists {
				if artist.ID > 0 && artist.MID != "" && artist.Name != "" {
					out.credits = append(out.credits, artist)
				}
			}
			out.failed = err != nil
		}
		a.post(func() {
			if l.collection != view && l.artist != view {
				return
			}
			*view = out
			if r.text == "credits" && a.route == r && len(out.credits) == 1 {
				artist := out.credits[0]
				qqmusic.RememberArtist(artist)
				a.show(route{page: pageQQ, text: "artist", id: artist.ID})
			}
		})
	}()
}

func (a *app) loadQQArtistTab(view *qqCollection, tab int) {
	if tab == artistHot || view.tabLoading[tab] {
		return
	}
	view.tabLoading[tab], view.tabFailed[tab] = true, false
	id, offset := view.at.id, view.albumOffset
	go func() {
		var latest []qqmusic.Track
		var albums []qqmusic.AlbumProfile
		var more bool
		var err error
		const albumPageSize = 24
		if tab == artistLatest {
			latest, err = fetchQQArtistLatest(id, 50)
		} else {
			albums, more, err = fetchQQArtistAlbums(id, albumPageSize, offset)
		}
		a.post(func() {
			if a.qql.artist != view {
				return
			}
			view.tabLoading[tab], view.tabFailed[tab] = false, err != nil
			if err != nil {
				return
			}
			view.tabLoaded[tab] = true
			if tab == artistLatest {
				view.latest = qqTracks(latest)
			} else {
				view.albums = append(view.albums, albums...)
				view.albumOffset += albumPageSize
				view.albumsMore = more && len(albums) != 0
			}
		})
	}()
}

func (a *app) qqCollectionPage(c *ui.Context) {
	r, view := a.route, a.qql.collection
	if view == nil || view.at != r || view.loading {
		a.centered(c, "正在加载…", nil)
		return
	}
	if view.failed {
		a.centered(c, "QQ 音乐内容暂时无法读取", func() { a.loadQQCollection(r) })
		return
	}
	if r.text == "credits" {
		top, bottom := a.insets(c)
		ui.Scroll(c.Key("qq-credits")).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).Children(func() {
			a.heading(c, "歌曲的歌手", "QQ 音乐")
			for _, artist := range view.credits {
				if a.wordPill(c.Key(artist.ID), iconForward, artist.Name, true).Clicked() {
					a.openQQArtist(artist)
				}
			}
			if len(view.credits) == 0 {
				a.empty(c, "这首歌曲暂无可打开的歌手资料")
			}
		})
		return
	}
	if r.text == "artist" {
		a.qqArtistPage(c, view)
		return
	}
	meta := whaleSongCount(len(view.tracks))
	if view.subtitle != "" {
		meta = view.subtitle + " · " + meta
	}
	a.toolRows(c, view.tracks, true, func(c *ui.Context) {
		a.listHeader(c, listHead{kind: "QQ 音乐 · 专辑", title: view.title, meta: meta, cover: view.cover, tracks: view.tracks})
	}, func(c *ui.Context) {
		if len(view.tracks) == 0 {
			a.empty(c, "暂无歌曲")
		}
	})
}

func (a *app) qqArtistPage(c *ui.Context, view *qqCollection) {
	tab := view.tab
	tracks := view.tracks
	if tab == artistLatest {
		tracks = view.latest
	}
	playTracks := tracks
	if len(playTracks) == 0 {
		playTracks = view.tracks
	}
	header := func(c *ui.Context) {
		a.listHeader(c, listHead{kind: "QQ 音乐 · 歌手", title: view.title, meta: view.subtitle,
			cover: view.cover, artistPhoto: true, description: view.description, tracks: playTracks})
		ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Margin(10, 0, 14, 0).Children(func() {
			ui.Text(c, artistTabTitles[tab]).FontSize(19).FontWeight(700).Grow(1)
			a.segmentedControl(c.Key("qq-artist-tab"), &view.tab, []string{"热门", "最新", "专辑"}, true, func(next int) {
				view.tab = next
				a.batch = batchSelection{}
				a.trackList.ScrollTo(0, ui.Start)
				if !view.tabLoaded[next] {
					a.loadQQArtistTab(view, next)
				}
			})
		})
	}
	status := func(c *ui.Context, empty string) {
		switch {
		case view.tabLoading[tab]:
			a.empty(c, "正在加载…")
		case view.tabFailed[tab]:
			a.dailyStatus(c, dailyMessage{title: "QQ 音乐内容暂时无法读取", button: "重试", action: func() {
				a.loadQQArtistTab(view, tab)
			}})
		case empty != "":
			a.empty(c, empty)
		}
	}
	if tab != artistAlbums {
		a.toolRows(c, tracks, true, header, func(c *ui.Context) {
			if len(tracks) == 0 {
				status(c, "暂无歌曲")
			}
		})
		return
	}
	a.scrollPage(c, func() {
		a.shownTracks = nil
		header(c)
		if len(view.albums) > 0 {
			ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(20).Children(func() {
				for _, album := range view.albums {
					if a.coverCard(c.Key(album.ID), album.Name, album.PicURL, 0, album.ArtistNames(), nil) {
						a.openPage(route{page: pageQQ, text: "album", id: album.ID})
					}
				}
			})
			if view.albumsMore && !view.tabFailed[tab] && !view.tabLoading[tab] &&
				a.wordPill(c.Key("more-qq-albums"), iconDown, "加载更多", true).Clicked() {
				a.loadQQArtistTab(view, tab)
			}
			status(c, "")
		} else {
			status(c, "暂无专辑")
		}
	})
}
