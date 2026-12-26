package app

import (
	"image"
	"image/color"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The default listening scene is a single, centered reading field. Chrome
// and the optional floating panel live outside this layer, so the lyrics
// don't reflow when the listener opens the controls. The page behind keeps
// the existing cached cover backdrop, transitions and user-selected scenes.
func (a *app) npImmersiveInk() ui.Color {
	if a.pal.dark {
		return ui.Hex("#f6f7fc")
	}
	return ui.Hex("#202936")
}

// One inexpensive full-window wash modifies the existing cover-colored field
// instead of copying or blurring the viewport. The original backdrop cache
// still owns its 700 ms handoff, including any configured dynamic background.
// Three tiny reusable masks approximate Folia's soft elliptical vignetting
// without a fullscreen shader, a live blur, or a per-frame canvas pass.
var (
	immersiveLightVeil = sync.OnceValue(func() *ui.Bitmap { return makeImmersiveVeil(false, false) })
	immersiveDarkVeil  = sync.OnceValue(func() *ui.Bitmap { return makeImmersiveVeil(true, false) })
	immersiveFogVeil   = sync.OnceValue(func() *ui.Bitmap { return makeImmersiveVeil(true, true) })
)

func makeImmersiveVeil(dark, fog bool) *ui.Bitmap {
	const size = 128
	im := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			u, v := (float64(x)+.5)/size, (float64(y)+.5)/size
			d := float32(math.Hypot((u-.5)*1.65, (v-.46)*1.45))
			k := easeRange(d, .05, .92)
			center, edge := float32(.88), float32(.73)
			l := uint8(lerp(245, 233, k))
			r, g, b := l, l+2, l+6
			if dark {
				center, edge = .13, .40
				if fog {
					center, edge = .37, .60
				}
				r, g, b = 7, 9, 14
			}
			im.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: uint8(lerp(center, edge, k)*255 + .5)})
		}
	}
	return ui.NewBitmap(im)
}

func (a *app) npImmersiveVeil(c *ui.Context) {
	mask := immersiveLightVeil
	if a.pal.dark {
		mask = immersiveDarkVeil
		if a.settings.Fog {
			mask = immersiveFogVeil
		}
	}
	ui.Box(c.Key("immersive-veil")).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		p.ImageRegion(mask(), ui.Rect{}, r, ui.ImageOptions{})
	})
}

type immersiveLayout struct {
	area      ui.Rect
	size, gap float32
}

// Reserve the largest expanded capsule and the top navigation even when
// hidden. The visual center doesn't jump as the pointer wakes the UI.
func layoutImmersive(w, h, top float32, scale float32) immersiveLayout {
	pad := max(18, min(64, w*.055))
	foot := float32(122)
	if w < 680 {
		foot = 106
	}
	top = min(max(top+12, 56), h*.24)
	foot = min(foot, h*.32)
	width := max(1, min(960, w-2*pad))
	available := max(1, h-top-foot)
	size := max(21, min(44, min(w*.035, h*.07))) * scale
	return immersiveLayout{
		area: ui.Rect{X: (w - width) / 2, Y: top, W: width, H: available},
		size: size,
		gap:  max(14, min(32, available*.04)),
	}
}

type immersiveLineKey struct {
	song  int64
	index int
	start time.Duration
}

// A line's exact measured layout is retained while media time advances. At
// most three lines are mounted, with a small bounded cache for seeks, never a
// whole-song layout or a per-frame text measurement.
type immersiveMeasureKey struct {
	track             int64
	index             int
	text, sub, family string
	words             *lyrics.Word
	size, width       float32
}

type immersiveMeasure struct {
	key                immersiveMeasureKey
	main, subtitle     *ui.TextLayout
	sweep              *sweepLayout
	height, mainHeight float32
}

type immersiveMeasureCache struct {
	layouts []immersiveMeasure
}

func firstLyricWord(words []lyrics.Word) *lyrics.Word {
	if len(words) == 0 {
		return nil
	}
	return &words[0]
}

