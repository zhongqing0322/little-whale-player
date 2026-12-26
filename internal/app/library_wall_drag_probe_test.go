package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

// Opt-in diagnostics. No provider calls, files, music playback, or real
// account state. Use MYGO_FRAME_STATS=all to split engine-phase timings.
func TestLibraryWallDragPerfProbe(t *testing.T) {
	if os.Getenv("WHALE_WALL_DRAG_PROBE") == "" {
		t.Skip("opt-in local diagnostics")
	}
	type config struct {
		name                           string
		w, h, count                    int
		dpi, zoom                      float32
		finite, selected, off, classic bool
	}
	cases := []config{
		{"base1440", 1440, 900, 360, 1, 1, false, false, false, false},
		{"largeLib1440", 1440, 900, 10000, 1, 1, false, false, false, false},
		{"finite1440", 1440, 900, 360, 1, 1, true, false, false, false},
		{"focusDrag1440", 1440, 900, 360, 1, 1, false, true, false, false},
		{"zoomOut1440", 1440, 900, 360, 1, .64, false, false, false, false},
		{"base1900", 1900, 1165, 360, 1, 1, false, false, false, false},
		{"dpi150", 1440, 900, 360, 1.5, 1, false, false, false, false},
		{"motionOff1440", 1440, 900, 360, 1, 1, false, false, true, false},
		{"cold1440", 1440, 900, 360, 1, 1, false, false, false, false},
		{"coldFocus1440", 1440, 900, 360, 1, 1, false, true, false, false},
		{"classic1440", 1440, 900, 360, 1, 1, false, false, true, true},
	}
	bitmaps := make([]*ui.Bitmap, 48)
	for i := range bitmaps {
		// Forty-eight distinct synthetic sleeves, built before the timed
		// test so image decode/network are deliberately not a confounder.
		img := image.NewRGBA(image.Rect(0, 0, 512, 512))
		c := libraryWallTones[i%len(libraryWallTones)]
		for y := 0; y < 512; y++ {
			for x := 0; x < 512; x++ {
				v := float64((x+i*11)%512)/512*.12 + float64(y)/512*.45
				x1, y1 := float64(x-180-i%5*35), float64(y-145-i%7*17)
				r := byte(float64(c.R) * (1 - v))
				g := byte(float64(c.G) * (1 - v))
				b := byte(float64(c.B) * (1 - v))
				if math.Hypot(x1, y1) < 85 {
					r, g, b = 230, 224, 205
				}
				img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
			}
		}
		bitmaps[i] = ui.NewBitmap(img)
	}
	filter := os.Getenv("WHALE_WALL_DRAG_CASE")
	for _, q := range cases {
		if filter != "" && q.name != filter {
			continue
		}
		t.Run(q.name, func(t *testing.T) {
			if os.Getenv("WHALE_PROBE_D3D") != "" {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
			}
			a := newTestApp()
			cold := strings.HasPrefix(q.name, "cold")
			var jobs chan func()
			var paths []string
			applied := 0
			if cold {
				jobs = make(chan func(), 1024)
				a.art = newArtCache(func(fn func()) { jobs <- fn })
				dir := t.TempDir()
				for i := range bitmaps {
					path := filepath.Join(dir, fmt.Sprintf("fake-cover-%02d.jpg", i))
					img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
					c := libraryWallTones[i%len(libraryWallTones)]
					for y := 0; y < 720; y++ {
						for x := 0; x < 1280; x++ {
							v := (x*73 + y*131 + i*59 + (x*y)%91) % 29
							img.SetRGBA(x, y, color.RGBA{byte((int(c.R) + v*2) % 255), byte((int(c.G) + v) % 255), byte((int(c.B) + v*3) % 255), 255})
						}
					}
					f, err := os.Create(path)
					if err != nil {
						t.Fatal(err)
					}
					err = jpeg.Encode(f, img, &jpeg.Options{Quality: 88})
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
					paths = append(paths, path)
				}
			}
			drain := func() {
				for jobs != nil {
					select {
					case fn := <-jobs:
						fn()
						applied++
					default:
						return
					}
				}
			}
			a.settings = defaultSettings()
			a.settings.path = filepath.Join(t.TempDir(), "probe-settings.json")
			a.settings.BrowseWall = !q.classic
			a.settings.BrowseHomeFinite = q.finite
			a.motion = motionFull
			if q.off {
				a.motion = motionOff
			}
			a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
			a.bili.profile = bilibili.Profile{LoggedIn: true}
			a.bili.folders = []bilibili.Folder{{ID: 100, Name: "Synthetic favourites", Count: q.count}}
			a.route = route{page: pageBiliFolder, id: 100}
			a.bili.openID = 100
			a.bili.openName = "Synthetic favourites"
			a.bili.tracks = testLibraryWallTracks(q.count)
			a.bili.folderTotal = q.count
			for i, bmp := range bitmaps {
				u := fmt.Sprintf("perf-sleeve-%d", i)
				art := &artwork{bmp: bmp, backdrop: bmp, tint: libraryWallTones[i%len(libraryWallTones)], light: .5}
				a.art.art[u], a.art.art[u+"#backdrop"] = art, art
			}
			for i := range a.bili.tracks {
				a.bili.tracks[i].Name = fmt.Sprintf("Whale performance · 曲目编号 %05d / Synthetic collection", i)
				a.bili.tracks[i].Album.PicURL = fmt.Sprintf("perf-sleeve-%d", i%len(bitmaps))
				if cold {
					a.bili.tracks[i].Album.PicURL = paths[i%len(paths)]
				}
			}
			a.pl.Cue(a.bili.tracks[:1]) // metadata only, paused
			views := 0
			var buildDur time.Duration
			measure := false
			tt := ui.NewTester(func(c *ui.Context) {
				now := time.Now()
				drain()
				a.view(c)
				if measure {
					views++
					buildDur += time.Since(now)
				}
			}, q.w, q.h)
			if gpu, ok := any(tt).(interface{ CloseProbeGPU() }); ok {
				defer gpu.CloseProbeGPU()
			}
			if q.dpi != 1 {
				tt.SetScale(q.dpi)
			}
			tt.SetPreferences(ui.Preferences{ReduceMotion: q.off})
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			p := a.libraryWallPage()
			if !q.classic {
				p.zoom = q.zoom
				p.resetCamera = true
				tt.Frame()
				tt.Advance(500 * time.Millisecond)
				tt.Frame()
				// warm up camera movement and glyphs before measurement
				tt.Scroll(float32(q.w)*.73, float32(q.h)*.45, 230, 210)
				tt.Advance(350 * time.Millisecond)
				tt.Frame()
				if q.selected {
					p.selectTrack(a.libraryWallData(p), 8)
					tt.Frame()
					tt.Advance(time.Second)
					tt.Frame()
				}
			}
			start := (ui.Point{X: float32(q.w) * .70, Y: float32(q.h) * .43})
			if !q.classic {
				at := addPoint(p.shown, p.pan)
				for _, hit := range p.hits {
					r := hit.rect
					x, y := at.X+r.X+r.W/2, at.Y+r.Y+r.H/2
					if x > float32(q.w)*.45 && x < float32(q.w)*.82 && y > float32(q.h)*.19 && y < float32(q.h)*.7 {
						start = ui.Point{X: x, Y: y}
						break
					}
				}
			}
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			fmt.Printf("WALLPROBE BEGIN %s n=%d dpi=%.2f zoom=%.2f selected=%v\n", q.name, q.count, q.dpi, q.zoom, q.selected)
			measure = true
			camera0 := addPoint(p.shown, p.pan)
			applied0 := applied
			deltaX := float32(8)
			if cold {
				deltaX = min(28, max(9, (start.X-22)/25))
			}
			camera1 := camera0
			isFlip := os.Getenv("WHALE_WALL_FLIP_PROBE") != "" && !q.classic && !q.finite
			var times []float64
			peak := 0
			if isFlip {
				initialBusy, peakBusy := len(a.art.busy), len(a.art.busy)
				initialMode := p.layout.home
				var activeTimes []float64
				t0 := time.Now()
				a.toggleLibraryWallHomeFinite()
				tt.Frame()
				first := float64(time.Since(t0)) / float64(time.Millisecond)
				for j := 0; j < 76; j++ {
					active := p.finiteFlip != nil && !p.finiteFlip.complete()
					t0 = time.Now()
					tt.Advance(17 * time.Millisecond)
					ms := float64(time.Since(t0)) / float64(time.Millisecond)
					times = append(times, ms)
					if active {
						activeTimes = append(activeTimes, ms)
					}
					peak = max(peak, len(p.lastFlipSeats))
					peakBusy = max(peakBusy, len(a.art.busy))
					if cold {
						time.Sleep(12 * time.Millisecond)
					}
					if p.finiteFlip != nil && p.finiteFlip.complete() {
						break
					}
				}
				sort.Float64s(activeTimes)
				if initialMode != homeWallLoop || p.layout.home != homeWallSingle || p.finiteFlip == nil || !p.finiteFlip.complete() || len(activeTimes) == 0 || peakBusy > max(4, initialBusy) {
					t.Fatalf("flip performance fixture failed: mode=%v activeFrames=%d peakBusy=%d", p.layout.home, len(activeTimes), peakBusy)
				}
				fmt.Printf("WALLFLIPPROBE %s first=%.2fms active=%d activeP95=%.2fms activeMax=%.2fms peakBusy=%d initialBusy=%d peakTiles=%d\n", q.name, first, len(activeTimes), activeTimes[len(activeTimes)*95/100], activeTimes[len(activeTimes)-1], peakBusy, initialBusy, peak)
			} else {
				tt.Press(start.X, start.Y)
				// The actual input path, not assigning camera offsets directly.
				for step := 0; step < 24; step++ {
					now := time.Now()
					x := start.X - float32(step+1)*deltaX
					y := start.Y + float32(step+1)*3
					tt.Move(x, y)
					tt.Advance(17 * time.Millisecond)
					times = append(times, float64(time.Since(now))/float64(time.Millisecond))
					peak = max(peak, len(p.hits))
					// Background decoders get real time between input events,
					// but wait time is not charged to the measured step.
					if cold {
						time.Sleep(12 * time.Millisecond)
					}
				}
				camera1 = addPoint(p.shown, p.pan)
				tt.Release(start.X-24*deltaX, start.Y+24*3)
			}
			measure = false
			fmt.Printf("WALLPROBE END %s\n", q.name)
			runtime.ReadMemStats(&after)
			sort.Float64s(times)
			if !isFlip && !q.classic && abs32(camera1.X-camera0.X)+abs32(camera1.Y-camera0.Y) < 40 {
				t.Fatalf("drag did not move real camera: %v -> %v", camera0, camera1)
			}
			if a.pl.Playing() {
				t.Fatal("diagnostic started audio")
			}
			fmt.Printf("WALLPROBE RESULT %s stepMedian=%.2fms p95=%.2fms viewCalls=%d viewMean=%.3fms peakTiles=%d totalAlloc=%.1fKB GC=%d camera=(%.1f,%.1f)\n",
				q.name, times[len(times)/2], times[len(times)*95/100], views, float64(buildDur)/float64(max(1, views))/float64(time.Millisecond), peak, float64(after.TotalAlloc-before.TotalAlloc)/1024, after.NumGC-before.NumGC, camera1.X-camera0.X, camera1.Y-camera0.Y)
			if cold {
				fmt.Printf("WALLCOLD %s completed=%d busy=%d warmBefore=%d\n", q.name, applied-applied0, len(a.art.busy), applied0)
				// A throttled drag is not allowed to leave a blurry wall.
				// Wait on real local decode workers, then sample the
				// viewport after its camera and size settle.
				tt.Advance(2 * time.Second)
				tt.Frame()
				deadline := time.Now().Add(8 * time.Second)
				ready, total := 0, 0
				for {
					drain()
					tt.Advance(100 * time.Millisecond)
					tt.Frame()
					wants := map[string]int{}
					for _, hit := range p.hits {
						if hit.index < 0 || hit.index >= len(a.bili.tracks) {
							continue
						}
						url := a.bili.tracks[hit.index].Album.PicURL
						size := 320
						face := max(hit.rect.W, hit.rect.H) - max(float32(3.5), min(float32(8), p.layout.step*.062))
						if face > 345 {
							size = 600
						}
						if face > 620 {
							size = 800
						}
						wants[url] = max(wants[url], size)
					}
					ready, total = 0, len(wants)
					for url, want := range wants {
						for _, size := range []int{800, 600, 320, 240} {
							if size >= want && bitmap(a.art.peek(netease.Sized(url, size))) != nil {
								ready++
								break
							}
						}
					}
					if ready == total && total > 0 || time.Now().After(deadline) {
						break
					}
					time.Sleep(22 * time.Millisecond)
				}
				fmt.Printf("WALLQUALITY %s ready=%d/%d busy=%d\n", q.name, ready, total, len(a.art.busy))
				if ready != total || total == 0 {
					t.Fatalf("rested wall did not load final-quality images: %d/%d", ready, total)
				}
				deadline = time.Now().Add(3 * time.Second)
				for len(a.art.busy) > 0 && time.Now().Before(deadline) {
					time.Sleep(10 * time.Millisecond)
					drain()
				}
			}
		})
	}
}

