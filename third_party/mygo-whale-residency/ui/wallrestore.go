package ui

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

// This opt-in path is only for immutable music-library artwork. A renderer
// with no hardware texture asks at most two background workers to restore
// the original image. The original synchronous Pixels path remains intact
// for software/WARP and other bitmaps.
type wallRestoreState struct {
	post       func(func())
	fallbackID uint64
}

var wallRestoreSlots = make(chan struct{}, 2)
var wallRestoreEpoch atomic.Uint64

const wallFallbackBytes = 16 << 20
const wallReadyBytes = 32 << 20

// Tiny actual-cover fallbacks, kept separately from original JPEGs in a
// bounded LRU. Entries own only their reduced RGBA, never the source Bitmap.
var wallFallbacks = struct {
	sync.Mutex
	images map[uint64]*scene.Image
	order  []uint64
	bytes  int
}{images: map[uint64]*scene.Image{}}

func wallFallbackGet(id uint64) *scene.Image {
	wallFallbacks.Lock()
	defer wallFallbacks.Unlock()
	im := wallFallbacks.images[id]
	if im != nil {
		for i, k := range wallFallbacks.order {
			if k == id {
				copy(wallFallbacks.order[i:], wallFallbacks.order[i+1:])
				wallFallbacks.order[len(wallFallbacks.order)-1] = id
				break
			}
		}
	}
	return im
}
func wallFallbackPut(im *scene.Image) uint64 {
	if im == nil {
		return 0
	}
	wallFallbacks.Lock()
	defer wallFallbacks.Unlock()
	id := im.ID()
	if _, ok := wallFallbacks.images[id]; ok {
		return id
	}
	wallFallbacks.images[id] = im
	wallFallbacks.order = append(wallFallbacks.order, id)
	wallFallbacks.bytes += len(im.Pix)
	for wallFallbacks.bytes > wallFallbackBytes && len(wallFallbacks.order) > 0 {
		k := wallFallbacks.order[0]
		wallFallbacks.order = wallFallbacks.order[1:]
		if old := wallFallbacks.images[k]; old != nil {
			wallFallbacks.bytes -= len(old.Pix)
			delete(wallFallbacks.images, k)
		}
	}
	return id
}
func wallMakeFallback(im *scene.Image) *scene.Image {
	if im == nil || len(im.Pix) == 0 {
		return nil
	}
	m := im
	for max(m.W, m.H) > 96 {
		m = halve(m)
	}
	if m == im {
		m = scene.NewImageRGBA(im.W, im.H, append([]byte(nil), im.Pix...))
	}
	m.WallCover = true
	return m
}

// Completed but not yet uploaded restore results must not retain an
// unbounded amount of decoded RAM if the user has already panned away.
// Main-thread only. Upload drops each result promptly; the small byte
// budget also drops unused work when a newer result arrives.
var wallReady = struct {
	bytes  int
	images []*scene.Image
	cost   map[*scene.Image]int
}{cost: map[*scene.Image]int{}}

func wallReadyForget(m *scene.Image) {
	if n, ok := wallReady.cost[m]; ok {
		delete(wallReady.cost, m)
		wallReady.bytes -= n
		for j, v := range wallReady.images {
			if v == m {
				copy(wallReady.images[j:], wallReady.images[j+1:])
				wallReady.images[len(wallReady.images)-1] = nil
				wallReady.images = wallReady.images[:len(wallReady.images)-1]
				break
			}
		}
	}
}
func wallReadyKeep(m *scene.Image) {
	wallReadyForget(m)
	n := len(m.Pix)
	if n == 0 {
		return
	}
	for wallReady.bytes+n > wallReadyBytes && len(wallReady.images) > 0 {
		old := wallReady.images[0]
		wallReadyForget(old)
		old.Pix = nil
	}
	// Opt-in inputs are capped to this size; defend the byte budget even
	// if a future caller accidentally submits a larger result.
	if n > wallReadyBytes {
		m.Pix = nil
		return
	}
	wallReady.images = append(wallReady.images, m)
	wallReady.cost[m] = n
	wallReady.bytes += n
}

