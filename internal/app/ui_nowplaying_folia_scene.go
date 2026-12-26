package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The rendering contract deliberately separates the three independently
// selected axes: visualizer, background, and scene. None reopens the
// browser/player or changes playback position.
func (a *app) foliaLyricsMotion() bool {
	return a.motion == motionFull && !a.settings.Visualizer.Static && !a.settings.PowerSaver
}

func (a *app) foliaSubtitle(l lyrics.Line) string {
	switch a.settings.Visualizer.SubtitleMode {
	case "none":
		return ""
	case "romanization":
		return l.Roman
	case "both":
		if l.Roman != "" && l.Translation != "" && l.Roman != l.Translation {
			return l.Roman + "\n" + l.Translation
		}
		if l.Translation != "" {
			return l.Translation
		}
		return l.Roman
	default:
		return l.Translation
	}
}

func (a *app) foliaSeek(c *ui.Context, tr *netease.Track, l lyrics.Line) {
	if a.more.npCalm.calm {
		a.more.npCalm.woke = true
		a.redraw()
		return
	}
	a.pl.Seek(max(0, l.At-a.lyricShift(tr.ID)))
	c.Invalidate()
}

func (a *app) foliaAppearance() foliaPlaybackLook {
	s := a.settings.Visualizer
	dark := a.pal.dark
	switch s.Appearance {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	// Folia's two original base palette roles, independent of the
	// browser's selected theme. The extra presets are local dual palettes.
	bg, ink, secondary, accent := ui.Hex("#f5f5f4"), ui.Hex("#1c1917"), ui.Hex("#44403c"), ui.Hex("#ea580c")
	if dark {
		bg, ink, secondary, accent = ui.Hex("#09090b"), ui.Hex("#f4f4f5"), ui.Hex("#a1a1aa"), ui.Hex("#f4f4f5")
	}
	if s.ThemeSource == "default" {
		switch s.ThemePreset {
		case "ocean":
			bg, ink, secondary, accent = ui.Hex("#e3e9ef"), ui.Hex("#202c3b"), ui.Hex("#64758a"), ui.Hex("#365f98")
			if dark {
				bg, ink, secondary, accent = ui.Hex("#101c2d"), ui.Hex("#eef5ff"), ui.Hex("#9aaec9"), ui.Hex("#7ba7e7")
			}
		case "mist":
			bg, ink, secondary, accent = ui.Hex("#e9ebee"), ui.Hex("#242932"), ui.Hex("#777d88"), ui.Hex("#627186")
			if dark {
				bg, ink, secondary, accent = ui.Hex("#1c2028"), ui.Hex("#f0f2f8"), ui.Hex("#aab1bc"), ui.Hex("#b8c4d5")
			}
		case "violet":
			bg, ink, secondary, accent = ui.Hex("#f0eaf6"), ui.Hex("#35243c"), ui.Hex("#7e688e"), ui.Hex("#8261bc")
			if dark {
				bg, ink, secondary, accent = ui.Hex("#241832"), ui.Hex("#f7edff"), ui.Hex("#c6add7"), ui.Hex("#caa7ec")
			}
		case "rose":
			bg, ink, secondary, accent = ui.Hex("#f6e8e9"), ui.Hex("#39272c"), ui.Hex("#85666f"), ui.Hex("#b95d78")
			if dark {
				bg, ink, secondary, accent = ui.Hex("#2e1e28"), ui.Hex("#ffecf3"), ui.Hex("#c5a3b2"), ui.Hex("#e5a0b7")
			}
		case "night":
			bg, ink, secondary, accent = ui.Hex("#e6e5e3"), ui.Hex("#292825"), ui.Hex("#777571"), ui.Hex("#515057")
			if dark {
				bg, ink, secondary, accent = ui.Hex("#0d0e12"), ui.Hex("#f5f4f2"), ui.Hex("#a5a5ab"), ui.Hex("#c9cbda")
			}
		}
	}
	if s.ThemeSource == "cover" {
		if art := a.npArt; art != nil && !art.failed && art.bmp != nil {
			// The playing art cache already extracted this image's vivid
			// color (dominantColor). Do not mix a previously selected
			// fixed preset into its theme. Derive both daylight and night
			// tones from the actual hue, with contrast-safe lightness and
			// capped chroma (a grayscale cover stays achromatic).
			_, chroma, hue := oklchOf(art.tint)
			tone := func(lightness, scale, cap float64) ui.Color {
				return ui.Oklch(float32(lightness), float32(min(chroma*scale, cap)), float32(hue))
			}
			if dark {
				bg, ink, secondary = tone(.21, .70, .075), tone(.94, .23, .035), tone(.72, .42, .065)
			} else {
				bg, ink, secondary = tone(.93, .62, .060), tone(.235, .58, .070), tone(.45, .46, .065)
			}
			accent = accentFor(art.tint, dark)
		}
	} else if s.ThemeSource == "custom" {
		parse := func(v string, fallback ui.Color) ui.Color {
			if len(v) == 7 && v[0] == '#' {
				return ui.Hex(v)
			}
			return fallback
		}
		bg = parse(s.CustomBackground, bg)
		ink = parse(s.CustomPrimary, ink)
		secondary = parse(s.CustomSecondary, secondary)
		accent = parse(s.CustomAccent, accent)
	}
	panel := ui.RGB(244, 244, 245).Alpha(.80)
	if dark {
		panel = ui.RGB(28, 28, 31).Alpha(.80)
	}
	if s.ThemeSource == "cover" {
		if dark {
			panel = bg.Mix(ui.Hex("#252527"), .42).Alpha(.80)
		} else {
			panel = bg.Mix(white, .40).Alpha(.80)
		}
	}
	return foliaPlaybackLook{Dark: dark, BG: bg, Ink: ink, Secondary: secondary, Accent: accent, Panel: panel, OnAccent: inkOnAccent(accent)}
}

type foliaTextKey struct {
	track                 int64
	index                 int
	text, sub, family     string
	words                 *lyrics.Word
	size, width, subscale float32
	weight                int
	center, right         bool
}
type foliaTextShape struct {
	key         foliaTextKey
	main, sub   *ui.TextLayout
	sweep       *sweepLayout
	w, h, mainH float32
}
type foliaShapeCache struct{ rows []foliaTextShape }

func (a *app) foliaMeasure(cache *foliaShapeCache, tr *netease.Track, index int, l lyrics.Line, width, size float32, weight int, center, sub bool, alignRight ...bool) foliaTextShape {
	right := len(alignRight) > 0 && alignRight[0]
	subtitle := ""
	if sub {
		subtitle = a.foliaSubtitle(l)
	}
	ss := float32(a.settings.Visualizer.SubtitleScale)
	if ss <= 0 {
		ss = 1
	}
	font := ui.Font{Family: a.lyricFamily(), Size: size, Weight: weight, LineHeight: 1.22}
	key := foliaTextKey{track: tr.ID, index: index, text: l.Text, sub: subtitle, family: font.Family, words: firstLyricWord(l.Words), size: size, width: width, subscale: ss, weight: weight, center: center, right: right}
	for k, m := range cache.rows {
		if m.key == key {
			if k > 0 {
				copy(cache.rows[1:k+1], cache.rows[:k])
				cache.rows[0] = m
			}
			return m
		}
	}
	m := foliaTextShape{key: key}
	var align ui.Align
	if center {
		align = ui.Center
	} else if right {
		align = ui.End
	} else {
		align = ui.Start
	}
	if len(l.Words) > 0 {
		m.sweep = layoutSweep(l.Words, font, width, npLyricSpacing, center, align)
		m.main = m.sweep.layout
	} else {
		m.main = ui.ShapeRichTextWith([]ui.Span{{Text: l.Text, LetterSpacing: npLyricSpacing}}, font, ui.TextShape{Width: width, Align: align})
	}
	m.w, m.mainH = m.main.Size()
	m.h = m.mainH
	if subtitle != "" {
		font.Size = max(13, size*.46) * ss
		font.Weight = 500
		m.sub = ui.ShapeRichTextWith([]ui.Span{{Text: subtitle}}, font, ui.TextShape{Width: width, Align: align})
		_, sh := m.sub.Size()
		m.h += sh + 8
	}
	if len(cache.rows) >= 32 {
		cache.rows = cache.rows[:31]
	}
	cache.rows = append(cache.rows, foliaTextShape{})
	copy(cache.rows[1:], cache.rows[:len(cache.rows)-1])
	cache.rows[0] = m
	return m
}

func (a *app) fitFoliaLine(cache *foliaShapeCache, tr *netease.Track, index int, line lyrics.Line, width, size, limit float32, weight int, center, sub bool, alignRight ...bool) foliaTextShape {
	m := a.foliaMeasure(cache, tr, index, line, width, size, weight, center, sub, alignRight...)
	for tries := 0; tries < 3 && m.h > limit && size > 12; tries++ {
		size = max(12, size*float32(math.Sqrt(float64(limit/m.h)))*.96)
		m = a.foliaMeasure(cache, tr, index, line, width, size, weight, center, sub, alignRight...)
	}
	return m
}

// A single retained lyric node owns its real seek target and paints native
// word timing at display rate. The cache only holds nearby words, not the
// entire song. Timed and plain lines share exact wrapping and script font.
func (a *app) foliaMeasuredRow(c *ui.Context, tr *netease.Track, index int, line lyrics.Line, m foliaTextShape, rect ui.Rect, scale, alpha float32, active bool, look foliaPlaybackLook) ui.Element {
	key := immersiveLineKey{song: tr.ID, index: index, start: line.At}
	row := ui.ButtonBase(c.Key(key)).Absolute().Left(rect.X).Top(rect.Y).Size(rect.W, m.h).FocusRing(false).Label(line.Text)
	if row.Hovered() || row.FocusVisible() {
		alpha = max(alpha, .74)
	}
	if a.foliaLyricsMotion() {
		row.AnimatePose(ui.Pose{Scale: scale, Fade: 1 - alpha}, ui.Animation{Duration: 260 * time.Millisecond, Ease: motionEase})
		row.Transition(ui.ElementTransition{Duration: 300 * time.Millisecond, Ease: motionEase, Position: true, Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}})
	} else {
		row.Scale(scale, scale).Opacity(alpha)
	}
	if a.more.npCalm.calm {
		row.Cursor(ui.CursorNone)
	}
	if row.Clicked() {
		a.foliaSeek(c, tr, line)
	}
	row.Children(func() {
		main := ui.Box(c.Key("words")).Absolute().Left(0).Top(0).Width(rect.W).Height(m.mainH).PassThrough()
		main.Draw(func(p *ui.Painter, r ui.Rect) {
			if active && m.sweep != nil && a.pl.Current() != nil && a.pl.Current().ID == tr.ID {
				i, f := lyrics.SungAt(line.Words, a.lyricNow(p.Now(), a.pl))
				row, x := m.sweep.sweepTo(i, f)
				paintSweep(p, m.sweep, ui.Point{X: r.X, Y: r.Y}, row, x, sweepPaint{dim: look.Ink.Alpha(.48), bright: look.Ink, feather: sweepEdge(m.key.size, m.sweep.edgeRoom(i, row, x))})
				if a.pl.Playing() {
					p.AnimationFrame()
				}
			} else {
				p.TextLayout(m.main, r.X, r.Y, look.Ink)
			}
		})
		if m.sub != nil {
			_, h := m.sub.Size()
			ui.Box(c.Key("translation")).Absolute().Left(0).Top(m.mainH+8).Size(rect.W, h).Label(m.key.sub).PassThrough().
				Draw(func(p *ui.Painter, r ui.Rect) { p.TextLayout(m.sub, r.X, r.Y, look.Secondary) })
		}
	})
	return row
}

