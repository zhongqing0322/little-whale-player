package player

import (
	"os"
	"path/filepath"
	"testing"
)

// 小鲸鱼播放器 keeps a song's audio as audio.bin: no extension says what it
// is, and the player must still play it.
func TestOpenLocalSniffsExtensionlessAudio(t *testing.T) {
	for _, name := range []string{"seek.mp3", "seek.flac"} {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "audio.bin")
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		st, s, err := openLocal(path, 1000)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		defer s.Close()
		want := "mp3"
		if filepath.Ext(name) == ".flac" {
			want = "flac"
		}
		if st.Type != want {
			t.Fatalf("%s 识别为 %q，想要 %q", name, st.Type, want)
		}
	}
}

func TestSniffAudio(t *testing.T) {
	cases := []struct {
		head []byte
		want string
	}{
		{[]byte("ID3\x04\x00\x00\x00\x00\x00\x00\x00\x00"), "mp3"},
		{[]byte{0xFF, 0xFB, 0x90, 0x00, 0, 0, 0, 0, 0, 0, 0, 0}, "mp3"},
		{[]byte("fLaC\x00\x00\x00\x22"), "flac"},
		{[]byte("RIFF\x24\x00\x00\x00WAVEfmt "), "wav"},
		{[]byte("\x00\x00\x00\x20ftypM4A "), "m4a"},
		{[]byte("FORM\x00\x00\x00\x00AIFF"), "aiff"},
		{[]byte("DSD \x1c\x00\x00\x00"), "dsf"},
		{[]byte("no audio here at all"), ""},
	}
	for _, c := range cases {
		f, err := os.CreateTemp(t.TempDir(), "head")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(c.head); err != nil {
			t.Fatal(err)
		}
		if got := sniffAudio(f); got != c.want {
			t.Errorf("% x: 识别为 %q，想要 %q", c.head, got, c.want)
		}
		f.Close()
	}
}
