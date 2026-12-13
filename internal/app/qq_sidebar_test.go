package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/qqmusic"
)

func TestQQSidebarPlaylistsFoldIndependently(t *testing.T) {
	prior := qqName
	qqName = "测试账号"
	t.Cleanup(func() { qqName = prior })
	a := &app{settings: defaultSettings(), motion: motionOff}
	a.qql = qqLib{
		loaded: true,
		made:   []qqmusic.Playlist{{ID: 42, Name: "测试创建歌单"}},
		saved:  []qqmusic.Playlist{{ID: 43, Name: "测试收藏歌单"}},
	}
	screen := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			a.qqSidebarPlaylists(c.Key("mine"), "QQ 音乐 · 我的歌单", a.qql.made, &a.qqMineCollapsed)
			a.qqSidebarPlaylists(c.Key("saved"), "QQ 音乐 · 收藏歌单", a.qql.saved, &a.qqSavedCollapsed)
		})
	}, 360, 420)
	screen.Frame()
	if !screen.HasText("测试创建歌单") || !screen.HasText("测试收藏歌单") {
		t.Fatal("两类歌单应在侧栏直接可见")
	}
	if err := screen.Click("QQ 音乐 · 我的歌单"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if screen.HasText("测试创建歌单") || !screen.HasText("测试收藏歌单") {
		t.Fatal("折叠创建歌单时，收藏分组应继续可见")
	}
	if err := screen.Click("QQ 音乐 · 我的歌单"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if !screen.HasText("测试创建歌单") {
		t.Fatal("再次点击应展开创建歌单")
	}
}
