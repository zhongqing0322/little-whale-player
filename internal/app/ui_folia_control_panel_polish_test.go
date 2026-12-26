package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Real native playback entry, not a hand-built mock. The four cases
// verify layout, volume, compact stepper and a fixed tab dock with both
// appearances and large/short windows using only silent synthetic data.
func TestFolia28ControlCenterDensityAndScrollbar(t *testing.T) {
	for _, size := range [][2]int{{1267, 790}, {880, 580}} {
		for _, dark := range []bool{false, true} {
			name := fmt.Sprintf("%dx%d-dark-%v", size[0], size[1], dark)
			t.Run(name, func(t *testing.T) {
				a, tracks := immersiveTestApp(t, true, immersiveTestLines(), true)
				a.settings.Visualizer = defaultFoliaPlaybackSettings()
				a.volume = .82
				var thickness float32
				tt := ui.NewTester(func(c *ui.Context) { a.view(c); thickness = c.Theme().ScrollbarWidth }, size[0], size[1])
				tt.SetDark(dark)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Move(float32(size[0])*.5, float32(size[1])-22)
				immersiveSettle(tt)
				if err := tt.Click("打开正在播放"); err != nil {
					t.Fatal(err)
				}
				tt.Move(float32(size[0])*.95, float32(size[1])*.93)
				immersiveSettle(tt)
				if err := tt.Click("展开播放面板"); err != nil {
					t.Fatal(err)
				}
				immersiveSettle(tt)
				st := &a.more.npImmersive
				if !st.panelOpen || thickness != 3 {
					t.Fatalf("panel scrollbar token %g, open=%v", thickness, st.panelOpen)
				}
				tran := immersiveMustFind(t, tt, "歌曲过渡")
				fx := immersiveMustFind(t, tt, "音效")
				// The bottom transport also has a mode button with the same
				// semantic label. Click the actual left control-center tile
				// by its measured sibling geometry instead of the capsule.
				mode := ui.Rect{X: tran.X - tran.W - 7, Y: tran.Y, W: tran.W, H: tran.H}
				if abs32(tran.Y-fx.Y) > 1 || abs32(tran.W-fx.W) > 2 || tran.H > 65 || mode.X < st.panelBox.X {
					t.Fatalf("tiles are not one compact aligned row: %v %v %v", mode, tran, fx)
				}
				previousMode := a.pl.Mode()
				tt.ClickAt(mode.X+mode.W/2, mode.Y+mode.H/2)
				immersiveSettle(tt)
				if a.pl.Mode() == previousMode {
					t.Fatal("actual control-center loop tile is not clickable")
				}
				tabs := immersiveMustFind(t, tt, "播放面板选项")
				if tabs.H > 36 || tabs.Y+tabs.H > st.panelBox.Y+st.panelBox.H+1 {
					t.Fatalf("fixed dock not contained in control center: %v panel %v", tabs, st.panelBox)
				}
				volume := immersiveMustFind(t, tt, "音量")
				tt.ClickAt(volume.X+volume.W*.36, volume.Y+volume.H/2)
				immersiveSettle(tt)
				if a.volume > .52 || a.volume < .20 {
					t.Fatalf("visible panel slider not bound: %v", a.volume)
				}
				a.volume = .82
				immersiveSettle(tt)
				scene := immersiveMustFind(t, tt, "场景：关")
				style := immersiveMustFind(t, tt, "歌词样式：莫奈")
				if style.Y-scene.Y > 52 || style.Y-scene.Y < 39 {
					t.Fatalf("mode rows not compact: %v %v", scene, style)
				}
				scrollBody := immersiveMustFind(t, tt, "控制中心滚动区")
				// The native scroll geometry places the thumb three DIPs
				// inside this box. Its full width must equal the panel, while
				// actual control tiles still retain their original inset.
				if abs32(scrollBody.X-st.panelBox.X) > 1 || abs32(scrollBody.X+scrollBody.W-st.panelBox.X-st.panelBox.W) > 1 ||
					mode.X-st.panelBox.X < 10 || st.panelBox.X+st.panelBox.W-(fx.X+fx.W) < 12 {
					t.Fatalf("scrollbar or content gutters not aligned: body=%v panel=%v tiles=%v %v", scrollBody, st.panelBox, mode, fx)
				}
				immersiveShot(t, tt, "panel28-"+name)
				// A short window intentionally clips the scroll body. Bring
				// the real style and background controls into its viewport
				// before measuring, rather than expecting clipped controls
				// to have an active hit rectangle outside it.
				x, y := st.panelBox.X+st.panelBox.W*.52, st.panelBox.Y+st.panelBox.H*.53
				if size[1] < 650 {
					// Drag on the actual 3-DIP edge thumb (native 9-DIP
					// track hit target), not a simulated second scrollbar.
					edgeX := scrollBody.X + scrollBody.W - 4.5
					edgeY := scrollBody.Y + 24
					tt.Press(edgeX, edgeY)
					tt.Move(edgeX, edgeY+65)
					tt.Advance(120 * time.Millisecond)
					tt.Release(edgeX, edgeY+65)
					immersiveSettle(tt)
					nextStyle := immersiveMustFind(t, tt, "歌词样式：莫奈")
					if nextStyle.Y >= style.Y-25 {
						t.Fatalf("outer edge native scroll drag not working: %v -> %v", style, nextStyle)
					}
					style = nextStyle
				}
				quick := immersiveMustFind(t, tt, "歌曲简介：自动")
				bg := immersiveMustFind(t, tt, "背景：莫奈")
				if quick.Y-(style.Y+style.H) > 7 || bg.Y-(quick.Y+quick.H) > 8 {
					t.Fatalf("mode picker and its quick chips separated: %v %v %v", style, quick, bg)
				}
				if size[1] < 650 {
					immersiveShot(t, tt, "panel28-middle-"+name)
				}
				// Scroll the actual body to theme/transparent without moving
				// the outer header or tabs. Short windows require more travel.
				for i := 0; i < 3; i++ {
					tt.Scroll(x, y, 0, 260)
					immersiveSettle(tt)
				}
				if bottom := immersiveMustFind(t, tt, "播放面板选项"); abs32(bottom.Y-tabs.Y) > 1 {
					t.Fatalf("scroll moved fixed tabs: %v -> %v", tabs, bottom)
				}
				toggle := immersiveMustFind(t, tt, "透明播放背景")
				t.Logf("before transparent: %v, tabs=%v", toggle, tabs)
				tt.ClickAt(toggle.X+toggle.W-20, toggle.Y+toggle.H/2)
				immersiveSettle(tt)
				if !a.settings.Visualizer.Transparent {
					t.Fatal("lower real control was unreachable")
				}
				immersiveShot(t, tt, "panel28-transparent-"+name)
				next := immersiveMustFind(t, tt, "透明播放背景")
				t.Logf("after transparent: %v, panel=%v", next, st.panelBox)
				tt.Move(next.X+next.W-20, next.Y+next.H/2)
				tt.Advance(350 * time.Millisecond)
				tt.ClickAt(next.X+next.W-20, next.Y+next.H/2)
				immersiveSettle(tt)
				if a.settings.Visualizer.Transparent {
					t.Fatal("toggle did not restore at the painted switch")
				}

				immersiveShot(t, tt, "panel28-lower-"+name)
				if err := tt.Click("歌词"); err != nil {
					t.Fatal(err)
				}
				immersiveSettle(tt)
				if st.tab != npImmersiveLyrics {
					t.Fatal("tab stopped switching")
				}
				tt.Key(0, ui.KeyEscape)
				immersiveSettle(tt)
				if st.panelOpen || thickness == 3 || a.pl.Playing() || a.pl.Current().ID != tracks[0].ID {
					t.Fatalf("panel chrome leaked after close: scroll width %g playing %v", thickness, a.pl.Playing())
				}
			})
		}
	}
}
