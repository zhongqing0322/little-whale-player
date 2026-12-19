package app

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

func TestBiliPartialAddRetryKeepsCreatedFolder(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.bili.accountVersion = 3
	a.bili.favorite = biliFavoriteState{open: true, busy: true, create: true, query: "旧搜索"}
	created := bilibili.Folder{ID: 11, Name: "已创建"}
	a.bili.folders = []bilibili.Folder{created}
	tracks := []netease.Track{{BiliBVID: "first"}, {BiliBVID: "second"}, {BiliBVID: "third"}}
	a.finishBiliFavorite(3, created, 11, tracks, 1, errors.New("暂时无法连接"))
	d := a.bili.favorite
	if d.busy || d.create || d.target != 11 || len(d.tracks) != 2 || d.tracks[0].BiliBVID != "second" || d.query != "" || len(a.bili.folders) != 1 {
		t.Fatal("retry would recreate a folder, duplicate it, or repeat successful additions")
	}
	if !strings.Contains(d.err, "已同步 1 条") || !strings.Contains(d.err, "收藏夹已创建") {
		t.Fatal("partial cloud success was hidden")
	}
}

func TestBiliOldAccountCannotFinishIntoNewAccount(t *testing.T) {
	a := newTestApp()
	a.bili.accountVersion = 4
	a.bili.favorite = biliFavoriteState{open: true, name: "新账号的操作"}
	a.finishBiliFavorite(3, bilibili.Folder{ID: 11}, 11, nil, 0, nil)
	if len(a.bili.folders) != 0 || a.bili.favorite.name != "新账号的操作" || !a.bili.favorite.open {
		t.Fatal("old account changed new account state")
	}
}

func saveWhalePreview(t *testing.T, name string, screen *ui.Tester) {
	t.Helper()
	root := os.Getenv("WHALE_PREVIEW_FRAMES")
	if root == "" {
		return
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(root, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, screen.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestWhaleAboutAndUpdateSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.tab = settingsAbout
	screen := ui.NewTester(a.settingsBody, 700, 1000)
	screen.Frame()
	for _, label := range []string{"Whale", "自动检查更新", "立即检查", "打开 GitHub"} {
		if !screen.HasText(label) {
			t.Fatalf("missing %s", label)
		}
	}
	for _, label := range []string{"Cloudy", "查看上游项目", "自动安装更新"} {
		if screen.HasText(label) {
			t.Fatalf("unexpected about text: %s", label)
		}
	}
	r, ok := screen.Find("自动检查更新")
	if !ok {
		t.Fatal("missing update switch")
	}
	screen.ClickAt(700-30-14-22, r.Y+r.H/2)
	screen.Frame()
	if !a.settings.DisableWhaleUpdateChecks {
		t.Fatal("could not turn off automatic update checks")
	}
}

func TestWhaleUpdateDailyScheduling(t *testing.T) {
	now := time.Unix(1900000000, 0)
	for _, v := range []struct {
		disabled bool
		last     int64
		want     bool
	}{{false, 0, true}, {true, 0, false}, {false, now.Add(-23 * time.Hour).Unix(), false}, {false, now.Add(-25 * time.Hour).Unix(), true}, {false, now.Add(time.Hour).Unix(), true}} {
		if whaleUpdateDue(v.disabled, v.last, now) != v.want {
			t.Fatal("incorrect update schedule")
		}
	}
}

func TestWhaleBiliAddEntryDoesNotOfferDeletion(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	track := netease.Track{ID: -42, Provider: "bilibili", BiliBVID: "BV1GJ411x7h7", Name: "测试稿件"}
	add := false
	for _, group := range a.songActions(&track, 123) {
		for _, action := range group {
			if strings.Contains(action.label, "删除") || strings.Contains(action.label, "移出") || strings.Contains(action.label, "取消收藏") {
				t.Fatalf("destructive Bilibili action: %s", action.label)
			}
			if action.label == "添加到 bilibili 收藏夹…" {
				add = true
			}
		}
	}
	if !add {
		t.Fatal("no add-to-favorites entry")
	}
}

func TestWhaleBiliDialogsAndPreviewFrames(t *testing.T) {
	for _, width := range []int{880, 1180} {
		a := playerBarLayoutApp()
		a.route = route{page: pageBiliFolder, id: 11}
		a.settings.Motion = "off"
		a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 7, Name: "预览账号", Face: "preview-avatar"}
		a.bili.loaded = true
		a.bili.folders = []bilibili.Folder{{ID: 11, Name: "海边音乐会", Cover: "bar-cover", Count: 1}}
		a.bili.openID, a.bili.openName, a.bili.openCover = 11, "海边音乐会", "bar-cover"
		a.bili.tracksLoaded = true
		a.bili.favorite = biliFavoriteState{open: true, create: true, private: true, name: "新的收藏夹"}
		screen := playerBarTester(a, width)
		for _, label := range []string{"新建 bilibili 收藏夹", "私密收藏夹", "创建并同步"} {
			if !screen.HasText(label) {
				t.Fatalf("%d missing %s", width, label)
			}
		}
		if width == 1180 {
			saveWhalePreview(t, "新建收藏夹", screen)
		}
		a.bili.favorite = biliFavoriteState{open: true, tracks: []netease.Track{{Provider: "bilibili", BiliBVID: "BV1GJ411x7h7"}}}
		screen.Frame()
		if !screen.HasText("添加到 bilibili 收藏夹") || !screen.HasText("海边音乐会") {
			t.Fatal("favorite picker missing existing folders")
		}
		if width == 1180 {
			saveWhalePreview(t, "添加收藏", screen)
		}
		a.bili.favorite.open = false
		a.settingsView.open = true
		a.settingsView.tab = settingsAbout
		screen.Frame()
		if width == 1180 {
			saveWhalePreview(t, "关于与更新", screen)
		}
	}
}

func TestWhaleOriginalIntroductionFrames(t *testing.T) {
	a := playerBarLayoutApp()
	a.splashed = false
	a.settings.Motion = "full"
	a.settings.IgnoreSystemMotion = true
	screen := ui.NewTester(a.view, 1180, 780)
	screen.Frame()
	last := 0
	for i, ms := range []int{260, 650, 1150, 1560, 1900, 2300} {
		screen.Advance(time.Duration(ms-last) * time.Millisecond)
		screen.Frame()
		last = ms
		saveWhalePreview(t, []string{"启动-声波", "启动-成形", "启动-鲸鱼", "启动-水滴", "启动-涟漪", "启动-结束"}[i], screen)
	}
	if !a.splashed {
		t.Fatal("intro did not finish")
	}
	a = playerBarLayoutApp()
	a.splashed = false
	a.settings.Motion = "off"
	screen = ui.NewTester(a.view, 1180, 780)
	screen.Frame()
	if !a.splashed {
		t.Fatal("reduced motion did not skip intro")
	}
}
