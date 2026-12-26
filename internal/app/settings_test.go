package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Global glass takes effect only after confirmation, and can be turned off
// directly. Cancelling the prompt keeps the previous setting.
func TestGlobalGlassRequiresConfirmation(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open, a.settingsView.tab = true, settingsAppearance
	a.settingsView.materialOpen = true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("切换全局液态玻璃")
	if !a.settingsView.confirmGlass || a.settings.GlobalGlass {
		t.Fatal("enabling glass should wait for confirmation")
	}
	click("取消")
	if a.settingsView.confirmGlass || a.settings.GlobalGlass || !a.settingsView.open {
		t.Fatal("cancelling should leave settings open with global glass off")
	}
	click("切换全局液态玻璃")
	click("确认开启")
	if a.settingsView.confirmGlass || !a.settings.GlobalGlass || !loadSettingsFrom(a.settings.path).GlobalGlass {
		t.Fatal("confirmation should apply and save global glass")
	}
	click("切换全局液态玻璃")
	if a.settingsView.confirmGlass || a.settings.GlobalGlass || loadSettingsFrom(a.settings.path).GlobalGlass {
		t.Fatal("disabling should apply and save directly")
	}
}

// Switching categories keeps edited settings and each category's scroll position.
func TestSettingsCategoryNavigation(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.updates = true, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	choose := func(label string, want settingsCategory) {
		t.Helper()
		if err := tt.Click("设置分类：" + label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settingsView.tab != want {
			t.Fatalf("%s opened category %d", label, a.settingsView.tab)
		}
	}
	choose("外观", settingsAppearance)
	wasAccent := a.settings.AccentCover
	a.settings.AccentCover = !wasAccent
	pane, _ := tt.Find("外观设置项")
	tt.Scroll(pane.X+40, pane.Y+pane.H/2, 0, 320)
	tt.Advance(time.Second)
	tt.Frame()
	at := a.settingsView.scroll[settingsAppearance].Y
	if at <= 0 {
		t.Fatal("the effects category did not scroll")
	}
	choose("账号与数据", settingsAccount)
	if a.settingsView.scroll[settingsAccount].Y != 0 || a.settings.AccentCover == wasAccent {
		t.Fatal("switching categories lost the edit or shared the scroll position")
	}
	choose("外观", settingsAppearance)
	if math.Abs(float64(a.settingsView.scroll[settingsAppearance].Y-at)) > 1 {
		t.Fatal("returning to effects lost its scroll position")
	}
	choose("播放", settingsPlayback)
	choose("关于", settingsAbout)
	// Whale owns its updater now. The older upstream application channel
	// selector must still be absent, while Whale's own release controls
	// remain discoverable (do not contact the live update endpoint).
	if tt.HasText("发布渠道") {
		t.Fatal("about exposed the upstream update channel")
	}
	for _, label := range []string{"自动检查更新", "检查新版本", "立即检查", "打开 GitHub"} {
		if !tt.HasText(label) {
			t.Fatalf("about lost Whale's own control: %s", label)
		}
	}
	choose("账号与数据", settingsAccount)
	choose("关于", settingsAbout)
	if !tt.HasText("Whale") || !tt.HasText("GitHub") {
		t.Fatal("returning to about did not show the app information")
	}
}

// With NM_FRAMES set, saves each settings category at regular and compact sizes.
func TestSettingsCategoryFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, size := range []struct{ w, h int }{{1180, 780}, {880, 580}} {
		for category := settingsAccount; category < settingsCategoryCount; category++ {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settingsView.open, a.updates = true, true
			a.settingsView.tab = category
			a.profile = &netease.Profile{UserID: 1, Nickname: "试听者"}
			tt := ui.NewTester(a.view, size.w, size.h)
			tt.SetDark(true)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			name := fmt.Sprintf("settings-%d-%d.png", int(size.w), category)
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

// Every category opens, and each has something in it.
func TestSettingsEveryCategory(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.updates = true, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	for i, cat := range settingsCategories {
		if err := tt.Click("设置分类：" + cat.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settingsView.tab != settingsCategory(i) {
			t.Fatalf("%s opened category %d", cat.label, a.settingsView.tab)
		}
		if _, ok := tt.Find(cat.label + "设置项"); !ok {
			t.Fatalf("%s shows no settings", cat.label)
		}
	}
	for _, label := range []string{"律动效果", "桌面歌词字号", "歌词字号"} {
		// The desk lyrics' are with the lyrics, the rest with Now Playing.
		page := "播放页"
		if label == "桌面歌词字号" {
			page = "歌词"
		}
		if err := tt.Click("设置分类：" + page); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		_, ok := tt.Find(label)
		if want := label == "歌词字号"; ok != want {
			t.Fatalf("%s shown: %v, with its switch off", label, ok)
		}
	}
}

// The search finds settings in any category, by their words or their
// group's, and says so when nothing matches.
func TestSettingsSearch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.updates = true, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	search := func(q string) {
		t.Helper()
		a.settingsView.query = q
		tt.Frame()
		tt.Frame()
	}
	search("翻译")
	if !tt.HasText("歌词翻译") || tt.HasText("音量均衡") {
		t.Fatal("searching 翻译 did not find just the translation")
	}
	search("缓存")
	if !tt.HasText("歌曲缓存上限") || !tt.HasText("歌曲") || !tt.HasText("曲库与缓存") {
		t.Fatal("searching 缓存 did not find the cache under its category")
	}
	// A group's title shows all its rows.
	search("桌面歌词")
	if !tt.HasText("锁定") || !tt.HasText("字号") {
		t.Fatal("searching a group did not show all its rows")
	}
	search("没有这种设置")
	if !tt.HasText("没有找到「没有这种设置」相关的设置") {
		t.Fatal("an empty search said nothing")
	}
	if err := tt.Click("设置分类：播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsView.query != "" || a.settingsView.tab != settingsPlayback {
		t.Fatal("choosing a category did not leave the search")
	}
}

// The power saver turns the costly effects off and puts them back as they
// were; turning one on by hand leaves it.
func TestPowerSaver(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	s := &a.settings
	s.Fog, s.Smoke = true, false
	s.GlobalGlass, s.SidebarGlass, s.MainGlass = true, true, false
	a.setPowerSaver(true)
	if s.panelGlass() || s.playerGlass() || s.sidebarGlass() || s.mainGlass() || s.BarSpin || s.NpLight || s.Fog || s.Smoke || !s.PowerSaver {
		t.Fatal("the saver left an effect on")
	}
	a.setPowerSaver(false)
	if !s.LiquidGlass || !s.GlobalGlass || !s.SidebarGlass || s.MainGlass || !s.BarSpin || !s.NpLight || !s.Fog || s.Smoke || s.PowerSaver {
		t.Fatalf("the saver did not put the effects back: %+v", s)
	}
	a.setPowerSaver(true)
	s.Fog = true
	a.leavePowerSaver()
	if s.PowerSaver || s.LiquidGlass || !s.Fog {
		t.Fatal("turning an effect on did not leave the saver as it was")
	}
}

// With NM_FRAMES set, saves a search of the settings, and a category in the
// light theme.
func TestSettingsSearchFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, shot := range []struct {
		name, query string
		tab         settingsCategory
		dark        bool
	}{{"settings-search.png", "缓存", 0, true}, {"settings-light.png", "", settingsAppearance, false}} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.open, a.updates = true, true
		a.settingsView.tab, a.settingsView.query = shot.tab, shot.query
		tt := ui.NewTester(a.view, 1180, 780)
		tt.SetDark(shot.dark)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, shot.name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

func TestListeningSyncSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.settingsView.tab = true, settingsAccount
	tt := ui.NewTester(a.view, 1250, 1050)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if !tt.HasText("听歌时长同步") || !tt.HasText("暂不支持上报") {
		t.Fatal("missing provider status")
	}
	_ = tt.Click("同步网易云音乐听歌时长")
	if a.settings.Scrobble {
		t.Fatal("enabled without an account")
	}
	a.profile = &netease.Profile{UserID: 1, Nickname: "试听者"}
	tt.Frame()
	if err := tt.Click("同步网易云音乐听歌时长"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.Scrobble {
		t.Fatal("unable to enable with an account")
	}
}

// The mail is off: its button says so and sending does nothing.
func TestFeedbackMailClosed(t *testing.T) {
	if feedbackMailOpen {
		t.Skip("the mail is open")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.settingsView.tab = true, settingsAbout
	a.feedback.text = "你好"
	tt := ui.NewTester(a.view, 1100, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	pane, _ := tt.Find("关于设置项")
	tt.Scroll(pane.X+40, pane.Y+pane.H/2, 0, 2000)
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText("用邮件发送") || tt.HasText("添加图片") {
		t.Fatal("the mail, or its pictures, are offered while it is closed")
	}
	if !tt.HasText("发到 bilibili 私信") || !tt.HasText("去 Issue 反馈") {
		t.Fatal("the ways to send feedback are not shown")
	}
	a.sendFeedback()
	if a.feedback.sending {
		t.Fatal("feedback went by mail while it is closed")
	}
}

// Enabling any glass option exits the saver without restoring unrelated effects.
func TestGlassOptionLeavesPowerSaver(t *testing.T) {
	for _, which := range []string{"global", "sidebar", "main", "panels"} {
		t.Run(which, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.setPowerSaver(true)
			switch which {
			case "global":
				a.settings.GlobalGlass = true
			case "sidebar":
				a.settings.SidebarGlass = true
			case "main":
				a.settings.MainGlass = true
			case "panels":
				a.settings.GlassPanels = true
			}
			a.leavePowerSaver()
			if a.settings.PowerSaver || a.settings.SaverBefore != nil || a.settings.BarSpin {
				t.Fatal("glass option did not leave the saver independently")
			}
		})
	}
}
