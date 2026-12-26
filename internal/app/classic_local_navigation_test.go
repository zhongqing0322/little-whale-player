package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

func TestClassicLocalRootNativeListAndModeHistory(t *testing.T) {
	a, tt := landingFixture(t, false, 1440, 900)
	a.recent.loaded = true
	root := browseLanding(browseLocal)
	all := route{page: pageWhaleLibrary}
	if _, ok := tt.Find("曲库空态"); !ok {
		t.Fatal("empty direct list lacks import guidance")
	}
	song := whale.Song{ID: "local-fixture-a", Title: "Synthetic imported metadata", Artist: "Offline Artist", Duration: 123, Audio: filepath.Join(t.TempDir(), "never-play.wav")}
	a.wh.lib.Songs = []whale.Song{song}
	a.wh.lib.ByID = map[string]whale.Song{song.ID: song}
	a.wh.lib.Catalog.Favorites = []string{song.ID}
	a.wh.lib.Catalog.Playlists = []whale.Playlist{{ID: "synthetic-list", Name: "Synthetic user playlist", TrackIDs: []string{song.ID}}}
	a.lib.tracks = []netease.Track{{ID: -47900, Name: "Synthetic watched metadata", Duration: 133000, LocalPath: filepath.Join(t.TempDir(), "never-play2.wav")}}
	a.recent.played = []playedSong{{Track: whaleTrack(song), At: time.Now().UnixMilli()}}
	a.wh.tracks = nil
	a.wh.tracksWithFolders = nil
	a.wh.rev++
	landingSettle(a, tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		landingSettle(a, tt)
	}
	verifyList := func(expected route, count int) {
		t.Helper()
		if a.route != expected || a.settings.BrowseWall || len(a.shownTracks) != count || a.pl.Playing() {
			t.Fatalf("expected real classic songs on %+v: route=%+v count=%d wall=%v", expected, a.route, len(a.shownTracks), a.settings.BrowseWall)
		}
	}
	verifyList(root, 2)
	for _, label := range []string{"Synthetic imported metadata", "Synthetic watched metadata"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("real song row %s missing", label)
		}
	}
	if tt.HasText("浏览歌单") {
		t.Fatal("old local collection index remains visible")
	}
	historyN := len(a.history)
	click("全部歌曲")
	verifyList(root, 2)
	if len(a.history) != historyN {
		t.Fatal("duplicate visual back-history entry")
	}
	click("最近播放")
	recent := route{page: pageWhaleRecent}
	verifyList(recent, 1)
	click("曲库来源：本地曲库")
	verifyList(root, 2)
	tt.Key(0, ui.KeyBack)
	landingSettle(a, tt)
	verifyList(recent, 1)
	tt.Key(0, ui.KeyForward)
	landingSettle(a, tt)
	verifyList(root, 2)
	click("Synthetic user playlist")
	verifyList(route{page: pageWhalePlaylist, text: "synthetic-list"}, 1)
	click("我喜欢的音乐")
	verifyList(route{page: pageWhaleFavorites}, 1)
	// Explicit All Songs from a different local route remains a track
	// collection and is not silently rewritten into the overview.
	click("全部歌曲")
	verifyList(all, 2)
	click("切换到封面墙模式")
	if !a.settings.BrowseWall || a.route != all {
		t.Fatal("explicit songs wall identity lost")
	}
	click("曲库来源：本地曲库")
	if a.route != root || !a.settings.BrowseWall {
		t.Fatal("local primary did not return to poster collection root")
	}
	d := a.libraryWallData(a.libraryWallPage())
	if !d.collections || len(d.cards) < 4 {
		t.Fatalf("poster lost genuine collections: %+v", d)
	}
	want := takeSharedStillSnapshot(a)
	keep := a.libraryWallPage()
	click("切换到常规模式")
	verifyList(root, 2)
	click("切换到封面墙模式")
	if a.libraryWallPage() != keep {
		t.Fatal("logical root lost its wall page memory")
	}
	assertSharedStillSnapshot(t, a, want)
}
