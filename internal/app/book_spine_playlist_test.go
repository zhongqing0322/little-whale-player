package app

import (
	"github.com/egoist/mygo/ui"
	"image"
	"image/color"
	"image/draw"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
	"testing"
	"time"
)

// These marks are locally generated solid-color fixture bitmaps, not
// network content. Pixel checks ensure a real cover is drawn in the same
// old Whale row that also handles collapse, selection and context menus.
func TestSharedBookOriginalPlaylistRows(t *testing.T) {
	oldQQ := qqName
	defer func() { qqName = oldQQ }()
	qqName = "Offline QQ fixture"
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Motion = "off"
	a.wh.loaded, a.bili.loaded, a.qql.loaded = true, true, true
	a.bili.profile.LoggedIn = true
	a.bili.folders = []bilibili.Folder{{ID: 101, Name: "Fixture Bili", Cover: "book-bili-cover"}, {ID: 102, Name: "Fixture empty Bili"}}
	a.wh.lib = &whale.Library{Catalog: whale.Catalog{
		Playlists: []whale.Playlist{{ID: "local-book", Name: "Fixture local"}},
		Covers:    map[string]string{"local:local-book": "book-local-cover", "qqmusic:201": "book-qq-custom"},
	}}
	a.qql.made = []qqmusic.Playlist{{ID: 201, Name: "Fixture QQ", CoverURL: "book-qq-original"}}
	a.qql.saved = []qqmusic.Playlist{{ID: 202, Name: "Fixture QQ saved", PicURL: "book-qq-saved"}}
	a.profile = &netease.Profile{UserID: 123, Nickname: "Offline"}
	a.mine = []netease.Playlist{{ID: 301, Name: "Fixture NetEase", CoverURL: "book-net-cover"}}
	a.saved = []netease.Playlist{{ID: 302, Name: "Fixture NetEase saved", PicURL: "book-net-saved"}}
	colors := map[string]color.RGBA{
		"book-bili-cover":  {R: 242, G: 27, B: 120, A: 255},
		"book-local-cover": {R: 30, G: 210, B: 92, A: 255},
		"book-qq-original": {R: 141, G: 70, B: 230, A: 255},
		"book-qq-custom":   {R: 232, G: 95, B: 12, A: 255},
		"book-qq-saved":    {R: 11, G: 129, B: 235, A: 255},
		"book-net-cover":   {R: 130, G: 17, B: 215, A: 255},
		"book-net-saved":   {R: 237, G: 73, B: 25, A: 255},
	}
	for url, col := range colors {
		im := image.NewRGBA(image.Rect(0, 0, 40, 40))
		draw.Draw(im, im.Bounds(), &image.Uniform{C: col}, image.Point{}, draw.Src)
		a.art.art[netease.Sized(url, 96)] = &artwork{bmp: ui.NewBitmap(im), tint: ui.RGB(col.R, col.G, col.B)}
	}
	cases := []struct {
		src             browseSource
		group, row, url string
	}{
		{browseLocal, "本地歌单", "Fixture local", "book-local-cover"},
		{browseBilibili, "bilibili · 收藏夹", "Fixture Bili", "book-bili-cover"},
		{browseQQ, "QQ 音乐 · 我的歌单", "Fixture QQ", "book-qq-custom"},
		{browseQQ, "QQ 音乐 · 收藏歌单", "Fixture QQ saved", "book-qq-saved"},
		{browseNetease, "网易云 · 我的歌单", "Fixture NetEase", "book-net-cover"},
		{browseNetease, "网易云 · 收藏歌单", "Fixture NetEase saved", "book-net-saved"},
	}
	for _, tc := range cases {
		a.settings.BrowseWall = false
		a.route = browseLanding(tc.src)
		a.navScroll = ui.ScrollState{}
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			ui.Scroll(c.Key("shared-secondary")).TrackScroll(&a.navScroll).Fill().Padding(8).Gap(4).Children(func() { a.browseNavRoutes(c, tc.src) })
		}, 340, 720)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r, ok := tt.Find(tc.row)
		if !ok {
			t.Fatalf("missing original row %s", tc.row)
		}
		if abs32(r.H-a.side().row) > 1 {
			t.Fatalf("old row dimensions changed: got %v want %v", r.H, a.side().row)
		}
		sample := func() color.RGBA {
			// navRowContent has an 8-DIP left inset, then the centered cover.
			return color.RGBAModel.Convert(tt.Image().At(int(r.X+8+a.side().cover/2), int(r.Y+r.H/2))).(color.RGBA)
		}
		check := func() {
			t.Helper()
			if got, want := sample(), colors[tc.url]; got != want {
				t.Fatalf("%s missing real cover pixels: got %#v want %#v", tc.row, got, want)
			}
		}
		check()
		if tc.src == browseBilibili {
			blank, ok := tt.Find("Fixture empty Bili")
			if !ok || abs32(blank.H-r.H) > 1 {
				t.Fatal("empty artwork must retain row height")
			}
		}
		if err := tt.Click(tc.group); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if _, ok := tt.Find(tc.row); ok {
			t.Fatalf("old disclosure didn't collapse %s", tc.group)
		}
		if err := tt.Click(tc.group); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r, ok = tt.Find(tc.row)
		if !ok {
			t.Fatal("group did not restore original row")
		}
		check()
		a.settings.BrowseWall = true
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r, ok = tt.Find(tc.row)
		if !ok {
			t.Fatal("poster group lost original row")
		}
		check()
	}
	if a.pl.Playing() {
		t.Fatal("rendering or folding playlist rows started playback")
	}
}
