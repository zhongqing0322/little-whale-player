package player

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"netease-music-mygo/internal/netease"
)

// A song from the listener's folder opens from its file, MP3 or FLAC,
// without being streamed or cached.
func TestLocalFileOpens(t *testing.T) {
	for _, name := range []string{"seek.mp3", "seek.flac"} {
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		p := &Player{}
		st, s, err := p.open(netease.Track{LocalPath: path, Duration: 1000}, "exhigh")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := strings.TrimPrefix(filepath.Ext(name), "."); st.Type != want {
			t.Errorf("%s opened as %q", name, st.Type)
		}
		buf := make([]float32, 4096)
		if n, _ := s.Read(buf); n == 0 {
			t.Errorf("%s decoded no samples", name)
		}
		s.Close()
	}
}

// A QQ track matched to an imported file decodes the original audio.bin locally.
func TestQQTrackUsesMatchedLocalFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "seek.flac"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "audio.bin")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p := &Player{LocalFile: func(t netease.Track) string {
		if t.QQID != 64 {
			return ""
		}
		return path
	}}
	st, stream, err := p.open(netease.Track{ID: -7, QQID: 64, Duration: 1000}, "standard")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if st.Path != path || st.Type != "flac" {
		t.Fatalf("opened audio as %+v", st)
	}
}
