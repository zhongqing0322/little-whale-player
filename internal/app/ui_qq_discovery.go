package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

const qqFMRadio = "qq-personal-fm"

type qqDiscovery struct {
	tab                                       int
	tags                                      []qqmusic.CategoryTag
	genre                                     int64
	styleShelves                              map[int64]*qqBrowseShelf
	stylesLoading, stylesFailed, stylesLoaded bool
	radar                                     []qqRadarGroup
	radarLoading, radarFailed                 bool
	radarAt                                   time.Time
	week                                      whale.Summary
	weekAt                                    time.Time
}

type qqRadarGroup struct {
	title  string
	tracks []netease.Track
}

var (
	fetchQQGenres   = qqmusic.PlaylistAllTags
	fetchQQCategory = qqmusic.CategoryPlaylists
	fetchQQRadar    = qqmusic.RecommendedSongShelves
	fetchQQFM       = qqmusic.PersonalRadio
)

func (a *app) qqDiscoveryDeck(c *ui.Context) {
	d := &a.qql.home.deck
	ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).Margin(0, 0, 12, 0).Children(func() {
		a.segmentedNamed(c.Key("pages"), "QQ 音乐推荐组件", &d.tab, "日推", "风格", "雷达", "FM", "周报")
	})
	switch d.tab {
	case 0:
		a.qqDailyHome(c.Key("daily"))
	case 1:
		a.qqStyleHome(c.Key("style"), d)
	case 2:
		a.qqRadarHome(c.Key("radar"), d)
	case 3:
		a.qqFMHome(c.Key("fm"))
	case 4:
		a.qqWeekHome(c.Key("week"), d)
	}
}

func (a *app) loadQQStyles(d *qqDiscovery) {
	if a.win == nil || d.stylesLoading || d.stylesFailed || d.stylesLoaded {
		return
	}
	d.stylesLoading = true
	version, uid := a.qql.accountVersion, a.qql.uid
	go func() {
		groups, err := fetchQQGenres()
		var tags []qqmusic.CategoryTag
		for _, group := range groups {
			if strings.Contains(group.Name, "流派") || strings.Contains(group.Name, "风格") || strings.Contains(group.Name, "曲风") {
				tags = append(tags, group.Tags...)
			}
		}
		a.post(func() {
			if a.qql.accountVersion != version || a.qql.uid != uid {
				return
			}
			d.stylesLoading, d.stylesFailed, d.stylesLoaded = false, err != nil, err == nil
			if len(tags) > 0 {
				d.tags = tags
				d.genre = tags[0].ID
				d.styleShelves = make(map[int64]*qqBrowseShelf)
			}
		})
	}()
}

func (a *app) qqStyleHome(c *ui.Context, d *qqDiscovery) {
	a.loadQQStyles(d)
	switch {
	case d.stylesLoading:
		a.dailyStatus(c, dailyMessage{title: "正在获取 QQ 音乐风格分类"})
	case d.stylesFailed:
		a.dailyStatus(c, dailyMessage{title: "风格分类暂时无法读取", button: "重试", action: func() {
			d.stylesFailed = false
			a.loadQQStyles(d)
		}})
	case len(d.tags) == 0:
		a.dailyStatus(c, dailyMessage{title: "暂无 QQ 音乐风格分类"})
	default:
		ui.Column(c).Gap(6).Children(func() {
			ui.Row(c.Key("genres")).Wrap().Gap(7).Children(func() {
				for _, tag := range d.tags {
					fill, fg := a.pal.hover.Over(a.pal.bg), a.pal.text
					if tag.ID == d.genre {
						fill, fg = a.pal.accent, a.pal.onAccent
					}
					if pillButton(c.Key(tag.ID), nil, tag.Name, fill, fg).Clicked() {
						d.genre = tag.ID
					}
				}
			})
			for _, tag := range d.tags {
				if tag.ID != d.genre {
					continue
				}
				shelf := d.styleShelves[tag.ID]
				if shelf == nil {
					shelf = &qqBrowseShelf{}
					d.styleShelves[tag.ID] = shelf
				}
				a.qqHomeSection(c.Key(tag.ID), tag.Name+"歌单", shelf, func() ([]qqmusic.Playlist, error) {
					page, err := fetchQQCategory(tag.ID, tag.ID, 0, "", 12, tag.IsAI())
					return page.Items, err
				}, 8)
				break
			}
		})
	}
}

func (a *app) loadQQRadar(d *qqDiscovery) {
	if a.win == nil || d.radarLoading || d.radarFailed || time.Since(d.radarAt) < 30*time.Minute {
		return
	}
	d.radarLoading = true
	version, uid := a.qql.accountVersion, a.qql.uid
	go func() {
		groups, err := fetchQQRadar()
		var shelves []qqRadarGroup
		for _, group := range groups {
			tracks := qqTracks(group.Tracks)
			if len(tracks) > 0 {
				shelves = append(shelves, qqRadarGroup{title: group.Title, tracks: tracks})
			}
		}
		a.post(func() {
			if a.qql.accountVersion != version || a.qql.uid != uid {
				return
			}
			d.radarLoading, d.radarFailed = false, err != nil
			if err == nil {
				d.radar, d.radarAt = shelves, time.Now()
			}
		})
	}()
}

