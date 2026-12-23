package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

var searchResults = netease.SearchPage

// searchLimit is how many results load at a time.
const searchLimit = 60

// searchKinds are the kinds of search, as their tabs show them.
var searchKinds = []struct {
	kind        netease.SearchType
	label, unit string
}{
	{netease.SearchSongs, "单曲", "首单曲"},
	{netease.SearchArtists, "歌手", "位歌手"},
	{netease.SearchAlbums, "专辑", "张专辑"},
	{netease.SearchPlaylists, "歌单", "个歌单"},
	{netease.SearchUsers, "用户", "位用户"},
	{netease.SearchPodcasts, "播客", "个播客"},
}

// searchData is what a search found, as far as its pages have loaded.
type searchData struct {
	res  netease.SearchResult
	page paged
}

// search searches for q, of the kind last searched for.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	kind := a.searched.kind
	if kind == 0 {
		kind = netease.SearchSongs
	}
	source := a.searched.page
	if a.searched.query == "" {
		switch a.settings.SearchSource {
		case "qq":
			source = pageQQ
		case "bilibili":
			source = pageBilibili
		}
	}
	if source == pageQQ {
		a.openQQSearchKind(q, kind)
		return
	}
	if source == pageBilibili {
		a.openBiliSearch(q)
		return
	}
	a.searchFor(route{page: pageSearch, query: q, kind: kind})
}

// searchFor opens the page of a search, remembering its query. Searched
// for again, it loads anew.
func (a *app) searchFor(r route) {
	a.rememberSearch(r.query)
	a.dismissSuggestions()
	if r == a.route {
		a.nowPlaying = false
		a.loadSearch(r, true)
		return
	}
	a.open(r)
}

// loadSearch loads the first page of a search, unless it has, or again.
func (a *app) loadSearch(r route, again bool) {
	if a.searches[r] != nil && !again {
		return
	}
	d := &searchData{}
	a.searches[r] = d
	a.moreResults(r, d)
}

// moreResults loads the next page of a search. A search done again has
// new data, so the last one's pages land where nothing shows them.
func (a *app) moreResults(r route, d *searchData) {
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	offset := d.res.Len()
	go func() {
		res, err := searchResults(r.query, r.kind, searchLimit, offset)
		a.post(func() {
			d.page.loading = false
			if err != nil {
				d.page.err = "搜索失败，请稍后再试"
				return
			}
			d.res.Append(res)
			// A server can claim more while sending none.
			d.page.loaded, d.page.more = true, res.Len() > 0 && d.res.Len() < d.res.Total
		})
	}()
}

// searchHistoryLimit is how many searches the history keeps.
const searchHistoryLimit = 20

// rememberSearch puts q first in the history of searches, once.
func (a *app) rememberSearch(q string) {
	history := []string{q}
	for _, s := range a.settings.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
}

func (a *app) searchPage(c *ui.Context) {
	r := a.route
	d := a.searches[r]
	header := func(c *ui.Context) { a.searchHeader(c, d) }
	more := func() { a.moreResults(r, d) }
	if r.kind == netease.SearchSongs {
		if !d.page.loaded && d.page.loading {
			a.trackSkeleton(c, a.pageShimmer(c), true, header)
			return
		}
		a.toolRows(c, d.res.Songs, true, header, func(c *ui.Context) {
			a.pageFoot(c, &d.page, more)
			a.searchEmpty(c, d)
		})
		return
	}
	a.scrollPage(c, func() {
		header(c)
		res := &d.res
		switch r.kind {
		case netease.SearchArtists:
			ui.Grid(c).Columns(a.columns(c, 132)).GapX(20).GapY(28).Children(func() {
				for i := range res.Artists {
					a.artistCard(c.Key(res.Artists[i].ID), &res.Artists[i])
				}
			})
		case netease.SearchAlbums:
			a.albumGrid(c, res.Albums)
		case netease.SearchPlaylists:
			ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
				for i := range res.Playlists {
					a.foundPlaylistCard(c.Key(res.Playlists[i].ID), &res.Playlists[i])
				}
			})
		case netease.SearchUsers:
			for i := range res.Users {
				a.userRow(c.Key(res.Users[i].UserID), &res.Users[i])
			}
		case netease.SearchPodcasts:
			for i := range res.Podcasts {
				a.podcastRow(c.Key(res.Podcasts[i].ID), &res.Podcasts[i])
			}
		}
		if !d.page.loaded && d.page.loading {
			a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 156), 156, false)
			return
		}
		a.pageFoot(c, &d.page, more)
		a.searchEmpty(c, d)
	})
}

func (a *app) searchEmpty(c *ui.Context, d *searchData) {
	if d.page.loaded && d.res.Len() == 0 {
		a.empty(c, "没有找到相关结果")
	}
}

func qqSearchKind(kind netease.SearchType) netease.SearchType {
	switch kind {
	case netease.SearchArtists, netease.SearchAlbums, netease.SearchPlaylists:
		return kind
	default:
		return netease.SearchSongs
	}
}

func (a *app) searchHeader(c *ui.Context, d *searchData) {
	a.searchControls(c, a.route, d.page.loaded, len(d.res.Songs) > 0, d.res.Total)
}