func (a *app) measureImmersiveLine(cache *immersiveMeasureCache, tr *netease.Track, i int, l lyrics.Line, width, size float32) immersiveMeasure {
	sub := ""
	if a.settings.LyricTrans && l.Translation != "" {
		sub = l.Translation
	} else if a.settings.LyricRoman && l.Roman != "" {
		sub = l.Roman
	}
	font := ui.Font{Family: a.lyricFamily(), Size: size, Weight: 700, LineHeight: 1.22}
	key := immersiveMeasureKey{track: tr.ID, index: i, text: l.Text, sub: sub, family: font.Family, words: firstLyricWord(l.Words), size: size, width: width}
	for k, e := range cache.layouts {
		if e.key == key {
			if k > 0 {
				copy(cache.layouts[1:k+1], cache.layouts[:k])
				cache.layouts[0] = e
			}
			return e
		}
	}
	measure := immersiveMeasure{key: key}
	if len(l.Words) > 0 {
		measure.sweep = layoutSweep(l.Words, font, width, npLyricSpacing, true)
		measure.main = measure.sweep.layout
	} else {
		measure.main = ui.ShapeRichTextWith([]ui.Span{{Text: l.Text, LetterSpacing: npLyricSpacing}}, font, ui.TextShape{Width: width, Align: ui.Center})
	}
	_, measure.mainHeight = measure.main.Size()
	measure.height = measure.mainHeight
	if sub != "" {
		font.Size, font.Weight, font.LineHeight = max(13, size*.48), 500, 1.25
		measure.subtitle = ui.ShapeRichTextWith([]ui.Span{{Text: sub}}, font, ui.TextShape{Width: width, Align: ui.Center})
		_, h := measure.subtitle.Size()
		measure.height += 8 + h
	}
	// Keep only a small working set across sequential lines and resizes.
	if len(cache.layouts) >= 24 {
		cache.layouts = cache.layouts[:23]
	}
	cache.layouts = append(cache.layouts, immersiveMeasure{})
	copy(cache.layouts[1:], cache.layouts[:len(cache.layouts)-1])
	cache.layouts[0] = measure
	return measure
}

type immersiveLineSlot struct {
	index                  int
	line                   lyrics.Line
	measure                immersiveMeasure
	center, scale, opacity float32
}

// A normal line is centered, independent of the lengths of its neighbors.
// The nearest preceding and following lines have the same airy margin as
// Folia's Still layout. If exceptional wrapping or a small window leaves
// little room, shrink the line block to fit before allowing any overlap.
func placeImmersiveLines(slots *[3]immersiveLineSlot, roomH, gap float32) {
	mid := roomH / 2
	current := &slots[1]
	current.center, current.opacity = mid, 1
	current.scale = min(1, roomH*.48/max(1, current.measure.height))
	activeH := current.measure.height * current.scale
	for _, i := range []int{0, 2} {
		s := &slots[i]
		s.opacity = .33
		room := max(1, (roomH-activeH)/2-gap)
		s.scale = min(.75, room/max(1, s.measure.height))
		// Keep the current line typographically dominant even when it
		// needs a smaller font to wrap an unusually long sentence.
		if current.measure.key.size > 0 && s.measure.key.size > 0 {
			s.scale = min(s.scale, .75*current.measure.key.size*current.scale/s.measure.key.size)
		}
		if i == 0 {
			s.center = mid - activeH/2 - gap - s.measure.height*s.scale/2
		} else {
			s.center = mid + activeH/2 + gap + s.measure.height*s.scale/2
		}
	}
}

// npImmersiveScene has no fixed cover column, title masthead, or panel
// navigation. The shared transport and controls are rendered by the caller.
func (a *app) npImmersiveScene(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h, calm float32) {
	layout := layoutImmersive(w, h, topBar(c), a.lyricScale())
	r := layout.area
	lines, loaded := a.shownLyrics()
	root := ui.Box(c.Key("immersive-stage")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).PassThrough()
	a.lyricFace(root)
	a.more.npPaneW = r.W
	ink := a.npImmersiveInk()
	dim, _ := a.quietShown(c, root, tr, lines, loaded)
	root.Children(func() {
		scene := quietUnder(ui.Box(c.Key("immersive-sheet")).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough(), dim)
		cache := ui.Local(scene, "lyric-layouts", func() immersiveMeasureCache { return immersiveMeasureCache{} })
		scene.Children(func() {
			switch {
			case len(lines) == 0:
				a.immersiveArtwork(c, tr, art, r, ink, loaded)
			case lyrics.IsPlain(lines):
				// Plain lyrics are not sung or auto-scrolled as if they had
				// times; retain the ability to read the whole text.
				a.immersivePlain(c, lines, layout, ink)
			default:
				a.immersiveLyrics(c, tr, lines, layout, ink, cache)
			}
		})
		if dim > .01 && a.quiet.cm != nil {
			ui.Column(c.Key("immersive-hot-comment")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().PassThrough().Children(func() {
				a.hotCard(c, dim, min(30, max(21, layout.size*.62)), func(card ui.Element) { card.Width(min(740, r.W)) }, ink)
			})
		}
	})
	_ = accent
	_ = calm
}

func (a *app) immersivePlain(c *ui.Context, lines []lyrics.Line, l immersiveLayout, ink ui.Color) {
	ui.Column(c.Key("immersive-plain")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Gap(16).Children(func() {
		ui.Text(c.Key("plain-note"), "歌词无时间轴，不随播放滚动").FontSize(12).TextColor(ink.Alpha(.55)).AlignSelf(ui.Center)
		ui.Scroll(c.Key("plain-lyrics")).Grow(1).MinHeight(0).Padding(16, 14).Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(max(14, l.size*.5)).Children(func() {
				for i, line := range lines {
					ui.Text(c.Key(i), line.Text).FontSize(l.size * .78).FontWeight(600).LineHeight(1.3).TextAlign(ui.Center).TextColor(ink.Alpha(.8))
				}
			})
		})
	})
}

