package app

import (
	"cmp"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/whale"
)

// whaleState is 小鲸鱼播放器's own profile, as the native app reads it: the
// songs the Electron client saved, its playlists, and what it counted.
//
// It is read, never written. The native app keeps its own data directory;
// the profile of the installed client stays the installed client's.
type whaleState struct {
	sample                                   whaleSample
	lastRecent                               string
	playlistSort                             sideSort
	savedAt                                  time.Time
	statsDirty                               bool
	playlistSource, playlistID, playlistName string
	dataBusy                                 bool
	dataSwitch                               whaleDataSwitch
	removal                                  localMusicRemoval
	editList                                 bool
	editID, editName                         string
	root                                     string // the profile folder: Library and catalog.json
	base                                     string // .deepseek-cover-player, where the counts live

	lib                 *whale.Library
	stats               *whale.Stats
	playlistCounts      map[string]string
	playlistCountsStats *whale.Stats

	loaded  bool
	loading bool
	err     string

	tracks            []netease.Track // the songs as the player queues them
	tracksWithFolders []netease.Track // cached union of imported songs and watched folders
	uuidByID          map[int64]string
	rev               int

	// What the statistics page last computed, for the filters it was
	// computed for: rebuilt per frame it made the heap grow by the hundred
	// megabytes, as every song was summed again sixty times a second.
	statsCache *whaleStatsCache
	// The statistics page's filters, kept while the app runs.
	statsRange  int // days; 0 for every day
	statsSource string
	statsView   string // "bars" or "pie"
	ranksKind   string // "tracks" or "playlists"
	ranksQuery  string
	ranksLimit  int
}

// whaleProfileRoot is where the installed client keeps the listener's
// songs: WHALE_PROFILE when set, else the profile of this Windows account.
func whaleProfileRoot() string {
	return candidateProfile
}

// whale counts where the client keeps them: at the root of the profile
// directory, beside Profile/ rather than in it.
func (a *app) whaleBase() string {
	if a.wh.base != "" {
		return a.wh.base
	}
	root := whaleProfileRoot()
	if root == "" {
		return ""
	}
	// A profile given as the Profile folder itself: the counts are above it.
	if filepath.Base(root) == "Profile" {
		root = filepath.Dir(root)
	}
	a.wh.base = root
	return root
}

// loadWhale reads the profile, once, or again when force asks for it as
// the page's 重新读取 does.
//
// It reads on the window's thread: what it reads is each song's
// metadata.json and the size of its audio.bin, not the audio itself, and a
// library of this size is read in milliseconds. Reading it in a goroutine
// and handing the result back with a.post lost the result when the window
// was still being built, and the page waited on it forever.
func (a *app) loadWhale(force bool) {
	w := &a.wh
	if w.loaded && !force {
		return
	}
	base := a.whaleBase()
	if base == "" {
		w.loaded, w.err = true, "找不到 Whale 的资料目录"
		return
	}
	lib, err := whale.Load(base)
	if err != nil {
		w.loaded, w.err = true, err.Error()
		return
	}
	for _, warning := range lib.Warnings {
		log.Printf("whale: %s", warning)
	}
	a.saveWhaleListening()
	stats := whale.LoadStats(base)
	// The library knows the lengths the count file may not, for songs
	// imported before it began counting.
	for _, song := range lib.Songs {
		stats.SetDuration(whale.SourceLocal, song.ID, song.Duration)
	}
	w.lib, w.stats = lib, stats
	w.playlistCounts = nil
	w.loaded, w.err = true, ""
	w.rev++
	w.tracks, w.tracksWithFolders = nil, nil
	w.uuidByID = make(map[int64]string, len(lib.Songs))
	for _, song := range lib.Songs {
		w.uuidByID[whale.ID(song.ID)] = song.ID
	}
	log.Printf("whale: 读取 %s：%d 首，跳过 %d", base, len(lib.Songs), len(lib.Warnings))
	a.noteLocalFiles()
	a.installWhaleLyrics()
	// 验证用：WHALE_AUTOPLAY=1 时直接播放第一首，检查音频链路。
	if os.Getenv("WHALE_AUTOPLAY") != "" && len(lib.Songs) > 0 {
		a.pl.PlayQueue(a.whaleTracks(), 0)
	}
}

// whaleLibrary is the profile as read, or nil while it is being read.
func (a *app) whaleLibrary() *whale.Library { return a.wh.Lib() }

// Lib guards nil for the views.
func (w *whaleState) Lib() *whale.Library { return w.lib }

// whaleTracks are the songs as the player queues them, made again only
// when the profile was read again.
func (a *app) whaleTracks() []netease.Track {
	w := &a.wh
	if w.lib == nil {
		return nil
	}
	if w.tracks != nil {
		return w.tracks
	}
	out := make([]netease.Track, 0, len(w.lib.Songs))
	for _, song := range w.lib.Songs {
		out = append(out, whaleTrack(song))
	}
	w.tracks = out
	return out
}

// whaleTrack is one song as the player takes it: its file, its cover, and
// a negative ID of its own, so NetEase's songs and these never mix.
func whaleTrack(song whale.Song) netease.Track {
	tr := netease.Track{
		ID:        whale.ID(song.ID),
		Name:      song.Title,
		Duration:  int64(math.Round(song.Duration * 1000)),
		LocalPath: song.Audio,
	}
	tr.Artists = []netease.Artist{{Name: song.Artist}}
	tr.Album.Name = song.Album
	if song.Cover != "" {
		tr.Album.PicURL = song.Cover
	}
	return tr
}

