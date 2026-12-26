//go:build windows

package d3d11

import (
	"github.com/egoist/mygo/internal/scene"
	"testing"
	"time"
)

func TestWallCacheHardwareBudget(t *testing.T) {
	for _, q := range []struct {
		vram uint64
		warp bool
		want int
	}{
		{0, false, 32 << 20}, {1 << 30, false, 32 << 20}, {2 << 30, false, 64 << 20},
		{4 << 30, false, 128 << 20}, {8 << 30, false, 256 << 20}, {24 << 30, false, 256 << 20},
		{8 << 30, true, 32 << 20},
	} {
		if got := hardwareWallCacheCeiling(q.vram, q.warp); got != q.want {
			t.Fatalf("VRAM %d WARP %v got %d want %d", q.vram, q.warp, got, q.want)
		}
	}
	r := &Renderer{wallImageCeil: 128 << 20, wallImageBudget: imageCacheLimit, frame: 10, images: map[uint64]*texture{}}
	for i := uint64(1); i <= 9; i++ {
		r.images[i] = &texture{w: 800, h: 800, lastFrame: 10, wallCover: true}
	}
	got := r.wallCacheLimit()
	if got < 64<<20 || got > 128<<20 || !time.Now().Before(r.wallActiveUntil) {
		t.Fatal("active working set not bounded", got)
	}
	r.frame++
	if r.wallCacheLimit() != got {
		t.Fatal("recent wall lost residency immediately")
	}
	r.wallActiveUntil = time.Now().Add(-time.Second)
	if r.wallCacheLimit() != imageCacheLimit {
		t.Fatal("idle/non-wall retains boosted cache")
	}
}
func TestWallPixelsSoftwareFallback(t *testing.T) {
	restores, requests := 0, 0
	im := scene.NewImageRGBA(1, 1, nil)
	im.Restore = func() []byte { restores++; return []byte{11, 22, 33, 255} }
	im.AsyncRequest = func() { requests++ }
	r := &Renderer{warp: true}
	if got := r.wallPixels(im); len(got) != 4 || got[2] != 33 || restores != 1 || requests != 0 {
		t.Fatal("software WARP didn't keep ordinary correct image behavior")
	}
	im.Pix = nil
	r.warp = false
	if got := r.wallPixels(im); got != nil || requests != 1 || restores != 1 {
		t.Fatal("hardware missing immutable texture blocked main thread")
	}
}
