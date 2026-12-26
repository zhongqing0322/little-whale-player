package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// Tab labels are also ordinary words (the Monet background source
// chip reads "封面"). Tester.Find returns the first text match even
// when that source chip is offscreen. Use the unique, visible segmented
// track and its actual equal-width cells, preserving native hit testing.
func immersiveTabRect(t *testing.T, tt *ui.Tester, index int) ui.Rect {
	t.Helper()
	track, ok := tt.Find("播放面板选项")
	if !ok || track.W < 80 || track.H < 24 || index < 0 || index > 3 {
		t.Fatalf("missing visible segmented tab dock: %+v", track)
	}
	width := (track.W - 12) / 4
	return ui.Rect{X: track.X + 3 + float32(index)*(width+2), Y: track.Y + 3, W: width, H: track.H - 6}
}

func immersiveClickTab(t *testing.T, tt *ui.Tester, a *app, index int) {
	t.Helper()
	r := immersiveTabRect(t, tt, index)
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	immersiveSettle(tt)
	st := &a.more.npImmersive
	if !st.panelOpen || st.tab != index {
		t.Fatalf("actual tab click %d at %+v selected %d panel=%v", index, r, st.tab, st.panelOpen)
	}
}

func TestImmersiveChromeTransportAndPanel(t *testing.T) {
	for _, tc := range []struct {
		w, h                int
		wall, dark, reduced bool
	}{
		{1267, 776, false, false, false},
		{880, 580, true, true, true},
	} {
		t.Run(fmt.Sprintf("%dx%d", tc.w, tc.h), func(t *testing.T) {
			a, tracks := immersiveTestApp(t, tc.wall, immersiveTestLines(), true)
			tt := immersiveStart(t, a, tc.w, tc.h, tc.dark, tc.reduced)
			st, pl := &a.more.npImmersive, a.pl
			w, h := float32(tc.w), float32(tc.h)
			bottom := float32(32)
			if tc.w < 944 {
				bottom = 16
			}
			checkAnchor := func(expanded bool) {
				t.Helper()
				r := st.dockBox
				wantW, wantH := foliaPlaybackDockSize(w, st.compact, expanded)
				if abs32(r.X+r.W/2-w/2) > 1 || abs32(r.Y+r.H-(h-bottom)) > 1 || abs32(r.W-wantW) > 1 || abs32(r.H-wantH) > 1 {
					t.Fatalf("Still dock lost viewport anchor expanded=%v rect=%+v want=%.1fx%.1f bottom=%.1f", expanded, r, wantW, wantH, bottom)
				}
			}
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatalf("real click %s: %v", label, err)
				}
				immersiveSettle(tt)
			}
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok || r.W <= 0 || r.H <= 0 {
					t.Fatalf("missing %s", label)
				}
				return r
			}
			if st.panelOpen || !st.dockOpen {
				t.Fatalf("Folia pauses automatically expose transport: panel=%v dock=%v", st.panelOpen, st.dockOpen)
			}
			checkAnchor(true)
			// Alt+P is an explicit keyboard collapse even in the paused
			// state; hovering back into the capsule reopens it.
			tt.Key(ui.Alt, ui.KeyP)
			immersiveSettle(tt)
			checkAnchor(false)
			immersiveShot(t, tt, fmt.Sprintf("chrome-%d-closed", tc.w))
			tt.Move(w/2, h-3)
			immersiveSettle(tt)
			if !st.dockOpen {
				t.Fatal("automatic proximity did not expand Still dock")
			}
			checkAnchor(true)
			immersiveShot(t, tt, fmt.Sprintf("chrome-%d-expanded", tc.w))
			// The actual seek thumb follows a held drag. The deck must
			// stay expanded away from its hotspot until release.
			scrub := find("播放进度")
			revision := pl.SeekRevision
			tt.Press(scrub.X+scrub.W*.42, scrub.Y+scrub.H/2)
			tt.Move(scrub.X+scrub.W*.63, h*.47)
			tt.Advance(time.Second)
			tt.Frame()
			if !a.npScrub.held || !st.dockOpen {
				t.Fatal("drag released the dock while seeking")
			}
			tt.Release(scrub.X+scrub.W*.63, h*.47)
			tt.Advance(2 * time.Millisecond)
			tt.Frame()
			immersiveSettle(tt)
			if a.npScrub.held || !st.dockOpen || pl.SeekRevision <= revision || pl.Playing() {
				t.Fatalf("seek or automatic collapse failed: held=%v open=%v revision=%d -> %d playing=%v", a.npScrub.held, st.dockOpen, revision, pl.SeekRevision, pl.Playing())
			}
			checkAnchor(true)
			// A real right-hand handle mounts the nonmodal sheet.
			click("展开播放面板")
			if !st.panelOpen || st.tab != npImmersiveControls {
				t.Fatal("right handle did not open control tab")
			}
			tabs := []string{"封面", "控制", "队列", "歌词"}
			baseY := map[string]float32{}
			for i, label := range tabs {
				r := immersiveTabRect(t, tt, i)
				baseY[label] = r.Y
			}
			immersiveShot(t, tt, fmt.Sprintf("chrome-%d-controls", tc.w))
			// These are the existing player settings, not just labels.
			vol := find("音量")
			tt.ClickAt(vol.X+vol.W*.37, vol.Y+vol.H/2)
			immersiveSettle(tt)
			if a.volume < .2 || a.volume > .6 {
				t.Fatalf("volume slider not updated: %.2f", a.volume)
			}
			oldMode := pl.Mode()
			click("播放顺序：" + oldMode.Name())
			if pl.Mode() != player.PlayMode((int(oldMode)+1)%4) {
				t.Fatal("play order did not change")
			}
			click("歌曲过渡")
			click("淡入淡出")
			if a.settings.transition() != transitionFade {
				t.Fatal("real crossfade setting did not update")
			}
			click("音质")
			if !a.settingsView.open || a.settingsView.tab != settingsPlayback {
				t.Fatal("local audio quality did not open original playback settings")
			}
			tt.Key(0, ui.KeyEscape)
			immersiveSettle(tt)
			if a.settingsView.open || !st.panelOpen {
				t.Fatal("closing playback settings also dismissed companion")
			}
			immersiveClickTab(t, tt, a, npImmersiveCover)
			if st.tab != npImmersiveCover {
				t.Fatal("cover tab did not select")
			}
			find("专辑封面")
			immersiveShot(t, tt, fmt.Sprintf("chrome-%d-cover", tc.w))
			for i, label := range tabs {
				if abs32(immersiveTabRect(t, tt, i).Y-baseY[label]) > 1 {
					t.Fatalf("switching to cover moved tab %s", label)
				}
			}
			immersiveClickTab(t, tt, a, npImmersiveQueue)
			if st.tab != npImmersiveQueue || st.queueAt < 0 {
				t.Fatal("actual queueRows did not mount")
			}
			if len(pl.Queue()) != len(tracks) || pl.Current() == nil || pl.Current().ID != tracks[0].ID {
				t.Fatal("mounting queue changed playback")
			}
			immersiveShot(t, tt, fmt.Sprintf("chrome-%d-queue", tc.w))
			for i, label := range tabs {
				if abs32(immersiveTabRect(t, tt, i).Y-baseY[label]) > 1 {
					t.Fatalf("switching to queue moved tab %s", label)
				}
			}
			// The side sheet remains above the maximum deck if they share
			// an X span. Real hover changes only the deck, not the sheet.
			panelBefore := st.panelBox
			tt.Move(w/2, h-3)
			immersiveSettle(tt)
			checkAnchor(true)
			if st.panelBox != panelBefore {
				t.Fatalf("capsule hover moved panel: %+v -> %+v", panelBefore, st.panelBox)
			}
			dock := st.dockBox
			panel := st.panelBox
			if panel.X < dock.X+dock.W && panel.X+panel.W > dock.X && panel.Y+panel.H > dock.Y-5 {
				t.Fatalf("open sheet overlaps expanded dock: panel=%+v dock=%+v", panel, dock)
			}
			immersiveShot(t, tt, fmt.Sprintf("chrome-%d-queue-hover", tc.w))
			// The real timeline tab seeks while preserving the paused song.
			immersiveClickTab(t, tt, a, npImmersiveLyrics)
			if st.tab != npImmersiveLyrics {
				t.Fatal("timeline tab not selected")
			}
			revision = pl.SeekRevision
			click("歌词行：微风翻过书页")
			if pl.SeekRevision <= revision || pl.Playing() {
				t.Fatal("timeline did not seek paused track")
			}
			// Escape closes only the optional panel, not the playback page.
			tt.Key(0, ui.KeyEscape)
			immersiveSettle(tt)
			if st.panelOpen || !a.nowPlaying {
				t.Fatal("Escape did not close only side panel")
			}
			tt.Move(w-8, h*.5)
			immersiveSettle(tt)
			checkAnchor(true)
			if pl.Playing() || pl.Current().ID != tracks[0].ID || len(pl.Queue()) != len(tracks) {
				t.Fatal("fixture unexpectedly played or changed the current song")
			}
		})
	}
}

