package app

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

func landingFixture(t *testing.T, wall bool, w, h int) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Accent = "#a7c34f"
	a.settings.Appearance = "light"
	a.settings.BrowseWall = wall
	a.route = browseLanding(browseLocal)
	a.wh.loaded, a.lib.loaded, a.bili.loaded, a.qql.loaded = true, true, true, true
	a.wh.lib = &whale.Library{ByID: map[string]whale.Song{}}
	// Original synthetic color swatch only. No actual music or account.
	im := image.NewRGBA(image.Rect(0, 0, 160, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 160; x++ {
			im.SetRGBA(x, y, color.RGBA{R: uint8(180 + x/3), G: uint8(173 + y/2), B: uint8(130 + x/8), A: 255})
		}
	}
	bmp := ui.NewBitmap(im)
	art := &artwork{bmp: bmp, backdrop: bmp, tint: ui.RGB(178, 185, 110), light: .74, size: 1, used: time.Now()}
	tr := netease.Track{ID: 238885, Name: "合成色卡", Duration: 210000}
	tr.Album.PicURL = filepath.Join(t.TempDir(), "synthetic-cover.png")
	for _, px := range []int{64, 96, 120, 240, 400, 600} {
		a.art.add(netease.Sized(tr.Album.PicURL, px), art)
	}
	a.art.add(netease.Sized(tr.Album.PicURL, 600)+"#backdrop", art)
	a.pl.Cue([]netease.Track{tr})
	tt := ui.NewTester(a.view, w, h)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Move(float32(w-26), float32(h/2))
	landingSettle(a, tt)
	return a, tt
}

func landingSettle(a *app, tt *ui.Tester) {
	tt.Frame()
	a.browseShell.coverGlass.at = time.Now().Add(-2 * backdropFade)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
}

func TestSharedLibraryLandingCards(t *testing.T) {
	oldQQ, oldData, oldProfile := qqName, candidateData, candidateProfile
	qqName = ""
	candidateData = t.TempDir()
	candidateProfile = t.TempDir()
	t.Cleanup(func() { qqName, candidateData, candidateProfile = oldQQ, oldData, oldProfile })
	dir := os.Getenv("WHALE_LANDING_FRAMES")
	cases := []struct {
		source, label, file, action string
		route                       route
	}{
		{"本地曲库", "曲库里还没有歌曲", "local", "导入歌曲", browseLanding(browseLocal)},
		{"QQ 音乐", "登录 QQ 音乐后查看歌单", "qq", "账号登录", browseLanding(browseQQ)},
		{"网易云音乐", "登录网易云音乐后查看收藏", "netease", "账号登录", browseLanding(browseNetease)},
		{"哔哩哔哩", "登录 bilibili 后查看收藏夹", "bili", "账号登录", browseLanding(browseBilibili)},
	}
	for _, wall := range []bool{false, true} {
		for _, w := range []int{1440, 880} {
			h := 900
			if w < 1000 {
				h = 680
			}
			t.Run(fmt.Sprintf("wall=%v/%d", wall, w), func(t *testing.T) {
				a, tt := landingFixture(t, wall, w, h)
				for i, tc := range cases {
					if i > 0 {
						if err := tt.Click("曲库来源：" + tc.source); err != nil {
							t.Fatal(err)
						}
						landingSettle(a, tt)
					}
					if a.route != tc.route || a.settings.BrowseWall != wall {
						t.Fatalf("wrong source route: got %+v want %+v", a.route, tc.route)
					}
					if wall && i == 0 {
						if _, ok := tt.Find("还没有导入本地音乐"); !ok {
							t.Fatal("poster local empty guidance missing")
						}
						if _, ok := tt.Find("曲库空态"); ok {
							t.Fatal("old central import card still covers the blank poster wall")
						}
						if _, ok := tt.Find("搜索歌曲"); !ok {
							t.Fatal("poster global search missing")
						}
						if a.pl.Playing() {
							t.Fatal("empty navigation started audio")
						}
						if dir != "" && w == 1440 {
							f, err := os.Create(filepath.Join(dir, "poster-local.png"))
							if err != nil {
								t.Fatal(err)
							}
							err = png.Encode(f, tt.Image())
							f.Close()
							if err != nil {
								t.Fatal(err)
							}
						}
						continue
					}
					card, ok := tt.Find("曲库空态")
					if !ok {
						t.Fatalf("%s missing shared landing card", tc.source)
					}
					action, ok := tt.Find(tc.action)
					if !ok {
						t.Fatalf("%s absent actual card action", tc.action)
					}
					if card.W > 421 || card.W < 100 || card.H < 90 || card.X < a.browseShell.seamX+a.browseShell.seamW-1 {
						t.Fatalf("card must fit content right of physical seam: card=%+v seam=%g+%g", card, a.browseShell.seamX, a.browseShell.seamW)
					}
					if action.X < card.X || action.X+action.W > card.X+card.W+1 || action.Y < card.Y || action.Y+action.H > card.Y+card.H+1 {
						t.Fatalf("action outside card: %+v card=%+v", action, card)
					}
					if _, ok := tt.Find(tc.label); !ok {
						t.Fatalf("notice %q missing", tc.label)
					}
					if wall {
						if _, ok := tt.Find("搜索歌曲"); !ok {
							t.Fatal("poster global search missing")
						}
					} else {
						if _, ok := tt.Find("搜索"); !ok {
							t.Fatal("classic top search missing")
						}
						if _, ok := tt.Find("搜索 QQ 音乐歌曲"); ok {
							t.Fatal("duplicate QQ search on empty landing")
						}
					}
					if dir != "" && w == 1440 {
						mode := "classic"
						if wall {
							mode = "poster"
						}
						f, err := os.Create(filepath.Join(dir, mode+"-"+tc.file+".png"))
						if err != nil {
							t.Fatal(err)
						}
						if err = png.Encode(f, tt.Image()); err != nil {
							f.Close()
							t.Fatal(err)
						}
						f.Close()
					}
					if i > 0 {
						if err := tt.Click("账号登录"); err != nil {
							t.Fatal(err)
						}
						// Click must open the original music-account settings;
						// no QR is requested and no actual account authenticated.
						if !a.settingsView.open || a.settingsView.tab != settingsAccount {
							t.Fatal("login action failed to open account settings")
						}
						a.settingsView.open = false
						landingSettle(a, tt)
					}
					if a.pl.Playing() {
						t.Fatal("empty navigation must never play audio")
					}
				}
			})
		}
	}
}

