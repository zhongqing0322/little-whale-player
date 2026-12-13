package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

// Saved QQ tracks keep distinct artist credits, so opening a co-artist never routes into NetEase.
func TestQQSongArtistLinks(t *testing.T) {
	source := qqmusic.Track{ID: 80, MID: "song", Name: "合唱", Artists: []qqmusic.Artist{
		{ID: 41, MID: "artistA", Name: "主唱甲"},
		{ID: 43, MID: "artistB", Name: "主唱乙"},
	}}
	raw, err := json.Marshal(qqTracks([]qqmusic.Track{source})[0])
	if err != nil {
		t.Fatal(err)
	}
	var track netease.Track
	if err := json.Unmarshal(raw, &track); err != nil {
		t.Fatal(err)
	}
	if len(track.Artists) != 2 || track.Artists[1].QQMID != "artistB" {
		t.Fatalf("artist credits lost after restore: %+v", track.Artists)
	}
	a := newTestApp()
	a.settings = defaultSettings()
	r := route{page: pageQQ, text: "artist", id: 43}
	a.qql.collection = &qqCollection{at: r}
	screen := ui.NewTester(func(c *ui.Context) {
		a.artistLinks(c, &track, a.pal.text, a.pal.accent)
	}, 600, 200)
	screen.Frame()
	if err := screen.Click("主唱乙"); err != nil {
		t.Fatal(err)
	}
	if a.route != r {
		t.Fatalf("co-artist opened on wrong route: %+v", a.route)
	}
}

// The QQ weekly report counts only recent QQ plays and opens the matching statistics filter.
func TestQQWeekFiltersListening(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageHome}
	a.homeDailyQQ = true
	now := time.Now()
	days := make(map[string]whale.Day)
	days[now.Format("2006-01-02")] = whale.Day{Tracks: map[string]whale.TrackUse{
		"qqmusic:1": {ID: "1", Source: whale.SourceQQ, MS: 120000},
		"netease:1": {ID: "1", Source: whale.SourceNetease, MS: 420000},
		"local:1":   {ID: "1", Source: whale.SourceLocal, MS: 820000},
	}}
	days[now.AddDate(0, 0, -8).Format("2006-01-02")] = whale.Day{Tracks: map[string]whale.TrackUse{
		"qqmusic:2": {ID: "2", Source: whale.SourceQQ, MS: 220000},
	}}
	a.wh.loaded, a.wh.lib, a.wh.stats = true, &whale.Library{}, &whale.Stats{Days: days}
	screen := ui.NewTester(a.view, 1160, 900)
	screen.SetPreferences(ui.Preferences{ReduceMotion: true})
	screen.Frame()
	if err := screen.Click("周报"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if s := a.qql.home.deck.week; s.TotalMS != 120000 || s.TrackCount != 1 {
		t.Fatalf("wrong scope: %+v", s)
	}
	if err := screen.Click("查看统计"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageWhaleStats || a.wh.statsRange != 7 || a.wh.statsSource != whale.SourceQQ {
		t.Fatal("report did not open matching stats")
	}
}