func (a *app) qqRadarHome(c *ui.Context, d *qqDiscovery) {
	if !a.qqSignedIn() {
		a.dailyStatus(c, dailyMessage{title: "登录 QQ 音乐查看推荐雷达", button: "扫码登录", action: a.openQQLogin})
		return
	}
	a.loadQQRadar(d)
	if len(d.radar) == 0 {
		switch {
		case d.radarLoading:
			a.dailyStatus(c, dailyMessage{title: "正在获取 QQ 音乐推荐雷达"})
		case d.radarFailed:
			a.dailyStatus(c, dailyMessage{title: "推荐雷达暂时无法读取", button: "重试", action: func() {
				d.radarFailed = false
				a.loadQQRadar(d)
			}})
		default:
			a.dailyStatus(c, dailyMessage{title: "QQ 音乐暂未提供推荐分组"})
		}
		return
	}
	ui.Column(c).Gap(10).Children(func() {
		for i, group := range d.radar {
			a.qqRecommendationCard(c.Key(i), group.title, "QQ 音乐 · 推荐雷达", group.tracks, func() {
				a.open(route{page: pageDaily, text: qqRadarSource, id: int64(i), query: group.title})
			})
		}
	})
}

func (a *app) qqRadarPage(c *ui.Context) {
	r := a.route
	shelves := a.qql.home.deck.radar
	if r.id < 0 || r.id >= int64(len(shelves)) || shelves[r.id].title != r.query || !a.qqSignedIn() {
		a.centered(c, "这组推荐已更新", func() { a.open(route{page: pageHome}) })
		return
	}
	group := shelves[r.id]
	a.toolRows(c, group.tracks, true, func(c *ui.Context) {
		a.listHeader(c, listHead{kind: "QQ 音乐 · 推荐雷达", title: group.title, meta: whaleSongCount(len(group.tracks)),
			cover: group.tracks[0].Album.PicURL, tracks: group.tracks})
	})
}

func (a *app) qqFMHome(c *ui.Context) {
	if !a.qqSignedIn() {
		a.dailyStatus(c, dailyMessage{title: "登录 QQ 音乐收听私人 FM", button: "扫码登录", action: a.openQQLogin})
		return
	}
	title, label := "QQ 音乐 · 私人 FM", "开始收听"
	ours := a.pl.Radio() == qqFMRadio
	starting := a.radioStarting == qqFMRadio
	switch {
	case starting:
		label = "正在连接…"
	case ours && a.pl.Playing():
		label = "暂停"
	case ours:
		label = "继续收听"
	}
	a.dailyStatus(c, dailyMessage{title: title, text: "连续播放 QQ 音乐的个性化电台推荐", button: label, action: func() {
		if starting {
			return
		}
		if ours {
			a.pl.TogglePlay()
		} else {
			a.startQQFM()
		}
	}})
}

func (a *app) startQQFM() {
	req := a.requestRadio(qqFMRadio)
	feed := a.qqFMFeed(true)
	feed(func(tracks []netease.Track) {
		if !a.acceptRadio(req) {
			return
		}
		if len(tracks) == 0 {
			a.toast = "QQ 音乐私人 FM 暂时无法播放，请稍后再试"
			return
		}
		a.pl.PlayRadio(qqFMRadio, tracks, feed)
	})
}

func (a *app) qqFMFeed(first bool) func(func([]netease.Track)) {
	version, uid := a.qql.accountVersion, a.qql.uid
	return func(got func([]netease.Track)) {
		if version != a.qql.accountVersion || uid != a.qql.uid || !a.qqSignedIn() {
			got(nil)
			return
		}
		initial := first
		first = false
		go func() {
			songs, err := fetchQQFM(initial)
			a.post(func() {
				if version != a.qql.accountVersion || uid != a.qql.uid || err != nil {
					got(nil)
					return
				}
				got(playable(qqTracks(songs)))
			})
		}()
	}
}

func (a *app) qqWeekHome(c *ui.Context, d *qqDiscovery) {
	a.loadWhale(false)
	if a.wh.err != "" {
		a.dailyStatus(c, dailyMessage{title: "收听记录暂时无法读取", button: "重试", action: func() { a.loadWhale(true) }})
		return
	}
	if a.wh.stats == nil {
		a.dailyStatus(c, dailyMessage{title: "正在读取收听记录"})
		return
	}
	if time.Since(d.weekAt) > 2*time.Second {
		d.weekAt = time.Now()
		d.week = a.wh.stats.Summary(whale.Range{Days: 7, Source: whale.SourceQQ}, d.weekAt)
	}
	a.dailyStatus(c, dailyMessage{
		title: "QQ 音乐收听周报",
		text: fmt.Sprintf("Whale 近 7 天记录 · %s · %d 首歌曲 · %d 个收听日",
			whaleDuration(d.week.TotalMS), d.week.TrackCount, d.week.ListenedDays),
		button: "查看统计",
		action: func() {
			a.wh.statsRange, a.wh.statsSource = 7, whale.SourceQQ
			a.wh.statsCache = nil
			a.open(route{page: pageWhaleStats})
		},
	})
}
