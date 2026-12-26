package app

import (
	"bytes"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// This background is independent from the browse page's wallpaper. Only
// a file explicitly selected in the native chooser is referenced; we
// neither contact an image service nor alter the original file.
type foliaCustomImageState struct {
	path            string
	bitmap          *ui.Bitmap
	loading, failed bool
	request         uint64 // stale decoder completion is ignored
	picker          uint64
}

const foliaImageMaxBytes = 64 << 20
const foliaImageMaxPixels = 64_000_000

func localFoliaImagePath(path string) string {
	if path == "" {
		return ""
	}
	// Reject URLs and remote share names; this entry is for static local
	// files. A real chooser supplies an absolute native path.
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) || strings.HasPrefix(clean, "\\\\") || strings.HasPrefix(clean, "//") {
		return ""
	}
	return clean
}

func readFoliaCustomImage(path string) (image.Image, error) {
	if path = localFoliaImagePath(path); path == "" {
		return nil, errors.New("not a local absolute image path")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > foliaImageMaxBytes {
		return nil, errors.New("invalid or oversized image file")
	}
	data, err := io.ReadAll(io.LimitReader(f, foliaImageMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > foliaImageMaxBytes {
		return nil, errors.New("oversized image file")
	}
	data = stillCover(data)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16000 || cfg.Height > 16000 || int64(cfg.Width)*int64(cfg.Height) > foliaImageMaxPixels {
		return nil, errors.New("unsafe image dimensions")
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return fitImage(im, pageImageLong), nil
}

// Only used by the existing native UI test harness so a synthetic file
// can be supplied instead of touching a real person's chooser.
var foliaImagePickerTestHook func(*app)

func (a *app) pickFoliaBackgroundImage() {
	if foliaImagePickerTestHook != nil {
		foliaImagePickerTestHook(a)
		return
	}
	if a.win == nil {
		return
	}
	st := &a.foliaImage
	st.picker++
	token, win := st.picker, a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择播放页本地背景图片", Multiple: false,
			Filters: []mygo.FileFilter{{Name: "静态图片", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp", "gif"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		path := localFoliaImagePath(paths[0])
		im, err := readFoliaCustomImage(path)
		a.post(func() {
			if token != a.foliaImage.picker {
				return
			}
			if err != nil {
				a.toast = "背景图片读取失败，请选择一张本地静态图片"
				a.redraw()
				return
			}
			a.applyFoliaCustomImage(path, im)
		})
	}()
}

func (a *app) applyFoliaCustomImage(path string, im image.Image) {
	path = localFoliaImagePath(path)
	if path == "" || im == nil {
		return
	}
	st := &a.foliaImage
	st.request++
	st.path, st.loading, st.failed = path, false, false
	st.bitmap = ui.NewBitmap(im)
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) {
		v.BackgroundImage = path
		if v.Background == "monet" {
			v.MonetBGSource = "custom"
		} else {
			v.Background = "url"
		}
	})
	a.redraw()
}

func (a *app) clearFoliaBackgroundImage() {
	a.foliaImage.request++
	a.foliaImage.picker++
	a.foliaImage.path, a.foliaImage.bitmap, a.foliaImage.loading, a.foliaImage.failed = "", nil, false, false
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.BackgroundImage = ""; v.MonetBGSource = "cover" })
}

func (a *app) foliaCustomImageStatus() string {
	path := a.settings.Visualizer.BackgroundImage
	if path == "" {
		return "未选择图片"
	}
	if a.foliaImage.path == path {
		if a.foliaImage.failed {
			return "图片读取失败 · " + filepath.Base(path)
		}
		if a.foliaImage.loading {
			return "正在读取 · " + filepath.Base(path)
		}
	}
	return filepath.Base(path)
}

// At most one retained bitmap and one pending load of the active path.
// A missing/corrupt reference is remembered instead of retrying disk IO
// on every UI frame. Re-selecting or clearing it gives the user a retry.
func (a *app) foliaCustomBitmap() *ui.Bitmap {
	path := localFoliaImagePath(a.settings.Visualizer.BackgroundImage)
	st := &a.foliaImage
	if path != st.path {
		st.request++
		st.path, st.bitmap, st.loading, st.failed = path, nil, false, false
	}
	if path == "" || st.bitmap != nil || st.loading || st.failed || a.win == nil {
		return st.bitmap
	}
	st.loading = true
	token := st.request
	go func() {
		im, err := readFoliaCustomImage(path)
		a.post(func() {
			if token != a.foliaImage.request || path != a.settings.Visualizer.BackgroundImage {
				return
			}
			st.loading = false
			if err != nil {
				st.failed = true
				a.toast = "自定义背景图片读取失败，可以在外观面板重新选择"
			} else {
				st.bitmap = ui.NewBitmap(im)
			}
			a.redraw()
		})
	}()
	return nil
}

func (a *app) drawFoliaCustomBackdrop(c *ui.Context, look foliaPlaybackLook, opacity float32) {
	if bmp := a.foliaCustomBitmap(); bmp != nil {
		ui.Image(c.Key("folio-local-background"), bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Fit(ui.Cover).Opacity(clamp01(opacity)).PassThrough()
		return
	}
	// Loading, cancelled or missing file is a real neutral theme field,
	// never an invented album-cover illustration or blocking popup.
	ui.Box(c.Key("folio-local-bg-neutral")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(look.BG).PassThrough()
}
