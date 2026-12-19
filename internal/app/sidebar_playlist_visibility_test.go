package app

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func sidebarManagerApp(t *testing.T) *app {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.motion = motionOff
	a.profile = &netease.Profile{UserID: 11}
	a.mine = []netease.Playlist{{ID: 1, Name: "网易测试歌单"}}
	a.qql.uid = 22
	a.qql.loaded = true
	a.qql.made = []qqmusic.Playlist{{ID: 1, Name: "QQ测试歌单"}}
	a.bili.profile = bilibili.Profile{UID: 33, LoggedIn: true, Name: "测试账号"}
	a.bili.loaded = true
	a.bili.folders = []bilibili.Folder{{ID: 1, Name: "bilibili 测试收藏夹"}}
	a.wh.lib = &whale.Library{Catalog: whale.Catalog{Playlists: []whale.Playlist{{ID: "1", Name: "本地测试歌单"}}}}
	return a
}
func TestSidebarPlaylistHiddenPersistsAndIsAccountScoped(t *testing.T) {
	a := sidebarManagerApp(t)
	before, _ := json.Marshal(a.bili.folders)
	r := a.biliSidebarRef(1, "bilibili 测试收藏夹")
	route := route{page: pageBiliFolder, id: 1}
	a.route = route
	if err := a.setSidebarPlaylistVisible(r, false); err != nil {
		t.Fatal(err)
	}
	if !a.settings.sidebarPlaylistHidden(r) {
		t.Fatal("hide failed")
	}
	for _, other := range []sidebarPlaylistRef{a.qqSidebarRef(1, "QQ测试歌单"), a.neteaseSidebarRef(1, "网易测试歌单"), localSidebarRef("1", "本地测试歌单"), {Provider: "bilibili", Account: "34", ID: "1"}} {
		if a.settings.sidebarPlaylistHidden(other) {
			t.Fatal("hide crossed account or provider")
		}
	}
	raw, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot settings
	if json.Unmarshal(raw, &snapshot) != nil || !snapshot.sidebarPlaylistHidden(r) {
		t.Fatal("setting did not survive reload")
	}
	restored := loadSettingsFrom(a.settings.path)
	if !restored.sidebarPlaylistHidden(r) {
		t.Fatal("settings loader discarded visibility state")
	}
	a.settings = restored
	a.settings.path = filepath.Join(t.TempDir(), "restored.json")
	if err := a.setSidebarPlaylistVisible(r, true); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(a.bili.folders)
	if !reflect.DeepEqual(before, after) || a.route != route || a.settings.sidebarPlaylistHidden(r) {
		t.Fatal("restoring visibility changed library or current page")
	}
}
func TestSidebarVisibilityWriteFailureDoesNotHide(t *testing.T) {
	a := sidebarManagerApp(t)
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, []byte("x"), 0600)
	a.settings.path = filepath.Join(blocker, "settings.json")
	r := a.biliSidebarRef(1, "test")
	if err := a.setSidebarPlaylistVisible(r, false); err == nil || a.settings.sidebarPlaylistHidden(r) {
		t.Fatal("failed write changed visibility")
	}
}
func TestSidebarPlaylistManagerListsAllPlatformsAndRestores(t *testing.T) {
	a := sidebarManagerApp(t)
	a.sidebarLists.open = true
	screen := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(650).Children(func() {
			k := &settingsKit{a: a, c: c, ink: a.inkOn(false), plain: true}
			k.group("歌单与收藏夹", func() { a.sidebarPlaylistManagement(k) })
		})
	}, 680, 700)
	screen.Frame()
	for _, name := range []string{"网易测试歌单", "QQ测试歌单", "bilibili 测试收藏夹", "本地测试歌单"} {
		if !screen.HasText(name) {
			t.Fatalf("manager missing %s", name)
		}
	}
	if err := screen.Click("隐藏：bilibili 测试收藏夹"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if !a.settings.sidebarPlaylistHidden(a.biliSidebarRef(1, "bilibili 测试收藏夹")) {
		t.Fatal("manager hide failed")
	}
	if err := screen.Click("恢复显示：bilibili 测试收藏夹"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if a.settings.sidebarPlaylistHidden(a.biliSidebarRef(1, "bilibili 测试收藏夹")) {
		t.Fatal("manager restore failed")
	}
	if len(a.bili.folders) != 1 || len(a.qql.made) != 1 || len(a.mine) != 1 || len(a.wh.lib.Catalog.Playlists) != 1 {
		t.Fatal("manager removed source lists")
	}
}
func TestSidebarHiddenRemainsRecoverableAfterLogout(t *testing.T) {
	a := sidebarManagerApp(t)
	r := a.biliSidebarRef(1, "bilibili 测试收藏夹")
	a.setSidebarPlaylistVisible(r, false)
	a.bili.folders = nil
	a.bili.profile = bilibili.Profile{}
	entries := a.sidebarPlaylistEntries()
	found := false
	for _, entry := range entries {
		if entry.key() == r.key() {
			found = true
		}
	}
	if !found {
		t.Fatal("hidden entry lost after logout")
	}
}
func TestHiddenPlaylistsKeepPositionWhenVisibleListsMove(t *testing.T) {
	if got := mergeSidebarPlaylistOrder([]int64{1, 2, 3, 4}, []int64{4, 1, 3}); !reflect.DeepEqual(got, []int64{4, 2, 1, 3}) {
		t.Fatalf("hidden position lost: %v", got)
	}
}

func TestHideAllKeepsCreateButtonsAndOnlyFiltersSidebar(t *testing.T) {
	for _, provider := range []string{"netease", "qqmusic", "local"} {
		t.Run(provider, func(t *testing.T) {
			a := sidebarManagerApp(t)
			prior := qqName
			qqName = "测试账号"
			t.Cleanup(func() { qqName = prior })
			created := false
			var ref sidebarPlaylistRef
			switch provider {
			case "netease":
				ref = a.neteaseSidebarRef(1, "网易测试歌单")
			case "qqmusic":
				ref = a.qqSidebarRef(1, "QQ测试歌单")
			default:
				ref = localSidebarRef("1", "本地测试歌单")
			}
			if err := a.setSidebarPlaylistVisible(ref, false); err != nil {
				t.Fatal(err)
			}
			screen := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Children(func() {
					switch provider {
					case "netease":
						a.myPlaylists(c, "网易云 · 我的歌单", a.mine, true, &a.mineCollapsed)
					case "qqmusic":
						a.qqSidebarPlaylists(c, "QQ 音乐 · 我的歌单", a.qql.made, &a.qqMineCollapsed, func() { created = true })
					default:
						a.whalePlaylistGroup(c, "本地歌单", &a.whaleListsCollapsed)
					}
				})
			}, 300, 500)
			screen.Frame()
			if screen.HasText(ref.Name) {
				t.Fatal("hidden item remained in sidebar")
			}
			if _, ok := screen.Find("新建歌单"); !ok {
				t.Fatal("hiding all lists removed create entry")
			}
			if provider == "qqmusic" {
				if err := screen.Click("新建歌单"); err != nil {
					t.Fatal(err)
				}
				if !created {
					t.Fatal("existing create callback lost")
				}
			}
		})
	}
	a := sidebarManagerApp(t)
	a.setSidebarPlaylistVisible(a.biliSidebarRef(1, "bilibili 测试收藏夹"), false)
	a.route = route{page: pageBilibili}
	screen := ui.NewTester(a.view, 1180, 780)
	screen.Frame()
	if !screen.HasText("bilibili 测试收藏夹") {
		t.Fatal("sidebar setting hid the overview too")
	}
}
