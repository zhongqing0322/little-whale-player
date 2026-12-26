package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

func syntheticWallRestore(t *testing.T, c color.RGBA) *Bitmap {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 192, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 192; x++ {
			im.SetRGBA(x, y, color.RGBA{c.R + uint8(x%17), c.G + uint8(y%23), c.B, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	v, err := DecodeBitmap(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func runWallPost(t *testing.T, jobs chan func()) {
	t.Helper()
	select {
	case fn := <-jobs:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("restore completion not posted")
	}
}
func TestWallRestoreExactPixelsAndFallback(t *testing.T) {
	a := syntheticWallRestore(t, color.RGBA{R: 60, G: 30, B: 90, A: 255})
	defer a.TrimWallRestoreCaches()
	want := append([]byte(nil), a.img.Pix...)
	jobs := make(chan func(), 4)
	a.EnableWallAsyncRestore(func(fn func()) { jobs <- fn }, true)
	f := a.img.AsyncFallback
	if f != nil {
		t.Fatal("not armed until pixels released")
	}
	a.ReleasePixels()
	if a.img.Pix != nil || !a.WallAsyncEnabled() || !a.img.WallCover {
		t.Fatal("release/opt-in state")
	}
	fallback := a.img.AsyncFallback()
	if fallback == nil || max(fallback.W, fallback.H) > 96 || fallback.Pix[2] != 90 {
		t.Fatal("missing or wrong immutable original fallback")
	}
	ver := a.img.Version()
	if pix := a.img.TryPixels(); pix != nil {
		t.Fatal("missing immutable cover synchronously restored")
	}
	runWallPost(t, jobs)
	if !bytes.Equal(want, a.img.Pix) || a.img.Version() == ver {
		t.Fatal("restored high pixels changed or no damage notification")
	}
	a.img.Uploaded()
	if a.img.Pix != nil || wallReady.bytes != 0 {
		t.Fatal("uploaded result retained decoded RAM")
	}
	if pix := a.img.TryPixels(); pix != nil {
		t.Fatal("second miss synchronous")
	}
	runWallPost(t, jobs)
	if !bytes.Equal(want, a.img.Pix) {
		t.Fatal("second restore not identical")
	}
}
func TestWallRestoreCancellationAndHide(t *testing.T) {
	b := syntheticWallRestore(t, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	defer b.TrimWallRestoreCaches()
	jobs := make(chan func(), 4)
	b.EnableWallAsyncRestore(func(fn func()) { jobs <- fn }, true)
	b.ReleasePixels()
	b.img.TryPixels()
	b.TrimWallRestoreCaches()
	runWallPost(t, jobs)
	if b.img.Pix != nil || b.img.AsyncFallback() != nil {
		t.Fatal("pre-hide result survived epoch")
	}
	b.img.TryPixels()
	runWallPost(t, jobs)
	if b.img.Pix == nil || b.img.AsyncFallback() == nil {
		t.Fatal("visible cover couldn't restore after hide")
	}
	b.ReleasePixels()
	b.img.TryPixels()
	replacement := image.NewRGBA(image.Rect(0, 0, 192, 128))
	replacement.SetRGBA(0, 0, color.RGBA{G: 222, A: 255})
	b.Update(replacement)
	runWallPost(t, jobs)
	if b.WallAsyncEnabled() || b.img.Pix[1] != 222 || b.img.AsyncRequest != nil {
		t.Fatal("stale immutable decode replaced Update")
	}
}
func TestWallRestoreWorkersAndMemoryBounds(t *testing.T) {
	b := syntheticWallRestore(t, color.RGBA{R: 5, G: 10, B: 15, A: 255})
	defer b.TrimWallRestoreCaches()
	var started atomic.Int32
	gate := make(chan struct{})
	jobs := make(chan func(), 8)
	var pics []*Bitmap
	for i := 0; i < 8; i++ {
		x := syntheticWallRestore(t, color.RGBA{R: uint8(i), G: 50, B: 90, A: 255})
		decode := x.decode
		x.decode = func() (*scene.Image, error) { started.Add(1); <-gate; return decode() }
		x.EnableWallAsyncRestore(func(fn func()) { jobs <- fn }, true)
		x.ReleasePixels()
		x.img.TryPixels()
		pics = append(pics, x)
	}
	deadline := time.Now().Add(time.Second)
	for started.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	n := started.Load()
	close(gate)
	if n != 2 {
		t.Fatalf("unbounded or missing recovery workers: %d", n)
	}
	runWallPost(t, jobs)
	runWallPost(t, jobs)
	for i := 0; i < 7; i++ {
		wallReadyKeep(scene.NewImageRGBA(1024, 1024, make([]byte, 4<<20)))
	}
	if wallReady.bytes > wallReadyBytes {
		t.Fatal("completed-result buffer exceeded budget")
	}
	for i := 0; i < 520; i++ {
		wallFallbackPut(scene.NewImageRGBA(96, 96, make([]byte, 96*96*4)))
	}
	wallFallbacks.Lock()
	actual := wallFallbacks.bytes
	wallFallbacks.Unlock()
	if actual > wallFallbackBytes {
		t.Fatal("small cover fallback LRU exceeded budget")
	}
	b.TrimWallRestoreCaches()
	if wallReady.bytes != 0 {
		t.Fatal("hide retains ready pixels")
	}
}
func TestWallRestoreNonOptInRemainsSynchronous(t *testing.T) {
	b := syntheticWallRestore(t, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	want := append([]byte(nil), b.img.Pix...)
	b.ReleasePixels()
	if b.WallAsyncEnabled() || !bytes.Equal(want, b.img.TryPixels()) {
		t.Fatal("ordinary artwork altered")
	}
}

func TestWallRestoreBrokenDecoderRecoversWorker(t *testing.T) {
	b := syntheticWallRestore(t, color.RGBA{R: 12, G: 44, B: 77, A: 255})
	defer b.TrimWallRestoreCaches()
	jobs := make(chan func(), 2)
	b.EnableWallAsyncRestore(func(fn func()) { jobs <- fn }, true)
	b.decode = func() (*scene.Image, error) { panic("synthetic corrupt decoder") }
	b.ReleasePixels()
	if b.img.TryPixels() != nil {
		t.Fatal("bad source produced pixels")
	}
	runWallPost(t, jobs)
	if len(wallRestoreSlots) != 0 || b.img.Pix != nil || b.img.AsyncFallback() == nil {
		t.Fatal("broken request leaked slot or lost stable same-source fallback")
	}
	b.img.TryPixels()
	select {
	case <-jobs:
		t.Fatal("failed decode retried without cooldown")
	case <-time.After(15 * time.Millisecond):
	}
}
