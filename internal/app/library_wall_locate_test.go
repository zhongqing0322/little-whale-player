package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

func clickLocatePlayingWall(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("定位正在播放的歌曲"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
	}
	if a.playingWallLocate != nil {
		t.Fatal("locator failed to settle")
	}
}
func TestPlayingWallLocateActualDuplicateAndFilter(t *testing.T) {
	a, tt := landingFixture(t, true, 1440, 900)
	a.recent.loaded = true
	a.route = route{page: pageWhaleLibrary}
	a.lib.tracks = testLibraryWallTracks(150)
	a.lib.tracks[121] = a.lib.tracks[3]
	tagged := a.annotatePickedLibrary(a.lib.tracks)
	if tagged[121].LibraryOrigin == nil || tagged[121].LibraryOrigin.Nth != 1 || a.lib.tracks[121].LibraryOrigin != nil {
		t.Fatal("source occurrence missing or polluted provider data")
	}
	a.pl.Cue([]netease.Track{tagged[121]})
	landingSettle(a, tt)
	p := a.libraryWallPage()
	p.query = "___ excludes exact target ___"
	p.filterOpen = true
	landingSettle(a, tt)
	want := takeSharedStillSnapshot(a)
	clickLocatePlayingWall(t, a, tt)
	if p.selected != 121 || p.selectedNth != 1 || !p.homeSelectionKnown || p.query != "" || p.focusManual {
		t.Fatalf("wrong duplicate/focus/filter: index=%v nth=%v known=%v query=%q manual=%v", p.selected, p.selectedNth, p.homeSelectionKnown, p.query, p.focusManual)
	}
	assertSharedStillSnapshot(t, a, want)
	// Legacy session without provenance and two indistinguishable
	// occurrences must not guess one or alter the route/selection.
	legacy := a.lib.tracks[121]
	a.pl.Cue([]netease.Track{legacy})
	p.clearSelection()
	landingSettle(a, tt)
	clickLocatePlayingWall(t, a, tt)
	if p.selected >= 0 || a.route != (route{page: pageWhaleLibrary}) || a.pl.Playing() {
		t.Fatal("ambiguous legacy source guessed")
	}
	// An actually unique legacy occurrence on this exact page can locate.
	a.pl.Cue([]netease.Track{a.lib.tracks[70]})
	landingSettle(a, tt)
	clickLocatePlayingWall(t, a, tt)
	if p.selected != 70 || !p.homeSelectionKnown || a.pl.Playing() {
		t.Fatal("unique legacy playing song didn't locate")
	}
}

func TestPlayingWallLocateCrossProviderNativeAndLost(t *testing.T) {
	a, tt := newSourceSeamFixture(t, true, true)
	a.recent.loaded = true
	a.bili.initialized = true
	a.bili.client = bilibili.New()
	a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 1001}
	a.qql.uid = 1003
	bTracks := []netease.Track{{ID: -101001, Provider: "bilibili", BiliBVID: "SYNTHETICBV", BiliCID: 20, Name: "Synthetic Bili"}, {ID: -101002, Provider: "bilibili", BiliBVID: "SYNTHETICBV2", BiliCID: 21, Name: "Synthetic Bili 2"}}
	a.bili.folders = []bilibili.Folder{{ID: 109, Name: "Synthetic Bili folder", Count: 2}}
	a.bili.folderCache = map[int64]biliFolderSnapshot{109: {info: a.bili.folders[0], tracks: bTracks, complete: true, savedAt: time.Now(), usedAt: time.Now()}}
	qq := &qqmusic.Playlist{ID: 711, Name: "Synthetic QQ list", TrackCount: 2, Tracks: []qqmusic.Track{{ID: 77001, MID: "offline001", Name: "Synthetic QQ"}, {ID: 77002, MID: "offline002", Name: "Synthetic QQ 2"}}}
	a.qql.made = []qqmusic.Playlist{*qq}
	a.qql.playlistCache = map[int64]qqPlaylistSnapshot{711: {list: qq, complete: true, savedAt: time.Now(), usedAt: time.Now()}}
	nTracks := []netease.Track{{ID: 88001, Name: "Synthetic Net"}, {ID: 88002, Name: "Synthetic Net 2"}}
	pl := &netease.Playlist{ID: 41, Name: "Synthetic Net playlist", TrackCount: 2, Tracks: nTracks}
	a.mine = []netease.Playlist{*pl}
	a.playlists[41] = pl
	a.playlistAt = map[int64]time.Time{41: time.Now()}
	// Use loaded normal cache pathways; no audio or account requests.
	a.route = browseLanding(browseLocal)
	landingSettle(a, tt)
	cases := []struct {
		r      route
		tracks []netease.Track
	}{
		{route{page: pageBiliFolder, id: 109}, bTracks},
		{route{page: pageQQPlaylist, id: 711}, qqTracks(qq.Tracks)},
		{route{page: pagePlaylist, id: 41}, nTracks},
	}
	for _, tc := range cases {
		a.route = browseLanding(browseLocal)
		tagged := a.annotateLibrarySource(tc.r, tc.tracks, tc.tracks)
		if tagged[1].LibraryOrigin == nil {
			t.Fatalf("origin not recorded: %+v", tc.r)
		}
		a.pl.Cue([]netease.Track{tagged[1]})
		landingSettle(a, tt)
		id := a.pl.Current().ID
		clickLocatePlayingWall(t, a, tt)
		p := a.libraryWallPage()
		if a.route != tc.r || p.selected != 1 || !p.homeSelectionKnown || a.pl.Playing() || a.pl.Current().ID != id || len(a.pl.Queue()) != 1 {
			t.Fatalf("cross source didn't locate exact real collection: want=%+v got=%+v selected=%v home=%v", tc.r, a.route, p.selected, p.homeSelectionKnown)
		}
	}
	// Known removed-track and changed-account sources must not navigate.
	old := a.route
	stale := nTracks[0]
	stale.LibraryOrigin = &netease.LibraryOrigin{Kind: "netease-playlist", ID: "41", Account: 99999, Nth: 0}
	a.pl.Cue([]netease.Track{stale})
	landingSettle(a, tt)
	clickLocatePlayingWall(t, a, tt)
	if a.route != old || a.pl.Playing() {
		t.Fatal("changed account navigated incorrectly")
	}
	stale.ID = -991111
	stale.LibraryOrigin.Account = a.profile.UserID
	a.pl.Cue([]netease.Track{stale})
	landingSettle(a, tt)
	clickLocatePlayingWall(t, a, tt)
	if a.route != old || a.pl.Playing() {
		t.Fatal("removed track navigated incorrectly")
	}
}

func TestPlayingWallLocateOriginSerializesOnlyInSession(t *testing.T) {
	o := &netease.LibraryOrigin{Kind: "local-playlist", ID: "fixture", Nth: 2}
	tr := netease.Track{ID: -14, Name: "metadata", LibraryOrigin: o}
	raw, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	var ordinary netease.Track
	if err = json.Unmarshal(raw, &ordinary); err != nil || ordinary.LibraryOrigin != nil {
		t.Fatal("ordinary provider metadata leaked origin")
	}
	ps := playbackSession{LibraryOrigins: []*netease.LibraryOrigin{o}}
	b, err := json.Marshal(ps)
	var restored playbackSession
	if err == nil {
		err = json.Unmarshal(b, &restored)
	}
	if err != nil || len(restored.LibraryOrigins) != 1 || *restored.LibraryOrigins[0] != *o {
		t.Fatal("session recording lost exact source")
	}
}
