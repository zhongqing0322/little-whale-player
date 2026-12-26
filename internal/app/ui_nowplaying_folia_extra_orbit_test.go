package app

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
)

func TestFoliaOrbitNativeGeometry(t *testing.T) {
	parts := orbitGraphemes("A\u0301👩\u200d💻中")
	if len(parts) != 3 {
		t.Fatalf("grapheme clusters split: %q", parts)
	}
	front := orbitProject(0, 250, -math.Pi/4, .65, 1, 1)
	rear := orbitProject(math.Pi, 250, -math.Pi/4, 0, 1, 1)
	if front.depth < .95 || rear.depth > .05 || front.scale < rear.scale*3 || front.opacity < rear.opacity*3 {
		t.Fatalf("orbit lacks near/far geometry: front=%+v rear=%+v", front, rear)
	}
	l := orbitGlyphLine{glyphs: []orbitGlyph{{advance: 10, start: 0, end: time.Second}, {advance: 15, start: time.Second, end: 2 * time.Second}}, total: 25}
	if orbitGlyphFocus(&l, 1500*time.Millisecond) <= orbitGlyphFocus(&l, 500*time.Millisecond) {
		t.Fatal("active focus did not advance with word time")
	}
	for _, size := range []ui.Rect{{W: 1300, H: 760}, {W: 580, H: 370}, {W: 460, H: 820}} {
		g := foliaClockGeometry(size, .42, false)
		m := foliaClockGeometry(size, .42, true)
		for _, angle := range []float32{-.8, 0, .8} {
			x, y := g.point(angle)
			mx, my := m.point(angle)
			if abs32(x+mx-size.W) > .01 || abs32(y-my) > .01 || g.textW < 36 {
				t.Fatalf("mirror geometry differs: %+v %+v", g, m)
			}
		}
	}
}

func TestFoliaOrbitStylesNativeEntry(t *testing.T) {
	// The standard fixture is original geometric artwork + silent, cue-only
	// synthetic lyric material. No decoder, network or account access.
	for _, mode := range []string{"claddagh", "pendolo"} {
		for _, reduced := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reduced=%v", mode, reduced), func(t *testing.T) {
				lines := immersiveTestLines()
				a, _ := immersiveTestApp(t, false, lines, true)
				a.settings.Visualizer.Style = mode
				a.settings.Visualizer.Appearance = "dark"
				a.settings.Visualizer.Background = "common"
				a.settings.Visualizer.ShowLyrics = true
				a.settings.Visualizer.OrbitAxis = true
				a.pl.Seek(9 * time.Second)
				tt := immersiveStart(t, a, 1400, 900, true, reduced)
				immersiveShot(t, tt, fmt.Sprintf("orbit-%s-reduced%v", mode, reduced))
				if mode == "pendolo" {
					r := immersiveMustFind(t, tt, lines[2].Text)
					if r.X >= 750 || r.Y > 650 || r.W < 80 {
						t.Fatalf("clock focal row not on rail: %+v", r)
					}
					if err := tt.Click(lines[3].Text); err != nil {
						t.Fatal(err)
					}
					immersiveSettle(tt)
					if a.pl.Position() != lines[3].At {
						t.Fatalf("arc click did not seek: got %s, want %s", a.pl.Position(), lines[3].At)
					}
					a.settings.Visualizer.Mirror = true
					a.settings.Visualizer.ClockworkCover = true
					immersiveSettle(tt)
					mirror := immersiveMustFind(t, tt, lines[3].Text)
					if mirror.X+mirror.W < 650 || mirror.X+mirror.W > 1400 {
						t.Fatalf("mirror target outside viewport: %+v", mirror)
					}
					immersiveShot(t, tt, fmt.Sprintf("orbit-pendolo-mirror-reduced%v", reduced))
				} else {
					a.settings.Visualizer.OrbitTilt = 20
					a.settings.Visualizer.OrbitRadius = .8
					a.settings.Visualizer.OrbitFocus = 1.1
					a.settings.Visualizer.OrbitAxis = false
					a.pl.Seek(10300 * time.Millisecond)
					immersiveSettle(tt)
					immersiveShot(t, tt, fmt.Sprintf("orbit-claddagh-tuned-reduced%v", reduced))
				}
				// The shared player continues to own the same selected track.
				if a.pl.Playing() {
					t.Fatal("style or seek unexpectedly started playback")
				}
			})
		}
	}
}

func TestFoliaOrbitEmptyAndLongNative(t *testing.T) {
	for _, mode := range []string{"claddagh", "pendolo"} {
		t.Run(mode, func(t *testing.T) {
			var lines []lyrics.Line
			// A real empty lyric view remains useful in instrumental mode.
			a, _ := immersiveTestApp(t, true, lines, true)
			a.settings.Visualizer.Style = mode
			a.settings.Visualizer.Appearance = "dark"
			tt := immersiveStart(t, a, 840, 560, true, true)
			immersiveShot(t, tt, "orbit-"+mode+"-instrumental")
			if a.pl.Playing() {
				t.Fatal("instrumental view started audio")
			}
			lines = immersiveTestLines()
			lines[2].Text = "灯火穿过生活的街角，细碎纸张和长长的旅途相互重叠，原野上还有几朵迟来的云"
			lines[2].Words = nil
			lines[2].Translation = "An original synthetic test caption that deliberately wraps over multiple lines."
			lines[2].Roman = "Synthetic romanization"
			a.pl.SetLyrics(lines)
			a.settings.Visualizer.SubtitleMode = "both"
			a.settings.Visualizer.SubtitleScale = 1.6
			a.settings.LyricScale = 1.5
			a.pl.Seek(9 * time.Second)
			immersiveSettle(tt)
			immersiveShot(t, tt, "orbit-"+mode+"-long-narrow")
			if mode == "pendolo" {
				r := immersiveMustFind(t, tt, lines[2].Text)
				if r.X < 0 || r.Y < 0 || r.X+r.W > 840.5 || r.Y+r.H > 560.5 {
					t.Fatalf("long lyric overflowed: %+v", r)
				}
			}
		})
	}
}

func TestFoliaOrbitNativeScroll(t *testing.T) {
	lines := immersiveTestLines()
	a, _ := immersiveTestApp(t, false, lines, true)
	a.settings.Visualizer.Style = "pendolo"
	a.settings.Visualizer.Appearance = "dark"
	a.pl.Seek(9 * time.Second)
	tt := immersiveStart(t, a, 1400, 900, true, false)
	r := immersiveMustFind(t, tt, lines[2].Text)
	next := immersiveMustFind(t, tt, lines[3].Text)
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 60)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	n := immersiveMustFind(t, tt, lines[3].Text)
	if abs32(n.Y+n.H/2-(r.Y+r.H/2)) > 9 || abs32(next.Y-n.Y) < 15 {
		t.Fatalf("scroll not focusing a new rail line: prev=%+v next=%+v focused=%+v", r, next, n)
	}
	if a.pl.Position() != 9*time.Second || a.pl.Playing() {
		t.Fatal("preview scroll changed playback")
	}
	tt.Advance(3 * time.Second)
	immersiveSettle(tt)
	q := immersiveMustFind(t, tt, lines[2].Text)
	if abs32(q.Y+q.H/2-(r.Y+r.H/2)) > 9 {
		t.Fatalf("wheel did not return to playing line: %+v -> %+v", r, q)
	}
}
