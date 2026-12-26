package app

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
)

func foliaTextTestLines() []lyrics.Line {
	var out []lyrics.Line
	for i, text := range []string{"纸页开场", "晨风掠过静静的玻璃窗", "测试句三", "飞过温柔的远方", "第四束微光", "云朵沿着最后一页的边缘", "让纸鹤停在窗边", "微光逐字落入书上", "彼岸的花园", "在一页纸上写下色彩", "此处收尾", "最后一点光"} {
		at := time.Duration(i) * 4 * time.Second
		line := lyrics.Line{At: at, End: at + 3*time.Second, Text: text, Translation: fmt.Sprintf("Visual subtitle %02d", i+1), Roman: fmt.Sprintf("Roman %02d", i+1), Timed: true}
		chars := []rune(text)
		for j, ch := range chars {
			line.Words = append(line.Words, lyrics.Word{Text: string(ch), Start: at + 3*time.Second*time.Duration(j)/time.Duration(len(chars)), End: at + 3*time.Second*time.Duration(j+1)/time.Duration(len(chars))})
		}
		out = append(out, line)
	}
	return out
}

func TestFoliaCappellaNativeConversation(t *testing.T) {
	lines := foliaTextTestLines()
	a, tracks := immersiveTestApp(t, false, lines, true)
	a.settings.Visualizer.Style = "cappella"
	a.settings.Visualizer.SubtitleMode = "translation"
	a.settings.Visualizer.ShowLyrics = true
	a.pl.Seek(13 * time.Second)
	tt := immersiveStart(t, a, 1400, 900, false, true)
	defer func() {
		if a.pl.Playing() {
			t.Error("synthetic lyric seek started playback")
		}
	}()
	first := immersiveMustFind(t, tt, lines[0].Text)
	third := immersiveMustFind(t, tt, lines[2].Text)
	fourth := immersiveMustFind(t, tt, lines[3].Text)
	if first.Y >= third.Y || third.Y+third.H > fourth.Y+1 {
		t.Fatalf("chat chronological spacing invalid: %v/%v/%v", first, third, fourth)
	}
	if math.Abs(float64(first.X-fourth.X)) < 200 {
		t.Fatalf("chat lacks distinct sender sides: %v/%v", first, fourth)
	}
	if _, ok := tt.Find(lines[4].Text); ok {
		t.Fatal("future lyric entered chat")
	}
	immersiveMustFind(t, tt, lines[3].Translation)
	immersiveShot(t, tt, "folia-cappella-mid")
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Mirror = true })
	immersiveSettle(tt)
	flipped := immersiveMustFind(t, tt, lines[0].Text)
	if math.Abs(float64(first.X-flipped.X)) < 200 {
		t.Fatal("mirror did not change actual conversation geometry")
	}
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.SubtitleMode = "romanization" })
	immersiveSettle(tt)
	immersiveMustFind(t, tt, lines[3].Roman)
	if _, ok := tt.Find(lines[3].Translation); ok {
		t.Fatal("translation survived Roman-only setting")
	}
	if err := tt.Click(lines[2].Text); err != nil {
		t.Fatal(err)
	}
	immersiveSettle(tt)
	if a.pl.Current().ID != tracks[0].ID || a.pl.Position() != lines[2].At {
		t.Fatalf("chat click did not seek same track: %v", a.pl.Position())
	}
	tt.SetSize(880, 580)
	immersiveSettle(tt)
	row := immersiveMustFind(t, tt, lines[2].Text)
	if row.X < 0 || row.Y < 0 || row.X+row.W > 880 || row.Y+row.H > 500 {
		t.Fatalf("short chat row not within stage: %v", row)
	}
	immersiveShot(t, tt, "folia-cappella-short-mirrored")
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.ShowLyrics = false })
	immersiveSettle(tt)
	if _, ok := tt.Find(lines[2].Text); ok {
		t.Fatal("hidden lyric still accessible")
	}
}

func TestFoliaFumeArticleAndCameraGeometry(t *testing.T) {
	lines := foliaTextTestLines()
	a, tracks := immersiveTestApp(t, true, lines, true)
	room := ui.Rect{W: 1100, H: 650}
	fp := foliaTextFingerprint(&tracks[0], lines)
	article := a.foliaFumeArticle(&tracks[0], lines, room, fp)
	if len(article.blocks) != len(lines) || len(article.index) != len(lines) {
		t.Fatal("article discarded lyrics")
	}
	hero, disordered := false, false
	for i, b := range article.blocks {
		hero = hero || b.hero
		if i > 0 && article.blocks[i-1].index > b.index {
			disordered = true
		}
		for j := 0; j < i; j++ {
			o := article.blocks[j].box
			if b.box.X < o.X+o.W-.4 && b.box.X+b.box.W > o.X+.4 && b.box.Y < o.Y+o.H-.4 && b.box.Y+b.box.H > o.Y+.4 {
				t.Fatalf("printed blocks overlap: %v/%v", b.box, o)
			}
		}
	}
	if !hero || !disordered {
		t.Fatal("not a varied composed article")
	}
	rebuild := a.foliaFumeArticle(&tracks[0], lines, room, fp)
	for i, b := range rebuild.blocks {
		if b.box != article.blocks[i].box || b.index != article.blocks[i].index {
			t.Fatal("article moved on same input")
		}
	}
	cur := 3
	before := article.camera(lines, lines[cur].At+time.Second, cur, room, true)
	after := article.camera(lines, lines[cur].At+2*time.Second, cur, room, true)
	if before == after {
		t.Fatal("camera does not track printed text")
	}
	static1 := article.camera(lines, lines[cur].At+time.Second, cur, room, false)
	static2 := article.camera(lines, lines[cur].At+2*time.Second, cur, room, false)
	if static1 != static2 {
		t.Fatal("static field drifts during line")
	}
	last := len(lines) - 1
	end := article.camera(lines, lines[last].End, last, room, true)
	if end != article.overview(room) {
		t.Fatalf("final line did not return to composed article overview: %v", end)
	}
}

