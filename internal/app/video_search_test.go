package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"testing"
	"time"
)

func TestSearchVideoPlatformRoundTrip(t *testing.T) {
	for _, width := range []int{880, 1180} {
		a := newTestApp()
		a.settings = defaultSettings()
		const q = "起风了"
		r := route{page: pageBilibili, query: q, kind: netease.SearchSongs}
		a.bili.searchQuery = q
		a.bili.searchPage = 2
		a.bili.searchLoaded = true
		a.bili.searchOrder = 1
		a.bili.total = 1
		a.bili.search = []netease.Track{{ID: -123, Name: "【完整版】起风了 现场演唱版本 · 很长很长的一个视频标题，包含歌手、翻唱者、作品名和现场信息", Provider: "bilibili", BiliViews: 1200, BiliPublished: 1700000000, Artists: []netease.Artist{{Name: "示例作者"}}}}
		a.qql.searchRoute = route{page: pageQQ, query: q, kind: netease.SearchSongs}
		a.qql.searchLoaded = true
		a.qql.searchOffset = 40
		a.qql.resultError = "测试错误"
		a.lastNetSearch = route{page: pageSearch, query: q, kind: netease.SearchSongs}
		a.searches[a.lastNetSearch] = &searchData{page: paged{loaded: true}}
		a.show(r)
		screen := ui.NewTester(a.view, width, 780)
		screen.SetPreferences(ui.Preferences{ReduceMotion: true})
		screen.Frame()
		screen.Advance(time.Second)
		for _, label := range []string{"视频", "bilibili · 找到 1 个视频", "已加载 1 个视频", "最多播放"} {
			if _, ok := screen.Find(label); !ok {
				t.Fatalf("%d: missing %s", width, label)
			}
		}
		if _, ok := screen.Find("加载更多"); ok {
			t.Fatal("manual paging button")
		}
		for _, tab := range []string{"QQ 音乐", "网易云音乐", "bilibili"} {
			if err := screen.Click(tab); err != nil {
				t.Fatal(err)
			}
			screen.Advance(time.Second)
			screen.Frame()
		}
		if a.route != r || a.bili.searchPage != 2 || a.bili.searchOrder != 1 || a.qql.searchOffset != 40 || a.qql.resultError != "测试错误" || a.settings.SearchSource != "bilibili" {
			t.Fatalf("lost independent results: %+v", a.route)
		}
	}
}

func TestBiliPageFootAutoLoadsOnce(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageBilibili, query: "dj"}
	a.motion = motionFull
	pg := paged{loaded: true, more: true}
	count := 0
	screen := ui.NewTester(func(c *ui.Context) {
		a.pageFoot(c, &pg, func() { count++; pg.loading = true })
	}, 880, 780)
	for range 5 {
		screen.Frame()
		screen.Advance(50 * time.Millisecond)
	}
	if count != 1 {
		t.Fatalf("auto requests: %d", count)
	}
	if _, ok := screen.Find("加载更多"); ok {
		t.Fatal("manual button")
	}
	pg.loading = false
	pg.more = false
	screen.Frame()
	if count != 1 {
		t.Fatal("extra request at end")
	}
}
