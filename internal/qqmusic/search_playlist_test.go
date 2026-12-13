package qqmusic

import (
	"encoding/json"
	"testing"
)

// Playlist search results retain the ID, source and metadata needed to open a real playlist.
func TestSearchResultsDecodeQQPlaylist(t *testing.T) {
	var rows []object
	err := json.Unmarshal([]byte(`[{"dissid":"172530","dissname":"测试歌单","logo":"https://y.gtimg.cn/a.jpg","song_count":23,"listennum":300,"creator":{"nick":"试听用户"}}]`), &rows)
	if err != nil {
		t.Fatal(err)
	}
	page := decodeSearchEntries(rows, SearchPlaylists, 28, SearchLite, 20, 0)
	if page.Len() != 1 || page.NextOffset != 20 {
		t.Fatalf("unexpected pagination: %+v", page)
	}
	p := page.Playlists[0]
	if p.ID != 172530 || p.Name != "测试歌单" || p.TrackCount != 23 || p.Creator.Nickname != "试听用户" {
		t.Fatalf("unexpected playlist: %+v", p)
	}
	var combined SearchResult
	combined.Append(page)
	if combined.Len() != 1 || combined.Source != SearchLite {
		t.Fatal("playlist page lost its provider or entries")
	}
}