func foliaIndex(lines []lyrics.Line, pos time.Duration) int {
	return lyrics.Index(lines, pos)
}

// The source's Still has three centered rows and no portrait or title
// placeholder. Blank/missing neighbors do not displace the active focus.
func (a *app) drawFoliaStill(c *ui.Context, tr *netease.Track, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook, cache *foliaShapeCache) {
	if len(lines) == 0 {
		return
	}
	f := max(22, min(44, min(room.W*.037, room.H*.105))) * a.lyricScale()
	width := min(room.W-24, 900)
	if width <= 0 {
		return
	}
	center := max(0, cur)
	var slots [3]struct {
		index    int
		line     lyrics.Line
		m        foliaTextShape
		scale, h float32
	}
	for i := range slots {
		j := center + i - 1
		s := &slots[i]
		s.index = -1
		s.scale = 1
		if i != 1 {
			s.scale = .75
		}
		if j < 0 || j >= len(lines) {
			continue
		}
		s.index = j
		s.line = a.npLine(lines[j])
		s.m = a.fitFoliaLine(cache, tr, j, s.line, width, f, room.H*.43, 700, true, true)
		s.h = s.m.h * s.scale
	}
	mid := room.Y + room.H*.49
	gap := max(14, min(32, room.H*.05))
	activeH := max(f, slots[1].h)
	// Neighbor glyphs may themselves be very long. Keep the active line
	// anchored while fitting each context row into its real half-room.
	for i := range slots {
		if i == 1 || slots[i].index < 0 || slots[i].m.h <= 0 {
			continue
		}
		space := mid - room.Y
		if i == 2 {
			space = room.Y + room.H - mid
		}
		slots[i].scale = min(slots[i].scale, max(0, space-activeH/2-gap-3)/slots[i].m.h)
		slots[i].h = slots[i].m.h * slots[i].scale
	}
	for i, s := range slots {
		if s.scale < .26 {
			continue
		}
		if s.index < 0 {
			continue
		}
		alpha := float32(.30)
		y := mid
		if i == 0 {
			y -= activeH/2 + gap + s.h/2
		}
		if i == 2 {
			y += activeH/2 + gap + s.h/2
		}
		if i == 1 {
			alpha = 1
			if cur < 0 {
				alpha = .55
			}
		}
		a.foliaMeasuredRow(c, tr, s.index, s.line, s.m, ui.Rect{X: room.X + (room.W-width)/2, Y: y - s.m.h/2, W: width, H: s.m.h}, s.scale, alpha, i == 1 && cur >= 0, look)
	}
}

