package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

func TestCloudPlaylistButtonsShareLayout(t *testing.T) {
	name := qqName
	qqName = "验证账号"
	t.Cleanup(func() { qqName = name })
	for _, layout := range []struct {
		w, h int
		dark bool
	}{{1180, 780, false}, {880, 640, true}} {
		var neteaseButtons map[string]ui.Rect
		for _, qq := range []bool{false, true} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.motion = motionOff
			a.qql.loaded = true
			provider := "netease"
			if qq {
				provider = "qq"
				a.route = route{page: pageQQPlaylist, id: 123}
				a.qql.openID, a.qql.openName, a.qql.tracksIn = 123, "测试歌单", true
				a.qql.tracks = []qqmusic.Track{{ID: 41, Name: "测试歌曲", Duration: 190000}}
			} else {
				a.route = route{page: pagePlaylist, id: 123}
				a.playlists = map[int64]*netease.Playlist{123: {
					ID: 123, Name: "测试歌单",
					Tracks: []netease.Track{{ID: 41, Name: "测试歌曲", Duration: 190000}},
				}}
			}
			screen := ui.NewTester(a.view, layout.w, layout.h)
			screen.SetDark(layout.dark)
			screen.SetPreferences(ui.Preferences{ReduceMotion: true})
			screen.Advance(time.Second)
			screen.Frame()
			buttons := make(map[string]ui.Rect)
			for _, label := range []string{"播放", "随机播放"} {
				rect, ok := screen.Find(label)
				if !ok || rect.H < 32 || rect.W < 32 {
					t.Fatalf("%s %d: missing or undersized %q: %+v", provider, layout.w, label, rect)
				}
				buttons[label] = rect
				if qq && rect != neteaseButtons[label] {
					t.Errorf("%d: %q QQ bounds %+v, NetEase bounds %+v", layout.w, label, rect, neteaseButtons[label])
				}
			}
			if !qq {
				neteaseButtons = buttons
			}
			if dir := os.Getenv("NM_FRAMES"); dir != "" {
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("playlist-%s-%d.png", provider, layout.w)))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, screen.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestQQPlaylistBatchUsesSharedMenuAndQueueActions(t *testing.T) {
	name := qqName
	qqName = "验证账号"
	t.Cleanup(func() { qqName = name })
	a := newTestApp()
	a.motion = motionOff
	a.route = route{page: pageQQPlaylist, id: 123}
	a.qql = qqLib{loaded: true, openID: 123, openName: "测试歌单", tracksIn: true,
		tracks: []qqmusic.Track{{ID: 41, Name: "测试歌曲", Duration: 190000}}}
	screen := ui.NewTester(a.view, 1180, 780)
	screen.SetPreferences(ui.Preferences{ReduceMotion: true})
	screen.Frame()
	if err := screen.Click("更多"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if err := screen.Click("批量操作"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	if !a.songsBatchActive() {
		t.Fatal("the playlist menu did not enter batch selection")
	}
	if !screen.HasText("加入队列") || !screen.HasText("下一首播放") || slices.Contains(screen.Texts(), "下载") {
		t.Fatalf("unexpected QQ batch actions: %v", screen.Texts())
	}
}