func TestLibraryLandingLocalPickerActions(t *testing.T) {
	oldImport, oldFolder := chooseWhaleSongFiles, chooseFolder
	t.Cleanup(func() { chooseWhaleSongFiles, chooseFolder = oldImport, oldFolder })
	imported, folder := make(chan bool, 1), make(chan string, 1)
	chooseWhaleSongFiles = func(*mygo.Window) ([]string, error) { imported <- true; return nil, nil }
	chooseFolder = func(_ *mygo.Window, title, _ string) (string, error) { folder <- title; return "", nil }
	for _, wall := range []bool{false, true} {
		a, tt := landingFixture(t, wall, 1160, 760)
		if wall {
			if _, ok := tt.Find("还没有导入本地音乐"); !ok {
				t.Fatal("missing source-aligned local wall")
			}
			// In the blank wall there are no invented clickable tiles. Import
			// remains the actual native book action; folder picker remains
			// available either directly among page tools or via local folders.
			if err := tt.Click("导入歌曲"); err != nil {
				t.Fatal(err)
			}
			select {
			case <-imported:
			case <-time.After(time.Second):
				t.Fatal("real import picker not called")
			}
			if _, ok := tt.Find("导入文件夹"); ok {
				if err := tt.Click("导入文件夹"); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := tt.Click("本地文件夹"); err != nil {
					t.Fatal(err)
				}
				landingSettle(a, tt)
				if err := tt.Click("添加文件夹"); err != nil {
					t.Fatal(err)
				}
			}
			tt.Frame()
			select {
			case title := <-folder:
				if title != "添加本地音乐文件夹" {
					t.Fatal(title)
				}
			case <-time.After(time.Second):
				t.Fatal("actual folder picker not called")
			}
			if a.pl.Playing() || len(a.settings.LocalFolders) != 0 || len(a.wh.lib.Songs) != 0 {
				t.Fatal("cancelled pickers changed library/audio")
			}
			continue
		}
		// Identify the row inside the actual central card, not the separate
		// sidebar's import shortcut which intentionally remains available.
		card, ok := tt.Find("曲库空态")
		if !ok {
			t.Fatal("missing local empty card")
		}
		// The card's primary button has its own key but shares title with
		// sidebar import. Locate it using bounds of the other button.
		add, ok := tt.Find("添加文件夹")
		if !ok || add.X < card.X || add.X+add.W > card.X+card.W {
			t.Fatal("no card-specific folder action")
		}
		// Capture actual click with native coordinates, matching the card row.
		tt.ClickAt(add.X+add.W/2, add.Y+add.H/2)
		tt.Frame()
		select {
		case title := <-folder:
			if title != "添加本地音乐文件夹" {
				t.Fatal(title)
			}
		case <-time.After(time.Second):
			t.Fatal("folder picker not called")
		}
		impX := (card.X+card.W/2+add.X)/2 - 14
		tt.ClickAt(impX, add.Y+add.H/2)
		tt.Frame()
		select {
		case <-imported:
		case <-time.After(time.Second):
			t.Fatal("real import picker not called")
		}
		if a.pl.Playing() || len(a.settings.LocalFolders) != 0 || len(a.wh.lib.Songs) != 0 {
			t.Fatal("cancelled pickers changed library or audio")
		}
		if err := tt.Click("本地文件夹"); err != nil {
			t.Fatal(err)
		}
		landingSettle(a, tt)
		if _, ok := tt.Find("曲库空态"); !ok {
			t.Fatal("folder page not using shared card")
		}
		if _, ok := tt.Find("还没有添加本地音乐文件夹"); !ok {
			t.Fatal("folder empty has incorrect explanation")
		}
	}
}

