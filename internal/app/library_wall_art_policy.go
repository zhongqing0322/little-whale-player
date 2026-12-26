package app

import (
	"image"
	"image/color"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// The cover wall submits image work conservatively. The provider cache
// stays shared with Now Playing, but a wall drag must not monopolize its
// entire eight-worker decode queue with several sizes of the same cover.
const (
	wallArtQuiet    = 140 * time.Millisecond
	wallArtRetry    = 45 * time.Millisecond
	wallArtKeyLimit = 192
)

var wallArtSizes = [4]int{240, 320, 600, 800}

type wallArtKeys struct {
	keys  [4]string
	visit uint64
}
type wallArtPolicy struct {
	entries                      map[string]wallArtKeys
	visit                        uint64
	camera                       ui.Point
	step                         float32
	seen, moving, quiet, delayed bool
	lastMotion, requestTime      time.Time
	issued                       int
}

func (p *wallArtPolicy) begin(now time.Time, camera ui.Point, step float32, moving bool) {
	if !p.seen {
		p.seen = true
		p.camera, p.step = camera, step
	}
	changed := abs32(camera.X-p.camera.X)+abs32(camera.Y-p.camera.Y) > .08 || abs32(step-p.step) > .01
	p.camera, p.step = camera, step
	p.moving = moving || changed
	if p.moving {
		p.lastMotion = now
	}
	p.quiet = !p.moving && (p.lastMotion.IsZero() || now.Sub(p.lastMotion) >= wallArtQuiet)
	p.delayed = false
	if p.requestTime != now {
		p.requestTime, p.issued = now, 0
	}
	p.visit++
}
func (p *wallArtPolicy) variants(url string) wallArtKeys {
	if p.entries == nil {
		p.entries = map[string]wallArtKeys{}
	}
	ks, ok := p.entries[url]
	if !ok {
		for i, size := range wallArtSizes {
			ks.keys[i] = netease.Sized(url, size)
		}
	}
	ks.visit = p.visit
	p.entries[url] = ks
	if len(p.entries) > wallArtKeyLimit {
		var oldest string
		minV := p.visit
		for k, v := range p.entries {
			if k != url && v.visit < minV {
				minV, oldest = v.visit, k
			}
		}
		if oldest != "" {
			delete(p.entries, oldest)
		}
	}
	return ks
}
func wallArtTier(px int) int {
	for j, n := range wallArtSizes {
		if px <= n {
			return j
		}
	}
	return len(wallArtSizes) - 1
}
func (p *wallArtPolicy) request(cache *artCache, key string) {
	if key == "" || cache.busy[key] {
		return
	}
	if known := cache.peek(key); known != nil {
		if bitmap(known) != nil {
			return
		}
		if known.failed && cache.now().Before(known.retryAt) {
			return
		}
	}
	limit, budget := 4, 2
	if !p.quiet {
		limit, budget = 2, 1
	}
	if p.issued >= budget || len(cache.busy) >= limit {
		p.delayed = true
		return
	}
	p.issued++
	cache.getWall(key)
}

type wallFaceArt struct {
	source string
	best   *ui.Bitmap
	tier   int
}

// Keep only the last *same source* decoded bitmap on this face. A repeated
// world slot can change to a different song on a data refresh, so holding
// unconditionally would paint the wrong cover. Peek higher tiers first:
// shrinking a sleeve never downgrades its already decoded artwork.
func (p *wallArtPolicy) choose(cache *artCache, held *wallFaceArt, url string, px int) *ui.Bitmap {
	if held.source != url {
		*held = wallFaceArt{source: url, tier: -1}
	}
	if url == "" {
		return nil
	}
	keys := p.variants(url)
	want := wallArtTier(px)
	for i := len(keys.keys) - 1; i >= 0; i-- {
		if art := cache.peek(keys.keys[i]); bitmap(art) != nil {
			cache.enableWallArt(art, false)
			if held.best == nil || i >= held.tier {
				held.best, held.tier = art.bmp, i
			}
			break
		}
	}
	if held.best != nil && held.tier >= want {
		return held.best
	}
	requestTier := want
	if !p.quiet {
		// A moving sleeve keeps its decoded art. Only an empty face
		// starts a modest base request; the final larger bitmap is
		// requested when the view has stopped changing dimensions.
		if held.best != nil {
			p.delayed = true
			return held.best
		}
		requestTier = 1
		if want < requestTier {
			requestTier = want
		}
		if requestTier < want && keys.keys[requestTier] != keys.keys[want] {
			p.delayed = true
		}
	}
	// Do not decode multiple sizes of one source concurrently.
	for i, key := range keys.keys {
		if cache.busy[key] {
			if i != requestTier && keys.keys[requestTier] != key {
				p.delayed = true
			}
			return held.best
		}
	}
	p.request(cache, keys.keys[requestTier])
	return held.best
}
func (a *app) libraryWallBitmap(face ui.Element, p *libraryWallPageState, url string, px int) *ui.Bitmap {
	held := ui.Local(face, "wall-artwork-source", func() wallFaceArt { return wallFaceArt{tier: -1} })
	return p.artPolicy.choose(a.art, held, url, px)
}
func (p *wallArtPolicy) finish(c *ui.Context) {
	if !p.delayed {
		return
	}
	d := wallArtRetry
	if !p.quiet {
		d = max(time.Millisecond, wallArtQuiet-c.Now().Sub(p.lastMotion))
	}
	// One wake for the entire visible wall, not one timer per cover.
	c.After(d)
}

// A small preprinted placeholder. Before this change every unready cover
// submitted thirteen cubic paths on every moving frame. The immutable
// poster palette needs just eight reusable textures, with the same quiet
// contour-line character, and no text, data or external imagery.
type wallUnprintedTexture struct {
	once sync.Once
	bmp  *ui.Bitmap
}

var wallUnprintedTextures [len(libraryWallTones)]wallUnprintedTexture

func wallUnprinted(t ui.Color) *ui.Bitmap {
	j := -1
	for i, v := range libraryWallTones {
		if v == t {
			j = i
			break
		}
	}
	if j < 0 {
		return nil
	}
	entry := &wallUnprintedTextures[j]
	entry.once.Do(func() {
		const side = 128
		img := image.NewRGBA(image.Rect(0, 0, side, side))
		light, dark := ui.RGB(249, 245, 230).Mix(t, .42), ui.RGB(40, 53, 64).Mix(t, .61)
		for y := range side {
			for x := range side {
				u, v := float64(x)/side, float64(y)/side
				c := light.Mix(dark, float32(max(0, min(1, .30*u+.70*v))))
				bend := math.Sin(u*math.Pi*1.7-.4)*.12 - math.Sin(u*math.Pi*.8)*.06
				n := math.Round((v - .23 - bend) / .041)
				if n >= 0 && n < 13 {
					d := math.Abs(v - (.23 + n*.041 + bend))
					if d < .006 {
						c = c.Mix(light, float32(.45*(1-d/.006)))
					}
				}
				img.SetRGBA(x, y, color.RGBA{c.R, c.G, c.B, 255})
			}
		}
		entry.bmp = ui.NewBitmap(img)
	})
	return entry.bmp
}

// The hardware renderer draws the reduced same-source fallback on an
// actual texture miss. Until any fallback exists (e.g. a previously
// released ordinary cover), the existing stable sleeve is painted under
// the image, so a missing texture never shows a white hole.
func wallBitmapAsync(b *ui.Bitmap) bool {
	if v, ok := any(b).(interface{ WallAsyncEnabled() bool }); ok {
		return v.WallAsyncEnabled()
	}
	return false
}
