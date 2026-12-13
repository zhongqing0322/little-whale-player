package player

import (
	"io"
	"os"
)

// sniffAudio names the format of a file by its first bytes, for the files
// that have no useful extension: 小鲸鱼播放器 keeps its songs as audio.bin,
// whatever they hold.
func sniffAudio(f io.ReaderAt) string {
	var head [16]byte
	n, err := f.ReadAt(head[:], 0)
	if err != nil && n < 8 {
		return ""
	}
	switch {
	case string(head[:3]) == "ID3":
		return "mp3"
	case head[0] == 0xFF && (head[1] == 0xFB || head[1] == 0xF3 || head[1] == 0xF2 || head[1] == 0xFA):
		return "mp3"
	case string(head[:4]) == "fLaC":
		return "flac"
	case string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		return "wav"
	case string(head[:4]) == "OggS":
		return "ogg"
	case string(head[4:8]) == "ftyp":
		return "m4a"
	case string(head[:4]) == "FORM" && (string(head[8:12]) == "AIFF" || string(head[8:12]) == "AIFC"):
		return "aiff"
	case string(head[:4]) == "DSD ":
		return "dsf"
	}
	return ""
}

// audioFormat is the format of the file at path: its extension when that is
// one the player takes, else what its bytes say.
func audioFormat(f *os.File, ext string) string {
	if ext != "" {
		return ext
	}
	return sniffAudio(f)
}
