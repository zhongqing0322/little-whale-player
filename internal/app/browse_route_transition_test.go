package app

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

func routeTransitionFixture(t *testing.T, wall, reduced bool) (*app, *ui.Tester) {
	t.Helper()
	a, tt := sharedBrowseFixture(t, reduced)
	if os.Getenv("WHALE_CLASSIC_LAYOUT_SHOTS") == "" {
		installSharedPreviewArt(t, a)
	}
	a.settings.BrowseWall = wall
	a.settings.Motion = "full"
	a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 1001}
	initBiliBookFixtures(a, []bilibili.Folder{
		{ID: 11, Name: "默认收藏夹", Count: 14},
		{ID: 29, Name: "第二测试收藏夹", Count: 14},
		{ID: 45, Name: "第三测试收藏夹", Count: 14},
	})
	for j, id := range []int64{11, 29, 45} {
		snap := a.bili.folderCache[id]
		for i := range snap.tracks {
			snap.tracks[i].ID = id*1000 + int64(i)
			snap.tracks[i].Name = fmt.Sprintf("第%d张合成歌单  ·  %03d", j+1, i)
			snap.tracks[i].Album.PicURL = fmt.Sprintf("fixture-shared-%d", (i+4*j)%12)
		}
		a.bili.folderCache[id] = snap
	}
	settle(tt)
	settle(tt)
	clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
	if a.route.id != 11 || a.browseRouteVisual.inFlight {
		t.Fatalf("fixture didn't open ready default folder: %+v", a.route)
	}
	return a, tt
}