func TestLibraryLandingKeepsRealCollectionsAndSearch(t *testing.T) {
	oldQQ := qqName
	qqName = "fixture"
	t.Cleanup(func() { qqName = oldQQ })
	a, tt := landingFixture(t, false, 1160, 760)
	a.wh.lib.Catalog.Playlists = []whale.Playlist{{ID: "p", Name: "我的空歌单"}}
	landingSettle(a, tt)
	if _, ok := tt.Find("曲库空态"); !ok {
		t.Fatal("traditional All Songs is genuinely empty; import guidance is missing")
	}
	if err := tt.Click("我的空歌单"); err != nil {
		t.Fatal("existing empty user playlist must stay accessible through the original sidebar: ", err)
	}
	landingSettle(a, tt)
	if a.route != (route{page: pageWhalePlaylist, text: "p"}) {
		t.Fatal("sidebar playlist did not open its real detail")
	}
	if err := tt.Click("曲库来源：本地曲库"); err != nil {
		t.Fatal(err)
	}
	landingSettle(a, tt)
	a.qql.made = []qqmusic.Playlist{{ID: 10, Name: "合成QQ歌单", TrackCount: 0}}
	// The account has an actual empty playlist, not an empty collection
	// directory. Seed the provider's normal complete cache for offline QA.
	a.qql.playlistCache = map[int64]qqPlaylistSnapshot{10: {
		list: &a.qql.made[0], complete: true, savedAt: time.Now(), usedAt: time.Now(),
	}}

	a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 1}
	a.bili.folders = []bilibili.Folder{{ID: 11, Name: "合成B站收藏夹", Count: 0}}
	a.profile = &netease.Profile{UserID: 1, Nickname: "合成用户"}
	a.mine = []netease.Playlist{{ID: 12, Name: "合成网易歌单"}}
	a.playlists[12] = &a.mine[0]
	a.playlistAt = map[int64]time.Time{12: time.Now()}

	for _, wall := range []bool{false, true} {
		a.settings.BrowseWall = wall
		for _, source := range []browseSource{browseQQ, browseBilibili, browseNetease, browseLocal} {
			a.route = browseLanding(source)
			landingSettle(a, tt)
			_, empty := tt.Find("曲库空态")
			if !wall && source == browseLocal {
				if !empty {
					t.Fatal("All Songs is genuinely empty")
				}
				if _, ok := tt.Find("我的空歌单"); !ok {
					t.Fatal("user playlist lost from classic navigation")
				}
			} else if empty {
				t.Fatalf("real playlist hidden: %v mode=%v", source, wall)
			}
			d := a.libraryWallData(a.libraryWallPage())
			if !wall && (source == browseQQ || source == browseNetease) {
				want := route{page: pagePlaylist, id: 12}
				title := "合成网易歌单"
				if source == browseQQ {
					want, title = route{page: pageQQPlaylist, id: 10}, "合成QQ歌单"
				}
				if a.route != want || d.collections || !tt.HasText(title) {
					t.Fatalf("real empty playlist lost: route=%+v want=%+v", a.route, want)
				}
			} else if d.len() == 0 {
				t.Fatal("actual collections lost")
			}
		}
	}
	a.route = route{page: pageQQ, query: "fiction", kind: netease.SearchSongs}
	if _, ok := a.libraryLandingFromData(libraryWallData{}, a.libraryWallPage()); ok {
		t.Fatal("search results are not a library landing")
	}
	a.route = browseLanding(browseQQ)
	for _, d := range []libraryWallData{{loading: true}, {err: "synthetic error"}, {tracks: []netease.Track{{ID: 2}}}} {
		if _, ok := a.libraryLandingFromData(d, a.libraryWallPage()); ok {
			t.Fatal("loading/error/real content must not be covered")
		}
	}
}
