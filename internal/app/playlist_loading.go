package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

const providerPlaylistCacheAge = 5 * time.Minute

type playlistLoadingState struct {
	loading, refreshing bool
	received, total     int
	err                 string
}

// A background refresh may shrink or reorder a playlist. Keep the previous
// complete view until that refresh is complete, rather than showing a mix.
func showPlaylistProgress(before, next []netease.Track, complete bool) bool {
	if complete || len(before) == 0 {
		return true
	}
	if len(next) < len(before) {
		return false
	}
	for i := range before {
		if keyOfTrack(&before[i]) != keyOfTrack(&next[i]) {
			return false
		}
	}
	return true
}

func playlistProgressMeta(total, shown int, s playlistLoadingState) string {
	meta := whaleSongCount(max(total, shown))
	if s.loading {
		if s.refreshing {
			meta += " · 正在更新"
		} else if s.received > 0 {
			meta += fmt.Sprintf(" · 已读取 %d 首", s.received)
		}
	}
	return meta
}

func (a *app) playlistLoadingFooter(c *ui.Context, s playlistLoadingState, noun string, retry func()) {
	if !s.loading && s.err == "" {
		return
	}
	ui.Column(c).Padding(16).Gap(8).AlignItems(ui.Center).Children(func() {
		message := "正在读取" + noun + "…"
		if s.refreshing {
			message = "正在更新" + noun + "，现有歌曲仍可播放…"
		} else if s.received > 0 {
			message = "正在补齐其余歌曲…"
		}
		if s.err != "" {
			message = s.err
		}
		ui.Text(c, message).FontSize(12).TextColor(a.pal.muted)
		if s.err != "" && retry != nil && ui.Button(c.Key("playlist-load-retry"), "重试").Clicked() {
			retry()
		}
	})
}