func (a *app) foliaNoLyrics(c *ui.Context, room ui.Rect, loaded bool, look foliaPlaybackLook) {
	label := "暂无歌词"
	if !loaded {
		label = "等待歌词…"
	}
	ui.Column(c.Key("empty-lyric")).Absolute().Left(room.X).Top(room.Y).Size(room.W, room.H).Center().PassThrough().Children(func() {
		ui.Text(c, label).FontSize(25).FontWeight(500).TextColor(look.Secondary.Alpha(.65))
	})
}

// Classic, Partita and Tilt are all word-driven but have different
// composition. A cached, bounded group of glyph layouts is painted by
// media time, so no per-word UI-tree rebuilding or full-screen filter.
type foliaSprite struct {
	word                     lyrics.Word
	layout                   *ui.TextLayout
	x, y, w, h, angle, scale float32
	col                      int
}
type foliaSpriteKey struct {
	track        int64
	mode         string
	line         time.Duration
	text, family string
	words        *lyrics.Word
	w, h, f      float32
}
type foliaSpriteLayout struct {
	key    foliaSpriteKey
	items  []foliaSprite
	guides [][4]float32
	timed  bool
}
type foliaSpriteCache struct{ last foliaSpriteLayout }

func (a *app) foliaSpritePlan(cache *foliaSpriteCache, tr *netease.Track, mode string, line lyrics.Line, room ui.Rect, fontSize float32) foliaSpriteLayout {
	key := foliaSpriteKey{track: tr.ID, mode: mode, line: line.At, text: line.Text, family: a.lyricFamily(), words: firstLyricWord(line.Words), w: room.W, h: room.H, f: fontSize}
	if cache.last.key == key {
		return cache.last
	}
	l := foliaSpriteLayout{key: key}
	words := line.Words
	l.timed = len(words) > 0
	if !l.timed {
		// Untimed text still has each style's actual geometry; these are
		// display chunks only, never invented karaoke timestamps.
		runes := []rune(line.Text)
		step := max(1, min(5, (len(runes)+11)/12))
		for i := 0; i < len(runes); i += step {
			words = append(words, lyrics.Word{Text: string(runes[i:min(len(runes), i+step)]), Start: line.At, End: line.End})
		}
	}
	if len(words) == 0 || len(words) > 96 {
		cache.last = l
		return l
	}
	f := fontSize
	if mode == "partita" {
		f *= .82
	}
	if mode == "tilt" {
		f *= 1.12
	}
	seed := float64(line.At/time.Millisecond) + float64(tr.ID%281)
	placed := false
	for tries := 0; tries < 3; tries++ {
		l.items = l.items[:0]
		l.guides = l.guides[:0]
		for i, word := range words {
			if word.Text == "" {
				continue
			}
			font := ui.Font{Family: key.family, Size: f, Weight: 750, LineHeight: 1.2}
			if mode == "tilt" {
				font.Weight = 500
				font.Italic = (i/3)%2 == 1
			}
			t := ui.ShapeText(word.Text, font, 0)
			w, h := t.Size()
			r := lineRandom(seed, float64(i)*11+4)
			s := foliaSprite{word: word, layout: t, w: w, h: h, scale: 1}
			if mode == "classic" {
				s.angle = (r - .5) * 13
				s.scale = 1 + .16*lineRandom(seed, float64(i)*13+1)
			}
			l.items = append(l.items, s)
		}
		if len(l.items) == 0 {
			break
		}
		switch mode {
		case "partita":
			// Right-to-left columns of timed chunks; guide strokes
			// are around each column rather than a single western row.
			n := len(l.items)
			rows := max(3, min(6, int(room.H/(f*1.55))))
			cols := (n + rows - 1) / rows
			cw := float32(0)
			for _, s := range l.items {
				cw = max(cw, s.w+f*.6)
			}
			if float32(cols)*cw > room.W*.78 || float32(rows)*f*1.5 > room.H*.8 {
				f *= .77
				continue
			}
			startX := (room.W - float32(cols)*cw) / 2
			for i := range l.items {
				col, at := i/rows, i%rows
				count := min(rows, n-col*rows)
				s := &l.items[i]
				s.col = col
				s.x = startX + float32(cols-1-col)*cw + (cw-s.w)/2
				s.y = (room.H-float32(count)*f*1.5)/2 + float32(at)*f*1.5
			}
			for i := 0; i < cols; i++ {
				x := startX + float32(i)*cw
				l.guides = append(l.guides, [4]float32{x, room.H * .18, x, room.H * .82})
			}
		default:
			// Measured rows for classic scattered words or Tilt's
			// offset typographic rows (not a copy of a web canvas).
			gap := f * .30
			limit := room.W * .81
			if mode == "tilt" {
				gap = f * .16
				limit = room.W * .72
				if len(l.items) >= 4 {
					var sum float32
					for _, s := range l.items {
						sum += s.w + gap
					}
					limit = min(limit, max(f*2, sum*.57))
				}
			}
			rowStarts := []int{0}
			rowWidths := []float32{0}
			for i := range l.items {
				s := &l.items[i]
				at := len(rowWidths) - 1
				take := s.w*max(1, s.scale) + gap
				if rowWidths[at]+take > limit && rowWidths[at] > 0 {
					rowStarts = append(rowStarts, i)
					rowWidths = append(rowWidths, 0)
					at++
				}
				rowWidths[at] += take
			}
			rowHeight := f * 1.75
			wide := false
			for _, rw := range rowWidths {
				if rw > room.W*.96 {
					wide = true
					break
				}
			}
			if wide || float32(len(rowWidths))*rowHeight > room.H*.88 {
				f *= .80
				continue
			}
			for row, from := range rowStarts {
				to := len(l.items)
				if row+1 < len(rowStarts) {
					to = rowStarts[row+1]
				}
				x := (room.W - rowWidths[row]) / 2
				if mode == "classic" {
					x += float32((row%3)-1) * min(f*.6, room.W*.06)
				}
				for i := from; i < to; i++ {
					s := &l.items[i]
					s.col = row
					s.x = x
					s.y = (room.H-float32(len(rowWidths))*rowHeight)/2 + float32(row)*rowHeight
					if mode == "classic" {
						s.y += (lineRandom(seed, float64(i)*7+8) - .5) * f * .42
					}
					if mode == "tilt" && row%2 == 1 {
						s.angle = -8
						s.y += float32(i%2*2-1) * f * .11
					}
					x += s.w*max(1, s.scale) + gap
				}
			}
		}
		placed = true
		break
	}
	if !placed {
		// The measured-line fallback must handle oversized words;
		// never draw unplaced word chunks at (0,0).
		l.items, l.guides = nil, nil
	}
	cache.last = l
	return l
}

