package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

func TestBiliFirstPagePublishedBeforeRemainingPages(t *testing.T) {
	second, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pn") == "1" {
			fmt.Fprint(w, `{"code":0,"data":{"info":{"id":11,"title":"音乐","media_count":2},"has_more":true,"medias":[{"id":1,"title":"首批歌曲"}]}}`)
			return
		}
		close(second)
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, `{"code":0,"data":{"info":{"id":11},"has_more":false,"medias":[{"id":2,"title":"后续歌曲"}]}}`)
	}))
	defer srv.Close()
	c := bilibili.New()
	c.API = srv.URL
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	updates := make(chan biliFolderSnapshot, 2)
	done := make(chan error, 1)
	go func() {
		done <- readBiliFolderPages(ctx, c, 11, biliFolderSnapshot{}, func(s biliFolderSnapshot) { updates <- s })
	}()
	var first biliFolderSnapshot
	select {
	case first = <-updates:
	case <-ctx.Done():
		t.Fatal("first page was not published")
	}
	if len(first.tracks) != 1 || first.complete || first.nextPage != 2 {
		t.Fatal("first page hidden until completion")
	}
	select {
	case <-second:
	case <-ctx.Done():
		t.Fatal("second page never started")
	}
	select {
	case <-done:
		t.Fatal("reader completed before remaining page arrived")
	default:
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	last := <-updates
	if !last.complete || len(last.tracks) != 2 || first.tracks[0].Name != "首批歌曲" {
		t.Fatal("progressive result changed an earlier prefix")
	}
}

func TestBiliPartialReadResumesAndRetainsDataOnError(t *testing.T) {
	requested := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested++
		if r.URL.Query().Get("pn") != "2" {
			t.Error("successful first page was fetched again")
		}
		w.WriteHeader(412)
	}))
	defer srv.Close()
	c := bilibili.New()
	c.API = srv.URL
	seed := biliFolderSnapshot{info: bilibili.Folder{ID: 11, Name: "音乐"}, tracks: []netease.Track{{ID: 1, Name: "已读取"}}, nextPage: 2}
	err := readBiliFolderPages(context.Background(), c, 11, seed, func(biliFolderSnapshot) { t.Error("failed page replaced saved data") })
	var limited *bilibili.RequestLimitedError
	if !errors.As(err, &limited) || requested != 1 || seed.tracks[0].Name != "已读取" {
		t.Fatal("partial read lost data or ignored limit", err)
	}
}

func TestBiliCachedSwitchesDoNotClearTracksOrStartRequests(t *testing.T) {
	a := newTestApp()
	now := time.Now()
	a.bili.folderCache = map[int64]biliFolderSnapshot{
		11: {info: bilibili.Folder{ID: 11, Name: "A", Count: 1}, tracks: []netease.Track{{ID: 1, Name: "A的歌曲"}}, nextPage: 2, complete: true, savedAt: now},
		12: {info: bilibili.Folder{ID: 12, Name: "B", Count: 1}, tracks: []netease.Track{{ID: 2, Name: "B的歌曲"}}, nextPage: 2, complete: true, savedAt: now},
	}
	for _, id := range []int64{11, 12, 11} {
		a.loadBiliFolder(id)
		if a.bili.tracksLoading || !a.bili.tracksLoaded || len(a.bili.tracks) != 1 || a.bili.folderCache[id].tracks[0].Name != a.bili.tracks[0].Name {
			t.Fatal("cached folder switched through an empty loading state")
		}
	}
	current := a.bili.tracks[0].Name
	a.applyBiliFolderSnapshot(a.bili.accountVersion, a.bili.request-1, 12, biliFolderSnapshot{info: bilibili.Folder{Name: "过期"}})
	a.applyBiliFolderSnapshot(a.bili.accountVersion+1, a.bili.request, 11, biliFolderSnapshot{info: bilibili.Folder{Name: "别的账号"}})
	if a.bili.tracks[0].Name != current || a.bili.openName != "A" {
		t.Fatal("late request overwrote the selected folder")
	}
}

