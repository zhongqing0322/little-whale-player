package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

func TestQQSearchSwitchKeepsActiveListStateIntact(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageSearch, query: "鱼玄机", kind: netease.SearchSongs}
	tracks := make([]netease.Track, 60)
	for i := range tracks {
		tracks[i] = netease.Track{ID: int64(i + 100), Name: fmt.Sprintf("搜索结果 %d", i)}
	}
	a.searches = map[route]*searchData{
		a.route: {page: paged{loaded: true}, res: netease.SearchResult{Songs: tracks, Total: 60}},
	}
	screen := ui.NewTester(a.view, 1180, 780)
	screen.Frame()
	if err := screen.Click("QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	screen.Advance(time.Second)
	screen.Frame()
	if a.route.page != pageQQ || a.route.query != "鱼玄机" || !a.qql.searchMode {
		t.Fatalf("source switch did not open the QQ search for this query: %+v", a.route)
	}
}

func TestQQCurrentSongShowsPublicHeartCount(t *testing.T) {
	a := newTestApp()
	a.redCounts = map[int64]*redCountState{-43: {known: true, value: netease.RedCount{Count: 1000001, Description: "4100w+"}}}
	tr := netease.Track{ID: -43, QQID: 42}
	screen := ui.NewTester(func(c *ui.Context) {
		a.countedHeart(c, &tr, 16, a.pal.text, true)
	}, 260, 72)
	screen.Frame()
	if !screen.HasText("4100w+ 人喜欢") || screen.HasText("1000001 人喜欢") {
		t.Fatalf("QQ red count did not render: %v", screen.Texts())
	}
}

func TestQQProfileKeepsReturnedAvatar(t *testing.T) {
	before := qqName
	t.Cleanup(func() { qqName = before })
	a := newTestApp()
	a.applyQQProfile(&qqmusic.Profile{Nickname: "测试用户", AvatarURL: "https://q1.qlogo.cn/example"})
	a.applyQQProfile(&qqmusic.Profile{Nickname: "测试用户"})
	if qqName != "测试用户" || a.qq.avatar != "https://q1.qlogo.cn/example" {
		t.Fatal("a profile refresh lost the QQ avatar")
	}
}

func TestQQPlaylistMenuSeparatesOwnAndSavedActions(t *testing.T) {
	a := newTestApp()
	owned := qqmusic.Playlist{ID: 71, Name: "自己的歌单", Editable: true}
	saved := qqmusic.Playlist{ID: 72, Name: "已收藏的歌单"}
	a.qql.made, a.qql.saved = []qqmusic.Playlist{owned}, []qqmusic.Playlist{saved}
	labels := func(list qqmusic.Playlist) (out []string) {
		for _, group := range a.qqPlaylistMenu(list) {
			for _, item := range group {
				out = append(out, item.label)
			}
		}
		return
	}
	if got := labels(owned); !slices.Equal(got, []string{"重命名…", "更换封面…", "分享", "删除歌单…"}) {
		t.Fatalf("own playlist actions: %q", got)
	}
	if got := labels(saved); !slices.Equal(got, []string{"分享", "取消收藏…"}) {
		t.Fatalf("saved playlist actions: %q", got)
	}
}

func TestQQTrackCoverUsesDifferentImageSizes(t *testing.T) {
	song := qqmusic.Track{ID: 3, Album: qqmusic.Album{PicURL: "https://y.gtimg.cn/music/photo_new/T002R500x500M000fixture.jpg"}}
	tr := qqTracks([]qqmusic.Track{song})[0]
	small, large := netease.Sized(tr.Album.PicURL, 96), netease.Sized(tr.Album.PicURL, 600)
	if !strings.Contains(small, "R120x120") || !strings.Contains(large, "R800x800") {
		t.Fatalf("incorrect sizes: %s %s", small, large)
	}
}
