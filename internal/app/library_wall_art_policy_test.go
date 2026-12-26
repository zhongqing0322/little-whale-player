package app

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

func wallPolicyFixture() *ui.Bitmap { return ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4))) }

func TestWallArtQualityRetainsSameSource(t *testing.T) {
	cache := newArtCache(func(func()) {})
	now := time.Now()
	cache.now = func() time.Time { return now }
	path := "C:\\synthetic-only\\wall-art-a.jpg"
	other := "C:\\synthetic-only\\wall-art-b.jpg"
	low, high, newCover := wallPolicyFixture(), wallPolicyFixture(), wallPolicyFixture()
	cache.art[netease.Sized(path, 320)] = &artwork{bmp: low}
	var state wallArtPolicy
	var held wallFaceArt
	state.begin(now, ui.Point{}, 100, true)
	if got := state.choose(cache, &held, path, 800); got != low || state.issued != 0 || !state.delayed {
		t.Fatal("moving face didn't keep decoded small art or deferred upgrade")
	}
	now = now.Add(200 * time.Millisecond)
	state.begin(now, ui.Point{}, 100, false)
	cache.art[netease.Sized(path, 800)] = &artwork{bmp: high}
	if got := state.choose(cache, &held, path, 800); got != high {
		t.Fatal("settled face didn't adopt high-quality art")
	}
	// The global cache may evict artwork; this mounted face still holds
	// the highest successfully decoded same-source image.
	delete(cache.art, netease.Sized(path, 800))
	if got := state.choose(cache, &held, path, 320); got != high {
		t.Fatal("shrinking downgraded previously decoded art")
	}
	// Simulate an already in-flight request on a *different* source, no
	// networking allowed. The old high image must not leak to this song.
	cache.busy[netease.Sized(other, 320)] = true
	if got := state.choose(cache, &held, other, 320); got != nil || held.source != other {
		t.Fatal("wrong song cover shown while loading")
	}
	delete(cache.busy, netease.Sized(other, 320))
	cache.art[netease.Sized(other, 320)] = &artwork{bmp: newCover}
	if got := state.choose(cache, &held, other, 320); got != newCover {
		t.Fatal("different source didn't update")
	}
}

func TestWallArtRequestCap(t *testing.T) {
	cache := newArtCache(func(func()) {})
	now := time.Now()
	var state wallArtPolicy
	state.begin(now, ui.Point{}, 100, true)
	// No file is fetched: in-flight dummy reservations fill moving cap.
	cache.busy["fake-job-1"], cache.busy["fake-job-2"] = true, true
	state.request(cache, "synthetic-deferred")
	if state.issued != 0 || !state.delayed {
		t.Fatal("wall exceeded its moving decode cap")
	}
	state.begin(now.Add(220*time.Millisecond), ui.Point{}, 100, false)
	cache.busy["fake-job-3"], cache.busy["fake-job-4"] = true, true
	state.request(cache, "fake-deferred-again")
	if state.issued != 0 || !state.delayed {
		t.Fatal("wall exceeded its settled decode cap")
	}
}

func TestWallArtBiliAliasAndPlaceholder(t *testing.T) {
	cache := newArtCache(func(func()) {})
	url := "https://i0.hdslb.com/bfs/archive/synthetic-diagnostic-cover.jpg"
	bmp := wallPolicyFixture()
	// Bilibili intentionally uses its single raw URL; all requested
	// sizes alias this cached record, never trigger another request.
	cache.art[url] = &artwork{bmp: bmp}
	var state wallArtPolicy
	state.begin(time.Now(), ui.Point{}, 100, true)
	var held wallFaceArt
	if got := state.choose(cache, &held, url, 800); got != bmp || state.issued != 0 || held.tier != 3 {
		t.Fatal("same raw cover requested again")
	}
	for _, tone := range libraryWallTones {
		a, b := wallUnprinted(tone), wallUnprinted(tone)
		if a == nil || a != b {
			t.Fatal("placeholder texture rebuilt")
		}
	}
}
