// Package whale reads 小鲸鱼播放器's own profile: the songs the Electron
// client saved, its playlists, and what it counted about listening.
//
// The profile is read, never written: the native app is a separate program
// with a separate data directory, and the old client keeps the real one.
package whale

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Song is one song of the profile's Library: a folder named by its UUID,
// holding the audio as audio.bin, the cover as cover.bin, and metadata.json.
type Song struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Duration float64 `json:"duration"` // seconds, as the client stored it
	Created  int64   `json:"created"`  // milliseconds since the epoch
	Audio    string  `json:"audio"`
	Cover    string  `json:"cover"`
	Mime     string  `json:"mime"`
	Lyrics   []Lyric `json:"lyrics"`
}

// Lyric is one timestamped line of a song's lyrics, as metadata.json keeps
// them: a time in seconds, and the lines shown from it.
type Lyric struct {
	Time  float64  `json:"time"`
	Lines []string `json:"lines"`
}

// Recent is a song played, and when.
type Recent struct {
	ID       string `json:"id"`
	PlayedAt int64  `json:"playedAt"`
}

// Playlist is a playlist the client kept, its songs by their UUIDs.
type Playlist struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Created  int64    `json:"created"`
	TrackIDs []string `json:"trackIds"`
}

// Catalog is catalog.json: what the listener liked, played and made.
type Catalog struct {
	Favorites         []string          `json:"favorites"`
	Recent            []Recent          `json:"recent"`
	Playlists         []Playlist        `json:"playlists"`
	Covers            map[string]string `json:"covers"` // "local:<id>" to a data: URL
	ModuleOrder       []string          `json:"moduleOrder"`
	PlaylistOrder     []string          `json:"playlistOrder"`
	RemovedTrackIDs   []string          `json:"removedTrackIds,omitempty"`
	RemovedLocalPaths []string          `json:"removedLocalPaths,omitempty"`
}

// Library is a whole profile, read.
type Library struct {
	Root    string
	Songs   []Song
	ByID    map[string]Song
	Catalog Catalog
	// Warnings say what could not be read, for the page to say in place of
	// the songs it is missing.
	Warnings []string
}

// Root is the profile directory of the client: its Profile folder, holding
// Library and catalog.json.
func Root(profile string) string { return filepath.Join(profile, "Profile") }

// Load reads the profile at dir (the .deepseek-cover-player directory, or
// its Profile folder), its songs oldest first as the client lists them.
func Load(dir string) (*Library, error) {
	base := dir
	if _, err := os.Stat(filepath.Join(base, "Library")); err != nil {
		alt := filepath.Join(base, "Profile")
		if _, err := os.Stat(filepath.Join(alt, "Library")); err == nil {
			base = alt
		}
	}
	lib := &Library{Root: base, ByID: map[string]Song{}}
	lib.Catalog = readCatalog(filepath.Join(base, "catalog.json"))
	entries, err := os.ReadDir(filepath.Join(base, "Library"))
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("曲库目录无法读取：%w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || !isUUID(entry.Name()) || slices.Contains(lib.Catalog.RemovedTrackIDs, entry.Name()) {
			continue
		}
		song, err := readSong(base, entry.Name())
		if err != nil {
			lib.Warnings = append(lib.Warnings, entry.Name()+": "+err.Error())
			continue
		}
		lib.Songs = append(lib.Songs, song)
		lib.ByID[song.ID] = song
	}
	sort.SliceStable(lib.Songs, func(i, j int) bool { return lib.Songs[i].Created < lib.Songs[j].Created })
	return lib, nil
}

