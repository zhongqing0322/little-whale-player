// Command whaleicon makes 小鲸鱼播放器's icons from the installed client's
// whale: the window and taskbar icon, the brand marks of the about card and
// of empty pages, and the tray's.
//
// Run it from the repository root: go run ./cmd/whaleicon <source.png>
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
)

func main() {
	src := "assets/app-icon.png"
	if len(os.Args) > 1 {
		src = os.Args[1]
	}
	f, err := os.Open(src)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取图标失败:", err)
		os.Exit(1)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, "图标不是 PNG:", err)
		os.Exit(1)
	}
	outputs := []struct {
		path string
		size int
	}{
		{"resources/icon.png", 512},
		{"resources/icon-dev.png", 512},
		{"internal/app/brand/icon.png", 512},
		{"internal/app/brand/mascot.png", 512},
		{"internal/app/tray/tray.png", 32},
	}
	for _, out := range outputs {
		if err := write(out.path, resize(img, out.size), false); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	// macOS tints the menu bar's icon itself: a black shape on nothing.
	if err := write("internal/app/tray/tray-template.png", resize(img, 32), true); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("图标已生成")
}

func resize(src image.Image, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	return dst
}

// write saves img, as the template black where it is not clear.
func write(path string, img *image.NRGBA, template bool) error {
	if template {
		out := image.NewNRGBA(img.Bounds())
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				_, _, _, a := img.At(x, y).RGBA()
				out.SetNRGBA(x, y, color.NRGBA{A: uint8(a >> 8)})
			}
		}
		img = out
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
