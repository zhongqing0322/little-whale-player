package app

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

func TestWallRecoveryOnlyOptsInWallArtwork(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 192, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 192; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 30, G: uint8(x), B: uint8(y), A: 255})
		}
	}
	write := func(name string) string {
		path := filepath.Join(dir, name)
		f, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		e = jpeg.Encode(f, img, &jpeg.Options{Quality: 90})
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		return netease.Sized(path, 320)
	}
	regular, wall := write("ordinary.jpg"), write("wall.jpg")
	posts := make(chan func(), 8)
	cache := newArtCache(func(fn func()) { posts <- fn })
	load := func(key string, wallMode bool) *artwork {
		t.Helper()
		if wallMode {
			cache.getWall(key)
		} else {
			cache.get(key, false)
		}
		select {
		case fn := <-posts:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("local synthetic art load timed out")
		}
		got := cache.peek(key)
		if got == nil || got.bmp == nil {
			t.Fatal("no artwork")
		}
		return got
	}
	a := load(regular, false)
	b := load(wall, true)
	if wallBitmapAsync(a.bmp) {
		t.Fatal("ordinary art opted into wall recovery")
	}
	if !wallBitmapAsync(b.bmp) || !cache.wallRecoveryUsed {
		t.Fatal("wall recovery opt-in absent")
	}
	// Late use in a wall can opt in an ordinary previously cached cover
	// without changing the original bitmap or reconstructing source art.
	cache.enableWallArt(a, false)
	if !wallBitmapAsync(a.bmp) {
		t.Fatal("cached wall art didn't gain recovery")
	}
	cache.setHidden(true)
	if cache.limit != hiddenArtLimit {
		t.Fatal("hidden cache budget")
	}
	cache.setHidden(false)
	if cache.limit != artLimit {
		t.Fatal("visible cache budget")
	}
}
