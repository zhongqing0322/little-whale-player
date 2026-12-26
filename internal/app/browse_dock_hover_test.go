package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestWallDockHoverReferenceTiming(t *testing.T) {
	for _, tc := range []struct {
		w, h         int
		enter, leave time.Duration
		bottom       float32
	}{
		{1166, 772, dockHoverExpand, dockHoverCollapse, 32},
		{880, 700, dockCompactExpand, dockCompactCollapse, 16},
	} {
		t.Run(fmt.Sprint(tc.w), func(t *testing.T) {
			a, tt := dockFixture(t, tc.w, tc.h, true)
			w, h := float32(tc.w), float32(tc.h)
			// The pointer has not entered the collapsed 312-wide bar, nor even
			// touched its physical bottom edge: its parent hitbox reaches the foot.
			x := w/2 + 183
			tt.Move(x, h-3)
			tt.Advance(tc.enter - time.Millisecond)
			if a.browseShell.dockOpen {
				t.Fatal("premature hover expansion")
			}
			tt.Advance(2 * time.Millisecond)
			tt.Frame()
			if !a.browseShell.dockOpen {
				t.Fatal("automatic proximity expansion missing")
			}
			dockSettle(tt)
			r := assertDockAnchor(t, a, w, h, tc.bottom)
			expW, expH := foliaPlaybackDockSize(w, a.browseShell.dockCompact, true)
			if abs32(r.W-expW) > 1 || abs32(r.H-expH) > 1 {
				t.Fatalf("not expanded capsule %+v", r)
			}
			// Enter the newly revealed top controls without closing.
			tt.Move(w/2, r.Y+8)
			tt.Advance(tc.leave + 10*time.Millisecond)
			tt.Frame()
			if !a.browseShell.dockOpen {
				t.Fatal("moving upward into deck shrank it")
			}
			tt.Move(w-4, h/2)
			tt.Advance(tc.leave - time.Millisecond)
			if !a.browseShell.dockOpen {
				t.Fatal("leave grace not respected")
			}
			tt.Advance(2 * time.Millisecond)
			tt.Frame()
			if a.browseShell.dockOpen {
				t.Fatal("moving away did not collapse")
			}
			dockSettle(tt)
			r = assertDockAnchor(t, a, w, h, tc.bottom)
			closeW, closeH := foliaPlaybackDockSize(w, a.browseShell.dockCompact, false)
			if abs32(r.W-closeW) > 1 || abs32(r.H-closeH) > 1 {
				t.Fatalf("collapsed geometry wrong %+v", r)
			}
			// Fast pass and early return cancel opposite timers; no flicker.
			tt.Move(x, h-3)
			tt.Advance(tc.enter / 2)
			tt.Move(w-4, h/2)
			tt.Advance(tc.enter + tc.leave)
			tt.Frame()
			if a.browseShell.dockOpen {
				t.Fatal("quick pass expanded after leaving")
			}
			tt.Move(x, h-3)
			tt.Advance(tc.enter + time.Millisecond)
			tt.Frame()
			tt.Move(w-4, h/2)
			tt.Advance(tc.leave / 2)
			tt.Move(x, h-3)
			tt.Advance(tc.leave + time.Millisecond)
			tt.Frame()
			if !a.browseShell.dockOpen {
				t.Fatal("quick reentry closed after returning")
			}
			if a.pl.Playing() {
				t.Fatal("hover started playback")
			}
		})
	}
}