// EnableWallAsyncRestore may be called before publishing a newly decoded
// immutable Bitmap (buildFallback=true), or on the UI thread for an old
// Bitmap (false avoids synchronous image resampling on the UI thread).
func (b *Bitmap) EnableWallAsyncRestore(post func(func()), buildFallback bool) {
	if b == nil || b.decode == nil || post == nil || b.img == nil || b.wall != nil {
		return
	}
	// Extremely large images still obey the standard fallback behavior,
	// rather than reserving unbounded temporary recovery buffers.
	if uint64(b.w)*uint64(b.h)*4 > 32<<20 {
		return
	}
	state := &wallRestoreState{post: post}
	b.wall = state
	b.img.WallCover = true
	for _, m := range b.levels {
		m.WallCover = true
	}
	if buildFallback && b.img.Pix != nil {
		state.fallbackID = wallFallbackPut(wallMakeFallback(b.img))
	}
	if b.released {
		b.armBase()
		for i, m := range b.levels {
			b.armWallLevel(m, i)
		}
	}
}
func (b *Bitmap) WallAsyncEnabled() bool { return b != nil && b.wall != nil }
func (b *Bitmap) cancelWallRestore() {
	if b.wall == nil {
		return
	}
	b.wall = nil
	for _, m := range append([]*scene.Image{b.img}, b.levels...) {
		wallReadyForget(m)
		m.AsyncRequest, m.AsyncFallback = nil, nil
		m.WallCover = false
	}
}
func (b *Bitmap) armWallLevel(m *scene.Image, i int) {
	m.Restore = b.levelPix(i)
	m.Dropped = func() { wallReadyForget(m); m.Pix = nil }
	b.armWallRequest(m, i+1)
}
func (b *Bitmap) armWallRequest(m *scene.Image, levels int) {
	state := b.wall
	if state == nil {
		return
	}
	m.WallCover = true
	m.AsyncFallback = func() *scene.Image { return wallFallbackGet(state.fallbackID) }
	var pendingAt, retryAt time.Time
	var serial uint64
	m.AsyncRequest = func() {
		now := time.Now()
		if m.Pix != nil || b.wall != state || b.decode == nil || now.Before(retryAt) {
			return
		}
		// A closed/detached window may discard a posted callback. Do
		// not strand its bitmap indefinitely when the window returns.
		if !pendingAt.IsZero() && now.Sub(pendingAt) < 2*time.Second {
			return
		}
		select {
		case wallRestoreSlots <- struct{}{}:
		default:
			return
		}
		pendingAt = now
		serial++
		request, epoch := serial, wallRestoreEpoch.Load()
		decode := b.decode
		needFallback := wallFallbackGet(state.fallbackID) == nil
		go func() {
			var pix []byte
			var f *scene.Image
			func() {
				// A broken/invalid decoder cannot strand a global worker
				// or crash the UI. Immutable valid artwork remains exact.
				defer func() {
					if recover() != nil {
						pix = nil
						f = nil
					}
				}()
				decoded, err := decode()
				if err != nil {
					return
				}
				if needFallback {
					f = wallMakeFallback(decoded)
				}
				for j := 0; j < levels; j++ {
					decoded = halve(decoded)
				}
				pix = decoded.Pix
			}()
			<-wallRestoreSlots
			state.post(func() {
				if serial != request {
					return
				}
				pendingAt = time.Time{}
				if b.wall != state || !b.released || m.Pix != nil || epoch != wallRestoreEpoch.Load() {
					return
				}
				if len(pix) != m.W*m.H*4 {
					retryAt = time.Now().Add(2 * time.Second)
					return
				}
				if f != nil && wallFallbackGet(state.fallbackID) == nil {
					state.fallbackID = wallFallbackPut(f)
				}
				m.Pix = pix
				m.Changed() // damage stationary missing face after background load
				wallReadyKeep(m)
			})
		}()
	}
}

// TrimWallRestoreCaches invalidates in-flight results and drops transient
// pixel/fallback caches when Whale explicitly hides to the tray. GPU
// textures are still independently released by the renderer's Idle.
func (b *Bitmap) TrimWallRestoreCaches() {
	wallRestoreEpoch.Add(1)
	wallFallbacks.Lock()
	clear(wallFallbacks.images)
	wallFallbacks.order = nil
	wallFallbacks.bytes = 0
	wallFallbacks.Unlock()
	for _, m := range wallReady.images {
		m.Pix = nil
	}
	clear(wallReady.cost)
	clear(wallReady.images)
	wallReady.images = nil
	wallReady.bytes = 0
}
