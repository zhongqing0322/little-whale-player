package app

import (
	"testing"
	"time"
)

// Fullscreen stays a real action in the proximity header, not an
// always-visible old titlebar button.
func TestNowPlayingHasFullScreenButton(t *testing.T) {
	a, tt, _ := coverApp(t)
	tt.Move(550, 400)
	settle(tt)
	if _, ok := tt.Find("全屏 (F11)"); ok {
		t.Fatal("fullscreen action remained in the idle old titlebar")
	}
	tt.Move(850, 6)
	settle(tt)
	if _, ok := tt.Find("全屏 (F11)"); !ok {
		t.Fatal("no real fullscreen action near the top edge")
	}
	if err := tt.Click("全屏 (F11)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.npFull {
		t.Fatal("fullscreen action did not affect window state")
	}
}

func TestNoOldFullScreenHintOnFirstEntryOrReopen(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.fullHintAt = time.Time{}
	for _, open := range []bool{true, false, true} {
		a.nowPlaying = open
		tt.Move(500, 350)
		tt.Advance(time.Second)
		tt.Frame()
		if tt.HasText("按 F11 全屏，Esc 退出") || tt.HasText("按 F11 全屏, Esc 退出") || tt.HasText("按 F11 全屏，Esc退出") {
			t.Fatal("the obsolete long first-run hint was rendered")
		}
		if open {
			if _, ok := tt.Find("返回"); ok {
				t.Fatal("default return should auto-hide")
			}
			tt.Move(32, 32)
			settle(tt)
			if r, ok := tt.Find("返回"); !ok || r.W <= 0 {
				t.Fatal("no actual return button on approach")
			}
		}
	}
}

// Following the system, the accent is the desktop's, and the app's red
// where the desktop has none; a color chosen is that color.
func TestChosenAccent(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	if got := a.chosenAccent(); got != "" {
		t.Fatalf("default accent %q, want the app's red", got)
	}
	a.settings.Accent = "#3D7BD9"
	if got := a.chosenAccent(); got != "#3D7BD9" {
		t.Fatalf("chosen accent %q", got)
	}
	a.settings.Accent = accentSystem
	if got := a.chosenAccent(); got != "" {
		t.Fatalf("system accent with none known: %q", got)
	}
	a.sysAccent = "#0078D4"
	if got := a.chosenAccent(); got != "#0078D4" {
		t.Fatalf("system accent %q", got)
	}
}

// Closing Now Playing leaves full screen.
func TestClosingNowPlayingLeavesFullScreen(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.npFull = true // as setNpFull would, with a window
	a.nowPlaying = false
	tt.Frame()
	if a.npFull {
		t.Fatal("still full screen with Now Playing closed")
	}
}
