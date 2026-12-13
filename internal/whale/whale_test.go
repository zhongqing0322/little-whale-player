package whale

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// write makes the file at path with value as its JSON.
func write(t *testing.T, path string, value any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// profile makes a profile of two songs, a playlist and a favourite.
func profile(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	base := filepath.Join(root, "Profile")
	first := "11111111-1111-4111-8111-111111111111"
	second := "22222222-2222-4222-8222-222222222222"
	write(t, filepath.Join(base, "Library", first, "metadata.json"), map[string]any{
		"id": first, "title": "第一首", "duration": 200.0, "created": 10, "mime": "audio/mpeg", "tagArtist": "甲",
	})
	write(t, filepath.Join(base, "Library", second, "metadata.json"), map[string]any{
		"id": second, "title": "第二首", "duration": 100.0, "created": 20, "mime": "audio/wav", "vocalist": "乙",
		"lyrics": []map[string]any{{"time": 1.5, "lines": []string{"一句"}}},
	})
	for _, id := range []string{first, second} {
		dir := filepath.Join(base, "Library", id)
		if err := os.WriteFile(filepath.Join(dir, "audio.bin"), []byte("audio"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "cover.bin"), []byte("cover"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(base, "catalog.json"), map[string]any{
		"favorites": []string{second},
		"recent":    []map[string]any{{"id": second, "playedAt": 3}, {"id": first, "playedAt": 2}, {"id": second, "playedAt": 1}},
		"playlists": []map[string]any{{"id": "pl-1", "name": "歌单", "created": 1, "trackIds": []string{first, "missing"}}},
		"personalization": map[string]any{
			"playlistOrder": []string{"pl-1"},
			"covers":        map[string]string{"local:pl-1": "data:image/png;base64,AA"},
		},
	})
	write(t, filepath.Join(root, "listening-stats.v1.json"), map[string]any{
		"version": 1, "startedAt": time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).UnixMilli(),
		"days": map[string]any{
			"2026-12-08": map[string]any{"tracks": map[string]any{
				"local:" + first:  map[string]any{"id": first, "source": "local", "title": "第一首", "artist": "甲", "ms": 600000.0},
				"local:" + second: map[string]any{"id": second, "source": "local", "title": "第二首", "artist": "乙", "ms": 50000.0},
				"netease:X":       map[string]any{"id": "X", "source": "netease", "title": "云", "artist": "丙", "ms": 40000.0},
			}},
			"2026-12-09": map[string]any{"tracks": map[string]any{
				"local:" + first: map[string]any{"id": first, "source": "local", "title": "第一首", "artist": "甲", "ms": 400000.0},
			}},
		},
	})
	write(t, filepath.Join(root, "play-counts.v1.json"), map[string]any{
		"version": 1, "startedAt": 1,
		"durations": map[string]any{
			"local:" + first:  map[string]any{"id": first, "source": "local", "title": "第一首", "artist": "甲", "duration": 200.0},
			"local:" + second: map[string]any{"id": second, "source": "local", "title": "第二首", "artist": "乙", "duration": 100.0},
		},
		"days": map[string]any{
			"2026-12-08": map[string]any{"playlists": map[string]any{
				"local:pl-1": map[string]any{"id": "pl-1", "source": "local", "title": "歌单", "tracks": map[string]any{
					"local:" + first:  map[string]any{"id": first, "source": "local", "title": "第一首", "artist": "甲", "ms": 600000.0},
					"local:" + second: map[string]any{"id": second, "source": "local", "title": "第二首", "artist": "乙", "ms": 50000.0},
				}},
			}},
		},
	})
	return root
}

func TestLoadReadsSongsAndCatalog(t *testing.T) {
	lib, err := Load(profile(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Songs) != 2 {
		t.Fatalf("歌曲数 = %d，想要 2", len(lib.Songs))
	}
	if lib.Songs[0].Title != "第一首" || lib.Songs[0].Artist != "甲" {
		t.Fatalf("第一首 = %+v", lib.Songs[0])
	}
	if lib.Songs[1].Artist != "乙" {
		t.Fatalf("歌手应回退到 vocalist：%q", lib.Songs[1].Artist)
	}
	if lib.Songs[1].Cover == "" {
		t.Fatal("封面应被找到")
	}
	if len(lib.Favorites()) != 1 || lib.Favorites()[0].Title != "第二首" {
		t.Fatalf("收藏 = %+v", lib.Favorites())
	}
	if got := lib.RecentlyPlayed(); len(got) != 2 {
		t.Fatalf("最近播放去重后 = %d，想要 2", len(got))
	}
	pls := lib.Playlists()
	if len(pls) != 1 || pls[0].Name != "歌单" {
		t.Fatalf("歌单 = %+v", pls)
	}
	if got := lib.SongsOf(pls[0].TrackIDs); len(got) != 1 {
		t.Fatalf("歌单里缺的歌曲应被跳过，得到 %d", len(got))
	}
	if lib.CoverOf("pl-1") != "data:image/png;base64,AA" {
		t.Fatal("歌单自定义封面应优先")
	}
}

func TestIDsAreStableAndNegative(t *testing.T) {
	id := "c557caed-0000-4000-8000-000000000000"
	first, second := ID(id), ID(id)
	if first != second {
		t.Fatal("同一个 UUID 必须得到同一个 ID")
	}
	if first >= 0 {
		t.Fatalf("本地歌曲 ID 应为负数，得到 %d", first)
	}
	if ID("c557caed-0000-4000-8000-000000000001") == first {
		t.Fatal("不同 UUID 不应撞号")
	}
}

func TestPlaysFollowTheClientRule(t *testing.T) {
	// 1,000,000 ms of a 200 s song is 5 plays; 0.4 of a play shows as 0.
	if got := FormatPlays(EquivalentPlays(1_000_000, 200)); got != "5" {
		t.Fatalf("5 次，得到 %q", got)
	}
	if got := FormatPlays(EquivalentPlays(79_000, 200)); got != "0" {
		t.Fatalf("不足一次应显示 0，得到 %q", got)
	}
	if got := FormatPlays(EquivalentPlays(200_000, 200)); got != "1" {
		t.Fatalf("1.0 次，得到 %q", got)
	}
	if got := FormatPlays(EquivalentPlays(150_000, 200)); got != "0" {
		t.Fatalf("0.75 次不足一次，应为 0，得到 %q", got)
	}
	if got := FormatPlays(EquivalentPlays(280_000, 200)); got != "1" {
		t.Fatalf("1.4 次应四舍五入到 1，得到 %q", got)
	}
	if got := FormatPlays(EquivalentPlays(60_000, 0)); got != "—" {
		t.Fatalf("时长未知应显示 —，得到 %q", got)
	}
	if got := FormatPlays(1234); got != "1,234" {
		t.Fatalf("千分位，得到 %q", got)
	}
}

func TestStatsCountsBothFiles(t *testing.T) {
	root := profile(t)
	lib, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	s := LoadStats(root)
	first := "11111111-1111-4111-8111-111111111111"
	second := "22222222-2222-4222-8222-222222222222"
	s.SetDuration(SourceLocal, first, lib.ByID[first].Duration)
	s.SetDuration(SourceLocal, second, lib.ByID[second].Duration)

	if got := s.ListenedMS(SourceLocal, first); got != 1_000_000 {
		t.Fatalf("第一首共听 %v ms", got)
	}
	if got := s.Plays(SourceLocal, first); got != 5 {
		t.Fatalf("第一首 5 次，得到 %v", got)
	}
	if got, known := s.PlaylistPlays(SourceLocal, "pl-1"); !known || got != 3.5 {
		t.Fatalf("歌单 3.5 次，得到 %v known=%v", got, known)
	}
	if got := s.TotalPlays(); got != 5.5 {
		t.Fatalf("总次数 5.5，得到 %v", got)
	}
}

func TestSummaryFiltersByRangeAndSource(t *testing.T) {
	root := profile(t)
	s := LoadStats(root)
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)

	all := s.Summary(Range{Source: "all"}, now)
	if all.TotalMS != 1_090_000 {
		t.Fatalf("总时长 = %v", all.TotalMS)
	}
	if all.LocalMS != 1_050_000 || all.NetMS != 40_000 {
		t.Fatalf("本地 %v 网易云 %v", all.LocalMS, all.NetMS)
	}
	if all.ListenedDays != 2 || all.TrackCount != 3 {
		t.Fatalf("收听日 %d 歌曲 %d", all.ListenedDays, all.TrackCount)
	}
	// 从开始计数到今天的每一列，没有听的日子也在其中。
	if len(all.Trend) != 9 || all.Monthly {
		t.Fatalf("趋势 %d 列，monthly=%v", len(all.Trend), all.Monthly)
	}
	if all.Trend[7].Date != "2026-12-08" || all.Trend[7].LocalMS != 650_000 {
		t.Fatalf("12-08 的列 = %+v", all.Trend[7])
	}
	if len(all.Top) != 3 || all.Top[0].ID != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("排行 = %+v", all.Top)
	}

	local := s.Summary(Range{Days: 1, Source: SourceLocal}, now)
	if local.TotalMS != 400_000 || local.NetMS != 0 {
		t.Fatalf("只看今天本地 = %+v", local)
	}

	if got := s.PlaylistRanking(Range{Source: "all"}, now); len(got) != 1 || FormatPlays(got[0].Count) != "4" {
		t.Fatalf("歌单排行 = %+v", got)
	}
}

func TestUnknownDurationHasNoPlaylistCount(t *testing.T) {
	root := profile(t)
	// Forget the second song's length: the playlist's count becomes unknown,
	// as the client shows it, rather than a number that is too high.
	path := filepath.Join(root, "play-counts.v1.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	delete(file["durations"].(map[string]any), "local:22222222-2222-4222-8222-222222222222")
	write(t, path, file)

	s := LoadStats(root)
	if _, known := s.PlaylistPlays(SourceLocal, "pl-1"); known {
		t.Fatal("有一首时长未知时，歌单次数应不可确定")
	}
}
