package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"netease-music-mygo/internal/lyrics"
)

// copyWhaleSidecar keeps the LRC next to audio.bin, where local playback
// already looks for it. Manual lyrics still take precedence there.
func copyWhaleSidecar(audioPath, songDir string) (bool, error) {
	source := strings.TrimSuffix(audioPath, filepath.Ext(audioPath)) + ".lrc"
	data, err := os.ReadFile(source)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err == nil {
		data, err = lyrics.DecodeFileText(data)
	}
	if err == nil && len(lyrics.FromText(string(data))) == 0 {
		err = errors.New("没有能识别的歌词")
	}
	if err == nil {
		dest := filepath.Join(songDir, "audio.lrc")
		err = os.WriteFile(dest, data, 0600)
		if err != nil {
			_ = os.Remove(dest)
		}
	}
	if err != nil {
		return false, fmt.Errorf("%s：%w", filepath.Base(source), err)
	}
	return true, nil
}
