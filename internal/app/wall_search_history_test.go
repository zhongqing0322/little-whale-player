package app

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

func TestWallSearchHistoryPopupPaintAndClick(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		mode := "full"
		if reduced {
			mode = "reduced"
		}
		t.Run(mode, func(t *testing.T) {
			a := newTestApp()
			a.settings = loadStartupSettingsFrom(filepath.Join(t.TempDir(), "settings.json"))
			a.settings.BrowseWall = true
			a.settings.ModeOnboardPending = false
			a.settings.SearchHistory = []string{"Synthetic QA: starlight", "Synthetic QA: shoreline"}
			a.settings.SearchSource = "netease"
			a.route = browseLanding(browseLocal)
			original := a.route
			a.bili.loaded, a.qql.loaded, a.wh.loaded, a.lib.loaded, a.dl.loaded = true, true, true, true, true
			r := route{page: pageSearch, query: a.settings.SearchHistory[0], kind: netease.SearchSongs}
			a.searches[r] = &searchData{res: netease.SearchResult{Songs: []netease.Track{{ID: 712, Name: "Synthetic cached result"}}, Total: 1}, page: paged{loaded: true}}
			tt := ui.NewTester(a.view, 1166, 772)
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
			settle(tt)
			before := tt.Image()
			if err := tt.Click("搜索歌曲"); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 10; i++ {
				tt.Advance(120 * time.Millisecond)
				tt.Frame()
			}
			if !a.browseShell.searchOpen || a.route != original {
				t.Fatal("search pane changed current wall")
			}
			b, ok := tt.Find("搜索历史：" + a.settings.SearchHistory[0])
			if !ok {
				t.Fatal("No history list")
			}
			after := tt.Image()
			if dir := os.Getenv("WHALE_HISTORY_SHOT"); dir != "" {
				f, err := os.Create(filepath.Join(dir, mode+".png"))
				if err != nil {
					t.Fatal(err)
				}
				png.Encode(f, after)
				f.Close()
			}
			scale := float32(after.Bounds().Dx()) / 1166
			rect := image.Rect(int((b.X+5)*scale), int((b.Y+5)*scale), int((b.X+b.W-5)*scale), int((b.Y+b.H-5)*scale)).Intersect(after.Bounds())
			different := 0
			for y := rect.Min.Y; y < rect.Max.Y; y++ {
				for x := rect.Min.X; x < rect.Max.X; x++ {
					if before.At(x, y) != after.At(x, y) {
						different++
					}
				}
			}
			t.Logf("motion=%v painted history chip differences=%d area=%d rect=%v", a.motion, different, rect.Dx()*rect.Dy(), b)
			if different < rect.Dx()*rect.Dy()/6 {
				t.Fatal("history accessibility exists but history panel was not painted")
			}
			if err := tt.Click("删除搜索历史：Synthetic QA: shoreline"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if len(a.settings.SearchHistory) != 1 || a.route != original || !a.browseShell.searchOpen {
				t.Fatal("deleting one history must not submit or close")
			}
			if err := tt.Click("搜索历史：Synthetic QA: starlight"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.route != r || a.pl.Playing() || !a.coverBrowseActive() || a.browseShell.searchOpen {
				t.Fatal("history click failed")
			}
			tt.Key(0, ui.KeyBack)
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyF)
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			if err := tt.Click("清空搜索历史"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if len(a.settings.SearchHistory) != 0 || a.route != original || !a.browseShell.searchOpen {
				t.Fatal("clear history altered route or closed search")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.browseShell.searchOpen || a.route != original || a.pl.Playing() {
				t.Fatal("Escape failed to restore original wall")
			}
		})
	}
}
