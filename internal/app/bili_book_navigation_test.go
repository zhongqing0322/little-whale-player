package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/whale"
)

func initBiliBookFixtures(a *app, folders []bilibili.Folder) {
	l := &a.bili
	l.folders, l.loaded = folders, true
	l.folderCache = make(map[int64]biliFolderSnapshot)
	for _, f := range folders {
		tracks := testLibraryWallTracks(14)
		l.folderCache[f.ID] = biliFolderSnapshot{info: f, tracks: tracks, complete: true, nextPage: 2, savedAt: time.Now(), usedAt: time.Now()}
	}
}

func newBiliBookTester(t *testing.T, wall, loaded bool) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = loadStartupSettingsFrom(filepath.Join(t.TempDir(), "settings.json"))
	a.settings.BrowseWall = wall
	a.settings.ModeOnboardPending = false
	a.settings.save()
	a.route = route{page: pageWhaleLibrary}
	a.wh.loaded, a.lib.loaded, a.dl.loaded, a.qql.loaded = true, true, true, true
	a.wh.lib = &whale.Library{}
	a.lib.tracks = testLibraryWallTracks(14)
	a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 1001}
	if loaded {
		initBiliBookFixtures(a, []bilibili.Folder{{ID: 29, Name: "普通测试收藏夹", Count: 14}, {ID: 11, Name: "默认收藏夹", Count: 14}, {ID: 45, Name: "我的测试收藏夹", Count: 14}})
	}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	settle(tt)
	return a, tt
}

func clickBiliBook(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	settle(tt)
}

func TestBiliBookDefaultSelectionAndReentry(t *testing.T) {
	for _, wall := range []bool{false, true} {
		a, tt := newBiliBookTester(t, wall, true)
		clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
		if a.route != (route{page: pageBiliFolder, id: 11}) || a.bili.openName != "默认收藏夹" {
			t.Fatalf("B站 first entry didn't use actual default folder: %+v", a.route)
		}
		if a.settings.BrowseWall != wall || a.pl.Playing() {
			t.Fatal("first provider entry changed mode/player")
		}
		// The old disclosure arrow changes the group, not the content route.
		clickBiliBook(t, tt, "bilibili · 收藏夹")
		if !a.bili.collapsed || a.route.id != 11 {
			t.Fatal("collapsing favorites navigated away")
		}
		clickBiliBook(t, tt, "bilibili · 收藏夹")
		if a.bili.collapsed {
			t.Fatal("favorites did not re-expand")
		}
		clickBiliBook(t, tt, "我的测试收藏夹")
		if a.route.id != 45 || a.route.page != pageBiliFolder {
			t.Fatal("did not select requested actual folder")
		}
		clickBiliBook(t, tt, "曲库来源：本地曲库")
		clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
		if a.route.id != 45 || a.route.page != pageBiliFolder {
			t.Fatal("provider reentry discarded last choice")
		}
		clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
		if a.route != browseLanding(browseBilibili) {
			t.Fatal("active provider icon no longer opens complete collections")
		}
		if _, ok := tt.Find("新建收藏夹"); !ok {
			t.Fatal("lost real add action")
		}
		clickBiliBook(t, tt, "曲库来源：本地曲库")
		clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
		if a.route != browseLanding(browseBilibili) {
			t.Fatal("explicit overview was replaced by default")
		}
		if a.settings.BrowseWall != wall || a.pl.Playing() {
			t.Fatal("reentry changed mode or started music")
		}
	}
}

func TestBiliBookPendingMetadataGuards(t *testing.T) {
	for _, stay := range []bool{true, false} {
		a, tt := newBiliBookTester(t, true, false)
		clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
		if a.route != browseLanding(browseBilibili) || !a.biliBook.pending {
			t.Fatal("unloaded source has no usable collection fallback")
		}
		if !stay {
			clickBiliBook(t, tt, "曲库来源：本地曲库")
		}
		before, n := a.route, len(a.history)
		initBiliBookFixtures(a, []bilibili.Folder{{ID: 11, Name: "默认收藏夹", Count: 14}})
		a.finishBiliBookEntry()
		settle(tt)
		if stay {
			if a.route != (route{page: pageBiliFolder, id: 11}) || len(a.history) != n {
				t.Fatal("pending default did not replace its temporary landing")
			}
		} else if a.route != before || len(a.history) != n {
			t.Fatal("late metadata navigated away from listener's other provider")
		}
		if a.biliBook.pending || !a.settings.BrowseWall || a.pl.Playing() {
			t.Fatal("stale pending/account/mode state")
		}
	}
	// Explicit reclick is also an opt-out from pending default navigation.
	a, tt := newBiliBookTester(t, false, false)
	clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
	clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
	initBiliBookFixtures(a, []bilibili.Folder{{ID: 11, Name: "默认收藏夹"}})
	a.finishBiliBookEntry()
	if a.route != browseLanding(browseBilibili) || a.biliBook.pending {
		t.Fatal("explicit overview was overridden")
	}
}

func TestBiliBookAmbiguousAndAccountScoped(t *testing.T) {
	for _, folders := range [][]bilibili.Folder{
		{{ID: 4, Name: "我的收藏夹"}, {ID: 1, Name: "别的列表"}},
		{{ID: 1, Name: "默认收藏夹"}, {ID: 2, Name: "默认收藏夹"}},
	} {
		a, tt := newBiliBookTester(t, false, false)
		initBiliBookFixtures(a, folders)
		clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
		if a.route != browseLanding(browseBilibili) {
			t.Fatal("guessed default in missing/ambiguous metadata")
		}
	}
	a, tt := newBiliBookTester(t, false, true)
	clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
	clickBiliBook(t, tt, "我的测试收藏夹")
	clickBiliBook(t, tt, "曲库来源：本地曲库")
	// New account even with an identically named folder must never reuse old IDs.
	a.bili.accountVersion++
	a.bili.profile.UID = 2002
	initBiliBookFixtures(a, []bilibili.Folder{{ID: 45, Name: "我的测试收藏夹"}, {ID: 95, Name: "默认收藏夹"}})
	clickBiliBook(t, tt, "曲库来源：哔哩哔哩")
	if a.route != (route{page: pageBiliFolder, id: 95}) {
		t.Fatal("previous account selection was incorrectly reused")
	}
}