func (a *app) searchControls(c *ui.Context, r route, loaded, songs bool, total int) {
	qq := r.page == pageQQ
	bili := r.page == pageBilibili
	kinds := searchKinds
	if qq {
		kinds = kinds[:4]
	}
	if bili {
		kinds = kinds[:1]
	}
	at, sub := 0, "搜索"
	for i, k := range kinds {
		if k.kind == r.kind {
			at = i
			break
		}
	}
	if loaded {
		sub = fmt.Sprintf("搜索 · 找到 %d %s", total, kinds[at].unit)
	}
	if bili {
		sub = "bilibili · 视频搜索"
		if loaded {
			sub = fmt.Sprintf("bilibili · 找到 %d 个视频", total)
		}
	}
	a.heading(c, "“"+r.query+"”", sub)
	ui.Row(c.Key("search-source-row")).Height(30).AlignItems(ui.Center).Margin(0, 0, 10, 0).Children(func() {
		source := 0
		if qq {
			source = 1
		}
		if bili {
			source = 2
		}
		if a.segmentedNamed(c.Key("search-source"), "音乐来源", &source, "网易云音乐", "QQ 音乐", "bilibili") {
			if source == 2 {
				a.openBiliSearch(r.query)
			} else if source == 1 {
				kind := qqSearchKind(r.kind)
				if a.qql.searchRoute.query == r.query {
					kind = a.qql.searchRoute.kind
				}
				a.openQQSearchKind(r.query, kind)
			} else {
				target := route{page: pageSearch, query: r.query, kind: qqSearchKind(r.kind)}
				if a.lastNetSearch.query == r.query {
					target = a.lastNetSearch
				}
				a.searchFor(target)
			}
			return
		}
	})
	if a.route != r {
		return
	}
	ui.Row(c.Key("search-kind-row")).Gap(8).Wrap().Margin(0, 0, 18, 0).AlignItems(ui.Center).Children(func() {
		labels := make([]string, len(kinds))
		for i, k := range kinds {
			labels[i] = k.label
		}
		if bili {
			labels[0] = "视频"
		}
		if a.segmentedNamed(c.Key("kind"), "搜索类型", &at, labels...) {
			r.kind = kinds[at].kind
			a.show(r)
			return
		}
		if r.kind == netease.SearchSongs && songs {
			ui.Spacer(c)
			a.batchEntry(c)
		}
	})
}

func (a *app) qqSearchPage(c *ui.Context) {
	r, l := a.route, &a.qql
	header := func(c *ui.Context) { a.searchControls(c, r, l.searchLoaded, len(l.result) > 0, l.searchTotal) }
	footer := func(c *ui.Context) {
		if a.route != r {
			return
		}
		pg := paged{loading: l.searching, loaded: l.searchLoaded, more: l.searchOffset > 0, err: l.resultError}
		a.pageFoot(c, &pg, func() { a.searchQQ(r.query, l.searchOffset > 0) })
		if pg.loaded && !pg.loading && l.qqResults.Len() == 0 {
			a.empty(c, "没有找到相关结果")
		}
	}
	if qqSearchKind(r.kind) == netease.SearchSongs {
		if l.searching && !l.searchLoaded {
			a.trackSkeleton(c, a.pageShimmer(c), true, header)
			return
		}
		a.toolRows(c, l.result, true, header, footer)
		return
	}
	a.scrollPage(c, func() {
		header(c)
		switch r.kind {
		case netease.SearchArtists:
			ui.Grid(c).Columns(a.columns(c, 132)).GapX(20).GapY(28).Children(func() {
				for _, artist := range l.qqResults.Artists {
					cover := artist.Avatar
					if cover == "" {
						cover = artist.PicURL
					}
					if a.searchArtistCard(c.Key(artist.ID), artist.Name, cover) {
						a.open(route{page: pageQQ, text: "artist", id: artist.ID})
					}
				}
			})
		case netease.SearchAlbums:
			ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
				for _, album := range l.qqResults.Albums {
					if a.coverCard(c.Key(album.ID), album.Name, album.PicURL, 0, album.ArtistNames(), nil) {
						a.open(route{page: pageQQ, text: "album", id: album.ID})
					}
				}
			})
		case netease.SearchPlaylists:
			a.qqPlaylistGrid(c, l.qqResults.Playlists)
		}
		if !l.searchLoaded && l.searching {
			a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 156), 156, false)
			return
		}
		footer(c)
	})
}

// artistCard is an artist's round photo over their name, opening their page.
func (a *app) artistCard(c *ui.Context, ar *netease.ArtistProfile) {
	photo := ar.Avatar
	if photo == "" {
		photo = ar.PicURL
	}
	if a.searchArtistCard(c, ar.Name, photo) {
		a.open(route{page: pageArtist, id: ar.ID})
	}
}

func (a *app) searchArtistCard(c *ui.Context, name, photo string) bool {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(name)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(999)
		if hovered {
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.Children(func() { a.coverFill(c, photo, 400, 999) })
		ui.Text(c, name).FontSize(13).FontWeight(500).SingleLine().AlignSelf(ui.Center)
	})
	return card.Clicked()
}

// foundPlaylistCard is a playlist a search found: its card, with how many
// songs it has and who made it under its name, as strangers' playlists
// are told apart by their makers.
func (a *app) foundPlaylistCard(c *ui.Context, pl *netease.Playlist) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if pl.Creator.Nickname != "" {
		sub += " · " + pl.Creator.Nickname
	}
	if a.coverCard(c, pl.Name, pl.Cover(), pl.PlayCount, sub, func() { a.loadPlaylist(pl.ID, true) }) {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}