func (a *app) immersiveLyrics(c *ui.Context, tr *netease.Track, lines []lyrics.Line, layout immersiveLayout, ink ui.Color, cache *immersiveMeasureCache) {
	pos := a.lyricPos()
	cur := lyrics.Index(lines, pos)
	if a.pl.Playing() && cur+1 < len(lines) {
		c.After(max(time.Millisecond, lines[cur+1].At-pos+20*time.Millisecond))
	}
	next, from, to := interludeAfterLine(lines, cur)
	dots := next >= 0 && pos >= from && pos < to
	if next >= 0 && pos < from && a.pl.Playing() {
		c.After(from - pos + 20*time.Millisecond)
	}
	// Before the very first line, keep its text at the focus softly,
	// unless a long intro deserves the existing three beat markers.
	anchor := max(0, cur)
	slots := [3]immersiveLineSlot{}
	for i := range slots {
		slots[i].index = -1
		index := anchor + i - 1
		if dots {
			switch i {
			case 0:
				index = next - 1
			case 1:
				index = -1
			case 2:
				index = next
			}
		}
		if index < 0 || index >= len(lines) {
			slots[i].measure.height = layout.size * 1.2
			continue
		}
		line := a.npLine(lines[index])
		size := layout.size
		measure := a.measureImmersiveLine(cache, tr, index, line, layout.area.W, size)
		// A very long sentence gets genuine reflow at a modest font size
		// before its block is scaled. This uses the available width rather
		// than shrinking the whole column into a tiny, narrow paragraph.
		limit := max(1, layout.area.H*.45)
		for tries := 0; tries < 3 && measure.height > limit && size > 13; tries++ {
			size = max(13, size*float32(math.Sqrt(float64(limit/measure.height)))*.97)
			measure = a.measureImmersiveLine(cache, tr, index, line, layout.area.W, size)
		}
		slots[i] = immersiveLineSlot{index: index, line: line, measure: measure}
	}
	placeImmersiveLines(&slots, layout.area.H, layout.gap)
	for i, s := range slots {
		if s.index < 0 {
			continue
		}
		active := i == 1 && cur >= 0 && !dots
		if i == 1 && !active {
			s.opacity = .5
		}
		a.immersiveLine(c, tr, s, layout, ink, active)
	}
	if dots {
		// Existing interlude detection and progress, but no fullscreen
		// scene or audio access. The surrounding lines remain visible.
		d := min(12, max(7, layout.size*.28))
		total := 3*d + 2*14
		box := ui.Box(c.Key("immersive-interlude")).Absolute().Left((layout.area.W-total)/2).Top((layout.area.H-d)/2).Size(total, d).Label("间奏").PassThrough()
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			at := a.lyricNow(p.Now(), a.pl)
			progress := clamp01(float32(at-from) / float32(max(time.Millisecond, to-from)))
			for i := range 3 {
				p.Fill(ui.Rect{X: r.X + float32(i)*(d+14), Y: r.Y, W: d, H: d}, ink.Alpha(.24+.66*interludeLit(progress, i)), d/2)
			}
			if a.pl.Playing() {
				p.AnimationFrame()
			}
		})
	}
}