func (a *app) drawFoliaAnimated(c *ui.Context, mode string, tr *netease.Track, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook, cache *foliaShapeCache) {
	if cur < 0 || cur >= len(lines) {
		return
	}
	line := a.npLine(lines[cur])
	// Folia uses a centered ~70vh visual field with shared subtitle
	// below. Keep the transport/chrome separate and the focus stable.
	subRoom := max(48, min(100, room.H*.19))
	main := ui.Rect{X: room.X, Y: room.Y + room.H*.03, W: room.W, H: max(1, room.H-subRoom)}
	size := max(24, min(68, min(room.W*.048, room.H*.14))) * a.lyricScale()
	if mode == "tilt" {
		size = max(28, min(78, min(room.W*.057, room.H*.16))) * a.lyricScale()
	}
	host := ui.Box(c.Key("animated-focus")).Absolute().Left(main.X).Top(main.Y).Size(main.W, main.H).PassThrough()
	sprites := ui.Local(host, "sprites", func() foliaSpriteCache { return foliaSpriteCache{} })
	plan := a.foliaSpritePlan(sprites, tr, mode, line, ui.Rect{W: main.W, H: main.H}, size)
	if len(plan.items) == 0 {
		// Untimed lyrics remain whole, not falsely timed word-by-word.
		m := a.fitFoliaLine(cache, tr, cur, line, main.W*.83, size, main.H*.66, 700, true, false)
		a.foliaMeasuredRow(c, tr, cur, line, m, ui.Rect{X: main.X + main.W*.085, Y: main.Y + (main.H-m.h)/2, W: main.W * .83, H: m.h}, 1, 1, true, look)
	} else {
		host.Label(line.Text).Draw(func(p *ui.Painter, r ui.Rect) {
			at := a.lyricNow(p.Now(), a.pl)
			for _, g := range plan.guides {
				p.Line(r.X+g[0], r.Y+g[1], r.X+g[2], r.Y+g[3], 1, look.Secondary.Alpha(.22))
			}
			for _, s := range plan.items {
				start, end := s.word.Start, max(s.word.End, s.word.Start+120*time.Millisecond)
				since := float32((at - start).Seconds()) + .08
				if mode == "tilt" {
					since += .17
				}
				rise := easeOutCubic(max(0, since) / .32)
				if since < 0 {
					rise = .05
				}
				progress := clamp01(float32(at-start) / float32(max(time.Millisecond, end-start)))
				after := max(float32((at - end).Seconds()), 0)
				pulse := float32(math.Sin(float64(progress) * math.Pi))
				if after > 0 {
					pulse *= 1 - easeOutCubic(after/.6)
				}
				alpha := min(1, .20+.80*rise)
				if after > 0 {
					alpha = lerp(1, .69, easeOutCubic(after/.6))
				}
				scale := s.scale * (.88 + .12*rise + .19*pulse)
				if !plan.timed {
					rise, alpha, pulse, scale = 1, 1, 0, s.scale
				} else if !a.foliaLyricsMotion() {
					rise, scale = 1, s.scale
				}
				x, y := r.X+s.x, r.Y+s.y+(1-rise)*18
				col := look.Ink
				if mode == "tilt" && s.col%2 == 1 {
					col = look.Accent
				}
				p.Transform(ui.Scaling(scale, scale).Then(ui.Rotation(s.angle*(.7+.3*rise))), x+s.w/2, y+s.h/2, func() {
					// The color reads the actual timing, accented only
					// while this displayed word is being sung.
					col = col.Mix(look.Accent, pulse*.22)
					p.TextLayout(s.layout, x, y, col.Alpha(alpha))
				})
			}
			if plan.timed && a.pl.Playing() {
				p.AnimationFrame()
			}
		})
		// Native semantic click target, not an invisible old masthead.
		b := ui.ButtonBase(c.Key("animated-seek")).Absolute().Left(main.X+main.W*.10).Top(main.Y+main.H*.10).Size(main.W*.80, main.H*.80).FocusRing(false).Label(line.Text)
		if b.Clicked() {
			a.foliaSeek(c, tr, line)
		}
	}
	ui.Column(c.Key("subtitle-rail")).Absolute().Left(room.X+room.W*.08).Top(room.Y+room.H-subRoom).Size(room.W*.84, subRoom).Center().Gap(7).PassThrough().Children(func() {
		if sub := a.foliaSubtitle(line); sub != "" {
			ui.Text(c.Key("translation"), sub).FontSize(18 * max(.5, float32(a.settings.Visualizer.SubtitleScale))).TextColor(look.Secondary).TextAlign(ui.Center).MaxLines(2)
		}
		if cur+1 < len(lines) {
			next := lines[cur+1]
			b := ui.ButtonBase(c.Key("next")).Label(next.Text).FocusRing(false).Center()
			b.Children(func() {
				ui.Text(c, next.Text).FontSize(15).TextColor(look.Secondary.Alpha(.58)).TextAlign(ui.Center).MaxLines(1)
			})
			if b.Clicked() {
				a.foliaSeek(c, tr, next)
			}
		}
	})
}

