package app

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	textunicode "golang.org/x/text/encoding/unicode"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/whale"
)

// Imported songs with the same base name in different source folders keep
// their own lyrics through migration, and a manually selected LRC can override them.
func TestWhaleImportMatchesAndKeepsSidecar(t *testing.T) {
	root := t.TempDir()
	previousProfile, previousOwnLyrics := candidateProfile, player.OwnLyrics
	t.Cleanup(func() {
		candidateProfile, player.OwnLyrics = previousProfile, previousOwnLyrics
	})
	candidateProfile = filepath.Join(root, "profile")
	if err := os.MkdirAll(filepath.Join(candidateProfile, "Profile", "Library"), 0700); err != nil {
		t.Fatal(err)
	}
	save := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	type fixture struct {
		dir, text string
		utf16     bool
	}
	cases := []fixture{{"one", "第一首歌词", false}, {"two", "第二首歌词", true}, {"three", "", false}}
	wav := []byte("RIFF")
	wav = binary.LittleEndian.AppendUint32(wav, 38)
	wav = append(wav, []byte("WAVEfmt ")...)
	wav = binary.LittleEndian.AppendUint32(wav, 16)
	wav = binary.LittleEndian.AppendUint16(wav, 1)
	wav = binary.LittleEndian.AppendUint16(wav, 1)
	wav = binary.LittleEndian.AppendUint32(wav, 44100)
	wav = binary.LittleEndian.AppendUint32(wav, 88200)
	wav = binary.LittleEndian.AppendUint16(wav, 2)
	wav = binary.LittleEndian.AppendUint16(wav, 16)
	wav = append(wav, []byte("data")...)
	wav = binary.LittleEndian.AppendUint32(wav, 2)
	wav = append(wav, 0, 0)
	for _, tc := range cases {
		source := filepath.Join(root, tc.dir)
		if err := os.Mkdir(source, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(source, "同名歌曲.wav")
		save(path, wav)
		if tc.text != "" {
			data := []byte("[00:01.50]" + tc.text + "\n")
			if tc.utf16 {
				var err error
				data, err = textunicode.UTF16(textunicode.LittleEndian, textunicode.UseBOM).NewEncoder().Bytes(data)
				if err != nil {
					t.Fatal(err)
				}
			}
			save(filepath.Join(source, "同名歌曲.lrc"), data)
		}
		save(filepath.Join(source, "不同名.lrc"), []byte("[00:00]不该匹配"))
		matched, lyricErr, importErr := importWhaleSong(path)
		if importErr != nil || lyricErr != nil || matched != (tc.text != "") {
			t.Fatalf("%s matched %v, lyric error %v, import error %v", tc.dir, matched, lyricErr, importErr)
		}
	}
	moved := filepath.Join(root, "restored")
	if _, err := whale.MigrateSnapshot(candidateProfile, moved); err != nil {
		t.Fatal(err)
	}
	lib, err := whale.Load(moved)
	if err != nil || len(lib.Songs) != 3 {
		t.Fatalf("restored library: %v, %v", lib, err)
	}
	a := newTestApp()
	a.settings.path = filepath.Join(moved, "Native", "settings.json")
	a.wh.lib = lib
	a.installWhaleLyrics()
	seen := make(map[string]int)
	var override netease.Track
	for _, song := range lib.Songs {
		tr := whaleTrack(song)
		lines, err := player.FetchLyrics(tr, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) == 0 {
			seen[""]++
			continue
		}
		if len(lines) != 1 || lines[0].At != 1500*time.Millisecond {
			t.Fatalf("unexpected lyrics: %+v", lines)
		}
		seen[lines[0].Text]++
		if lines[0].Text == "第一首歌词" {
			override = tr
		}
	}
	for _, tc := range cases {
		if seen[tc.text] != 1 {
			t.Fatalf("bad matches: %v", seen)
		}
	}
	manual := filepath.Join(root, "manual.lrc")
	save(manual, []byte("[00:02]手动歌词"))
	if msg, ok := keepOwnLyrics(a.ownLyricsDir(), override, manual); !ok {
		t.Fatal(msg)
	}
	lines, err := player.FetchLyrics(override, nil)
	if err != nil || len(lines) != 1 || lines[0].Text != "手动歌词" {
		t.Fatalf("manual lyric did not override sidecar: %+v, %v", lines, err)
	}
}