func (a *app) immersiveLine(c *ui.Context, tr *netease.Track, s immersiveLineSlot, layout immersiveLayout, ink ui.Color, active bool) {
	measure := s.measure
	r := ui.Rect{W: layout.area.W, H: measure.height}
	key := immersiveLineKey{song: tr.ID, index: s.index, start: s.line.At}
	row := ui.ButtonBase(c.Key(key)).Absolute().Left(0).Top((layout.area.H-r.H)/2).Size(r.W, r.H).Label(s.line.Text).FocusRing(false)
	opacity := s.opacity
	if row.Hovered() || row.FocusVisible() {
		opacity = max(opacity, .7)
	}
	// Layout stays fixed and all retained motion runs on the paint clock.
	// Only three sibling rows animate; there is no transformed full-page clip.
	pose := ui.Pose{Y: s.center - layout.area.H/2, Scale: s.scale, Fade: 1 - opacity}
	switch a.motion {
	case motionOff:
		row.Scale(pose.Scale, pose.Scale).Translate(0, pose.Y).Opacity(opacity)
	case motionLite:
		row.Scale(pose.Scale, pose.Scale).Translate(0, pose.Y).AnimatePose(ui.Pose{Fade: pose.Fade}, ui.Animation{Duration: 180 * time.Millisecond})
	default:
		row.AnimatePose(pose, ui.Animation{Duration: 300 * time.Millisecond, Ease: motionEase})
	}
	if a.more.npCalm.calm {
		row.Cursor(ui.CursorNone)
	}
	if row.Clicked() {
		if a.more.npCalm.calm {
			a.more.npCalm.woke = true
			a.redraw()
		} else {
			a.pl.Seek(max(0, s.line.At-a.lyricShift(tr.ID)))
			c.Invalidate()
		}
	}
	row.Children(func() {
		main := ui.Box(c.Key("text")).Absolute().Left(0).Top(0).Width(r.W).Height(measure.mainHeight).PassThrough()
		if !active && a.settings.LyricBlur && !a.settings.PowerSaver && a.motion != motionOff {
			main.Blur(min(1.1, float32(a.settings.LyricBlurLevel)*1.4))
		}
		main.Draw(func(p *ui.Painter, rect ui.Rect) {
			if active && measure.sweep != nil && a.pl.Current() != nil && a.pl.Current().ID == tr.ID {
				// Native measured wrap/glyph positions, the actual word times,
				// and the same feathered shader as the previous lyrics page.
				pos := a.lyricNow(p.Now(), a.pl)
				i, fraction := lyrics.SungAt(s.line.Words, pos)
				line, x := measure.sweep.sweepTo(i, fraction)
				paintSweep(p, measure.sweep, ui.Point{X: rect.X, Y: rect.Y}, line, x, sweepPaint{
					dim: ink.Alpha(.50), bright: ink, feather: sweepEdge(measure.key.size, measure.sweep.edgeRoom(i, line, x)),
				})
				if a.pl.Playing() {
					p.AnimationFrame()
				}
			} else {
				p.TextLayout(measure.main, rect.X, rect.Y, ink)
			}
		})
		if measure.subtitle != nil {
			_, height := measure.subtitle.Size()
			ui.Box(c.Key("subtitle")).Absolute().Left(0).Top(measure.mainHeight + 8).Width(r.W).Height(height).PassThrough().Label(measure.key.sub).
				Draw(func(p *ui.Painter, rect ui.Rect) { p.TextLayout(measure.subtitle, rect.X, rect.Y, ink.Alpha(.75)) })
		}
		// The old glow shader is optional, only the active line, and
		// kept gentle so the default still scene remains legible.
		if active && a.settings.NpLight && a.pal.dark && !a.settings.PowerSaver && measure.sweep != nil {
			ui.Box(c.Key("lyric-light")).Absolute().Left(0).Top(0).Width(r.W).Height(measure.mainHeight).PassThrough().Opacity(.32).Children(func() {
				a.lineGlow(c, s.line, linesStyle{size: measure.key.size, weight: 700, lineHeight: 1.22, center: true})
			})
		}
	})
}

type immersiveCoverState struct {
	shown, before *ui.Bitmap
	at            time.Time
}

