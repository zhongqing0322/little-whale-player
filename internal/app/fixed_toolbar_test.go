package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// Scrolling a playlist changes its rows, never paints rows into the fixed toolbar.
func TestFixedToolbarClipsScrollingSongs(t *testing.T) {
	for _, width := range []int{880, 1180} {
		for _, dark := range []bool{false, true} {
			for _, glass := range []bool{false, true} {
				a := newTestApp()
				a.settings = defaultSettings()
				a.settings.MainGlass = glass
				a.settings.Smoke, a.settings.BarSpin = false, false
				a.route = route{page: pagePlaylist, id: 7}
				a.playlists[7] = &netease.Playlist{ID: 7, Name: "滚动测试歌单", Tracks: entranceTracks(120, false)}
				tt := ui.NewTester(a.view, width, 780)
				tt.SetDark(dark)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				for range 5 {
					tt.Frame()
				}
				a.trackList.ScrollTo(20, ui.Start)
				for range 5 {
					tt.Frame()
				}
				before := tt.Image()
				a.trackList.ScrollTo(31, ui.Start)
				for range 5 {
					tt.Frame()
				}
				after := tt.Image()
				for y := 0; y < int(buttonsHeight)-1; y++ {
					for x := int(a.sideWidth(float32(width))) + 2; x < width-2; x++ {
						if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
							t.Fatalf("song content entered toolbar at %d,%d (width %d, dark %v, glass %v)", x, y, width, dark, glass)
						}
					}
				}
				// Wheel input over the toolbar cannot scroll the list behind it.
				first, _ := a.trackList.Visible()
				tt.Scroll(float32(width)-200, 20, 0, 400)
				for range 3 {
					tt.Frame()
				}
				got, _ := a.trackList.Visible()
				if first != got {
					t.Fatalf("toolbar scrolled the list: %d -> %d", first, got)
				}
				if dir := os.Getenv("NM_FRAMES"); dir != "" {
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("toolbar-%d-dark-%v-glass-%v.png", width, dark, glass)))
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, after)
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
}
