package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/qqmusic"
)

type qqBrowseShelf struct {
	lists           []qqmusic.Playlist
	loading, failed bool
	at              time.Time
}

type qqHomeBrowse struct {
	recommended, featured, charts qqBrowseShelf
	deck                          qqDiscovery
}

var (
	fetchQQCharts      = qqmusic.Charts
	fetchQQFeatured    = func() ([]qqmusic.Playlist, error) { return qqmusic.FeaturedPlaylists(16) }
	fetchQQRecommended = qqmusic.RecommendedPlaylists
)

func (a *app) loadQQShelf(s *qqBrowseShelf, fetch func() ([]qqmusic.Playlist, error)) {
	if a.win == nil || s.loading || s.failed || time.Since(s.at) < 30*time.Minute {
		return
	}
	s.loading = true
	accountVersion, uid := a.qql.accountVersion, a.qql.uid
	go func() {
		lists, err := fetch()
		a.post(func() {
			if accountVersion != a.qql.accountVersion || uid != a.qql.uid {
				return
			}
			s.loading, s.failed = false, err != nil
			if err == nil {
				s.lists, s.at = lists, time.Now()
			}
		})
	}()
}

func (a *app) qqHomeSections(c *ui.Context) {
	home := &a.qql.home
	if a.qqSignedIn() {
		a.qqHomeSection(c, "为你推荐的歌单", &home.recommended, fetchQQRecommended, 8)
	}
	a.qqHomeSection(c, "QQ 音乐榜单", &home.charts, fetchQQCharts, 8)
	a.qqHomeSection(c, "热门歌单", &home.featured, fetchQQFeatured, 8)
}

func (a *app) qqHomeSection(c *ui.Context, title string, shelf *qqBrowseShelf, fetch func() ([]qqmusic.Playlist, error), preview int) {
	a.loadQQShelf(shelf, fetch)
	preview = min(preview, a.columns(c, 156))
	ui.Column(c.Key(title)).Children(func() {
		head := ui.Row(c.Key("shelf-heading")).Gap(8).Margin(27, 0, 12, 0).AlignItems(ui.Center)
		showAll := ui.Local(head, "expanded", func() bool { return false })
		head.Children(func() {
			ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Grow(1)
			if len(shelf.lists) > preview {
				label, icon := fmt.Sprintf("展开全部 %d", len(shelf.lists)), iconDown
				if *showAll {
					label, icon = "收起", iconUp
				}
				if a.wordPill(c.Key("expand"), icon, label, true).Clicked() {
					*showAll = !*showAll
				}
			}
		})
		if len(shelf.lists) == 0 {
			switch {
			case shelf.loading:
				a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 156), 156, false)
			case shelf.failed:
				a.dailyStatus(c, dailyMessage{title: "这组内容暂时无法读取", button: "重试", action: func() {
					shelf.failed = false
					a.loadQQShelf(shelf, fetch)
				}})
			default:
				a.empty(c, "暂无内容")
			}
			return
		}
		limit := min(preview, len(shelf.lists))
		if *showAll {
			limit = len(shelf.lists)
		}
		a.qqPlaylistGrid(c, shelf.lists[:limit])
	})

}

func (a *app) qqPlaylistGrid(c *ui.Context, lists []qqmusic.Playlist) {
	ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(20).Children(func() {
		for _, list := range lists {
			meta := list.Creator.Nickname
			if list.TrackCount > 0 {
				if meta != "" {
					meta += " · "
				}
				meta += whaleSongCount(list.TrackCount)
			}
			if meta == "" {
				meta = list.UpdateFreq
			}
			if a.coverCard(c.Key(list.ID), list.Name, qqCover(list), list.PlayCount, meta, nil) {
				a.openQQPlaylist(list)
			}
		}
	})
}