// whaleSongsOf lists songs as tracks, skipping those the profile lost.
func (a *app) whaleSongsOf(songs []whale.Song) []netease.Track {
	out := make([]netease.Track, 0, len(songs))
	for _, s := range songs {
		out = append(out, whaleTrack(s))
	}
	return out
}

// whaleLibraryTracks is the whole library as the page lists it.
func (a *app) whaleLibraryTracks() []netease.Track {
	imported, watched := a.whaleTracks(), a.lib.tracks
	if len(watched) == 0 {
		return imported
	}
	if len(imported) == 0 {
		return watched
	}
	if a.wh.tracksWithFolders == nil {
		a.wh.tracksWithFolders = slices.Concat(imported, watched)
	}
	return a.wh.tracksWithFolders
}

// whaleFavorites lists the songs liked in the client.
func (a *app) whaleFavorites() []netease.Track {
	if a.wh.lib == nil {
		return nil
	}
	return a.whaleSongsOf(a.wh.lib.Favorites())
}

// whaleRecent combines the legacy catalog and the native playback history.
func (a *app) whaleRecent() []netease.Track {
	a.loadHistory()
	played := slices.Clone(a.recent.played)
	if lib := a.wh.lib; lib != nil {
		byUUID := make(map[string]netease.Track, len(lib.Songs))
		byID := make(map[int64]netease.Track, len(lib.Songs))
		for i, song := range lib.Songs {
			track := a.whaleTracks()[i]
			byUUID[song.ID], byID[track.ID] = track, track
		}
		for i, item := range played {
			if item.Track.QQID == 0 && item.Track.LocalPath != "" {
				if track, ok := byID[item.Track.ID]; ok {
					played[i].Track = track
				}
			}
		}
		for _, item := range lib.Catalog.Recent {
			if track, ok := byUUID[item.ID]; ok {
				played = append(played, playedSong{Track: track, At: item.PlayedAt})
			}
		}
	}
	slices.SortStableFunc(played, func(a, b playedSong) int { return cmp.Compare(b.At, a.At) })
	tracks := make([]netease.Track, 0, min(len(played), historyLimit))
	seen := make(map[string]bool, len(played))
	for _, item := range played {
		key := historyKey(&item.Track)
		if seen[key] {
			continue
		}
		seen[key] = true
		tracks = append(tracks, item.Track)
		if len(tracks) == historyLimit {
			break
		}
	}
	return tracks
}

// whalePlaylistTracks lists one playlist's songs, in its own order.
func (a *app) whalePlaylistTracks(id string) []netease.Track {
	if a.wh.lib == nil {
		return nil
	}
	p, ok := a.wh.lib.Playlist(id)
	if !ok {
		return nil
	}
	return a.whaleSongsOf(a.wh.lib.SongsOf(p.TrackIDs))
}

// whalePlays is a song's play count, as the client shows it.
func (a *app) whalePlays(track netease.Track) float64 {
	if a.wh.stats == nil {
		return -1
	}
	id, ok := a.wh.uuidByID[track.ID]
	if ok {
		return a.wh.stats.Plays(whale.SourceLocal, id)
	}
	if track.QQID > 0 {
		return a.wh.stats.Plays(whale.SourceQQ, "qqmusic:"+strconv.FormatInt(track.QQID, 10))
	}
	if track.ID > 0 && track.ProgramID == 0 {
		return a.wh.stats.Plays(whale.SourceNetease, "netease:"+strconv.FormatInt(track.ID, 10))
	}
	return -1
}

// installWhaleLyrics gives the player the lyrics the client stored with
// each song, before any other source.
func (a *app) installWhaleLyrics() {
	if a.wh.lib == nil {
		return
	}
	byID := make(map[int64][]lyrics.Line, len(a.wh.lib.Songs))
	for _, song := range a.wh.lib.Songs {
		if len(song.Lyrics) == 0 {
			continue
		}
		lines := make([]lyrics.Line, 0, len(song.Lyrics))
		for _, entry := range song.Lyrics {
			text, translation := "", ""
			if len(entry.Lines) > 0 {
				text = entry.Lines[0]
			}
			if len(entry.Lines) > 1 {
				translation = entry.Lines[1]
			}
			if text == "" && translation == "" {
				continue
			}
			lines = append(lines, lyrics.Line{
				At:          time.Duration(entry.Time * float64(time.Second)),
				Text:        text,
				Translation: translation,
			})
		}
		if len(lines) > 0 {
			byID[whale.ID(song.ID)] = lines
		}
	}
	dir := a.ownLyricsDir()
	player.OwnLyrics = func(t netease.Track) []lyrics.Line {
		if lines := readOwnLyrics(dir, t); len(lines) > 0 {
			return lines
		}
		return byID[t.ID]
	}
}

// whaleStatsCache is the statistics of one filter, computed once and kept a
// moment: a frame has no reason to add up three hundred songs again.
type whaleStatsCache struct {
	key     string
	at      time.Time
	summary whale.Summary
	songs   []whale.Row
	lists   []whale.PlaylistRow
}
