package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

// An unavailable NetEase home still exposes QQ recommendations, and opening the loaded list keeps its provider.
func TestDailySourcesKeepQQIndependent(t *testing.T) {
	old := qqName
	qqName = ""
	t.Cleanup(func() { qqName = old })
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageHome}
	a.homeErr = "network unavailable"
	screen := ui.NewTester(a.view, 1160, 820)
	screen.SetPreferences(ui.Preferences{ReduceMotion: true})
	screen.Frame()
	if err := screen.Click("QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if !a.homeDailyQQ || !screen.HasText("登录 QQ 音乐查看每日推荐") {
		t.Fatal("QQ login state did not open after a NetEase network error")
	}

	qqName = "测试账号"
	const date = "2026-12-13"
	a.qql.uid, a.qql.accountVersion = 42, 2
	a.qql.daily = qqDailyRecommendations{day: date, loading: true}
	song := qqmusic.Track{ID: 202, MID: "fake", Name: "QQ 日推测试歌曲", Duration: 90000}
	a.qqDailyAnswered(1, 42, date, []qqmusic.Track{song}, nil)
	if len(a.qql.daily.tracks) != 0 {
		t.Fatal("a response from a previous account was applied")
	}
	a.qqDailyAnswered(2, 42, date, nil, errors.New("offline"))
	if status := a.dailyNotice(true); status.button != "重试" {
		t.Fatal("QQ errors did not offer retry")
	}
	a.qql.daily.loading = true
	a.qqDailyAnswered(2, 42, date, []qqmusic.Track{song}, nil)
	a.daily = []netease.Track{{ID: 20, Name: "网易云歌曲测试"}}
	screen.Frame()
	if err := screen.Click("查看歌曲"); err != nil {
		t.Fatal(err)
	}
	screen.Advance(time.Second)
	if a.route != (route{page: pageDaily, text: dailyQQSource}) || !screen.HasText(song.Name) || screen.HasText("网易云歌曲测试") {
		t.Fatal("opened a daily list from the wrong provider")
	}
	if len(a.shownTracks) != 1 || a.shownTracks[0].QQID != song.ID {
		t.Fatal("QQ tracks did not retain their playback IDs")
	}
}

// Filters and the pie view can be used with actual data on the same statistics page.
func TestListeningDashboardKeepsFiltersWhenChangingChart(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageWhaleStats}
	a.wh.loaded = true
	a.wh.lib = &whale.Library{}
	now := time.Now()
	a.wh.stats = &whale.Stats{StartedAt: now.UnixMilli(), Days: map[string]whale.Day{
		now.Format("2006-01-02"): {Tracks: map[string]whale.TrackUse{
			"qqmusic:1": {ID: "1", Source: whale.SourceQQ, Title: "QQ 测试", MS: 180000},
			"local:1":   {ID: "1", Source: whale.SourceLocal, Title: "本地测试", MS: 3600000},
		}},
	}}
	screen := ui.NewTester(a.view, 1160, 820)
	screen.SetPreferences(ui.Preferences{ReduceMotion: true})
	screen.Frame()
	if err := screen.Click("QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if err := screen.Click("饼图"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if a.wh.statsView != "pie" || a.wh.statsSource != whale.SourceQQ || a.wh.statsCache.summary.TotalMS != 180000 {
		t.Fatal("chart change lost the source filter")
	}
}