// For tracks without synchronized words, give the artwork real space rather
// than leaving an empty lyrics workbench beside it. The frame contains the
// entire original artwork (also non-square art); a replacement crossfades
// only when its bitmap is ready. No new image request sizes or audio path.
func (a *app) immersiveArtwork(c *ui.Context, tr *netease.Track, art *artwork, r ui.Rect, ink ui.Color, loaded bool) {
	titleSize := max(15, min(27, r.H*.065))
	gap := max(8, min(20, r.H*.033))
	reserve := titleSize*2.4 + max(12, titleSize*.57)*2.6 + 18 + gap + 22
	cover := max(20, min(500, min(r.W*.78, min(r.H*.70, r.H-reserve))))
	col := ui.Column(c.Key("immersive-artwork")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().Gap(gap)
	state := ui.Local(col, "handoff", func() immersiveCoverState { return immersiveCoverState{} })
	bmp := bitmap(art)
	if bmp == nil && tr.Album.PicURL != "" {
		bmp = bitmap(a.art.peek(netease.Sized(tr.Album.PicURL, 120)))
	}
	if bmp != nil && bmp != state.shown || (tr.Album.PicURL == "" || art != nil && art.failed) && state.shown != nil {
		state.before, state.shown, state.at = state.shown, bmp, c.Now()
	}
	if a.motion == motionOff {
		state.before = nil
	}
	cw, ch := cover, cover
	shown := state.shown
	if shown == nil {
		shown = state.before
	}
	if shown != nil {
		bw, bh := shown.Size()
		if bw > 0 && bh > 0 {
			k := cover / float32(max(bw, bh))
			cw, ch = float32(bw)*k, float32(bh)*k
		}
	}
	// A wide artwork is a wide print, not an image floating in a square
	// matte. It keeps its whole composition and one real shadow; if a
	// replacement changes aspect, the frame settles with the existing fade.
	if a.motion != motionOff {
		cw = col.AnimateTo("cover-width", cw, ui.Animation{Duration: 320 * time.Millisecond, Ease: motionEase})
		ch = col.AnimateTo("cover-height", ch, ui.Animation{Duration: 320 * time.Millisecond, Ease: motionEase})
	}
	radius := max(8, min(23, min(cw, ch)*.055))
	col.Children(func() {
		box := ui.Box(c.Key("immersive-cover")).Size(cw, ch).Radius(radius).Label("专辑封面").Center()
		a.coverContext(box, tr)
		if state.shown == nil && state.before == nil {
			box.Background(ink.Alpha(.065)).Children(func() { ui.Icon(c, iconNote).Size(cover*.24, cover*.24).TextColor(ink.Alpha(.4)) })
		}
		box.Draw(func(p *ui.Painter, rect ui.Rect) {
			contain := func(b *ui.Bitmap) ui.Rect {
				if b == nil {
					return ui.Rect{}
				}
				bw, bh := b.Size()
				if bw <= 0 || bh <= 0 {
					return ui.Rect{}
				}
				k := min(rect.W/float32(bw), rect.H/float32(bh))
				d := ui.Rect{W: float32(bw) * k, H: float32(bh) * k}
				d.X, d.Y = rect.X+(rect.W-d.W)/2, rect.Y+(rect.H-d.H)/2
				return d
			}
			draw := func(b *ui.Bitmap, alpha float32) {
				if b == nil || alpha <= 0 {
					return
				}
				d := contain(b)
				if d.W <= 0 || d.H <= 0 {
					return
				}
				p.Clip(d, min(radius, min(d.W, d.H)/2), func() {
					p.ImageRegion(b, ui.Rect{}, d, ui.ImageOptions{Tint: white.Alpha(alpha)})
				})
			}
			ground := contain(shown)
			if ground.W > 0 && ground.H > 0 {
				p.Shadow(ground, min(radius, min(ground.W, ground.H)/2), 0, 16, 34, -6, ui.RGB(5, 10, 22).Alpha(.34))
			}
			draw(state.shown, 1)
			if state.before != nil {
				k := easeRange(float32(p.Now().Sub(state.at))/float32(backdropFade), 0, 1)
				if k < 1 {
					draw(state.before, 1-k)
					p.AnimationFrame()
				} else {
					state.before = nil
				}
			}
		})
		ui.Column(c.Key("immersive-track-title")).Width(min(r.W, 700)).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c.Key("song"), tr.Name).FontSize(titleSize).FontWeight(700).LineHeight(1.15).TextColor(ink).TextAlign(ui.Center).MaxLines(2)
			if artist := tr.ArtistNames(); artist != "" {
				ui.Text(c.Key("artist"), artist).FontSize(max(12, titleSize*.57)).FontWeight(500).TextColor(ink.Alpha(.67)).TextAlign(ui.Center).MaxLines(2)
			}
			status := "正在加载歌词…"
			if loaded {
				status = "暂无歌词"
				raw, _ := a.pl.Lyrics()
				if pureMusic(raw) {
					status = "纯音乐，请欣赏"
				}
				if tr.QQID != 0 && a.pl.LyricsError() != nil {
					status = a.lyricUnavailable()
				}
			}
			ui.Text(c.Key("status"), status).Margin(4, 0, 0, 0).FontSize(12).TextColor(ink.Alpha(.5)).TextAlign(ui.Center).SingleLine()
		})
	})
}