// The Monet poster composition is separate from the ordinary full-screen
// lyrics. It uses the real artwork and metadata, and the left lyric rail
// retains the steady focus at 46% of its height. None is a valid portrait
// choice. Mirroring reverses both the composition and alignment.
func (a *app) drawFoliaMonet(c *ui.Context, tr *netease.Track, art *artwork, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook, cache *foliaShapeCache) {
	prefs := a.settings.Visualizer
	portrait := prefs.Portrait != "none" && room.W >= 700
	gap := max(18, min(52, room.W*.045))
	// The square print grows into the text column rather than stretching
	// a square album into a tall crop. The rectangular option preserves
	// the source's .74 aspect. Both respect the same screen edge.
	coverW := min(450, room.W*.30)
	coverH := min(room.H*.79, coverW/0.74)
	if prefs.MonetPortraitStyle != "rectangular" {
		coverW = min(room.H*.80, min(room.W*.44, coverW*1.35135))
		coverH = coverW
	} else {
		coverW = min(coverW, coverH*.74)
	}
	type portraitDrag struct {
		off                     ui.Point
		last                    float64
		mirror, ready, dragging bool
	}
	dragHost := ui.Box(c.Key("monet-drag-state")).Absolute().Left(0).Top(0).Size(1, 1).PassThrough()
	drag := ui.Local(dragHost, "position", func() portraitDrag { return portraitDrag{} })
	sign := float32(1)
	if prefs.Mirror {
		sign = -1
	}
	maxShift := min(float32(150), room.W*.18)
	if !drag.ready || drag.last != prefs.MonetOffset || drag.mirror != prefs.Mirror {
		drag.off = ui.Point{X: sign * max(-maxShift, float32(prefs.MonetOffset))}
		drag.last, drag.mirror, drag.ready = prefs.MonetOffset, prefs.Mirror, true
		drag.dragging = false
	}
	reserve := min(maxShift, abs32(drag.off.X))
	textW := room.W
	if portrait {
		textW = max(180, room.W-coverW-gap-reserve)
	}
	x := room.X
	if portrait && prefs.Mirror {
		x += coverW + gap + reserve
	}
	// Leave enough room for an actual two-line title even at minimum height.
	metaH := min(room.H*.47, max(152, min(206, room.H*.34)))
	headY := room.Y + room.H*.07
	if len(lines) == 0 {
		headY = room.Y + room.H*.24
	}
	header := ui.Column(c.Key("monet-meta")).Absolute().Left(x).Top(headY).Width(textW).Height(metaH).Gap(6).AlignItems(ui.Start)
	if prefs.Mirror {
		header.AlignItems(ui.End)
	}
	header.Children(func() {
		if artist := tr.ArtistNames(); artist != "" {
			ui.Text(c, artist).Italic().FontSize(max(17, min(29, room.W*.020))).TextColor(look.Ink.Alpha(.9)).SingleLine()
		}
		ui.Box(c).Width(1).Height(max(21, min(48, room.H*.081))).Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{Angle: 180, From: look.Ink.Alpha(.55), To: ui.Transparent}, 0)
		})
		ui.Text(c, tr.Name).FontSize(max(23, min(45, min(textW*.073, room.W*.037)))).FontWeight(650).TextColor(look.Ink).LineHeight(1.08).MaxLines(2)
		if tr.Album.Name != "" {
			ui.Text(c, tr.Album.Name).FontSize(14).TextColor(look.Secondary).SingleLine()
		}
	})
	if portrait {
		cw, ch := coverW, coverH
		cx := room.X + room.W - cw
		if prefs.Mirror {
			cx = room.X
		}
		bmp := bitmap(art)
		radius := min(float32(32), cw*.085)
		frame := ui.Box(c.Key("monet-print")).Absolute().Left(cx).Top(room.Y+(room.H-ch)/2).Size(cw, ch).Radius(radius).
			Background(look.Panel).Shadow(0, 22, 54, -12, look.Accent.Alpha(.26)).Center().Label("专辑封面")
		if prefs.MonetHanger != "never" {
			bounds := ui.Rect{X: -maxShift, W: maxShift}
			if prefs.Mirror {
				bounds.X = 0
			}
			frame.Draggable(&drag.off, ui.DraggableOptions{Axis: ui.Horizontal, Bounds: &bounds, Rigid: true, Animation: ui.Animation{Duration: time.Millisecond}})
			off := frame.DragOffset()
			if frame.Dragging() {
				drag.dragging = true
			} else if drag.dragging {
				drag.dragging = false
				value := float64(max(-maxShift, min(0, sign*off.X)))
				drag.last = value
				a.setFoliaVisualizer(func(p *foliaPlaybackSettings) { p.MonetOffset = value })
			}
			if frame.Hovered() || frame.Dragging() {
				frame.Cursor(ui.CursorGrab)
			}
		} else {
			frame.Translate(drag.off.X, 0)
		}
		state := ui.Local(frame, "portrait-handoff", func() immersiveCoverState { return immersiveCoverState{} })
		if bmp != nil && bmp != state.shown {
			state.before, state.shown, state.at = state.shown, bmp, c.Now()
		}
		if tr.Album.PicURL == "" {
			state.before, state.shown = nil, nil
		}
		if !a.foliaLyricsMotion() {
			state.before = nil
		}
		frame.Draw(func(p *ui.Painter, r ui.Rect) {
			draw := func(b *ui.Bitmap, alpha float32) {
				if b == nil {
					return
				}
				bw, bh := b.Size()
				if bw <= 0 || bh <= 0 {
					return
				}
				p.Clip(r, radius, func() {
					p.ImageRegion(b, ui.Rect{}, coverRect(r, float32(bw), float32(bh)), ui.ImageOptions{Tint: white.Alpha(alpha)})
				})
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
		frame.Children(func() {
			if state.shown == nil {
				ui.Icon(c, iconNote).Size(52, 52).TextColor(look.Secondary)
			}
			if prefs.MonetHanger != "never" && (prefs.MonetHanger == "always" || frame.Hovered() || frame.Dragging()) {
				grip := ui.Box(c.Key("portrait-hanger")).Absolute().Top(-15).Size(12, 42).Radius(999).
					Background(look.Panel).Border(1.5, look.Ink.Alpha(.45)).Label("立绘拖动条").PassThrough()
				if prefs.Mirror {
					grip.Left(20)
				} else {
					grip.Right(20)
				}
			}
		})
	}
	if prefs.Description != "never" {
		desc := ui.Row(c.Key("monet-description")).Absolute().Left(x).Bottom(3).Radius(999).Padding(8, 14).Gap(10).AlignItems(ui.Center).Background(look.Panel).Label("莫奈说明")
		alpha := float32(0)
		if prefs.Description == "always" || desc.Hovered() {
			alpha = 1
		}
		desc.Opacity(desc.AnimateTo("description", alpha, ui.Animation{Duration: 180 * time.Millisecond})).Children(func() {
			ui.Box(c).Size(7, 7).Radius(4).Background(look.Accent)
			ui.Text(c, "莫奈").FontSize(12).TextColor(look.Secondary)
		})
	}
	// Native spectrum uses the real engine's frequency bands only.
	// No dummy waveform in a silent, paused, static or unsupported source.
	if prefs.MonetAudio && a.pl.Playing() && a.foliaLyricsMotion() {
		audioW := min(450, textW*.80)
		audioX := x
		if prefs.Mirror {
			audioX += textW - audioW
		}
		ui.Box(c.Key("monet-real-audio")).Absolute().Left(audioX).Top(room.Y+room.H-23).Size(audioW, 23).PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) {
				levels, live := a.pl.Levels()
				if !live {
					return
				}
				slot := r.W / float32(len(levels))
				for i, value := range levels {
					if value <= .015 {
						continue
					}
					h := r.H * clamp01(value)
					p.Fill(ui.Rect{X: r.X + float32(i)*slot, Y: r.Y + r.H - h, W: max(1, slot*.53), H: h}, look.Accent.Alpha(.50), 1)
				}
				p.After(time.Second / 30)
			})
	}
	if len(lines) == 0 {
		return
	}
	railY := headY + metaH + 16
	railH := max(1, room.H-(railY-room.Y)-30)
	f := max(22, min(44, min(room.W*.031, textW*.064))) * a.lyricScale() * float32(prefs.MonetFontScale)
	current := max(cur, 0)
	center := railY + railH*.46
	var shapes [5]foliaTextShape
	var ll [5]lyrics.Line
	for i := -2; i <= 2; i++ {
		j := current + i
		if j < 0 || j >= len(lines) {
			continue
		}
		ll[i+2] = a.npLine(lines[j])
		shapes[i+2] = a.fitFoliaLine(cache, tr, j, ll[i+2], textW, f, railH*.5, 600, false, true, prefs.Mirror)
	}
	mainH := max(f, shapes[2].h)
	gapY := max(12, f*.43)
	yUp, yDown := center-mainH/2-gapY, center+mainH/2+gapY
	paint := func(i int, y, scale, alpha float32) {
		idx := current + i
		m := shapes[i+2]
		if idx < 0 || idx >= len(lines) || m.h == 0 {
			return
		}
		if y-m.h*scale/2 < railY || y+m.h*scale/2 > railY+railH {
			return
		}
		row := a.foliaMeasuredRow(c, tr, idx, ll[i+2], m, ui.Rect{X: x, Y: y - m.h/2, W: textW, H: m.h}, scale, alpha, i == 0 && cur >= 0, look)
		if prefs.Mirror {
			row.TransformOrigin(1, .5)
		} else {
			row.TransformOrigin(0, .5)
		}
	}
	paint(0, center, 1, 1)
	for d := 1; d <= 2; d++ {
		sc := float32(.88) * float32(math.Pow(.90, float64(d-1)))
		u, dn := shapes[2-d].h*sc, shapes[2+d].h*sc
		paint(-d, yUp-u/2, sc, max(.28, .52-float32(d-1)*.12))
		paint(d, yDown+dn/2, sc, max(.36, .72-float32(d-1)*.18))
		if u > 0 {
			yUp -= u + gapY
		}
		if dn > 0 {
			yDown += dn + gapY
		}
	}
}