func BenchmarkPosterWallGeometryProbe(b *testing.B) {
	for _, n := range []int{360, 10000} {
		b.Run(fmt.Sprintf("visible_%d", n), func(b *testing.B) {
			l := makeLibraryWallLayout(n, libraryWallColumns(n), 1900, 1165, 380, 0, .64)
			l.home, l.viewportW, l.viewportH = homeWallLoop, 1900, 1165
			l = l.posterLayout(.64).withSeam(0, 300, 1900, 350)
			b.ReportAllocs()
			b.ResetTimer()
			sum := 0
			for i := 0; i < b.N; i++ {
				at := ui.Point{X: float32(i%10000) * -17, Y: float32(i%10000) * -11}
				l.visibleHomeSlots(at, 1900, 1165, func(v int, _ homeWorldSlot, _ ui.Rect) { sum += v })
			}
			runtime.KeepAlive(sum)
		})
	}
	b.Run("focusTargetSolver", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		var out posterSeatRects
		for i := 0; i < b.N; i++ {
			out = posterFocusRects(homeWorldSlot{i % 9, i % 5, i % 12})
		}
		runtime.KeepAlive(out)
	})
}

// Compare direct (Bili-style raw thumbnail) decoding against local
// re-thumbnailing and subsequent decoding. No URL is ever fetched.
func BenchmarkPosterArtDecodeProbe(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for y := 0; y < 720; y++ {
		for x := 0; x < 1280; x++ {
			v := (x*73 + y*131 + (x*y)%91) % 29
			img.SetRGBA(x, y, color.RGBA{byte(60 + v*3), byte(145 + v*2), byte(165 + v*2), 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		b.Fatal(err)
	}
	data := buf.Bytes()
	local, _ := filepath.Abs("synthetic-cover.jpg")
	for _, c := range []struct{ name, url string }{
		{"raw_Bili_equivalent", "perf-only"},
		{"local320", netease.Sized(local, 320)},
		{"local600", netease.Sized(local, 600)},
		{"local800", netease.Sized(local, 800)},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				out, err := artOf(data, c.url, false, false, false)
				if err != nil {
					b.Fatal(err)
				}
				runtime.KeepAlive(out)
			}
		})
	}
}
