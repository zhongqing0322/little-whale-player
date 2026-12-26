package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

// Uses the repository's original synthetic artwork and fake song
// metadata only. The exact real playlist caches satisfy both provider
// loaders: no login, HTTP, streaming or playback is required.
func seedOnlineBookPlaylists(t *testing.T, a *app) {
	t.Helper()
	names := []string{"晴日散步", "午夜星光", "沿海列车", "云端来信", "蓝色信笺", "春日书页", "薄荷汽水", "微风日记"}
	a.lib.tracks = make([]netease.Track, len(names))
	qqSongs := make([]qqmusic.Track, len(names))
	netSongs := make([]netease.Track, len(names))
	biliSongs := make([]netease.Track, len(names))
	for i, name := range names {
		cover := fmt.Sprintf("fixture-shared-%d", i%12)
		tr := netease.Track{ID: int64(82000 + i), Name: name, Duration: int64(180000 + i*3000),
			Artists: []netease.Artist{{Name: "合成艺人"}},
			Album:   netease.Album{Name: "合成专辑", PicURL: cover}}
		a.lib.tracks[i] = tr
		netSongs[i] = tr
		biliSongs[i] = tr
		biliSongs[i].Provider = "bilibili"
		biliSongs[i].BiliBVID = fmt.Sprintf("offline-fixture-%d", i)
		q := qqmusic.Track{ID: int64(83000 + i), MID: fmt.Sprintf("offline%d", i),
			Name: name, Duration: tr.Duration, Artists: []qqmusic.Artist{{Name: "合成艺人"}}}
		q.Album.Name, q.Album.PicURL = tr.Album.Name, cover
		qqSongs[i] = q
	}
	installSharedPreviewArt(t, a)
	now := time.Now()
	qqName = "合成 QQ 账号"
	a.qql.uid, a.qql.loaded = 73001, true
	a.qql.made = []qqmusic.Playlist{
		{ID: 73100, Name: "晴天收藏", CoverURL: "fixture-shared-1", TrackCount: len(qqSongs), Tracks: qqSongs},
		{ID: 73199, Name: "我喜欢", SpecialType: 5, CoverURL: "fixture-shared-2", TrackCount: len(qqSongs), Tracks: qqSongs},
	}
	a.qql.saved = []qqmusic.Playlist{
		{ID: 73103, Name: "收藏的清晨歌单", CoverURL: "fixture-shared-3", TrackCount: len(qqSongs), Tracks: qqSongs},
	}
	a.qql.playlistCache = make(map[int64]qqPlaylistSnapshot)
	for _, pl := range append(append([]qqmusic.Playlist(nil), a.qql.made...), a.qql.saved...) {
		copy := pl
		a.qql.playlistCache[pl.ID] = qqPlaylistSnapshot{list: &copy, complete: true, savedAt: now, usedAt: now}
	}
	a.profile = &netease.Profile{UserID: 74001, Nickname: "合成网易账号"}
	a.mine = []netease.Playlist{
		{ID: 74101, Name: "月光档案", CoverURL: "fixture-shared-4", TrackCount: len(netSongs), Tracks: netSongs},
		{ID: 74187, Name: "我喜欢的音乐", SpecialType: 5, CoverURL: "fixture-shared-5", TrackCount: len(netSongs), Tracks: netSongs},
	}
	a.saved = []netease.Playlist{
		{ID: 74103, Name: "收藏的云间乐章", CoverURL: "fixture-shared-6", TrackCount: len(netSongs), Tracks: netSongs},
	}
	if a.playlistAt == nil {
		a.playlistAt = make(map[int64]time.Time)
	}
	for _, pl := range append(append([]netease.Playlist(nil), a.mine...), a.saved...) {
		copy := pl
		a.playlists[pl.ID], a.playlistAt[pl.ID] = &copy, now
	}
	a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 75001}
	folder := bilibili.Folder{ID: 75101, Name: "默认收藏夹", Cover: "fixture-shared-7", Count: len(biliSongs)}
	a.bili.folders = []bilibili.Folder{folder}
	a.bili.folderCache = map[int64]biliFolderSnapshot{folder.ID: {
		info: folder, tracks: biliSongs, complete: true, savedAt: now, usedAt: now,
	}}
	// Represent existing search state, but don't perform any online query.
	a.searched = route{page: pageSearch, query: "历史合成搜索", kind: netease.SearchSongs}
}

func onlineBookShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("WHALE_ONLINE_BOOK_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

func assertClassicOnlineSongs(t *testing.T, a *app, tt *ui.Tester, want route, title string) {
	t.Helper()
	if a.settings.BrowseWall || a.route != want || len(a.shownTracks) != 8 {
		t.Fatalf("classic provider did not open actual songs: route=%+v shown=%d want=%+v texts=%v", a.route, len(a.shownTracks), want, tt.Texts())
	}
	first, ok := tt.Find("晴日散步")
	if !ok || first.X < a.browseShell.seamW || !tt.HasText(title) {
		t.Fatalf("real song row/header absent from main pane: first=%+v found=%v", first, ok)
	}
	for _, text := range []string{"搜索 QQ 音乐歌曲", "创建的歌单", "收藏的歌单", "搜索结果", "上次搜索结果", "搜索歌曲", "曲库空态"} {
		if _, ok := tt.Find(text); ok {
			t.Fatalf("unwanted duplicate provider/search directory control %q", text)
		}
	}
	for _, control := range []string{"搜索", "在列表内搜索", "播放", "随机播放"} {
		if _, ok := tt.Find(control); !ok {
			t.Fatalf("actual shared song list control missing %q; texts=%v", control, tt.Texts())
		}
	}
	if a.pl.Playing() {
		t.Fatal("navigation started playback")
	}
}

func TestClassicOnlineBookRealPlaylistEntries(t *testing.T) {
	oldQQ := qqName
	t.Cleanup(func() { qqName = oldQQ })
	for _, width := range []int{1440, 880} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			height := 900
			if width < 1000 {
				height = 680
			}
			a, tt := landingFixture(t, false, width, height)
			seedOnlineBookPlaylists(t, a)
			landingSettle(a, tt)
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				landingSettle(a, tt)
			}
			click("曲库来源：QQ 音乐")
			qqLiked := route{page: pageQQPlaylist, id: 73199}
			assertClassicOnlineSongs(t, a, tt, qqLiked, "我喜欢")
			onlineBookShot(t, tt, fmt.Sprintf("classic-qq-%d", width))
			click("晴天收藏")
			qqChosen := route{page: pageQQPlaylist, id: 73100}
			assertClassicOnlineSongs(t, a, tt, qqChosen, "晴天收藏")
			click("曲库来源：网易云音乐")
			netLiked := route{page: pagePlaylist, id: 74187}
			assertClassicOnlineSongs(t, a, tt, netLiked, "我喜欢的音乐")
			onlineBookShot(t, tt, fmt.Sprintf("classic-netease-%d", width))
			click("曲库来源：QQ 音乐")
			assertClassicOnlineSongs(t, a, tt, qqChosen, "晴天收藏")

			// An implicit classic entry corresponds to the collection
			// wall in poster mode; a mode switch isn't a history click.
			history := len(a.history)
			click("切换到封面墙模式")
			if a.route != browseLanding(browseQQ) || !a.settings.BrowseWall ||
				!a.libraryWallData(a.libraryWallPage()).collections || len(a.history) != history {
				t.Fatal("classic default did not restore the corresponding poster collection")
			}
			if _, ok := tt.Find("上次搜索结果"); ok {
				t.Fatal("poster secondary search shortcut remained")
			}
			onlineBookShot(t, tt, fmt.Sprintf("poster-qq-%d", width))
			click("切换到常规模式")
			assertClassicOnlineSongs(t, a, tt, qqChosen, "晴天收藏")
			if len(a.history) != history {
				t.Fatal("implicit mode bridge polluted history")
			}

			// An explicit selected playlist is not the implicit bridge;
			// both presentations can still view its actual songs.
			click("我喜欢")
			assertClassicOnlineSongs(t, a, tt, qqLiked, "我喜欢")
			click("切换到封面墙模式")
			if a.route != qqLiked || a.libraryWallData(a.libraryWallPage()).collections {
				t.Fatal("explicit playlist was incorrectly replaced by the collection wall")
			}
			click("曲库来源：QQ 音乐")
			if a.route != browseLanding(browseQQ) {
				t.Fatal("poster provider entry did not restore its collection overview")
			}
			click("曲库来源：网易云音乐")
			if a.route != browseLanding(browseNetease) || !a.libraryWallData(a.libraryWallPage()).collections {
				t.Fatal("poster NetEase entry no longer collection wall")
			}
			onlineBookShot(t, tt, fmt.Sprintf("poster-netease-%d", width))
			click("切换到常规模式")
			assertClassicOnlineSongs(t, a, tt, netLiked, "我喜欢的音乐")

			// Bili retains its actual playlist template. The local root
			// now projects the real all-songs list without old index cards.
			click("曲库来源：哔哩哔哩")
			assertClassicOnlineSongs(t, a, tt, route{page: pageBiliFolder, id: 75101}, "默认收藏夹")
			onlineBookShot(t, tt, fmt.Sprintf("classic-bili-%d", width))
			click("曲库来源：本地曲库")
			localRoot := browseLanding(browseLocal)
			assertClassicOnlineSongs(t, a, tt, localRoot, "本地音乐")
			localHistory := len(a.history)
			click("全部歌曲")
			assertClassicOnlineSongs(t, a, tt, localRoot, "本地音乐")
			if len(a.history) != localHistory {
				t.Fatal("same list duplicated back history")
			}
		})
	}
}

