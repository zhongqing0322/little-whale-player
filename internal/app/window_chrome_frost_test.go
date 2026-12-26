package app

import (
	"fmt"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

// Native renderer over actual colorful local test sleeves, rather than a
// white empty state. The visual test is also suitable at the user's 150% DPI.
func TestWallChromeFrostKeepsAlbumColor(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.BrowseWall = true
		a.route = route{page: pageBilibili}
		a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
		a.bili.profile = bilibili.Profile{LoggedIn: true}
		a.bili.openID = 100
		a.chrome.own = true
		titles := []string{"蓝色时光", "夜色散步", "星光来信", "夏日海岸", "云端旅行", "轻音收藏", "晨曦日记", "微光·纯音乐", "薄荷汽水", "晚风与海", "深蓝色旅途", "和你一起"}
		for i, title := range titles {
			url := fmt.Sprintf("fixture-frost-%d", i)
			f, err := os.Open(filepath.Join("testdata", "library-sleeves", fmt.Sprintf("%02d.jpg", i)))
			if err != nil {
				t.Fatal(err)
			}
			im, err := jpeg.Decode(f)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			bmp := ui.NewBitmap(im)
			for _, px := range []int{80, 96, 240, 320, 600} {
				a.art.art[netease.Sized(url, px)] = &artwork{bmp: bmp, tint: libraryWallTones[i%len(libraryWallTones)]}
			}
			a.bili.folders = append(a.bili.folders, bilibili.Folder{ID: int64(100 + i), Name: title, Cover: url, Count: 15 + i*3})
		}
		tt := ui.NewTester(a.view, 1166, 772)
		tt.SetScale(1.5)
		tt.SetDark(dark)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Move(600, 260)
		for range 3 {
			tt.Frame()
		}
		before := tt.Image()
		tt.Move(750, 6)
		for range 3 {
			tt.Frame()
		}
		tt.Advance(time.Second)
		tt.Frame()
		bb, ok := tt.Find("关闭窗口")
		if !ok || bb.H != wallCaptionHeight {
			t.Fatalf("chromeless height got %+v ok=%v, should be %d DIP", bb, ok, wallCaptionHeight)
		}
		after := tt.Image()
		// Where the loose left/middle strip overlays art (never the action
		// buttons), bring enough album color through to stay recognizable.
		var prevChroma, postChroma, count int
		for x := 30; x < min(after.Bounds().Dx()-450, 1170); x += 13 {
			cb := before.RGBAAt(x, 24)
			ca := after.RGBAAt(x, 24)
			d := int(max(cb.R, cb.G, cb.B)) - int(min(cb.R, cb.G, cb.B))
			if d < 25 {
				continue
			}
			prevChroma += d
			postChroma += int(max(ca.R, ca.G, ca.B)) - int(min(ca.R, ca.G, ca.B))
			count++
		}
		if count < 5 || postChroma*100 < prevChroma*65 {
			t.Fatalf("frost washed out sleeves, dark=%v samples=%d before=%d after=%d", dark, count, prevChroma, postChroma)
		}
		t.Logf("dark=%v, color energy %d%%, height=%v", dark, postChroma*100/prevChroma, bb.H)
		if dir := os.Getenv("WHALE_CHROME_FRAMES"); dir != "" {
			hidden, err := os.Create(filepath.Join(dir, fmt.Sprintf("window-hidden-dark-%v.png", dark)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(hidden, before)
			hidden.Close()
			if err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("window-frost-dark-%v.png", dark)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, after)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Render traditional mode with the Windows-owned caption buttons present,
// not the headless host's absent native traffic lights.
func TestWallChromeClassicNormalVisual(t *testing.T) {
	a, _ := sharedBrowseFixture(t, true)
	a.chrome.own = true
	tt := ui.NewTester(a.view, 1166, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Move(600, 200)
	for range 4 {
		tt.Frame()
	}
	labels := []string{"锁定窗口位置", "迷你窗口", "全屏 (F11)", "最小化", "最大化"}
	for _, label := range labels {
		r, ok := tt.Find(label)
		if !ok || r.Y < 0 || r.Y+r.H > wallCaptionHeight+.5 || r.H != wallCaptionHeight {
			t.Fatalf("classic top control %s moved out of the matching fixed toolbar: %+v found=%v", label, r, ok)
		}
	}
	if r, ok := tt.Find("搜索"); !ok || r.Y < 0 || r.Y+r.H > wallCaptionHeight+.5 {
		t.Fatalf("classic real search missing or outside glass: %+v", r)
	}
	if _, ok := tt.Find("关闭窗口"); ok {
		t.Fatal("classic retained the previously removed close cell")
	}
	if a.browseVisual.leafRect.Y > .5 || a.chrome.shown {
		t.Fatal("classic retained immersive inset")
	}
	if dir := os.Getenv("WHALE_CHROME_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "classic-fixed-chrome.png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}