func TestImmersiveChromeKeyboardTabs(t *testing.T) {
	a, _ := immersiveTestApp(t, true, immersiveTestLines(), true)
	tt := immersiveStart(t, a, 880, 580, false, true)
	st := &a.more.npImmersive
	if err := tt.Click("展开播放面板"); err != nil {
		t.Fatal(err)
	}
	immersiveSettle(tt)
	// The segmented tabs remain genuine native keyboard choices.
	if err := tt.Click("控制"); err != nil {
		t.Fatal(err)
	}
	immersiveSettle(tt)
	tt.Key(0, ui.KeyRight)
	immersiveSettle(tt)
	if st.tab != npImmersiveQueue {
		t.Fatalf("right keyboard choice did not move focus/selection: tab=%d", st.tab)
	}
	tt.Key(0, ui.KeyLeft)
	immersiveSettle(tt)
	if st.tab != npImmersiveControls {
		t.Fatalf("left keyboard choice did not move back: tab=%d", st.tab)
	}
	if err := tt.Click("收起播放面板"); err != nil {
		t.Fatal(err)
	}
	immersiveSettle(tt)
	if st.panelOpen || a.pl.Playing() {
		t.Fatal("handle close did not preserve paused state")
	}
}

// The shared Still scene no longer has the old permanent comment button.
// A commentable song's existing native drawer is accessible from its song
// menu, while local-only tracks do not advertise a nonexistent feature.
func TestImmersiveChromeCommentsMenu(t *testing.T) {
	for _, supported := range []bool{true, false} {
		t.Run(fmt.Sprint(supported), func(t *testing.T) {
			a, tracks := immersiveTestApp(t, true, immersiveTestLines(), true)
			if supported {
				// Synthetic QQ identity on the silent local fixture; no song
				// or account is fetched. Mock the original drawer data.
				tracks[0].QQID = 456789
				a.pl.Cue(tracks)
				a.pl.SetLyrics(immersiveTestLines())
			}
			a.comments = commentState{track: tracks[0].ID, thread: commentThread(&tracks[0]), loaded: true, total: 1,
				latest: []netease.Comment{{ID: 901, Content: "合成的评论内容"}}}
			tt := immersiveStart(t, a, 1267, 776, false, true)
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatalf("click %s: %v", label, err)
				}
				immersiveSettle(tt)
			}
			click("展开播放面板")
			immersiveClickTab(t, tt, a, npImmersiveCover)
			click("歌曲更多操作")
			if _, ok := tt.Find("查看评论"); ok != supported {
				t.Fatalf("comments action visible=%v supported=%v", ok, supported)
			}
			if !supported {
				return
			}
			click("查看评论")
			if !a.npCommentsOut() || a.more.npImmersive.panelOpen || !a.nowPlaying {
				t.Fatal("comment action did not replace optional sheet with native drawer")
			}
			if _, ok := tt.Find("合成的评论内容"); !ok {
				t.Fatal("native comments drawer did not display mocked comment")
			}
			immersiveShot(t, tt, "chrome-comments")
			tt.Key(0, ui.KeyEscape)
			immersiveSettle(tt)
			if a.npCommentsOut() || !a.nowPlaying {
				t.Fatal("escape failed to close just the comment drawer")
			}
			tt.Key(0, ui.KeyEscape)
			immersiveSettle(tt)
			if a.nowPlaying || a.pl.Playing() || a.pl.Current().ID != tracks[0].ID {
				t.Fatal("return from comments changed current paused track")
			}
		})
	}
}