func TestOnlineBookLateLibraryAndAccountScope(t *testing.T) {
	oldQQ := qqName
	t.Cleanup(func() { qqName = oldQQ })
	a, tt := landingFixture(t, false, 1440, 900)
	seedOnlineBookPlaylists(t, a)
	qqMade, qqSaved := a.qql.made, a.qql.saved
	netMade, netSaved := a.mine, a.saved
	a.qql.made, a.qql.saved, a.qql.loaded = nil, nil, false
	a.mine, a.saved = nil, nil
	a.librarySync.busy = true
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		landingSettle(a, tt)
	}
	click("曲库来源：QQ 音乐")
	if a.route != browseLanding(browseQQ) || !tt.HasText("正在读取 QQ 音乐歌单") {
		t.Fatal("QQ temporary loading directory not rendered")
	}
	click("曲库来源：网易云音乐")
	if a.route != browseLanding(browseNetease) || !tt.HasText("正在读取网易云音乐歌单") {
		t.Fatal("NetEase temporary loading directory not rendered")
	}
	a.qql.made, a.qql.saved, a.qql.loaded = qqMade, qqSaved, true
	landingSettle(a, tt)
	if a.route != browseLanding(browseNetease) {
		t.Fatal("late QQ reply stole current source")
	}
	a.mine, a.saved, a.librarySync.busy = netMade, netSaved, false
	landingSettle(a, tt)
	assertClassicOnlineSongs(t, a, tt, route{page: pagePlaylist, id: 74187}, "我喜欢的音乐")
	click("曲库来源：QQ 音乐")
	assertClassicOnlineSongs(t, a, tt, route{page: pageQQPlaylist, id: 73199}, "我喜欢")
	click("晴天收藏")
	// Lost previous membership or a replacement account must not
	// re-open the old remembered playlist ID.
	a.qql.accountVersion++
	a.qql.uid++
	a.qql.made = []qqmusic.Playlist{{ID: 73201, Name: "新账号真实歌单"}}
	a.qql.saved = nil
	if target := a.classicOnlineTarget(browseQQ); target.id != 73201 {
		t.Fatalf("QQ inherited old account target: %+v", target)
	}
	a.accountGen++
	a.profile = &netease.Profile{UserID: 74999}
	a.mine = nil
	a.saved = []netease.Playlist{{ID: 74998, Name: "新账号收藏歌单"}}
	if target := a.classicOnlineTarget(browseNetease); target.id != 74998 {
		t.Fatalf("NetEase inherited old account target: %+v", target)
	}
	if a.pl.Playing() {
		t.Fatal("account metadata test played audio")
	}
}

func TestOnlineBookClassicSearchHistoryIndependent(t *testing.T) {
	oldQQ := qqName
	t.Cleanup(func() { qqName = oldQQ })
	a, tt := landingFixture(t, false, 1440, 900)
	seedOnlineBookPlaylists(t, a)
	landingSettle(a, tt)
	if err := tt.Click("曲库来源：QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	landingSettle(a, tt)
	r := route{page: pageQQ, query: "offline search fixture", kind: netease.SearchSongs}
	a.qql.searchRoute, a.qql.result, a.qql.searchLoaded = r,
		[]netease.Track{{ID: 88001, Name: "离线搜索结果", Duration: 120000}}, true
	a.settings.SearchSource = "qq"
	a.openQQSearch(r.query)
	landingSettle(a, tt)
	if a.route != r || !tt.HasText("离线搜索结果") {
		t.Fatalf("real QQ search result lost: %+v", a.route)
	}
	for _, label := range []string{"搜索结果", "上次搜索结果"} {
		if _, ok := tt.Find(label); ok {
			t.Fatal("search duplicated in secondary menu")
		}
	}
	if _, ok := tt.Find("音乐来源"); !ok {
		t.Fatal("cross-provider results selector lost")
	}
	// Even though QQ remains the selected provider, its primary
	// navigation returns from search to the actual personal songs.
	if err := tt.Click("曲库来源：QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	landingSettle(a, tt)
	assertClassicOnlineSongs(t, a, tt, route{page: pageQQPlaylist, id: 73199}, "我喜欢")
	tt.Key(0, ui.KeyBack)
	landingSettle(a, tt)
	if a.route != r || !tt.HasText("离线搜索结果") || a.searched != r {
		t.Fatal("back/history discarded existing search results")
	}
	if a.pl.Playing() {
		t.Fatal("search test started playback")
	}
}