func readSong(base, id string) (Song, error) {
	dir := filepath.Join(base, "Library", id)
	raw, err := os.ReadFile(filepath.Join(dir, "metadata.json"))
	if err != nil {
		return Song{}, errors.New("缺少 metadata.json")
	}
	var meta struct {
		ID         string  `json:"id"`
		Title      string  `json:"title"`
		Filename   string  `json:"filename"`
		Vocalist   string  `json:"vocalist"`
		TagArtist  string  `json:"tagArtist"`
		Artist     string  `json:"artist"`
		Album      string  `json:"album"`
		Duration   float64 `json:"duration"`
		Created    float64 `json:"created"` // 有的歌曲存的是小数毫秒
		Mime       string  `json:"mime"`
		Lyrics     []Lyric `json:"lyrics"`
		MissingOne bool    `json:"-"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return Song{}, errors.New("metadata.json 格式无效")
	}
	audio := filepath.Join(dir, "audio.bin")
	info, err := os.Stat(audio)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return Song{}, errors.New("缺少 audio.bin")
	}
	cover := filepath.Join(dir, "cover.bin")
	if _, err := os.Stat(cover); err != nil {
		cover = ""
	}
	title := strings.TrimSpace(meta.Title)
	if title == "" {
		title = strings.TrimSuffix(meta.Filename, filepath.Ext(meta.Filename))
	}
	if title == "" {
		title = "未命名歌曲"
	}
	artist := firstNonEmpty(meta.Artist, meta.TagArtist, meta.Vocalist, "未知歌手")
	album := strings.TrimSpace(meta.Album)
	if album == "" {
		album = "未知专辑"
	}
	return Song{
		ID:       id,
		Title:    title,
		Artist:   artist,
		Album:    album,
		Duration: meta.Duration,
		Created:  int64(meta.Created),
		Audio:    audio,
		Cover:    cover,
		Mime:     meta.Mime,
		Lyrics:   meta.Lyrics,
	}, nil
}

func readCatalog(path string) Catalog {
	out := Catalog{Covers: map[string]string{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	var value struct {
		Favorites         []string `json:"favorites"`
		Recent            []Recent `json:"recent"`
		Playlists         []Playlist
		RemovedTrackIDs   []string `json:"removedTrackIds"`
		RemovedLocalPaths []string `json:"removedLocalPaths"`
		Personalization   struct {
			Covers        map[string]string `json:"covers"`
			ModuleOrder   []string          `json:"moduleOrder"`
			PlaylistOrder []string          `json:"playlistOrder"`
		} `json:"personalization"`
	}
	if json.Unmarshal(raw, &value) != nil {
		return out
	}
	out.Favorites = value.Favorites
	out.Recent = value.Recent
	out.Playlists = value.Playlists
	out.RemovedTrackIDs = value.RemovedTrackIDs
	out.RemovedLocalPaths = value.RemovedLocalPaths
	out.Covers = value.Personalization.Covers
	out.ModuleOrder = value.Personalization.ModuleOrder
	out.PlaylistOrder = value.Personalization.PlaylistOrder
	if out.Covers == nil {
		out.Covers = map[string]string{}
	}
	return out
}

// Song returns the song of id.
func (l *Library) Song(id string) (Song, bool) {
	s, ok := l.ByID[id]
	return s, ok
}

// Playlists returns the playlists in the order the listener put them, then
// those the order never named, as the client shows them.
func (l *Library) Playlists() []Playlist {
	rank := make(map[string]int, len(l.Catalog.PlaylistOrder))
	for i, id := range l.Catalog.PlaylistOrder {
		rank[id] = i
	}
	out := append([]Playlist(nil), l.Catalog.Playlists...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, iok := rank[out[i].ID]
		rj, jok := rank[out[j].ID]
		if iok != jok {
			return iok
		}
		if iok && ri != rj {
			return ri < rj
		}
		return out[i].Created < out[j].Created
	})
	return out
}

// Playlist returns the playlist of id.
func (l *Library) Playlist(id string) (Playlist, bool) {
	for _, p := range l.Catalog.Playlists {
		if p.ID == id {
			return p, true
		}
	}
	return Playlist{}, false
}

// SongsOf lists the songs of ids, those the profile has, in that order.
func (l *Library) SongsOf(ids []string) []Song {
	out := make([]Song, 0, len(ids))
	for _, id := range ids {
		if s, ok := l.ByID[id]; ok {
			out = append(out, s)
		}
	}
	return out
}

// Favorites lists the songs the listener liked, newest liked first is not
// known to the client either: it keeps a set, listed as the songs come.
func (l *Library) Favorites() []Song {
	return l.SongsOf(l.Catalog.Favorites)
}

// RecentlyPlayed lists the songs played lately, the last first, once each.
func (l *Library) RecentlyPlayed() []Song {
	seen := map[string]bool{}
	out := make([]Song, 0, len(l.Catalog.Recent))
	for _, r := range l.Catalog.Recent {
		if seen[r.ID] {
			continue
		}
		s, ok := l.ByID[r.ID]
		if !ok {
			continue
		}
		seen[r.ID] = true
		out = append(out, s)
	}
	return out
}

// CoverOf returns the playlist's own cover (a data: URL) if the listener
// set one, else the cover of its first song that has one.
func (l *Library) CoverOf(playlistID string) string {
	if url := l.Catalog.Covers["local:"+playlistID]; url != "" {
		return url
	}
	if p, ok := l.Playlist(playlistID); ok {
		for _, id := range p.TrackIDs {
			if s, ok := l.ByID[id]; ok && s.Cover != "" {
				return s.Cover
			}
		}
	}
	return ""
}

// ID converts a song's UUID to the number the player and the lists use: a
// stable, negative int64, so it never looks like a NetEase song ID.
func ID(uuid string) int64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(uuid); i++ {
		h ^= uint64(uuid[i])
		h *= 1099511628211
	}
	// Keep the top bit clear and the sign negative.
	return -int64(h&0x3fffffffffffffff) - 1
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return false
			}
		}
	}
	return true
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// milliseconds parses a number that may be kept as a JSON number or string.
func milliseconds(value json.RawMessage) int64 {
	if len(value) == 0 {
		return 0
	}
	var n float64
	if json.Unmarshal(value, &n) == nil {
		return int64(n)
	}
	var s string
	if json.Unmarshal(value, &s) == nil {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			return int64(v)
		}
	}
	return 0
}
