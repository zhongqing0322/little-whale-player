package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

func TestUnifiedRefreshKeepsOldSongsUntilComplete(t *testing.T) {
	tracks := []netease.Track{{ID: 1, Name: "旧列表第一首"}, {ID: 2, Name: "旧列表第二首"}}
	a := newTestApp()
	old := &netease.Playlist{ID: 11, Name: "歌单", Tracks: tracks, TrackCount: 2}
	a.playlists[11] = old
	a.playlistLoads = map[int64]*playlistLoadingState{11: {loading: true, refreshing: true}}
	a.applyNeteasePlaylistProgress(11, &netease.Playlist{ID: 11, Tracks: tracks[:1]}, false)
	if a.playlists[11] != old {
		t.Fatal("netease refresh cleared the previous complete list")
	}
	a.playlistAnswered(a.accountGen, 11, nil, errors.New("offline"))
	if a.playlists[11] != old || a.playlistLoads[11].err == "" {
		t.Fatal("failed netease refresh discarded cached data")
	}
	a.playlistAnswered(a.accountGen, 11, &netease.Playlist{ID: 11, Tracks: tracks[:1]}, nil)
	if len(a.playlists[11].Tracks) != 1 {
		t.Fatal("completed refresh did not apply remote removals")
	}

	a.bili.openID, a.bili.request = 11, 2
	a.bili.tracks = tracks
	a.bili.tracksLoaded, a.bili.tracksLoading = true, true
	a.applyBiliFolderSnapshot(0, 2, 11, biliFolderSnapshot{info: bilibili.Folder{ID: 11}, tracks: tracks[:1], complete: false})
	if len(a.bili.tracks) != 2 {
		t.Fatal("bilibili refresh cleared the previous complete list")
	}
	a.applyBiliFolderSnapshot(0, 2, 11, biliFolderSnapshot{info: bilibili.Folder{ID: 11}, tracks: tracks[:1], complete: true})
	if len(a.bili.tracks) != 1 {
		t.Fatal("completed bilibili refresh did not replace old data")
	}

	a.qql.openID, a.qql.request, a.qql.uid = 11, 3, 7
	a.qql.tracks = []qqmusic.Track{{ID: 1, Name: "第一首"}, {ID: 2, Name: "第二首"}}
	a.qql.tracksIn = true
	partial := &qqmusic.Playlist{ID: 11, Tracks: a.qql.tracks[:1]}
	a.applyQQPlaylistProgress(0, 3, 7, partial, false)
	if len(a.qql.tracks) != 2 {
		t.Fatal("qq refresh cleared the previous complete list")
	}
	a.applyQQPlaylistProgress(0, 3, 7, partial, true)
	if len(a.qql.tracks) != 1 {
		t.Fatal("completed qq refresh did not replace old data")
	}
}

func TestQQCachedSwitchAndLateAccountReply(t *testing.T) {
	a := newTestApp()
	a.qql.uid = 7
	a.qql.playlistCache = map[int64]qqPlaylistSnapshot{}
	for _, id := range []int64{11, 12} {
		a.qql.playlistCache[id] = qqPlaylistSnapshot{list: &qqmusic.Playlist{ID: id, Name: "已读歌单", Tracks: []qqmusic.Track{{ID: id, Name: "已读歌曲"}}, TrackCount: 1}, complete: true, savedAt: time.Now()}
	}
	for _, id := range []int64{11, 12, 11} {
		a.startQQPlaylist(qqmusic.Playlist{ID: id}, false)
		if a.qql.playlistLoading.loading || !a.qql.tracksIn || a.qql.tracks[0].ID != id {
			t.Fatal("cached QQ switch started an empty loading state")
		}
		first := a.qqDisplayedTracks()
		again := a.qqDisplayedTracks()
		if &first[0] != &again[0] {
			t.Fatal("QQ tracks were converted again on every frame")
		}
	}
	a.applyQQPlaylistProgress(a.qql.accountVersion+1, a.qql.request, 7, &qqmusic.Playlist{ID: 11, Name: "旧账号", Tracks: []qqmusic.Track{{ID: 99}}}, true)
	if a.qql.tracks[0].ID != 11 {
		t.Fatal("late account reply overwrote the selected playlist")
	}
}

func TestPlaylistLoadingFooterIsSharedAndNonDestructive(t *testing.T) {
	for _, noun := range []string{"歌单", "收藏夹"} {
		a := newTestApp()
		state := playlistLoadingState{loading: true, refreshing: true, received: 20, total: 200}
		screen := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.playlistLoadingFooter(c, state, noun, func() {}) }, 800, 200)
		screen.Frame()
		if !screen.HasText("现有歌曲仍可播放") {
			t.Fatal("refresh discarded the old-list message", noun)
		}
		state.loading = false
		state.err = "读取未完成"
		screen.Frame()
		if !screen.HasText("读取未完成") || !screen.HasText("重试") {
			t.Fatal("partial error replaced the loading footer")
		}
	}
}

func TestBilibiliSongSubtitleOnlyShowsUploader(t *testing.T) {
	a := newTestApp()
	track := netease.Track{Provider: "bilibili", BiliBVID: "BV1GJ411x7h7", Artists: []netease.Artist{{Name: "测试UP主"}}}
	screen := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Row(c).Children(func() { a.trackAvailabilityBadge(c, &track); ui.Text(c, track.ArtistNames()) })
	}, 400, 80)
	screen.Frame()
	if !screen.HasText("测试UP主") || screen.HasText("bilibili") {
		t.Fatal("platform badge remains beside the uploader")
	}
}