func (a *app) drawFoliaExtraStyle(c *ui.Context, mode string, tr *netease.Track, art *artwork, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook) bool {
	if a.drawFoliaExtraTextStyle(c, mode, tr, art, lines, pos, cur, room, look) {
		return true
	}
	return a.drawFoliaExtraOrbitStyle(c, mode, tr, art, lines, pos, cur, room, look)
}

// Cinema is a native two-dimensional auditorium framing the independently
// chosen visualizer/background on the same wide screen. It does not change
// theme/style settings or claim the web version's 3D spatial audio engine.
func foliaCinemaRoom(w, h float32) ui.Rect {
	sw := min(w*.77, h*.68*14/7.57)
	sh := sw * 7.57 / 14
	return ui.Rect{X: (w - sw) / 2, Y: max(40, h*.12), W: sw, H: sh}
}
func foliaCinemaFrame(c *ui.Context, w, h float32, screen ui.Rect, look foliaPlaybackLook) {
	ui.Box(c.Key("cinema-auditorium")).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		shade := ui.Hex("#171015")
		p.Fill(ui.Rect{W: w, H: screen.Y}, shade, 0)
		p.Fill(ui.Rect{X: 0, Y: screen.Y, W: screen.X, H: screen.H}, ui.Hex("#24161d"), 0)
		p.Fill(ui.Rect{X: screen.X + screen.W, Y: screen.Y, W: w - screen.X - screen.W, H: screen.H}, ui.Hex("#24161d"), 0)
		p.FillGradient(ui.Rect{Y: screen.Y + screen.H, W: w, H: h - screen.Y - screen.H}, ui.LinearGradient{Angle: 180, From: ui.Hex("#2a1820"), To: ui.Hex("#100c12")}, 0)
		p.Stroke(ui.Rect{X: screen.X - 7, Y: screen.Y - 7, W: screen.W + 14, H: screen.H + 14}, ui.Hex("#65505b"), 5, 4)
		for side := 0; side < 2; side++ {
			for j := 0; j < 7; j++ {
				x := float32(j) * screen.X / 7
				if side == 1 {
					x = w - screen.X + x
				}
				p.FillGradient(ui.Rect{X: x, Y: screen.Y, W: max(1, screen.X/7-2), H: screen.H}, ui.LinearGradient{Angle: 90, From: ui.Hex("#3e202b"), To: ui.Hex("#24141c")}, 0)
			}
		}
		floor := screen.Y + screen.H + 18
		for row := 0; row < 3; row++ {
			y := floor + float32(row)*(h-floor)*.25
			cell := w / 16 * (1 + float32(row)*.09)
			for i := -2; i < 19; i++ {
				x := float32(i)*cell - float32(row)*6
				p.Fill(ui.Rect{X: x + 4, Y: y, W: cell - 8, H: max(12, min(44, (h-floor)*.2))}, ui.Hex("#352027").Mix(ui.Hex("#161018"), float32(row)*.17), 12)
			}
		}
	})
}

