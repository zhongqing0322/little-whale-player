package player

import (
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

// QQ returned word timings, but the player sent them to the NetEase parser.
func TestFetchQQLyricsKeepsWordTimingsAndTranslation(t *testing.T) {
	previous := qqLyricsOf
	t.Cleanup(func() { qqLyricsOf = previous })
	qqLyricsOf = func(track qqmusic.Track) (string, string, string, error) {
		if track.ID != 42 || track.MID != "exampleMID" {
			t.Fatalf("incorrect QQ song reference: %+v", track)
		}
		return "", "[00:01.00]Translation", "[1000,900]晚(1000,400)风(1400,500)", nil
	}
	lines, err := FetchLyrics(netease.Track{ID: -2, QQID: 42, QQMID: "exampleMID"}, nil)
	if err != nil || len(lines) != 1 {
		t.Fatalf("QQ lyrics = %+v, %v", lines, err)
	}
	line := lines[0]
	if line.Text != "晚风" || line.Translation != "Translation" || !line.Timed ||
		len(line.Words) != 2 || line.Words[1].Start != 1400*time.Millisecond {
		t.Fatalf("lost QQ timings or translation: %+v", line)
	}
}