func TestImmersiveChromeStyleMenu(t *testing.T) {
	a, tracks := immersiveTestApp(t, true, immersiveTestLines(), true)
	a.settings.Visualizer.Style = "classic"
	tt := immersiveStart(t, a, 1267, 776, false, true)
	st := &a.more.npImmersive
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		immersiveSettle(tt)
	}
	if _, ok := tt.Find("展开外观面板"); ok {
		t.Fatal("redundant left appearance launcher remains")
	}
	click("展开播放面板")
	control := st.panelBox
	click("更多外观设置")
	if !st.appearanceOpen || st.panelOpen {
		t.Fatal("right companion appearance subpage failed")
	}
	box := st.appearanceBox
	if box.W <= 0 || box.X < 700 || abs32(box.X+box.W-control.X-control.W) > 1 || abs32(box.Y+box.H-control.Y-control.H) > 1 {
		t.Fatalf("appearance does not use the same right glass anchor: control=%+v appearance=%+v", control, box)
	}
	if _, ok := tt.Find("展开外观面板"); ok {
		t.Fatal("left launcher reappeared on subpage")
	}

	click("歌词样式：" + foliaChoiceLabel(foliaStyleOptions, a.foliaStyle()))
	if st.appearancePicker != foliaPickerStyle {
		t.Fatal("real style preview grid not opened")
	}
	immersiveShot(t, tt, "folia25-style-grid")
	click("选择云阶")
	if a.settings.Visualizer.Style != "partita" || !a.nowPlaying {
		t.Fatal("preview did not switch shared lyrics style in place")
	}
	click("歌词样式：下一项")
	if a.settings.Visualizer.Style != foliaChoiceCycle(foliaStyleOptions, "partita", 1) {
		t.Fatal("style stepper not bound")
	}
	click("场景：" + foliaChoiceLabel(foliaSceneOptions, a.settings.Visualizer.Scene))
	click("选择影厅")
	if a.settings.Visualizer.Scene != "cinema" {
		t.Fatal("scene selector did not activate cinematic scene")
	}
	click("背景主题")
	before := a.settings.Visualizer.Background
	click("背景：下一项")
	if a.settings.Visualizer.Background != foliaChoiceCycle(foliaBackgroundOptions, before, 1) {
		t.Fatal("backdrop stepper not bound")
	}
	click("背景：" + foliaChoiceLabel(foliaBackgroundOptions, a.settings.Visualizer.Background))
	immersiveShot(t, tt, "folia25-background-grid")
	click("选择漫游")
	if a.settings.Visualizer.Background != "nomand" {
		t.Fatal("background preview not bound")
	}
	// The sixth, user-provided local backdrop is an actual file-picker
	// entry, not an empty preview or a network download request.
	if foliaHasChoice(foliaBackgroundOptions, "url") {
		click("选择自定义图片")
		if a.settings.Visualizer.Background != "url" {
			t.Fatal("custom background selector not real")
		}
		if _, ok := tt.Find("选择本地图片"); !ok {
			t.Fatal("custom background does not expose local file picker")
		}
	}
	click("歌词显示")
	immersiveShot(t, tt, "folia25-typography")
	r, ok := tt.Find("歌词字号调节")
	if !ok {
		t.Fatal("font slider missing")
	}
	tt.ClickAt(r.X+r.W*.72, r.Y+r.H/2)
	immersiveSettle(tt)
	if float64(a.lyricScale()) < 1.3 {
		t.Fatalf("font slider did not update: %.2f rect=%+v", a.lyricScale(), r)
	}
	click("字幕内容：双语")
	if a.settings.Visualizer.SubtitleMode != "both" {
		t.Fatal("subtitle selector not persisted")
	}
	click("始终显示返回按钮")
	if !a.settings.Visualizer.AlwaysBack {
		t.Fatal("explicit always-back not enabled")
	}
	click("始终显示返回按钮")
	if a.settings.Visualizer.AlwaysBack {
		t.Fatal("always-back not disabled")
	}
	tt.Move(600, 300)
	immersiveSettle(tt)
	if _, ok := tt.Find("返回"); ok {
		t.Fatal("optional permanent return ignored")
	}
	tt.Move(40, 40)
	immersiveSettle(tt)
	if _, ok := tt.Find("返回"); !ok {
		t.Fatal("top-left hover return inaccessible")
	}
	click("更多歌词设置")
	if !a.settingsView.open || a.settingsView.tab != settingsLyrics {
		t.Fatal("old lyric settings lost")
	}
	tt.Key(0, ui.KeyEscape)
	immersiveSettle(tt)
	if !st.appearanceOpen {
		t.Fatal("settings Escape closed companion")
	}
	tt.Key(0, ui.KeyEscape)
	immersiveSettle(tt)
	if st.appearanceOpen || !st.panelOpen || !a.nowPlaying || st.tab != npImmersiveControls || a.pl.Playing() || a.pl.Current().ID != tracks[0].ID {
		t.Fatal("appearance Escape did not return to same right control sheet")
	}
	// Control's direct picker and explicit back link use the very same
	// subpage. Its one handle closes the entire sheet, not a duplicate.
	click("歌词样式：" + foliaChoiceLabel(foliaStyleOptions, a.foliaStyle()))
	if !st.appearanceOpen || st.appearancePicker != foliaPickerStyle {
		t.Fatal("direct style stepper not routed to right subpage")
	}
	click("返回控制面板")
	if st.appearanceOpen || !st.panelOpen {
		t.Fatal("subpage back did not restore control")
	}
	click("更多外观设置")
	click("收起播放面板")
	if st.appearanceOpen || st.panelOpen || !a.nowPlaying {
		t.Fatal("single right X did not close entire sheet")
	}
	if _, ok := tt.Find("外观自定义"); ok {
		t.Fatal("inaccessible ghost appearance sheet remains")
	}

}
