package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

func removalFixture(t *testing.T) (*app, []netease.Track, string) {
	t.Helper()
	old, lyrics := candidateProfile, player.OwnLyrics
	candidateProfile = t.TempDir()
	t.Cleanup(func() { candidateProfile = old; player.OwnLyrics = lyrics })
	put := func(path string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ids := []string{"11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"}
	for i, id := range ids {
		dir := filepath.Join(candidateProfile, "Profile", "Library", id)
		put(filepath.Join(dir, "audio.bin"), []byte("original audio"))
		put(filepath.Join(dir, "cover.bin"), []byte("original cover"))
		put(filepath.Join(dir, "lyrics.lrc"), []byte("[00:01]原歌词"))
		put(filepath.Join(dir, "metadata.json"), []byte(fmt.Sprintf(`{"id":%q,"title":"测试歌曲%d","created":%d,"duration":120}`, id, i+1, i)))
	}
	put(filepath.Join(candidateProfile, "Profile", "catalog.json"), []byte(fmt.Sprintf(`{"version":1,"favorites":[%q],"playlists":[{"id":"one","name":"歌单一","trackIds":[%q,%q]},{"id":"two","name":"歌单二","trackIds":[%q]}],"personalization":{"unknown":"preserved"}}`, ids[0], ids[0], ids[1], ids[0])))
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(candidateProfile, "Native", "settings.json")
	a.lib.index = filepath.Join(candidateProfile, "Native", "local-music.json")
	a.lib.artDir = filepath.Join(candidateProfile, "cache")
	a.loadWhale(true)
	a.lib.loaded = true
	return a, a.whaleTracks(), candidateProfile
}

// Removing imported and watched songs survives a reload/rescan without touching their files.
func TestLocalMusicRemovalPersistsAndKeepsFiles(t *testing.T) {
	a, tracks, root := removalFixture(t)
	dir := filepath.Join(t.TempDir(), "watched")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "source.wav")
	if err := os.WriteFile(path, []byte("cached audio"), 0600); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	folderTrack := netease.Track{ID: -99, Name: "文件夹歌曲", LocalPath: path}
	item := download.Item{Track: folderTrack, Path: path, Size: info.Size(), At: info.ModTime(), Numbered: true, Keyed: true, Grouped: true}
	a.settings.LocalFolders = []string{dir}
	a.setLibrary([]download.Item{item})
	protected := map[string][]byte{}
	for _, name := range []string{"audio.bin", "cover.bin", "lyrics.lrc", "metadata.json"} {
		path := filepath.Join(root, "Profile", "Library", "11111111-1111-4111-8111-111111111111", name)
		protected[path], _ = os.ReadFile(path)
	}
	if err := a.removeLocalMusic([]netease.Track{tracks[0], folderTrack}); err != nil {
		t.Fatal(err)
	}
	if got := len(a.whaleLibraryTracks()); got != 1 {
		t.Fatalf("after removal: %d songs", got)
	}
	a.loadWhale(true)
	a.scanLibraryLater()
	if got := len(a.whaleLibraryTracks()); got != 1 {
		t.Fatalf("removed songs returned after reload/rescan: %d", got)
	}
	// A restart reads the same catalogue masks, even with the old scan index supplied.
	restarted := newTestApp()
	restarted.settings.path = filepath.Join(root, "Native", "restart-settings.json")
	restarted.loadWhale(true)
	restarted.setLibrary([]download.Item{item})
	if got := len(restarted.whaleLibraryTracks()); got != 1 {
		t.Fatalf("restart: %d songs", got)
	}
	for path, want := range protected {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("original changed: %s (%v)", path, err)
		}
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "cached audio" {
		t.Fatalf("source file changed: %v", err)
	}
}

// Cancelling keeps the library intact; confirming a playlist removal affects that playlist alone.
func TestLocalMusicRemovalDialogCancelAndPlaylistScope(t *testing.T) {
	a, tracks, _ := removalFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.localMusicRemoveDialog(c) }, 700, 500)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.confirmLocalMusicRemoval(tracks[:1], "")
	settle(tt)
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.wh.removal.open || len(a.whaleTracks()) != 2 {
		t.Fatal("cancel changed the library")
	}
	a.confirmLocalMusicRemoval(tracks[:1], "one")
	settle(tt)
	if err := tt.Click("移除"); err != nil {
		t.Fatal(err)
	}
	if a.wh.removal.open {
		t.Fatal("confirmation did not close")
	}
	if len(a.whalePlaylistTracks("one")) != 1 || len(a.whalePlaylistTracks("two")) != 1 || len(a.whaleTracks()) != 2 {
		t.Fatal("playlist removal affected another list or the library")
	}
}

// A catalogue write failure must leave visible songs and source data intact.
func TestLocalMusicRemovalWriteFailureKeepsSongs(t *testing.T) {
	a, tracks, root := removalFixture(t)
	if err := os.WriteFile(filepath.Join(root, "Profile", "catalog.json"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	a.confirmLocalMusicRemoval(tracks[:1], "")
	a.applyLocalMusicRemoval()
	if !a.wh.removal.open || len(a.whaleTracks()) != 2 {
		t.Fatal("failed write removed songs or closed confirmation")
	}
	if _, err := os.Stat(tracks[0].LocalPath); err != nil {
		t.Fatal(err)
	}
}

// Both the single-song menu and batch bar lead to the same non-destructive confirmation.
func TestLocalMusicRemovalMenuAndBatch(t *testing.T) {
	a, tracks, root := removalFixture(t)
	a.route = route{page: pageWhaleLibrary}
	groups := a.songActions(&tracks[0], 0)
	last := groups[len(groups)-1]
	if len(last) != 1 || !last[0].danger {
		t.Fatal("removal is not the final destructive group")
	}
	last[0].do()
	if !a.wh.removal.open {
		t.Fatal("song menu did not ask for confirmation")
	}
	a.wh.removal.open = false
	a.batch = batchSelection{on: true, songs: true, at: a.route, selected: map[int64]bool{tracks[0].ID: true, tracks[1].ID: true}}
	a.shownTracks = tracks
	a.settings.path = filepath.Join(root, "Native", "settings.json")
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("从曲库移除"); err != nil {
		t.Fatal(err)
	}
	if !a.wh.removal.open || len(a.wh.removal.tracks) != 2 {
		t.Fatal("batch did not capture selected tracks")
	}
	settle(tt)
	if err := tt.Click("移除"); err != nil {
		t.Fatal(err)
	}
	if len(a.whaleTracks()) != 0 || a.batch.on {
		t.Fatal("batch confirmation did not remove songs and end selection")
	}
	var catalog map[string]json.RawMessage
	raw, _ := os.ReadFile(filepath.Join(root, "Profile", "catalog.json"))
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(catalog["personalization"], []byte("preserved")) {
		t.Fatal("unrelated catalogue information lost")
	}
}