func (a *app) drawFoliaPlaybackScene(c *ui.Context, tr *netease.Track, art *artwork, w, h, calm float32) {
	look := a.foliaAppearance()
	prefs := a.settings.Visualizer
	mode := a.foliaStyle()
	lines, loaded := a.shownLyrics()
	pos := a.lyricPos()
	cur := foliaIndex(lines, pos)
	if a.pl.Playing() && cur+1 < len(lines) {
		c.After(max(time.Millisecond, lines[cur+1].At-pos+15*time.Millisecond))
	}
	room := ui.Rect{X: max(24, w*.055), Y: max(54, h*.07), W: w - 2*max(24, w*.055), H: max(1, h-max(54, h*.07)-105)}
	if mode == "pendolo" && prefs.Scene != "cinema" {
		// The Pendolo hub lies beyond the actual viewport edge, not
		// against an inset column which would visibly crop its clock.
		room.X, room.W = 0, w
	}
	if prefs.Scene == "cinema" {
		screen := foliaCinemaRoom(w, h)
		foliaCinemaFrame(c, w, h, screen, look)
		room = ui.Rect{X: screen.X + 14, Y: screen.Y + 12, W: screen.W - 28, H: max(1, screen.H-24)}
	}
	if room.W <= 0 || room.H <= 0 {
		return
	}
	// The opacity applies solely to visualizer content, not the shared
	// transport/back/panels. Shell stays fixed while styles exchange.
	holder := ui.Box(c.Key("folia-visualizer-stage")).Absolute().Left(room.X).Top(room.Y).Size(room.W, room.H).Opacity(float32(prefs.VisualizerOpacity)).PassThrough()
	if prefs.Scene == "cinema" {
		holder.Clip()
	}
	a.lyricFace(holder)
	holder.Children(func() {
		if !prefs.ShowLyrics {
			lines = nil
			cur = -1
		}
		scene := ui.Box(c.Key("style-" + mode)).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough()
		if a.foliaLyricsMotion() {
			scene.Transition(ui.ElementTransition{Duration: 300 * time.Millisecond, Ease: motionEase, Enter: &ui.Motion{Opacity: 0, Scale: .985}, Exit: &ui.Motion{Opacity: 0, Scale: 1.015}})
		}
		cache := ui.Local(scene, "nearby-lyric-shapes", func() foliaShapeCache { return foliaShapeCache{} })
		local := ui.Rect{W: room.W, H: room.H}
		scene.Children(func() {
			if mode == "monet" {
				if !prefs.ShowLyrics {
					lines = nil
					cur = -1
				}
				a.drawFoliaMonet(c, tr, art, lines, pos, cur, local, look, cache)
				return
			}
			if lyrics.IsPlain(lines) {
				if !prefs.ShowLyrics {
					return
				}
				// No timestamps means no invented singing. Plain lyrics
				// remain scrollable within the same focus field.
				ui.Column(c.Key("plain-lyrics")).Absolute().Left(local.W*.12).Top(0).Size(local.W*.76, local.H).Gap(14).Children(func() {
					ui.Text(c, "歌词无时间轴，不随播放滚动").FontSize(12).TextColor(look.Secondary).AlignSelf(ui.Center)
					ui.Scroll(c).Grow(1).Children(func() {
						ui.Column(c).Gap(18).AlignItems(ui.Center).Children(func() {
							for i, l := range lines {
								ui.Text(c.Key(i), l.Text).FontSize(27 * a.lyricScale()).TextAlign(ui.Center).FontWeight(600).TextColor(look.Ink)
							}
						})
					})
				})
				return
			}
			if a.drawFoliaExtraStyle(c, mode, tr, art, lines, pos, cur, local, look) {
				return
			}
			if mode == "still" {
				a.drawFoliaStill(c, tr, lines, pos, cur, local, look, cache)
				return
			}
			if !prefs.ShowLyrics {
				return
			}
			if len(lines) == 0 {
				a.foliaNoLyrics(c, local, loaded, look)
				return
			}
			if cur < 0 {
				ui.Column(c.Key("intro")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().PassThrough().Children(func() { ui.Text(c, "·  ·  ·").FontSize(31).TextColor(look.Secondary) })
				return
			}
			if mode != "partita" && mode != "tilt" {
				mode = "classic"
			}
			a.drawFoliaAnimated(c, mode, tr, lines, pos, cur, local, look, cache)
		})
	})
	_ = calm
}
