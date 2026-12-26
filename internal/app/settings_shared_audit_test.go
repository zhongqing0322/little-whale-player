package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

func auditSettingsOpen(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	a.bili.initialized = true
	if err := tt.Click("书脊设置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.settingsView.open {
		t.Fatal("actual settings did not open")
	}
}
func auditSettingsSearch(t *testing.T, tt *ui.Tester, q string) {
	t.Helper()
	if err := tt.Click("搜索设置"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(q)
	settle(tt)
}
func TestSharedSettingsSearchAndRealBindings(t *testing.T) {
	oldData, oldProfile := candidateData, candidateProfile
	candidateData, candidateProfile = t.TempDir(), t.TempDir()
	t.Cleanup(func() { candidateData, candidateProfile = oldData, oldProfile })
	a, tt := landingFixture(t, false, 1440, 900)
	a.settings.Visualizer.Style = "monet"
	a.settings.Visualizer.Background = "monet"
	a.settings.Visualizer.Version = 2
	auditSettingsOpen(t, a, tt)
	for _, old := range []string{"封面上的顶部遮罩", "高清动态文字"} {
		auditSettingsSearch(t, tt, old)
		if !tt.HasText("没有找到「" + old + "」相关的设置") {
			t.Fatalf("obsolete setting searchable: %s", old)
		}
	}
	auditSettingsSearch(t, tt, "镜像布局")
	before := a.settings.Visualizer.Mirror
	if err := tt.Click("启用镜像布局"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.settings.Visualizer.Mirror == before || loadSettingsFrom(a.settings.path).Visualizer.Mirror == before {
		t.Fatal("new shared mirror setting not applied/persisted")
	}
	auditSettingsSearch(t, tt, "莫奈字号")
	r, ok := tt.Find("莫奈字号滑杆")
	if !ok {
		t.Fatal("new Monet setting absent from settings search")
	}
	beforeScale := a.settings.Visualizer.MonetFontScale
	tt.ClickAt(r.X+r.W*.93, r.Y+r.H*.5)
	settle(tt)
	if a.settings.Visualizer.MonetFontScale == beforeScale || loadSettingsFrom(a.settings.path).Visualizer.MonetFontScale != a.settings.Visualizer.MonetFontScale {
		t.Fatalf("Monet range not applied/saved old %.2f new %.2f bounds=%+v", beforeScale, a.settings.Visualizer.MonetFontScale, r)
	}
	auditSettingsSearch(t, tt, "播放栏玻璃")
	if err := tt.Click("毛玻璃"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.settings.BarFrost || !a.settings.LiquidGlass || !loadSettingsFrom(a.settings.path).BarFrost {
		t.Fatal("shared frosted transport preference inactive")
	}
	if err := tt.Click("跟随材质"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.settings.BarFrost || !a.settings.LiquidGlass {
		t.Fatal("follow material did not clear frost override")
	}
	if err := tt.Click("纯色"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.settings.LiquidGlass || a.settings.GlobalGlass || a.settings.BarFrost || loadSettingsFrom(a.settings.path).LiquidGlass {
		t.Fatal("pure shared transport did not disable real glass")
	}
	for _, q := range []string{"音量均衡", "原文下方", "自定义背景", "播放页自定义图片", "歌词字号", "歌曲缓存上限", "全局快捷键", "GitHub"} {
		auditSettingsSearch(t, tt, q)
		if !tt.HasText(q) && !tt.HasText("播放页"+q) {
			t.Fatalf("real setting missing from search: %s", q)
		}
	}
	if a.pl.Playing() {
		t.Fatal("settings audit started audio")
	}
}

func TestSharedHotCommentsFromRealSettings(t *testing.T) {
	oldData, oldProfile := candidateData, candidateProfile
	candidateData, candidateProfile = t.TempDir(), t.TempDir()
	t.Cleanup(func() { candidateData, candidateProfile = oldData, oldProfile })
	a, tt := landingFixture(t, true, 1440, 900)
	tr := *a.pl.Current()
	a.settings.Visualizer.Style = "still"
	a.settings.Visualizer.Background = "common"
	a.settings.Visualizer.Static = true
	a.settings.HotComments, a.settings.HotAll = false, false
	a.pl.SetLyrics([]lyrics.Line{{At: 20 * time.Second, End: 25 * time.Second, Text: "An original quiet test line"}, {At: 25 * time.Second, End: 30 * time.Second, Text: "A second original exercise"}})
	a.pl.Seek(23 * time.Second)
	cm := netease.Comment{ID: 1234, Content: "Synthetic reader comment only", LikedCount: 7}
	cm.User.Nickname = "Offline fixture"
	a.comments = commentState{track: tr.ID, loaded: true, hot: []netease.Comment{cm}}
	auditSettingsOpen(t, a, tt)
	auditSettingsSearch(t, tt, "热评模式")
	if err := tt.Click("启用热评模式"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.settings.HotComments || !a.settings.HotAll || !loadSettingsFrom(a.settings.path).HotComments {
		t.Fatal("actual Hot Comments setting not saved")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.settingsView.open {
		t.Fatal("settings did not close")
	}
	tt.Move(720, 896)
	tt.Advance(time.Second)
	dockSettle(tt)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	immersiveSettle(tt)
	if !a.nowPlaying || !tt.HasText(cm.Content) || !tt.HasText("热评") {
		t.Fatal("shared scene did not display actual comment")
	}
	if err := tt.Click("查看评论"); err != nil {
		t.Fatal(err)
	}
	immersiveSettle(tt)
	if !a.npComments {
		t.Fatal("real comment card did not open original drawer")
	}
	a.npComments = false
	a.settings.HotAll = false // quiet-only kept by the same existing setting
	immersiveSettle(tt)
	if tt.HasText(cm.Content) || !tt.HasText("An original quiet test line") {
		t.Fatal("quiet-only mode did not restore singing lyric")
	}
	a.pl.Seek(5 * time.Second)
	immersiveSettle(tt)
	if !tt.HasText(cm.Content) {
		t.Fatal("interlude did not show real comment")
	}
	a.settings.HotComments = false
	immersiveSettle(tt)
	if tt.HasText(cm.Content) || a.pl.Playing() {
		t.Fatalf("off switch did not remove comments or changed playback: playing=%v, hot=%v, drawer=%v, text=%v", a.pl.Playing(), a.settings.HotComments, a.npComments, tt.Texts())
	}
}