func TestBrowseRouteNativeRenderedFrames(t *testing.T) {
	for _, wall := range []bool{false, true} {
		t.Run(fmt.Sprintf("wall=%v", wall), func(t *testing.T) {
			a, tt := routeTransitionFixture(t, wall, false)
			rect := image.Rect(680, 165, 1320, 720)
			if !wall {
				rect = image.Rect(400, 100, 1100, 750)
			}
			frame := 0
			rec := func() image.Image {
				im := tt.Image()
				saveSharedPreview(t, tt, fmt.Sprintf("route-%v-%02d.png", wall, frame))
				frame++
				return im
			}
			old := rec()
			if err := tt.Click("第二测试收藏夹"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			start := rec()
			if !a.browseRouteVisual.inFlight || a.browseRouteVisual.waiting || a.route.id != 29 {
				t.Fatalf("not a real ready transition %+v", a.browseRouteVisual)
			}
			var middle image.Image
			limit := 19
			if wall {
				limit = 40
			}
			for i := 1; i <= limit; i++ {
				tt.Advance(16 * time.Millisecond)
				tt.Frame()
				im := rec()
				if i == 9 {
					middle = im
				}
			}
			tt.Advance(80 * time.Millisecond)
			tt.Frame()
			settleRouteTurn(t, a, tt)
			end := rec()
			total := morphPixelDelta(old, end, rect)
			first := morphPixelDelta(old, start, rect)
			midOld, midNew := morphPixelDelta(old, middle, rect), morphPixelDelta(end, middle, rect)
			t.Logf("route endpoints %.2f, start %.2f, middle vs old %.2f, middle vs new %.2f", total, first, midOld, midNew)
			if total < .7 || first > max(1.5, total*.35) || midOld < total*.07 || midNew < total*.07 {
				t.Fatal("render skipped retained outgoing content or mixed frames")
			}
			if a.browseRouteVisual.inFlight || len(a.browseRouteVisual.stack) != 1 || a.route.id != 29 || a.pl.Playing() || a.settings.BrowseWall != wall {
				t.Fatal("route did not settle on selected collection")
			}
			// While the incoming layer is visibly advancing, rapidly click another
			// collection through the real always-live spine. No old live loader
			// or player action may run.
			if err := tt.Click("默认收藏夹"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			rapidAt := 145 * time.Millisecond
			if wall {
				rapidAt = 320 * time.Millisecond
			} // new book face has opened; wall wave is still active
			tt.Advance(rapidAt)
			tt.Frame()
			pre := rec()
			if err := tt.Click("第三测试收藏夹"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			post := rec()
			delta := morphPixelDelta(pre, post, rect)
			t.Logf("rapid click initial delta %.2f / total %.2f", delta, total)
			if delta > max(2.5, total*.55) {
				t.Fatalf("rapid click snapped content: %.2f", delta)
			}
			settle(tt)
			settle(tt)
			settleRouteTurn(t, a, tt)
			rec()
			if a.route.id != 45 || a.browseRouteVisual.inFlight || len(a.browseRouteVisual.stack) != 1 || a.pl.Playing() {
				t.Fatal("latest route didn't win")
			}
		})
	}
}

// Inject loader state, rather than querying an online provider. This
// simulates the state of the normal view after a slow collection open.
func injectPendingFolder(a *app, id int64) {
	a.route = route{page: pageBiliFolder, id: id}
	a.bili.openID = id
	a.bili.openName = "合成读取中"
	a.bili.tracks = nil
	a.bili.tracksLoading = true
	a.bili.tracksLoaded = false
	a.bili.trackErr = ""
}

func TestBrowseRouteHoldUntilReady(t *testing.T) {
	a, tt := routeTransitionFixture(t, true, false)
	rect := image.Rect(680, 165, 1320, 720)
	old := tt.Image()
	injectPendingFolder(a, 29)
	tt.Frame()
	tt.Advance(650 * time.Millisecond)
	tt.Frame()
	wait := tt.Image()
	saveSharedPreview(t, tt, "route-loading-retained.png")
	v := &a.browseRouteVisual
	if !v.waiting || v.alpha != 0 || len(v.stack) != 2 || morphPixelDelta(old, wait, rect) > 3 {
		t.Fatalf("loading didn't retain old view: waiting=%v alpha=%.2f planes=%d pixels=%.2f", v.waiting, v.alpha, len(v.stack), morphPixelDelta(old, wait, rect))
	}
	// A second still-hidden destination uses the same live slot and retains
	// the first outgoing view, not a snapshot of the loading page.
	injectPendingFolder(a, 45)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if !v.waiting || len(v.stack) != 2 || v.route.id != 45 {
		t.Fatal("pending latest route failed")
	}
	snap := a.bili.folderCache[45]
	a.bili.tracks = snap.tracks
	a.bili.tracksLoading = false
	a.bili.tracksLoaded = true
	tt.Frame()
	if v.waiting || v.started.IsZero() {
		t.Fatal("first ready frame didn't begin handoff")
	}
	start := v.started
	tt.Advance(130 * time.Millisecond)
	tt.Frame()
	a.bili.tracks = append(a.bili.tracks, netease.Track{ID: 987654, Name: "分页到达的离线数据"})
	tt.Frame()
	if v.started != start {
		t.Fatal("pagination restarted the transition")
	}
	settle(tt)
	settleRouteTurn(t, a, tt)
	if v.inFlight || a.route.id != 45 || a.pl.Playing() {
		t.Fatal("pending route failed to settle")
	}
	injectPendingFolder(a, 29)
	tt.Frame()
	tt.Advance(browseRouteWaitLimit + 25*time.Millisecond)
	tt.Frame()
	if v.waiting || v.started.IsZero() {
		t.Fatal("no bounded fallback when loader never resolves")
	}
	settle(tt)
	settleRouteTurn(t, a, tt)
	if v.inFlight || a.route.id != 29 || a.pl.Playing() {
		t.Fatal("fallback did not expose loading route")
	}
}

func TestBrowseRouteReducedInstant(t *testing.T) {
	a, tt := routeTransitionFixture(t, true, true)
	if err := tt.Click("第二测试收藏夹"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	v := &a.browseRouteVisual
	if v.inFlight || v.alpha != 1 || len(v.stack) != 1 || a.route.id != 29 || a.pl.Playing() {
		t.Fatal("reduced motion must show route immediately")
	}
	injectPendingFolder(a, 45)
	tt.Frame()
	if v.inFlight || v.alpha != 1 {
		t.Fatal("reduced motion retained old page")
	}
}

// Retained scene nodes from an earlier route remain paintable if the user
// changes presentation before the next online collection has any results.
// This uses a simulated loader, never a network request or user account.
func TestBrowseModeSwitchWhileRouteWaiting(t *testing.T) {
	a, tt := routeTransitionFixture(t, true, false)
	rect := image.Rect(680, 165, 1320, 720)
	injectPendingFolder(a, 29)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !a.browseRouteVisual.waiting {
		t.Fatal("fixture not holding old collection")
	}
	before := tt.Image()
	if err := tt.Click("切换到常规模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	start := tt.Image()
	delta := morphPixelDelta(before, start, rect)
	t.Logf("pending route interrupted by mode switch, start delta %.2f", delta)
	if delta > 3 {
		t.Fatal("mode switch discarded the retained collection")
	}
	tt.Advance(130 * time.Millisecond)
	tt.Frame()
	if morphPixelDelta(before, tt.Image(), rect) > 3 {
		t.Fatal("cold target didn't hold until first available frame")
	}
	snap := a.bili.folderCache[29]
	a.bili.tracks = snap.tracks
	a.bili.tracksLoading = false
	a.bili.tracksLoaded = true
	tt.Frame()
	tt.Advance(140 * time.Millisecond)
	tt.Frame()
	if k, active := a.browseModeMotion(); !active || k >= .99 || k <= 0 {
		t.Fatalf("mode didn't ease after first ready frame: k %.2f active %v", k, active)
	}
	settle(tt)
	settle(tt)
	if a.settings.BrowseWall || a.browseVisual.modeActive || a.route.id != 29 || a.pl.Playing() || a.browseRouteVisual.inFlight {
		t.Fatal("pending mode transition didn't settle on chosen collection")
	}
}
