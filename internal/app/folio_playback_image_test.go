package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFoliaLocalPictureChooserCachePersistenceAndClear(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	setSharedStillFixture(a)
	// Only a synthetic local file in the isolated test directory. The
	// actual picker button delegates to this injected chooser response.
	path := filepath.Join(t.TempDir(), "synthetic-folia-red.png")
	im := image.NewRGBA(image.Rect(0, 0, 96, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 96; x++ {
			im.SetRGBA(x, y, color.RGBA{R: 235, G: 22 + uint8(x%5), B: 36, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
	f.Close()
	hook := foliaImagePickerTestHook
	picks := 0
	foliaImagePickerTestHook = func(got *app) {
		picks++
		decoded, e := readFoliaCustomImage(path)
		if e != nil {
			t.Fatal(e)
		}
		got.applyFoliaCustomImage(path, decoded)
	}
	t.Cleanup(func() { foliaImagePickerTestHook = hook })
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) {
		v.Background = "url"
		v.BackgroundOpacity = 1
		v.DisableVignette = true
	})
	settle(tt)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("展开播放面板"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("更多外观设置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("背景主题"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("选择本地图片"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if picks != 1 || a.settings.Visualizer.BackgroundImage != path || a.foliaImage.bitmap == nil {
		t.Fatal("real picker and selected file not connected")
	}
	reloaded := loadSettingsFrom(a.settings.path)
	if reloaded.Visualizer.Background != "url" || reloaded.Visualizer.BackgroundImage != path {
		t.Fatal("local image reference not persisted")
	}
	cached := a.foliaImage.bitmap
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	tt.Move(720, 450)
	settle(tt)
	for range 12 {
		tt.Frame()
		if a.foliaCustomBitmap() != cached {
			t.Fatal("bitmap decoded or rebuilt again")
		}
	}
	pixel := tt.Image().RGBAAt(1100, 150)
	if pixel.R < 210 || pixel.G > 65 || pixel.B > 70 {
		t.Fatalf("chosen original synthetic image not visibly rendered: %v", pixel)
	}
	if err := tt.Click("展开播放面板"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("更多外观设置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("背景主题"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("清除图片"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.settings.Visualizer.BackgroundImage != "" || a.foliaImage.bitmap != nil {
		t.Fatal("clear not connected")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("clear changed/deleted original user image")
	}
	if got := loadSettingsFrom(a.settings.path).Visualizer.BackgroundImage; got != "" {
		t.Fatal("clear not persisted")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if q := tt.Image().RGBAAt(1100, 150); q == pixel {
		t.Fatal("clear still rendered old image")
	}
	if _, err := readFoliaCustomImage(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Fatal("missing image accepted")
	}
	if _, err := readFoliaCustomImage("https://fixture.invalid/a.png"); err == nil {
		t.Fatal("URL incorrectly accepted as local image")
	}
}

func TestFoliaVisibleLyricSeeksOnFirstClickAfterIdle(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	setSharedStillFixture(a)
	a.settings.NpCalm = true // old profile preference cannot intercept new style
	settle(tt)
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Move(900, 440)
	tt.Advance(5 * time.Second)
	tt.Frame()
	if a.more.npCalm.calm {
		t.Fatal("old calm path remained active on new music visualizer")
	}
	if err := tt.Click("Three dots in the margin"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pl.Position() != 8*time.Second || a.pl.Playing() {
		t.Fatalf("first real click did not silently seek: %v playing=%v", a.pl.Position(), a.pl.Playing())
	}
}
