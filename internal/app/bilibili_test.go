package app

import (
	"github.com/egoist/mygo/ui"
	"image/png"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"os"
	"path/filepath"
	"rsc.io/qr"
	"strings"
	"testing"
	"time"
)

func TestBiliQRUsesFullSharedLoginArea(t *testing.T) {
	code, err := qr.Encode("https://passport.bilibili.com/h5-app/passport/login/scan?navhide=1&qrcode_key=0123456789abcdef0123456789abcdef", qr.M)
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{880, 1180} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.motion = motionOff
		a.route = route{page: pageBiliFolder, id: 1}
		a.bili.tracksLoaded = true
		a.bili.openName = "测试收藏夹"
		a.bili.login = biliLoginState{open: true, code: code, status: "用哔哩哔哩手机端扫码，并确认登录"}
		screen := ui.NewTester(a.view, width, 780)
		screen.SetPreferences(ui.Preferences{ReduceMotion: true})
		screen.Advance(time.Second)
		screen.Frame()
		r, ok := screen.Find("B 站登录二维码")
		if !ok || r.W != 212 || r.H != 212 {
			t.Fatalf("wrong QR area: %+v", r)
		}
		img := screen.Image()
		minX, minY, maxX, maxY, n := int(r.X+r.W), int(r.Y+r.H), int(r.X), int(r.Y), 0
		for y := int(r.Y) + 3; y < int(r.Y+r.H)-3; y++ {
			for x := int(r.X) + 3; x < int(r.X+r.W)-3; x++ {
				red, green, blue, alpha := img.At(x, y).RGBA()
				if red < 12000 && green < 12000 && blue < 12000 && alpha > 50000 {
					n++
					minX = min(minX, x)
					maxX = max(maxX, x)
					minY = min(minY, y)
					maxY = max(maxY, y)
				}
			}
		}
		if maxX-minX < 150 || maxY-minY < 150 || n < 5000 {
			t.Fatalf("QR collapsed into a corner: %dx%d, %d dark pixels", maxX-minX, maxY-minY, n)
		}
		if path := os.Getenv("BILI_UI_FRAME"); path != "" && width == 1180 {
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

func TestBiliTracksKeepUnavailableVideosAndAvoidNeteaseWrites(t *testing.T) {
	got := biliTracks([]bilibili.SearchVideo{{BVID: "BV1GJ411x7h7", Title: "测试歌曲", Duration: "3:33"}, {ID: 123, Title: "已失效视频"}})
	if len(got) != 2 || got[0].ID >= 0 || got[0].Duration != 213000 || !got[0].Playable() || got[1].Playable() {
		t.Fatal("track mapping lost duration or unavailable entry")
	}
	a := newTestApp()
	for i := range got {
		if !heartless(&got[i]) {
			t.Fatal("Bili track offered NetEase likes")
		}
		for _, group := range a.songActions(&got[i], 0) {
			for _, action := range group {
				if strings.Contains(action.label, "下载到本机") || strings.Contains(action.label, "加入歌单") {
					t.Fatal("Bili track offered NetEase write action")
				}
			}
		}
	}
}
func TestBiliSidebarFoldsWithoutChangingQQ(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionOff
	a.bili.loaded = true
	a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 1, Name: "测试账号"}
	a.bili.folders = []bilibili.Folder{{ID: 2, Name: "测试收藏夹"}}
	screen := ui.NewTester(func(c *ui.Context) { ui.Column(c).Children(func() { a.biliSidebar(c, "B 站 · 收藏夹") }) }, 360, 400)
	screen.Frame()
	if !screen.HasText("测试收藏夹") {
		t.Fatal("folder missing")
	}
	if err := screen.Click("B 站 · 收藏夹"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if screen.HasText("测试收藏夹") || a.qqMineCollapsed {
		t.Fatal("Bili fold changed QQ or failed to hide folder")
	}
	if err := screen.Click("B 站 · 收藏夹"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if !screen.HasText("测试收藏夹") {
		t.Fatal("folder did not expand")
	}
}
func TestBiliFolderUsesSharedUI(t *testing.T) {
	for _, width := range []int{880, 1180} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.motion = motionOff
		a.route = route{page: pageBiliFolder, id: 1}
		a.bili.openName = "测试收藏夹"
		a.bili.tracksLoaded = true
		a.bili.tracks = []netease.Track{{ID: -42, Provider: "bilibili", BiliBVID: "BV1GJ411x7h7", Name: "测试歌曲", Duration: 213000}}
		screen := ui.NewTester(a.view, width, 780)
		screen.SetPreferences(ui.Preferences{ReduceMotion: true})
		screen.Advance(time.Second)
		screen.Frame()
		for _, label := range []string{"测试收藏夹", "播放", "随机播放", "在列表内搜索"} {
			if _, ok := screen.Find(label); !ok {
				t.Fatalf("%d: missing %s", width, label)
			}
		}
	}
}
