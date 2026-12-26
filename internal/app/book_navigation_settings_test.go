package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

func TestBookNavigationLegacyVisibleDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	// The old automatic hidden flags were mostly ignored by the shared
	// book. Existing working hidden flags, extra choices and order survive.
	if err := os.WriteFile(path, []byte(`{"browseWall":true,"sideHidden":["home","fm","charts","podcasts","cloud","downloads","local","recent","qq-saved","albums","whale-stats"],"sideOrder":["charts","home","mine","saved"],"sideFolded":["mine"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFrom(path)
	if !s.BrowseWall || s.BookNavVersion != bookNavVersion ||
		!slices.Equal(s.SideHidden, []string{"podcasts", "recent", "qq-saved", "albums"}) ||
		!slices.Equal(s.SideOrder, []string{"charts", "home", "mine", "saved"}) ||
		!s.sideFolded("mine") || !s.sideOn("whale-stats") {
		t.Fatalf("legacy migration lost visible/explicit state: hidden=%v order=%v folded=%v", s.SideHidden, s.SideOrder, s.SideFolded)
	}
	if !s.sideOn("home") || !s.sideOn("downloads") || s.sideOn("podcasts") {
		t.Fatal("legacy current-visible defaults changed")
	}
	a := newTestApp()
	a.settings = s
	a.setSideShown("downloads", false)
	if loadSettingsFrom(path).sideOn("downloads") {
		t.Fatal("new explicit hidden choice was remigrated")
	}
	for _, id := range slices.Clone(a.settings.SideHidden) {
		a.setSideShown(id, true)
	}
	if got := loadSettingsFrom(path); len(got.SideHidden) != 0 || !got.sideOn("podcasts") || !got.sideOn("recent") {
		t.Fatal("show all did not survive reload")
	}
	if !defaultSettings().sideOn("home") || defaultSettings().sideOn("recent") {
		t.Fatal("new-profile visible defaults differ from current shared book")
	}
}

func bookSettingsTap(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

func bookManagerDrag(t *testing.T, tt *ui.Tester, first, second string) {
	t.Helper()
	r, ok := tt.Find("拖动排序 " + first)
	target, found := tt.Find("拖动排序 " + second)
	if !ok || !found || r.W <= 0 || target.W <= 0 {
		t.Fatalf("settings drag rows missing: %s %v, %s %v", first, r, second, target)
	}
	x, y := r.X+16, r.Y+r.H/2
	to := target.Y + target.H/2
	tt.Press(x, y)
	tt.Move(x, y+(to-y)*.3)
	tt.Move(x, y+(to-y)*.75)
	tt.Move(x, to)
	tt.Release(x, to)
	settle(tt)
}

func TestBookNavigationSettingsActualEntry(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	tt.SetSize(1440, 1200)
	a.wh.lib = &whale.Library{Catalog: whale.Catalog{Playlists: []whale.Playlist{{ID: "settings-book", Name: "Synthetic local list"}}}}
	settle(tt)
	before := a.route
	// User entry: gear, sidebar category, real switches and directory.
	bookSettingsTap(t, tt, "书脊设置")
	bookSettingsTap(t, tt, "侧栏")
	if a.settingsView.tab != settingsHome {
		t.Fatal("settings sidebar route not entered")
	}
	bookSettingsTap(t, tt, "图标与名称")
	bookSettingsTap(t, tt, "默认有限墙模式开关")
	if a.settings.BrowseIconsOnly || !a.settings.BrowseHomeFinite {
		t.Fatalf("new controls not wired to the actual book preferences: icons=%v finite=%v", a.settings.BrowseIconsOnly, a.settings.BrowseHomeFinite)
	}
	bookSettingsTap(t, tt, "管理侧栏内容")
	if !a.sideDrawer || a.sideSort.source != browseLocal {
		t.Fatal("actual settings drawer did not open local source")
	}
	if _, ok := tt.Find("拖动排序 统计"); ok {
		t.Fatal("global statistics was exposed as a draggable row")
	}
	bookManagerDrag(t, tt, "我喜欢的音乐", "全部歌曲")
	order := a.settings.bookSideIDs(browseLocal)
	if len(order) < 2 || order[0] != "whale-favorites" || order[1] != "whale-local" {
		t.Fatalf("native drag didn't write source order: %v", order)
	}
	bookSettingsTap(t, tt, "隐藏 下载歌曲")
	bookSettingsTap(t, tt, "默认收起 本地歌单")
	if a.settings.sideOn("downloads") || !a.whaleListsCollapsed || !a.settings.sideFolded("whale-lists") {
		t.Fatal("hide/default-fold did not apply")
	}
	saveSharedPreview(t, tt, "book-settings-local-manager.png")
	bookSettingsTap(t, tt, "关闭")
	if a.route != before || a.settingsView.open {
		t.Fatal("editing directory abandoned current page")
	}
	assertDirectory := func() {
		t.Helper()
		fav, ok := tt.Find("我喜欢的音乐")
		all, found := tt.Find("全部歌曲")
		if !ok || !found || !(fav.Y < all.Y) {
			t.Fatalf("real rendered book didn't reorder: fav=%v all=%v", fav, all)
		}
		for _, text := range []string{"下载歌曲", "Synthetic local list"} {
			if _, ok := tt.Find(text); ok {
				t.Fatalf("hidden or folded row remained: %s", text)
			}
		}
		if _, ok := tt.Find("本地歌单"); !ok {
			t.Fatal("fold hid group header")
		}
		if _, ok := tt.Find("统计"); !ok {
			t.Fatal("primary statistics missing")
		}
		if !tt.HasText("导入歌曲") {
			t.Fatal("fixed import action missing")
		}
		r, ok := tt.Find("曲库来源：本地曲库")
		if !ok || r.H != 55 {
			t.Fatalf("actual full-window caption rail didn't update: %v", r)
		}
	}
	assertDirectory()
	saveSharedPreview(t, tt, "book-settings-native-classic.png")
	bookSettingsTap(t, tt, "切换到封面墙模式")
	assertDirectory()
	if !a.settings.BrowseWall || a.libraryWallPage().layout.home != homeWallSingle {
		t.Fatal("actual wall did not use the global finite preference")
	}
	saveSharedPreview(t, tt, "book-settings-native-poster.png")
	persisted := loadSettingsFrom(a.settings.path)
	if persisted.BrowseIconsOnly || !persisted.BrowseHomeFinite ||
		persisted.sideOn("downloads") || !persisted.sideFolded("whale-lists") ||
		!slices.Equal(persisted.bookSideIDs(browseLocal), order) {
		t.Fatal("new settings, order, hide or fold did not persist")
	}
	bookSettingsTap(t, tt, "书脊设置")
	bookSettingsTap(t, tt, "侧栏")
	// Reopen the same manager and restore a hidden row through its
	// real button. At this tall fixture the hidden section may require
	// normal scrolling; use the settings viewport instead of direct state.
	if !a.sideDrawer {
		bookSettingsTap(t, tt, "管理侧栏内容")
	}
	tt.Scroll(910, 760, 0, 620)
	settle(tt)
	bookSettingsTap(t, tt, "显示 下载歌曲")
	if !a.settings.sideOn("downloads") || !loadSettingsFrom(a.settings.path).sideOn("downloads") {
		t.Fatal("restore action not persisted")
	}
	bookSettingsTap(t, tt, "关闭")
	if _, ok := tt.Find("下载歌曲"); !ok {
		t.Fatal("restored entry didn't return to poster")
	}
	if a.pl.Playing() {
		t.Fatal("settings started playback")
	}
}

func TestBookNavigationEveryProviderVisibility(t *testing.T) {
	// Use the exact live shared-directory renderer and synthetic signed-in
	// metadata. Never load or query an actual provider, browse audio, or
	// enter a route that could contact a service.
	prior := qqName
	qqName = "Synthetic"
	t.Cleanup(func() { qqName = prior })
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionOff
	a.bili.loaded, a.qql.loaded, a.wh.loaded = true, true, true
	a.bili.profile = bilibili.Profile{LoggedIn: true}
	a.bili.folders = []bilibili.Folder{{ID: 1, Name: "Bili fixture"}}
	a.wh.lib = &whale.Library{Catalog: whale.Catalog{Playlists: []whale.Playlist{{ID: "local", Name: "Local fixture"}}}}
	a.qql.made = []qqmusic.Playlist{{ID: 1, Name: "QQ made fixture"}}
	a.qql.saved = []qqmusic.Playlist{{ID: 2, Name: "QQ saved fixture"}}
	a.profile = &netease.Profile{UserID: 42, Nickname: "Synthetic"}
	a.mine = []netease.Playlist{{ID: 1, Name: "Net made fixture"}}
	a.saved = []netease.Playlist{{ID: 2, Name: "Net saved fixture"}}
	for _, wall := range []bool{false, true} {
		a.settings.BrowseWall = wall
		for src := browseLocal; src <= browseNetease; src++ {
			t.Run(fmt.Sprintf("wall=%v/source=%d", wall, src), func(t *testing.T) {
				a.route = browseLanding(src)
				tt := ui.NewTester(func(c *ui.Context) {
					a.pal = paletteFor(c.Theme())
					ui.Column(c).Fill().Gap(4).Padding(8).Children(func() { a.browseNavRoutes(c, src) })
				}, 360, 900)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				for _, id := range a.settings.bookSideIDs(src) {
					it, _ := sideItemOf(id)
					if id == "albums" {
						continue
					} // no synthetic saved album in this fixture
					a.setSideShown(id, true)
					tt.Frame()
					if _, ok := tt.Find(it.label); !ok {
						t.Fatalf("visible %s missing", it.label)
					}
					a.setSideShown(id, false)
					tt.Frame()
					if _, ok := tt.Find(it.label); ok {
						t.Fatalf("hidden %s remained", it.label)
					}
					a.setSideShown(id, true)
				}
				tt.Frame()
				if src == browseQQ || src == browseNetease {
					if _, ok := tt.Find("每日推荐"); !ok {
						t.Fatal("fixed daily action missing")
					}
				}
				if _, ok := tt.Find("统计"); ok {
					t.Fatal("duplicate secondary statistics")
				}
				before := a.settings.bookSideIDs(src)
				if len(before) > 1 {
					other := a.settings.bookSideIDs((src + 1) % 4)
					reversed := slices.Clone(before)
					slices.Reverse(reversed)
					a.sideReorder(src, reversed)
					tt.Frame()
					one, _ := sideItemOf(reversed[0])
					two, _ := sideItemOf(reversed[1])
					if one.id != "albums" && two.id != "albums" {
						r1, ok := tt.Find(one.label)
						r2, found := tt.Find(two.label)
						if !ok || !found || !(r1.Y < r2.Y) {
							t.Fatalf("rendered order mismatch: %s %v, %s %v", one.label, r1, two.label, r2)
						}
					}
					if !slices.Equal(a.settings.bookSideIDs((src+1)%4), other) {
						t.Fatal("different source moved")
					}
					a.sideReorder(src, before)
				}
			})
		}
	}
}

// Tabs are the actual settings controls, not a state-only provider test.
// Account settings remain untouched; a second native directory view uses
// fabricated loaded metadata solely to verify the saved group choices.
func TestBookNavigationManagerSourceTabs(t *testing.T) {
	a, tt := sharedBrowseFixture(t, true)
	tt.SetSize(1440, 1120)
	settle(tt)
	bookSettingsTap(t, tt, "书脊设置")
	bookSettingsTap(t, tt, "侧栏")
	bookSettingsTap(t, tt, "管理侧栏内容")
	local := a.settings.bookSideIDs(browseLocal)
	bookSettingsTap(t, tt, "B站")
	if a.sideSort.source != browseBilibili {
		t.Fatal("B站 tab did not switch")
	}
	if _, ok := tt.Find("拖动排序 全部歌曲"); ok {
		t.Fatal("local rows remained in B站 manager")
	}
	bookSettingsTap(t, tt, "默认收起 bilibili · 收藏夹")
	bookSettingsTap(t, tt, "隐藏 bilibili · 收藏夹")
	bookSettingsTap(t, tt, "显示 bilibili · 收藏夹")
	bookSettingsTap(t, tt, "QQ音乐")
	if a.sideSort.source != browseQQ {
		t.Fatal("QQ tab did not switch")
	}
	bookManagerDrag(t, tt, "QQ 音乐 · 收藏歌单", "QQ 音乐 · 我的歌单")
	bookSettingsTap(t, tt, "默认收起 QQ 音乐 · 我的歌单")
	saveSharedPreview(t, tt, "book-settings-qq-manager.png")
	bookSettingsTap(t, tt, "网易云")
	if a.sideSort.source != browseNetease {
		t.Fatal("Net tab did not switch")
	}
	bookSettingsTap(t, tt, "隐藏 私人 FM")
	if !slices.Equal(local, a.settings.bookSideIDs(browseLocal)) {
		t.Fatal("changing other source altered local order")
	}
	bookSettingsTap(t, tt, "关闭")
	cfg := loadSettingsFrom(a.settings.path)
	if !cfg.sideFolded("bilibili-folders") || !cfg.sideOn("bilibili-folders") ||
		!cfg.sideFolded("qq-mine") || cfg.sideOn("fm") ||
		!slices.Equal(cfg.bookSideIDs(browseQQ), []string{"qq-saved", "qq-mine"}) {
		t.Fatal("actual provider-tab edits didn't persist")
	}
	b := newTestApp()
	b.settings = cfg
	b.motion = motionOff
	b.sideFold()
	b.bili.profile = bilibili.Profile{LoggedIn: true}
	b.bili.loaded, b.qql.loaded = true, true
	b.bili.folders = []bilibili.Folder{{ID: 1, Name: "Synthetic Bili group member"}}
	b.qql.made = []qqmusic.Playlist{{ID: 1, Name: "Synthetic QQ group member"}}
	b.qql.saved = []qqmusic.Playlist{{ID: 2, Name: "Synthetic QQ saved member"}}
	prior := qqName
	qqName = "Synthetic"
	t.Cleanup(func() { qqName = prior })
	for _, wall := range []bool{false, true} {
		b.settings.BrowseWall = wall
		for _, src := range []browseSource{browseBilibili, browseQQ} {
			b.sideFold()
			b.route = browseLanding(src)
			nav := ui.NewTester(func(c *ui.Context) {
				b.pal = paletteFor(c.Theme())
				ui.Column(c).Fill().Gap(4).Children(func() { b.browseNavRoutes(c, src) })
			}, 360, 600)
			nav.SetPreferences(ui.Preferences{ReduceMotion: true})
			nav.Frame()
			title, member := "bilibili · 收藏夹", "Synthetic Bili group member"
			if src == browseQQ {
				title, member = "QQ 音乐 · 我的歌单", "Synthetic QQ group member"
				saved, ok := nav.Find("QQ 音乐 · 收藏歌单")
				mine, found := nav.Find(title)
				if !ok || !found || saved.Y >= mine.Y {
					t.Fatal("QQ reorder did not reach restarted directory")
				}
			}
			if _, ok := nav.Find(member); ok {
				t.Fatal("saved default fold did not reach live group")
			}
			bookSettingsTap(t, nav, title)
			if _, ok := nav.Find(member); !ok {
				t.Fatal("saved fold prevented expanding real group")
			}
		}
	}
}