func TestBiliLoadingKeepsHeaderAndPlayablePartialSongs(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageBiliFolder, id: 11}
	a.bili.openName, a.bili.folderTotal, a.bili.tracksLoading = "音乐", 222, true
	screen := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.biliFolderPage(c) }, 1100, 700)
	screen.Frame()
	for _, label := range []string{"音乐", "222 首歌曲", "播放", "正在读取收藏夹"} {
		if !screen.HasText(label) {
			t.Fatal("loading header disappeared", label)
		}
	}
	a.bili.tracks = []netease.Track{{ID: 1, Provider: "bilibili", BiliBVID: "BV1GJ411x7h7", Name: "首批可播放歌曲", Duration: 100000}}
	a.bili.tracksLoaded = true
	screen.Frame()
	for _, label := range []string{"首批可播放歌曲", "已读取 1 首", "正在补齐其余歌曲"} {
		if !screen.HasText(label) {
			t.Fatal("partial songs hidden", label)
		}
	}
}

func BenchmarkBiliFolderCoverCount(b *testing.B) {
	a := newTestApp()
	a.wh.stats = &whale.Stats{Days: map[string]whale.Day{}, Durations: map[string]float64{}}
	for day := 0; day < 90; day++ {
		tracks := map[string]whale.TrackUse{}
		for song := 0; song < 200; song++ {
			id := fmt.Sprintf("song:%d", song)
			key := "bilibili:" + id
			a.wh.stats.Durations[key] = 200
			tracks[key] = whale.TrackUse{Source: whale.SourceBilibili, ID: id, MS: 100000}
		}
		a.wh.stats.Days[fmt.Sprint(day)] = whale.Day{Playlists: map[string]whale.PlaylistUse{"bilibili:11": {Tracks: tracks}}}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.whaleListCount(whale.SourceBilibili, "11")
	}
}

func TestBiliFolderCacheStaysBoundedAndKeepsCurrent(t *testing.T) {
	a := newTestApp()
	a.bili.openID = 1
	a.bili.folderCache = map[int64]biliFolderSnapshot{}
	for id := int64(1); id <= 20; id++ {
		a.bili.folderCache[id] = biliFolderSnapshot{usedAt: time.Unix(id, 0)}
	}
	a.trimBiliFolderCache()
	if len(a.bili.folderCache) != 12 {
		t.Fatal("folder cache grew without a bound")
	}
	if _, ok := a.bili.folderCache[1]; !ok {
		t.Fatal("visible folder was evicted")
	}
	if _, ok := a.bili.folderCache[2]; ok {
		t.Fatal("oldest unused folder was retained")
	}
}

func TestPlaylistCountCacheFollowsReloadedStatistics(t *testing.T) {
	a := newTestApp()
	if a.whaleListCount(whale.SourceBilibili, "11") != "0" {
		t.Fatal("empty statistics")
	}
	a.wh.stats = &whale.Stats{Durations: map[string]float64{"bilibili:video": 100}, Days: map[string]whale.Day{"today": {Playlists: map[string]whale.PlaylistUse{"bilibili:11": {Tracks: map[string]whale.TrackUse{"bilibili:video": {Source: whale.SourceBilibili, ID: "video", MS: 200000}}}}}}}
	if a.whaleListCount(whale.SourceBilibili, "11") != "2" || a.whaleListCount(whale.SourceBilibili, "11") != "2" {
		t.Fatal("reloaded statistics still show an old cached count")
	}
}

func TestBiliProgressExtendsOnlyTheUnchangedOriginalQueue(t *testing.T) {
	a, b, c := netease.Track{ID: 1}, netease.Track{ID: 2}, netease.Track{ID: 3}
	before, next := []netease.Track{a, b}, []netease.Track{a, b, c}
	if more := biliQueueExtension(before, next, before); len(more) != 1 || more[0].ID != 3 {
		t.Fatal("later pages did not join the original queue")
	}
	for _, queue := range [][]netease.Track{{b, a}, {a}, {a, b, c}} {
		if len(biliQueueExtension(before, next, queue)) != 0 {
			t.Fatal("user-edited queue was extended")
		}
	}
	if len(biliQueueExtension(before, []netease.Track{b, a, c}, before)) != 0 {
		t.Fatal("refreshed or sorted list changed the playback queue")
	}
}