func TestWallDockHoverHoldsSeekAndPopovers(t *testing.T) {
	a, tt := dockFixture(t, 1166, 772, true)
	tt.Move(583, 768)
	tt.Advance(dockHoverExpand + time.Millisecond)
	dockSettle(tt)
	if !a.browseShell.dockOpen {
		t.Fatal("didn't expand")
	}
	// Queue open anchors to the actual expanded button, and remains visible
	// while the cursor is above the capsule in its own popup.
	if err := tt.Click("播放列表"); err != nil {
		t.Fatal(err)
	}
	dockSettle(tt)
	b, ok := tt.Find("关闭")
	if !ok {
		t.Fatal("queue did not render")
	}
	tt.Move(b.X+b.W/2, b.Y+b.H/2)
	tt.Advance(time.Second)
	tt.Frame()
	if !a.more.queue.open || !a.browseShell.dockOpen {
		t.Fatal("moving into queue collapsed capsule")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Move(1120, 350)
	tt.Advance(time.Second)
	tt.Frame()
	if a.more.queue.open || a.browseShell.dockOpen {
		t.Fatal("closed queue left capsule expanded")
	}
	tt.Move(583, 768)
	tt.Advance(dockHoverExpand + time.Millisecond)
	dockSettle(tt)
	// Actual seek slider: metadata-only cue has no online stream/player output.
	r, ok := tt.Find("播放进度")
	if !ok {
		t.Fatal("missing seek control")
	}
	tt.Press(r.X+r.W/2, r.Y+r.H/2)
	tt.Move(r.X+r.W/2, 400)
	tt.Advance(time.Second)
	tt.Frame()
	if !a.browseShell.scrub.held || !a.browseShell.dockOpen {
		t.Fatal("held seek lost its expanded anchor")
	}
	tt.Release(r.X+r.W/2, 400)
	tt.Advance(2 * time.Millisecond)
	tt.Frame()
	tt.Advance(dockHoverCollapse + time.Millisecond)
	tt.Frame()
	if a.browseShell.scrub.held || a.browseShell.dockOpen {
		t.Fatalf("seek release did not allow collapse: held=%v active=%v hover=%+v", a.browseShell.scrub.held, a.browseShell.scrub.active, a.browseShell.dockHover)
	}
	if a.pl.Playing() {
		t.Fatal("hover or queued seek started audio")
	}
	tt.Move(583, 768)
	tt.Advance(dockHoverExpand + time.Millisecond)
	dockSettle(tt)
	// The wide reference has no old extra speaker/arrow. Wheel changes
	// the real player volume and the same accessible control sheet is
	// reachable through the capsule's own context menu.
	r = assertDockAnchor(t, a, 1166, 772, 32)
	a.volume = .4
	tt.Scroll(r.X+r.W/2, r.Y+2, 0, -400)
	dockSettle(tt)
	if a.volume <= .4 {
		t.Fatalf("capsule wheel did not raise real volume: %.3f", a.volume)
	}
	tt.RightClickAt(r.X+r.W/2, r.Y+2)
	dockSettle(tt)
	if err := tt.Click("音量与播放控制"); err != nil {
		t.Fatal(err)
	}
	immersiveSettle(tt)
	if !a.nowPlaying || !a.more.npImmersive.panelOpen || a.more.npImmersive.tab != npImmersiveControls {
		t.Fatal("capsule volume context did not open real playback controls")
	}
	tt.Key(0, ui.KeyEscape)
	immersiveSettle(tt)
	if a.more.npImmersive.panelOpen || !a.nowPlaying {
		t.Fatal("controls Escape left playback")
	}
	tt.Key(0, ui.KeyEscape)
	immersiveSettle(tt)
	if a.nowPlaying || a.pl.Playing() || a.pl.Current() == nil || a.pl.Current().ID != 975 {
		t.Fatal("return lost actual paused song")
	}
}

// The two hosts share the concrete layout, not just a palette or a
// screenshot. A click on the browse lyrics slot hands off to the
// existing playback timeline, preserving route and current queue.
func TestSharedFoliaCapsuleGeometryAndTimeline(t *testing.T) {
	for _, tc := range []struct {
		w, h   int
		bottom float32
	}{{1267, 776, 32}, {880, 580, 16}} {
		t.Run(fmt.Sprint(tc.w), func(t *testing.T) {
			a, tt := dockFixture(t, tc.w, tc.h, true)
			w, h := float32(tc.w), float32(tc.h)
			route := a.route
			id := a.pl.Current().ID
			closed := assertDockAnchor(t, a, w, h, tc.bottom)
			wantW, wantH := foliaPlaybackDockSize(w, a.browseShell.dockCompact, false)
			if abs32(closed.W-wantW) > 1 || abs32(closed.H-wantH) > 1 {
				t.Fatalf("wrong Folia closed capsule: %+v", closed)
			}
			if tc.w >= 944 {
				if _, ok := tt.Find("播放"); ok {
					t.Fatal("closed desktop capsule has old play control")
				}
			}
			saveTransportMorph(t, tt, fmt.Sprintf("folia26-%d-closed.png", tc.w))
			tt.Move(w/2, h-3)
			tt.Advance(time.Second)
			dockSettle(tt)
			r := assertDockAnchor(t, a, w, h, tc.bottom)
			play, ok := tt.Find("播放")
			if !ok {
				t.Fatal("expanded lacks circular play")
			}
			if tc.w >= 944 {
				if play.W != 48 || play.H != 48 {
					t.Fatalf("old tiny play button: %+v", play)
				}
			}
			if _, ok := tt.Find("打开正在播放"); !ok {
				t.Fatal("playback entry lost")
			}
			saveTransportMorph(t, tt, fmt.Sprintf("folia26-%d-expanded.png", tc.w))
			if tc.w >= 944 {
				if err := tt.Click("歌词时间轴"); err != nil {
					t.Fatal(err)
				}
			} else {
				// A compact capsule names/opens the same native stage.
				if err := tt.Click("打开正在播放"); err != nil {
					t.Fatal(err)
				}
			}
			immersiveSettle(tt)
			if !a.nowPlaying || !a.npImmersiveActive() {
				t.Fatal("shared playback did not open")
			}
			if tc.w >= 944 && (!a.more.npImmersive.panelOpen || a.more.npImmersive.tab != npImmersiveLyrics) {
				t.Fatal("lyrics slot did not open real timeline")
			}
			n := a.more.npImmersive.dockBox
			if abs32(n.W-r.W) > 1 || abs32(n.H-r.H) > 1 || abs32(n.X-r.X) > 1 || abs32(n.Y-r.Y) > 1 {
				t.Fatalf("poster/stage physical geometry differs: %+v vs %+v", r, n)
			}
			saveTransportMorph(t, tt, fmt.Sprintf("folia26-%d-stage.png", tc.w))
			if a.more.npImmersive.panelOpen {
				tt.Key(0, ui.KeyEscape)
				immersiveSettle(tt)
			}
			tt.Move(18, 17)
			immersiveSettle(tt)
			if err := tt.Click("返回"); err != nil {
				t.Fatalf("actual stage back: %v", err)
			}
			immersiveSettle(tt)
			if a.nowPlaying || a.route != route || a.pl.Playing() || a.pl.Current().ID != id {
				t.Fatalf("navigation changed route or paused track: stage=%v route=%+v want=%+v playing=%v id=%v want=%v", a.nowPlaying, a.route, route, a.pl.Playing(), a.pl.Current().ID, id)
			}
			assertDockAnchor(t, a, w, h, tc.bottom)
		})
	}
}
