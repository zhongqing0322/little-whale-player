package app

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFoliaMonetSevenQuickControlsAndSharedImage(t *testing.T) {
	a, tracks := immersiveTestApp(t, true, immersiveTestLines(), true)
	v := &a.settings.Visualizer
	v.Style, v.Background = "monet", "monet"
	v.Description, v.MonetHanger = "auto", "auto"
	v.MonetAudio, v.MonetStreaks, v.MonetDrift = true, true, true
	v.MonetBGLayout, v.MonetBGSource = "full-overlay", "cover"
	tt := immersiveStart(t, a, 1267, 790, false, true)
	st := &a.more.npImmersive
	click := func(label string) {
		t.Helper()
		// Short/control body is scrollable. Find actual clipped row
		// position and bring it into the body, not the stable tab dock.
		for range 4 {
			r, ok := tt.Find(label)
			if !ok || (!st.appearanceOpen && !st.panelOpen) {
				break
			}
			centre := r.Y + r.H/2
			top, bottom := st.panelBox.Y+88, st.panelBox.Y+st.panelBox.H-68
			if st.appearanceOpen {
				top = st.panelBox.Y + 52
			}
			delta := float32(0)
			if centre > bottom {
				delta = max(110, centre-bottom+30)
			}
			if centre < top {
				delta = -max(110, top-centre+30)
			}
			// Heading buttons and tabs lie outside the scrolling body.
			if label == "返回控制面板" || label == "背景主题" || label == "收起播放面板" {
				delta = 0
			}
			if delta == 0 {
				break
			}
			tt.Scroll(st.panelBox.X+st.panelBox.W*.5, st.panelBox.Y+st.panelBox.H*.54, 0, delta)
			immersiveSettle(tt)
		}
		if r, ok := tt.Find(label); ok {
			t.Logf("%s rect=%+v panel=%+v", label, r, st.panelBox)
			if r.W <= 0 || r.H <= 0 {
				immersiveShot(t, tt, "folia27-scroll-block")
				t.Fatalf("actual scroll could not make %s reachable", label)
			}
		}
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		immersiveSettle(tt)
	}
	click("展开播放面板")
	click("歌曲简介：自动")
	if v.Description != "always" {
		t.Fatal("Monet description not cycled")
	}
	click("立绘拖动条：自动")
	if v.MonetHanger != "always" {
		t.Fatal("Monet portrait hanger not cycled")
	}
	click("音频可视化：开启")
	if v.MonetAudio {
		t.Fatal("Monet audio toggle not bound")
	}
	click("背景布局：全屏叠色")
	if v.MonetBGLayout != "half-pane-gradient" {
		immersiveShot(t, tt, "folia27-monet-layout-failure")
		t.Fatalf("Monet background layout not bound: %s", v.MonetBGLayout)
	}
	click("背景光柱：开启")
	if v.MonetStreaks {
		t.Fatal("Monet streaks not bound")
	}
	click("背景漂移：开启")
	if v.MonetDrift {
		t.Fatal("Monet drift not bound")
	}
	// Real picker is reached through the same right panel subpage. Its
	// synthetic response deliberately keeps the Monet background.
	click("更多外观设置")
	click("背景主题")
	before := foliaImagePickerTestHook
	t.Cleanup(func() { foliaImagePickerTestHook = before })
	im := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			im.SetRGBA(x, y, color.RGBA{R: 220, G: 42, B: 80, A: 255})
		}
	}
	path := t.TempDir() + "\\synthetic-monet.png"
	foliaImagePickerTestHook = func(got *app) { got.applyFoliaCustomImage(path, im) }
	click("选择本地图片")
	if v.Background != "monet" || v.MonetBGSource != "custom" || v.BackgroundImage == "" {
		t.Fatal("Monet picker switched to unrelated URL background")
	}
	click("莫奈背景来源：自定义图片")
	if v.MonetBGSource != "cover" {
		t.Fatal("Monet source not switched to cover")
	}
	click("莫奈背景来源：封面")
	if v.MonetBGSource != "custom" {
		t.Fatal("Monet image source not switched back")
	}
	click("清除图片")
	if v.Background != "monet" || v.MonetBGSource != "cover" || v.BackgroundImage != "" {
		t.Fatal("Monet clear did not safely restore cover")
	}
	immersiveShot(t, tt, "folia27-monet-more")
	click("返回控制面板")
	if st.appearanceOpen || !st.panelOpen {
		t.Fatal("Monet appearance returned to wrong surface")
	}
	immersiveShot(t, tt, "folia27-monet-quick")
	tt.Key(0, ui.KeyEscape)
	immersiveSettle(tt)
	if st.panelOpen || st.appearanceOpen || a.pl.Playing() || a.pl.Current().ID != tracks[0].ID {
		t.Fatal("Monet native controls changed playback")
	}
}
