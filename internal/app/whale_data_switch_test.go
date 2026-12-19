package app

import (
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDataSwitchDialogExplainsConsequencesAndCancelDoesNotChangePointer(t *testing.T) {
	root := t.TempDir()
	pointer := filepath.Join(root, "active-profile.txt")
	os.WriteFile(pointer, []byte("恢复-current"), 0600)
	a := newTestApp()
	a.wh.dataSwitch = whaleDataSwitch{open: true, name: "迁移副本", current: "本地歌曲 30 首 · 累计听歌 30 小时", target: "本地歌曲 13 首 · 累计听歌 18 小时"}
	screen := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.whaleDataSwitchDialog(c) }, 1000, 850)
	screen.Frame()
	screen.Advance(1000000000)
	screen.Frame()
	for _, text := range []string{"这不是合并操作", "当前资料", "准备改用的资料", "先备份，再切换", "取消，不切换", "30 小时", "18 小时"} {
		if !screen.HasText(text) {
			t.Fatal("missing consequence text", text)
		}
	}
	if err := screen.Click("取消，不切换"); err != nil {
		t.Fatal(err)
	}
	screen.Frame()
	a.confirmWhaleDataSwitch()
	raw, _ := os.ReadFile(pointer)
	if string(raw) != "恢复-current" || a.wh.dataSwitch.open {
		t.Fatal("cancel changed the active profile")
	}
}

func TestDataSummaryCountsWatchedSongsAndRefusesMissingProfile(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "Profile", "Library"), 0700)
	os.MkdirAll(filepath.Join(root, "Native"), 0700)
	os.WriteFile(filepath.Join(root, "Profile", "catalog.json"), []byte(`{"version":1,"playlists":[{"id":"one","name":"歌单"}]}`), 0600)
	os.WriteFile(filepath.Join(root, "Native", "local-music.json"), []byte(`[{},{}]`), 0600)
	summary, err := whaleDataSummary(root)
	if err != nil || !strings.Contains(summary, "本地歌曲 2 首") || !strings.Contains(summary, "本地歌单 1 个") {
		t.Fatal(summary, err)
	}
	if _, err := whaleDataSummary(filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing profile was offered as an empty valid library")
	}
}
