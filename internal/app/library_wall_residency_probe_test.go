package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

// Opt-in experimental residency diagnostics. Uses only locally generated
// varied JPEGs, never a live login, real music, or an external image host.
// The private MyGo probe module implements these methods; ordinary
// production-dependency tests simply skip the diagnostics.
type residencyTester interface {
	ProbeResidencySnapshot() map[string]uint64
	ProbeRefreshRate(float32)
	ProbePhysicalSize(int, int)
	ProbeGPUIdle()
	CloseProbeGPU()
}

func residencyInt(name string, def int) int {
	if v, e := strconv.Atoi(os.Getenv(name)); e == nil && v > 0 {
		return v
	}
	return def
}
func residencyDelta(a, b map[string]uint64, k string) uint64 {
	if b[k] < a[k] {
		return 0
	}
	return b[k] - a[k]
}
func residencyJPEG(i int) []byte {
	dims := [6][2]int{{600, 600}, {800, 800}, {960, 960}, {1280, 720}, {1600, 900}, {1920, 1080}}
	w, h := dims[i%len(dims)][0], dims[i%len(dims)][1]
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	p := libraryWallTones[i%len(libraryWallTones)]
	for y := range h {
		for x := range w {
			// Textured original synthetic sleeve, with a distinctive
			// seed and aspect; JPEG restoration has meaningful work.
			n := (x*37 + y*71 + i*97 + (x*y)%193) % 37
			v := (x/23 + y/31 + i*3) % 17
			img.SetRGBA(x, y, color.RGBA{
				byte((int(p.R) + n*3 + v*3) % 255), byte((int(p.G) + n*2 + v*2) % 255),
				byte((int(p.B) + n + v*5) % 255), 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 86})
	return b.Bytes()
}

type residencyPhase struct {
	name                                  string
	before                                map[string]uint64
	times                                 []float64
	restoreSteps, overBudget, restoreSlow int
	worstRestore                          float64
}

func (q *residencyPhase) record(timing func(), d residencyTester) {
	old := d.ProbeResidencySnapshot()
	start := time.Now()
	timing()
	dur := time.Since(start)
	ms := float64(dur) / float64(time.Millisecond)
	next := d.ProbeResidencySnapshot()
	q.times = append(q.times, ms)
	restores := residencyDelta(old, next, "base_restores") + residencyDelta(old, next, "mip_restores")
	restoreMS := float64(residencyDelta(old, next, "base_restore_ns")+residencyDelta(old, next, "mip_restore_ns")) / 1e6
	q.worstRestore = max(q.worstRestore, restoreMS)
	if restores > 0 {
		q.restoreSteps++
	}
	if ms > 1000.0/144.0 {
		q.overBudget++
		if restores > 0 {
			q.restoreSlow++
		}
	}
	if os.Getenv("WHALE_RESIDENCY_PACE_REAL") != "" && dur < time.Second/144 {
		time.Sleep(time.Second/144 - dur)
	}
}
func (q *residencyPhase) report(d residencyTester, unique int) {
	sort.Float64s(q.times)
	if len(q.times) == 0 {
		return
	}
	x := d.ProbeResidencySnapshot()
	diff := func(k string) uint64 { return residencyDelta(q.before, x, k) }
	fmt.Printf("RESIDENCY_PHASE %s steps=%d frames=%d unique=%d median=%.3fms p95=%.3fms max=%.3fms slow=%d restoreSteps=%d restoreSlow=%d miss=%d first=%d repeat=%d upload=%d uploadMiB=%.2f uploadMS=%.2f uploadRestore=%d gpuRestoreMS=%.2f baseRestore=%d mipRestore=%d allRestoreMS=%.2f worstStepRestoreMS=%.2f trimEvict=%d trimMiB=%.2f ageEvict=%d ageMiB=%.2f ageFrames=%d peakCacheMiB=%.2f peakLiveMiB=%.2f peakBudgetMiB=%.2f asyncMissing=%d actualFallback=%d asyncDone=%d asyncWorkerMS=%.2f\n",
		q.name, len(q.times), diff("frames"), unique, q.times[len(q.times)/2], q.times[len(q.times)*95/100], q.times[len(q.times)-1],
		q.overBudget, q.restoreSteps, q.restoreSlow, diff("misses"), diff("first_misses"), diff("repeat_misses"), diff("uploads"), float64(diff("upload_bytes"))/(1<<20), float64(diff("upload_ns"))/1e6,
		diff("upload_restores"), float64(diff("restore_ns"))/1e6, diff("base_restores"), diff("mip_restores"), float64(diff("base_restore_ns")+diff("mip_restore_ns"))/1e6, q.worstRestore,
		diff("evictions"), float64(diff("evicted_bytes"))/(1<<20), diff("age_evictions"), float64(diff("age_evicted_bytes"))/(1<<20), x["age_frames"], float64(x["peak_cache_bytes"])/(1<<20), float64(x["peak_live_bytes"])/(1<<20), float64(x["peak_budget_bytes"])/(1<<20), diff("async_misses"), diff("fallback_draws"), diff("async_done"), float64(diff("async_ns"))/1e6)
}

func TestLibraryWallResidencyProbe(t *testing.T) {
	if os.Getenv("WHALE_WALL_RESIDENCY_PROBE") == "" {
		t.Skip("opt-in isolated GPU residency probe")
	}
	if os.Getenv("WHALE_PROBE_D3D") == "" || os.Getenv("WHALE_DIAG_GPU_STATS") == "" {
		t.Fatal("use the isolated hardware probe and residency counters")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mode := os.Getenv("WHALE_RESIDENCY_SOURCE")
	if mode == "" {
		mode = "raw"
	}
	if mode != "raw" && mode != "local" {
		t.Fatal("source must be raw or local")
	}
	const count = 256
	w, h := residencyInt("WHALE_RESIDENCY_DIP_W", 1166), residencyInt("WHALE_RESIDENCY_DIP_H", 772)
	dpi := float32(1.5)
	leaseMiB := residencyInt("WHALE_RESIDENCY_LEASE_MIB", 0)
	qaMatch := os.Getenv("WHALE_RESIDENCY_QA_MATCH") != ""
	steps := residencyInt("WHALE_RESIDENCY_STEPS", 16)
	if qaMatch {
		steps = residencyInt("WHALE_RESIDENCY_STEPS", 69)
	}
	a := newTestApp()
	async := os.Getenv("WHALE_RESIDENCY_ASYNC") != ""
	var completions chan func()
	if async {
		completions = make(chan func(), 128)
		a.art = newArtCache(func(fn func()) { completions <- fn })
	}
	drain := func() {
		for completions != nil {
			select {
			case fn := <-completions:
				fn()
			default:
				return
			}
		}
	}
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "probe-settings.json")
	a.settings.BrowseWall = true
	a.settings.BrowseHomeFinite = false
	a.settings.Motion = "full"
	a.wh.loaded, a.bili.loaded, a.qql.loaded, a.lib.loaded, a.dl.loaded = true, true, true, true, true
	a.route = route{page: pageBiliFolder, id: 141}
	a.bili.openID = 141
	a.bili.openName = "Original synthetic JPEG residency wall"
	a.bili.tracks = testLibraryWallTracks(count)
	a.bili.folderTotal = count
	artByIndex := make([]*artwork, count)
	var compressed, totalPixels uint64
	fixtureDir := os.Getenv("WHALE_RESIDENCY_FIXTURE_DIR")
	if fixtureDir == "" {
		fixtureDir = t.TempDir()
	}
	if err := os.MkdirAll(fixtureDir, 0700); err != nil {
		t.Fatal(err)
	}
	var supplied []string
	if input := os.Getenv("WHALE_RESIDENCY_INPUT_FIXTURES"); input != "" {
		// Only the QA worker's explicitly named original synthetic fixture
		// directory is permitted, not a real user's photo/music folder.
		entries, err := os.ReadDir(input)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.IsDir() {
				// QA's fixture stores its synthetic JPEG as cover.bin
				// under each generated UUID. Do not read its metadata
				// or audio files, or enumerate any other path.
				cover := filepath.Join(input, e.Name(), "cover.bin")
				if st, err := os.Stat(cover); err == nil && !st.IsDir() {
					supplied = append(supplied, cover)
				}
			} else if filepath.Ext(e.Name()) == ".jpg" || filepath.Ext(e.Name()) == ".jpeg" {
				supplied = append(supplied, filepath.Join(input, e.Name()))
			}
		}
		sort.Strings(supplied)
		if len(supplied) != count {
			t.Fatal("expected exactly 256 QA-generated JPEGs", len(supplied))
		}
	}
	for i := 0; i < count; i++ {
		path := filepath.Join(fixtureDir, fmt.Sprintf("original-synthetic-%03d.jpg", i))
		if len(supplied) > 0 {
			path = supplied[i]
		}
		b, err := os.ReadFile(path)
		if os.IsNotExist(err) && len(supplied) == 0 {
			b = residencyJPEG(i)
			if err = os.WriteFile(path, b, 0600); err != nil {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		// The raw alias is deliberately not a URL or local path, but
		// netease.Sized returns it unchanged like Bili's raw image URL.
		// Even an accidental missing fixture cannot fetch the network.
		url := fmt.Sprintf("residency-raw-fixture-%03d", i)
		key := url
		if mode == "local" {
			url = path
			key = netease.Sized(url, 800)
		}
		art, err := artOf(b, key, false, false, false)
		if err != nil {
			t.Fatal(err)
		}
		art.used = time.Now()
		artByIndex[i] = art
		compressed += uint64(art.size)
		bw, bh := art.bmp.Size()
		totalPixels += uint64(bw * bh * 4)
		// The real artCache calls ReleasePixels after one second. Headless
		// testers do not reliably dispatch mygo.RunOnMain's timer, so
		// explicitly start from the exact post-release state.
		if async {
			enable, ok := any(art.bmp).(interface{ EnableWallAsyncRestore(func(func()), bool) })
			if !ok {
				t.Fatal("isolated async bitmap patch missing")
			}
			enable.EnableWallAsyncRestore(func(fn func()) { completions <- fn }, true)
		}
		art.bmp.ReleasePixels()
		a.art.art[key] = art
		a.art.size += art.size
		a.bili.tracks[i].Name = fmt.Sprintf("Synthetic sleeve %03d", i)
		a.bili.tracks[i].Album.PicURL = url
	}
	fmt.Printf("RESIDENCY_FIXTURE source=%s distinct=%d dip=%dx%d dpi=%.2f physical~=%dx%d cadence=144Hz compressedMiB=%.2f fullDecodedMiB=%.2f cpuLeaseMiB=%d gpuBudgetEnv=%s\n", mode, count, w, h, dpi, int(float32(w)*dpi), int(float32(h)*dpi), float64(compressed)/(1<<20), float64(totalPixels)/(1<<20), leaseMiB, os.Getenv("WHALE_DIAG_GPU_CACHE_MIB"))
	// Cache seeds are produced by actual artOf but deterministic. This
	// probe isolates retained bitmap/texture misses, not cache network/
	// disk loading. If compressed budget is exceeded report it openly.
	if compressed > artLimit {
		fmt.Printf("RESIDENCY_NOTE fixture bypasses compressed-blob limit by %.2fMiB; GPU/restore experiment only\n", float64(compressed-artLimit)/(1<<20))
	}
	tt := ui.NewTester(func(c *ui.Context) { drain(); a.view(c) }, w, h)
	gpu, ok := any(tt).(residencyTester)
	if !ok {
		t.Fatal("missing isolated residency MyGo module")
	}
	defer gpu.CloseProbeGPU()
	gpu.ProbeRefreshRate(144)
	tt.SetScale(dpi)

	physicalW, physicalH := int(float32(w)*dpi), int(float32(h)*dpi)
	if w == 1166 && h == 772 {
		physicalW, physicalH = 1748, 1158
	}
	gpu.ProbePhysicalSize(residencyInt("WHALE_RESIDENCY_PHYSICAL_W", physicalW), residencyInt("WHALE_RESIDENCY_PHYSICAL_H", physicalH))
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	p := a.libraryWallPage()
	size := gpu.ProbeResidencySnapshot()
	fmt.Printf("RESIDENCY_ACTUAL_PROBE_BUFFER %dx%d\n", size["viewport_w"], size["viewport_h"])
	at0 := wallCameraPoint(p)
	seen := map[int]int{}
	visits := 0
	updateSeen := func() {
		visits++
		for _, f := range p.lastFlipSeats {
			if !f.motion.outgoing && f.index >= 0 && f.index < count {
				seen[f.index] = visits
			}
		}
	}
	updateSeen()
	interval := time.Second / 144
	movement := func(dx, dy float32, phase *residencyPhase) {
		// The same real pointer drag path as a user: grab a free part
		// of the wall, swipe across native Draggable, rest then let go.
		W, H := float32(w), float32(h)
		fold := p.layout.seam(wallCameraPoint(p))
		xs := []float32{W * .84, W * .78, W * .92, W * .70, W * .62}
		if dx > 0 {
			xs = []float32{W * .16, W * .22, W * .08, W * .30, W * .38}
		}
		x := xs[0]
		for _, k := range xs {
			if fold.width < 1 || k < fold.left-18 || k > fold.left+fold.width+18 {
				x = k
				break
			}
		}
		dx = max(18-x, min(W-x-18, dx))
		y := H * .34
		if dy < 0 {
			y = H * .65
		}
		dy = max(80-y, min(H-y-150, dy))
		tt.Press(x, y)
		for i := 1; i <= steps; i++ {
			k := float32(i) / float32(steps)
			phase.record(func() { tt.Move(x+dx*k, y+dy*k); tt.Advance(interval) }, gpu)
			updateSeen()
		}
		// A stationary final sample suppresses fling variability.
		tt.Advance(100 * time.Millisecond)
		tt.Release(x+dx, y+dy)
		tt.Advance(80 * time.Millisecond)
		updateSeen()
	}
	out := residencyPhase{name: "outbound-released", before: gpu.ProbeResidencySnapshot()}
	// Capture across many physical sheets, not 48 repeated textures.
	strokes := 0
	dxMax, dyMax := float32(w)*.55, float32(h)*.24
	limit := 64
	if qaMatch {
		dxMax, dyMax = float32(w)*.45, 0
		limit = 7
	}
	for ; strokes < limit && (qaMatch || len(seen) < 205); strokes++ {
		movement(-dxMax, dyMax, &out)
	}
	out.report(gpu, len(seen))
	if !qaMatch && len(seen) <= 192 {
		t.Fatalf("did not traverse 192 unique sources: %d after %d strokes", len(seen), strokes)
	}
	// Real host Idle runs after 2s without a frame, retaining only
	// current textures. Distinguish the idle trim from frame trims.
	pauseMS := residencyInt("WHALE_RESIDENCY_PAUSE_MS", 1700)
	idle := pauseMS >= 2000
	tt.Advance(time.Duration(pauseMS) * time.Millisecond)
	time.Sleep(time.Duration(pauseMS) * time.Millisecond)
	idleBefore := gpu.ProbeResidencySnapshot()
	if idle {
		gpu.ProbeGPUIdle()
	}
	idleAfter := gpu.ProbeResidencySnapshot()
	fmt.Printf("RESIDENCY_PAUSE durationMS=%d simulatedHostIdle=%v evicted=%d bytesMiB=%.2f remainingMiB=%.2f camera=(%.1f,%.1f)\n", pauseMS, idle, residencyDelta(idleBefore, idleAfter, "evictions"), float64(residencyDelta(idleBefore, idleAfter, "evicted_bytes"))/(1<<20), float64(idleAfter["cache_bytes"])/(1<<20), p.shown.X+p.pan.X, p.shown.Y+p.pan.Y)
	if leaseMiB > 0 {
		// This comparison models an app that had *kept* the most recent
		// decoded covers in a bounded CPU pixel lease instead of releasing
		// them after 1s. Pin the same bounded set OUTSIDE measured input;
		// report prewarm cost, don't claim it is a recommended synchronous
		// production operation.
		order := make([]int, 0, len(seen))
		for i := range seen {
			order = append(order, i)
		}
		sort.Slice(order, func(i, j int) bool {
			if seen[order[i]] == seen[order[j]] {
				return order[i] < order[j]
			}
			return seen[order[i]] > seen[order[j]]
		})
		budget := uint64(leaseMiB) << 20
		var pinned uint64
		n := 0
		start := time.Now()
		for _, i := range order {
			b := artByIndex[i].bmp
			bw, bh := b.Size()
			upper := uint64(bw*bh*4)*4/3 + 4096
			if pinned+upper > budget {
				continue
			}
			pin, ok := any(b).(interface{ ProbePinPixels() uint64 })
			if !ok {
				t.Fatal("missing diagnostic bitmap pin")
			}
			pinned += pin.ProbePinPixels()
			n++
		}
		if pinned > budget {
			t.Fatal("CPU lease exceeded bound")
		}
		fmt.Printf("RESIDENCY_LEASE covers=%d pinnedMiB=%.2f budgetMiB=%d preparationMS=%.2f (excluded from input; simulates already kept recent pixels)\n", n, float64(pinned)/(1<<20), leaseMiB, float64(time.Since(start))/1e6)
	}
	outSeen := len(seen)
	seen = map[int]int{}
	reverse := residencyPhase{name: "reverse", before: gpu.ProbeResidencySnapshot()}
	for i := 0; i < strokes+2; i++ {
		now := wallCameraPoint(p)
		dx, dy := at0.X-now.X, at0.Y-now.Y
		if abs32(dx)+abs32(dy) < 80 {
			break
		}
		movement(max(-dxMax, min(dxMax, dx)), max(-dyMax, min(dyMax, dy)), &reverse)
	}
	reverse.report(gpu, len(seen))
	at1 := wallCameraPoint(p)
	fmt.Printf("RESIDENCY_DONE outwardUnique=%d reverseUnique=%d strokes=%d returnDistance=%.1f artBusy=%d playing=%v\n", outSeen, len(seen), strokes, abs32(at1.X-at0.X)+abs32(at1.Y-at0.Y), len(a.art.busy), a.pl.Playing())
	minReverse := 120
	if qaMatch {
		minReverse = max(15, outSeen*2/5)
	}
	if len(seen) < minReverse || a.pl.Playing() || len(a.art.busy) > 0 {
		t.Fatal("reverse did not traverse representative cached covers, or unexpectedly loaded media")
	}
	settleQuality := func(label string) {
		if !async {
			return
		}
		deadline := time.Now().Add(6 * time.Second)
		start := time.Now()
		for {
			drain()
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
			if gpu.ProbeResidencySnapshot()["last_async_miss"] == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s visible images still pending", label)
			}
			time.Sleep(12 * time.Millisecond)
		}
		fmt.Printf("RESIDENCY_FINAL_QUALITY phase=%s pending=0 actualVisible=%d settledMS=%.2f\n", label, len(p.lastFlipSeats), float64(time.Since(start))/1e6)
	}
	settleQuality("reverse")
	if os.Getenv("WHALE_RESIDENCY_FLIP") != "" {
		f := residencyPhase{name: "finite-wall-turn", before: gpu.ProbeResidencySnapshot()}
		f.record(func() { a.toggleLibraryWallHomeFinite(); tt.Frame() }, gpu)
		for j := 0; j < 180 && p.finiteFlip != nil && !p.finiteFlip.complete(); j++ {
			f.record(func() { tt.Advance(interval) }, gpu)
		}
		f.report(gpu, len(p.lastFlipSeats))
		if p.finiteFlip == nil || !p.finiteFlip.complete() || p.layout.home != homeWallSingle {
			t.Fatal("finite turn did not settle")
		}
		settleQuality("finite-turn")
	}
	if os.Getenv("WHALE_RESIDENCY_ROUTE") != "" {
		tracks := append([]netease.Track(nil), a.bili.tracks...)
		a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 141, Name: "Synthetic fixture only"}
		a.bili.initialized, a.bili.loaded, a.bili.tracksLoaded = true, true, true
		a.bili.folderCache = map[int64]biliFolderSnapshot{}
		for i := 0; i < 24; i++ {
			f := bilibili.Folder{ID: int64(1000 + i), Name: fmt.Sprintf("Synthetic directory %02d", i), Count: len(tracks), Cover: tracks[(i*11+73)%len(tracks)].Album.PicURL}
			a.bili.folders = append(a.bili.folders, f)
			a.bili.folderCache[f.ID] = biliFolderSnapshot{info: f, tracks: tracks, complete: true, nextPage: 1, savedAt: time.Now(), usedAt: time.Now()}
		}
		cur := bilibili.Folder{ID: a.bili.openID, Name: a.bili.openName, Count: len(tracks)}
		a.bili.folderCache[cur.ID] = biliFolderSnapshot{info: cur, tracks: tracks, complete: true, nextPage: 1, savedAt: time.Now(), usedAt: time.Now()}
		transition := func(name string, act func()) {
			f := residencyPhase{name: name, before: gpu.ProbeResidencySnapshot()}
			f.record(func() { act(); tt.Frame() }, gpu)
			for j := 0; j < 192; j++ {
				if j > 0 && !a.browseRouteVisual.inFlight {
					break
				}
				f.record(func() { tt.Advance(interval) }, gpu)
			}
			p = a.libraryWallPage()
			f.report(gpu, len(p.lastFlipSeats))
			if a.browseRouteVisual.inFlight {
				t.Fatalf("%s route didn't settle", name)
			}
			settleQuality(name)
		}
		transition("song-to-collection", func() { a.open(browseLanding(browseBilibili)) })
		if a.route.page != pageBilibili {
			t.Fatal("not collection home")
		}
		var hit ui.Point
		for _, face := range p.lastFlipSeats {
			r := face.screenRect
			left, right := max(float32(24), r.X+12), min(float32(w-24), r.X+r.W-12)
			top, bottom := max(float32(100), r.Y+12), min(float32(h-125), r.Y+r.H-12)
			if left+12 < right && top+12 < bottom {
				hit = ui.Point{X: (left + right) / 2, Y: (top + bottom) / 2}
				break
			}
		}
		if hit.X == 0 {
			t.Fatal("no clickable cached collection")
		}
		transition("collection-click-song", func() { tt.ClickAt(hit.X, hit.Y) })
		if a.route.page != pageBiliFolder || a.route.id < 1000 {
			t.Fatal("actual native collection click did not enter fixture")
		}
		transition("collection-return", a.back)
		if a.route.page != pageBilibili || a.pl.Playing() || len(a.art.busy) > 0 {
			t.Fatal("return/media fixture failure")
		}
	}
}
