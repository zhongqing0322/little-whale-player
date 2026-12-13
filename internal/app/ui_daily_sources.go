package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

const (
	dailyQQSource = "qqmusic"
	qqRadarSource = "qqmusic-radar"
)

var fetchQQDaily = qqmusic.DailySongs

type qqDailyRecommendations struct {
	tracks          []netease.Track
	day             string
	loading, failed bool
}

func (a *app) loadQQDaily() {
	daily := &a.qql.daily
	if !a.qqSignedIn() || a.win == nil || daily.loading {
		return
	}
	day := time.Now().In(beijing).Format("2006-01-02")
	if daily.day == day {
		return
	}
	*daily = qqDailyRecommendations{day: day, loading: true}
	version := a.qql.accountVersion
	uid := a.qql.uid
	go func() {
		songs, err := fetchQQDaily()
		a.post(func() { a.qqDailyAnswered(version, uid, day, songs, err) })
	}()
}

func (a *app) qqDailyAnswered(version uint64, uid int64, day string, songs []qqmusic.Track, err error) {
	daily := &a.qql.daily
	if version != a.qql.accountVersion || uid != a.qql.uid || day != daily.day || !daily.loading {
		return
	}
	daily.loading, daily.failed = false, err != nil
	if err == nil {
		daily.tracks = qqTracks(songs)
	}
}

func (a *app) dailySourcePicker(c *ui.Context, qq bool, selectSource func(bool)) {
	at := 0
	if qq {
		at = 1
	}
	ui.Row(c).Gap(14).Wrap().AlignItems(ui.Center).Margin(0, 0, 16, 0).Children(func() {
		ui.Text(c, "推荐来源").FontSize(13).FontWeight(600).TextColor(a.pal.muted)
		a.segmentedControl(c.Key("source"), &at, []string{"网易云音乐", "QQ 音乐"}, true, func(i int) { selectSource(i == 1) })
	})
}

type dailyMessage struct {
	title, text, button string
	action              func()
}

func (a *app) dailyNotice(qq bool) dailyMessage {
	if !qq {
		switch {
		case a.homeLoading:
			return dailyMessage{title: "正在获取网易云推荐"}
		case a.homeErr != "":
			return dailyMessage{title: "网易云推荐暂时无法读取", button: "重试", action: a.loadHome}
		default:
			return dailyMessage{title: "网易云今天暂无每日推荐", button: "重新获取", action: a.loadHome}
		}
	}
	switch {
	case !a.qqSignedIn():
		return dailyMessage{title: "登录 QQ 音乐查看每日推荐", text: "根据你的 QQ 音乐账号获取推荐歌曲", button: "扫码登录", action: a.openQQLogin}
	case a.qql.daily.loading:
		return dailyMessage{title: "正在获取 QQ 音乐推荐"}
	case a.qql.daily.failed:
		return dailyMessage{title: "QQ 音乐推荐暂时无法读取", button: "重试", action: a.retryQQDaily}
	default:
		return dailyMessage{title: "QQ 音乐今天暂无每日推荐", button: "重新获取", action: a.retryQQDaily}
	}
}

func (a *app) retryQQDaily() {
	a.qql.daily.day = ""
	a.loadQQDaily()
}

func (a *app) dailyStatus(c *ui.Context, msg dailyMessage) {
	p := a.pal
	fill, edge := a.cardColors()
	ui.Column(c).Padding(22).Gap(8).Radius(14).Background(fill).Border(1, edge).Children(func() {
		ui.Text(c, msg.title).FontSize(17).FontWeight(700)
		if msg.text != "" {
			ui.Text(c, msg.text).FontSize(13).TextColor(p.muted)
		}
		if msg.action != nil {
			ui.Row(c).Margin(6, 0, 0, 0).Children(func() {
				if pillButton(c.Key("daily-action"), nil, msg.button, p.accent, p.onAccent).Clicked() {
					msg.action()
				}
			})
		}
	})
}

func (a *app) qqDailyHome(c *ui.Context) {
	a.loadQQDaily()
	songs := a.qql.daily.tracks
	if len(songs) == 0 {
		a.dailyStatus(c, a.dailyNotice(true))
		return
	}
	a.qqRecommendationCard(c, "今日推荐歌曲", "QQ 音乐", songs, func() {
		a.open(route{page: pageDaily, text: dailyQQSource})
	})
}

func (a *app) qqRecommendationCard(c *ui.Context, title, provider string, songs []netease.Track, view func()) {
	p := a.pal
	fill, edge := a.cardColors()
	ui.Row(c).Radius(20).Background(fill).Border(1, edge).Padding(20).AlignItems(ui.Center).Gap(20).Children(func() {
		a.cover(c, songs[0].Album.PicURL, 256, 124, 14).Shrink(0)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, provider).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, title).FontSize(26).FontWeight(800).MaxLines(2)
			ui.Text(c, dailyArtists(songs)).FontSize(13).TextColor(p.muted).SingleLine()
			ui.Row(c).Gap(8).Wrap().Margin(10, 0, 0, 0).Children(func() {
				ours := a.queueIs(songs)
				a.dailyPlayButton(c.Key("play"), songs, ours, ours && a.pl.Playing())
				if a.wordPill(c.Key("view"), iconListPlus, "查看歌曲", true).Clicked() {
					view()
				}
			})
		})
	})
}