func TestFoliaFumeNativeArticle(t *testing.T) {
	lines := foliaTextTestLines()
	a, tracks := immersiveTestApp(t, true, lines, true)
	a.settings.Visualizer.Style = "fume"
	a.settings.Visualizer.SubtitleMode = "translation"
	a.settings.Visualizer.ShowLyrics = true
	a.settings.Visualizer.Static = true
	a.pl.Seek(21 * time.Second)
	tt := immersiveStart(t, a, 1400, 900, true, true)
	active := immersiveMustFind(t, tt, lines[5].Text)
	immersiveMustFind(t, tt, lines[5].Translation)
	if _, ok := tt.Find(lines[6].Text); ok {
		t.Fatal("unprinted future block was made interactive")
	}
	immersiveShot(t, tt, "folia-fume-stage")
	a.pl.Seek(25 * time.Second)
	immersiveSettle(tt)
	next := immersiveMustFind(t, tt, lines[6].Text)
	if err := tt.Click(lines[6].Text); err != nil {
		t.Fatal(err)
	}
	if a.pl.Position() != lines[6].At || a.pl.Current().ID != tracks[0].ID || a.pl.Playing() {
		t.Fatal("article seek changed song or played it")
	}
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.SubtitleMode = "none" })
	tt.SetSize(880, 580)
	immersiveSettle(tt)
	short := immersiveMustFind(t, tt, lines[6].Text)
	if short.X+short.W <= 0 || short.X >= 880 || short.Y+short.H <= 0 || short.Y >= 500 {
		t.Fatalf("active print offscreen after reflow: %v", short)
	}
	if _, ok := tt.Find(lines[6].Translation); ok {
		t.Fatal("subtitle is not disabled")
	}
	if active == next {
		t.Fatal("separate print blocks did not reframe")
	}
	immersiveShot(t, tt, "folia-fume-short")
}

// Sample the full-motion native stage at two real media times without
// starting playback. This catches a mode that only changes names or
// paints a static mock instead of responding to the lyric clock.
func TestFoliaTextNativeTimedMotion(t *testing.T) {
	lines := foliaTextTestLines()
	a, _ := immersiveTestApp(t, false, lines, true)
	a.settings.Visualizer.Style = "cappella"
	a.settings.Visualizer.Static = false
	a.settings.PowerSaver = false
	a.pl.Seek(lines[3].At + 160*time.Millisecond)
	tt := immersiveStart(t, a, 1400, 900, false, false)
	if !a.foliaLyricsMotion() {
		t.Fatal("fixture did not enable full motion")
	}
	early := immersiveMustFind(t, tt, lines[3].Text)
	a.pl.Seek(lines[3].At + 2600*time.Millisecond)
	immersiveSettle(tt)
	late := immersiveMustFind(t, tt, lines[3].Text)
	if late.W < early.W+15 {
		t.Fatalf("active bubble did not grow with timed glyphs: %v -> %v", early, late)
	}
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Static = true })
	a.pl.Seek(lines[3].At + 160*time.Millisecond)
	immersiveSettle(tt)
	still := immersiveMustFind(t, tt, lines[3].Text)
	if still.W < late.W-2 {
		t.Fatal("static setting did not stop bubble geometry animation")
	}
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Style = "fume"; v.Static = false })
	a.pl.Seek(lines[3].At + 500*time.Millisecond)
	immersiveSettle(tt)
	first := immersiveMustFind(t, tt, lines[3].Text)
	a.pl.Seek(lines[3].At + 2400*time.Millisecond)
	immersiveSettle(tt)
	last := immersiveMustFind(t, tt, lines[3].Text)
	if math.Abs(float64(last.X-first.X)) < 10 {
		t.Fatalf("article camera did not follow printed line: %v -> %v", first, last)
	}
	immersiveShot(t, tt, "folia-fume-moving")
	a.setFoliaVisualizer(func(v *foliaPlaybackSettings) { v.Static = true })
	a.pl.Seek(lines[3].At + 500*time.Millisecond)
	immersiveSettle(tt)
	still1 := immersiveMustFind(t, tt, lines[3].Text)
	a.pl.Seek(lines[3].At + 2400*time.Millisecond)
	immersiveSettle(tt)
	still2 := immersiveMustFind(t, tt, lines[3].Text)
	if still1 != still2 || a.pl.Playing() {
		t.Fatalf("static article moves with time: %v -> %v", still1, still2)
	}
}
