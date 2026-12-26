//go:build windows

package d3d11

import (
	"github.com/egoist/mygo/internal/scene"
	"time"
	"unsafe"
)

// IDXGIAdapter::GetDesc (vtbl 8), checked result. A failed query and UMA
// adapters without useful dedicated memory keep the original 32 MiB cap.
type wallAdapterDesc struct {
	description                                   [128]uint16
	vendor, device, subsystem, revision           uint32
	dedicatedVideo, dedicatedSystem, sharedSystem uintptr
	luid                                          [2]uint32
}

func hardwareWallCacheCeiling(dedicated uint64, warp bool) int {
	if warp || dedicated < 2<<30 {
		return imageCacheLimit
	}
	// At most 1/32 of dedicated video memory; ceil at 256 MiB.
	const unit = 16 << 20
	return int(max(uint64(imageCacheLimit), min(uint64(256<<20), dedicated/(32*unit)*unit)))
}
func (r *Renderer) initWallImageBudget(adapter uintptr) {
	var d wallAdapterDesc
	r.wallImageCeil = imageCacheLimit
	r.wallImageBudget = imageCacheLimit
	if !r.warp && !failed(call(adapter, 8, uintptr(unsafe.Pointer(&d)))) {
		r.wallImageCeil = hardwareWallCacheCeiling(uint64(d.dedicatedVideo), r.warp)
	}
}
func (r *Renderer) wallPixels(img *scene.Image) []byte {
	if !r.warp && img.AsyncRequest != nil {
		return img.TryPixels()
	}
	return img.Pixels()
}

// Expand only whilst actual opted-in posters are displayed, based on the
// live cover working set. RTX-class hardware gets up to three viewports;
// lower-memory/UMA/WARP retain original budget. Strict byte LRU always
// runs, and Idle immediately returns unused textures as before.
func (r *Renderer) wallCacheLimit() int {
	if r.wallImageCeil <= imageCacheLimit {
		return imageCacheLimit
	}
	var live, count int
	for _, t := range r.images {
		if t.wallCover && t.lastFrame == r.frame {
			live += t.w * t.h * 4
			count++
		}
	}
	now := time.Now()
	if count >= 3 {
		const unit = 16 << 20
		goal := min(r.wallImageCeil, max(64<<20, ((live*3+unit-1)/unit)*unit))
		r.wallImageBudget = max(r.wallImageBudget, goal)
		r.wallActiveUntil = now.Add(2 * time.Second)
	} else if !now.Before(r.wallActiveUntil) {
		r.wallImageBudget = imageCacheLimit
	}
	return r.wallImageBudget
}
