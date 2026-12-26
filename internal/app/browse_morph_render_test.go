package app

import (
	"fmt"
	"image"
	"math"
	"os"
	"testing"
	"time"
)

func morphPixelDelta(a, b image.Image, rect image.Rectangle) float64 {
	rect = rect.Intersect(a.Bounds()).Intersect(b.Bounds())
	var sum, n float64
	for y := rect.Min.Y; y < rect.Max.Y; y += 4 {
		for x := rect.Min.X; x < rect.Max.X; x += 4 {
			ar, ag, ab, _ := a.At(x, y).RGBA()
			br, bg, bb, _ := b.At(x, y).RGBA()
			sum += math.Abs(float64(ar)-float64(br)) + math.Abs(float64(ag)-float64(bg)) + math.Abs(float64(ab)-float64(bb))
			n += 3 * 257
		}
	}
	if n == 0 {
		return 0
	}
	return sum / n
}

// This observes native pixels, not transition flags: no media files or real
// account, only previously authored test album artwork and virtual tracks.
func TestBrowseMorphRetainsOutgoingPixelsAndReverses(t *testing.T) {
	a, tt := sharedBrowseFixture(t, false)
	if os.Getenv("WHALE_CLASSIC_LAYOUT_SHOTS") == "" {
		installSharedPreviewArt(t, a)
	}
	a.settings.Motion = "full"
	settle(tt)
	settle(tt)
	origin := a.route
	rect := image.Rect(680, 165, 1320, 720) // neither moving spine, title bar, nor player/toast
	frameNo := 0
	record := func() image.Image {
		im := tt.Image()
		saveSharedPreview(t, tt, fmt.Sprintf("morph-%02d.png", frameNo))
		frameNo++
		return im
	}
	classic := record()
	classicBar := a.barBox
	if err := tt.Click("切换到封面墙模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	startWall := record()
	if abs32(a.barBox.W-classicBar.W) > 3 {
		t.Fatal("transport jumped on initial frame")
	}
	var midWall image.Image
	var midWallBar float32
	lastClip := a.browseVisual.clipRight
	for i := 1; i <= 28; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		im := record()
		if a.browseVisual.clipRight < lastClip-1 {
			t.Fatal("wall opening reversed during one direction")
		}
		lastClip = a.browseVisual.clipRight
		if i == 13 {
			midWall = im
			midWallBar = a.barBox.W
		}
	}
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	wall := record()
	wallBar := a.barBox
	if !(wallBar.W < midWallBar && midWallBar < classicBar.W) {
		t.Fatalf("transport didn't continuously shrink: %.1f %.1f %.1f", classicBar.W, midWallBar, wallBar.W)
	}
	total := morphPixelDelta(classic, wall, rect)
	if total < 15 {
		t.Fatalf("fixture doesn't expose a distinct content change: %.1f", total)
	}
	first := morphPixelDelta(classic, startWall, rect)
	midOld, midNew := morphPixelDelta(classic, midWall, rect), morphPixelDelta(wall, midWall, rect)
	t.Logf("forward: endpoints %.1f start %.1f middle↔old %.1f middle↔new %.1f", total, first, midOld, midNew)
	if first > total*.38 {
		t.Fatalf("old classic pixels vanished on the start frame: %.1f / %.1f", first, total)
	}
	if midOld < total*.08 || midNew < total*.08 {
		t.Fatalf("no visible outgoing/incoming spatial handoff in middle frame %.1f / %.1f", midOld, midNew)
	}
	if a.route != origin || a.pl.Playing() || !a.settings.BrowseWall {
		t.Fatal("render changed route/player")
	}
	if err := tt.Click("切换到常规模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	startClassic := record()
	if abs32(a.barBox.W-wallBar.W) > 3 {
		t.Fatal("transport jumped on reverse start")
	}
	var midClassic image.Image
	var midClassicBar float32
	lastClip = a.browseVisual.clipRight
	for i := 1; i <= 28; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		im := record()
		if a.browseVisual.clipRight > lastClip+1 {
			t.Fatal("wall closing reversed during one direction")
		}
		lastClip = a.browseVisual.clipRight
		if i == 13 {
			midClassic = im
			midClassicBar = a.barBox.W
		}
	}
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	endClassic := record()
	if !(wallBar.W < midClassicBar && midClassicBar < classicBar.W) || abs32(a.barBox.W-classicBar.W) > 2 {
		t.Fatal("transport didn't naturally restore full width")
	}
	firstReverse := morphPixelDelta(wall, startClassic, rect)
	reverseOld, reverseNew := morphPixelDelta(wall, midClassic, rect), morphPixelDelta(endClassic, midClassic, rect)
	t.Logf("reverse: start %.1f middle↔old %.1f middle↔new %.1f final classic delta %.1f", firstReverse, reverseOld, reverseNew, morphPixelDelta(classic, endClassic, rect))
	if firstReverse > total*.38 || reverseOld < total*.08 || reverseNew < total*.08 {
		t.Fatal("reverse path skipped outgoing/mixed frames")
	}
	if morphPixelDelta(classic, endClassic, rect) > total*.18 {
		t.Fatal("classic content failed to restore")
	}
	// Reverse an in-progress transition through the same always-live spine
	// control. A two-identity retained subtree must not accumulate copies.
	if err := tt.Click("切换到封面墙模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	beforeReverse := tt.Image()
	if err := tt.Click("切换到常规模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	afterReverse := tt.Image()
	rapid := morphPixelDelta(beforeReverse, afterReverse, rect)
	t.Logf("rapid reverse first frame delta %.1f / full %.1f", rapid, total)
	if rapid > total*.45 {
		t.Fatalf("rapid reverse snapped: %.1f", rapid)
	}
	tt.Advance(browseMorphFull + time.Second/10)
	tt.Frame()
	tt.Frame()
	if a.settings.BrowseWall || a.route != origin || a.pl.Playing() || a.browseVisual.opacity != 1 {
		t.Fatal("reverse failed to settle")
	}
}
