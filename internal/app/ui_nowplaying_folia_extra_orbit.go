package app

import (
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/segmenter"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Native listening-stage interpretations of Folia's Claddagh and Pendolo.
// Reference: chthollyphile/folia-major a5e21ea2, claddagh/VisualizerCladdagh,
// CladdaghRingLine, pendolo/VisualizerPendolo and pendoloGeometry. The native
// geometry, drawing and caches below are independent; no web renderer/assets.
func (a *app) drawFoliaExtraOrbitStyle(c *ui.Context, mode string, tr *netease.Track, art *artwork, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook) bool {
	switch mode {
	case "claddagh":
		if room.W > 0 && room.H > 0 {
			a.foliaCladdagh(c, tr, lines, pos, cur, room, look)
		}
		return true
	case "pendolo":
		if room.W > 0 && room.H > 0 {
			a.foliaPendolo(c, tr, art, lines, pos, cur, room, look)
		}
		return true
	}
	return false
}

func orbitFraction(x, from, to time.Duration) float32 {
	if x <= from {
		return 0
	}
	if x >= to || to <= from {
		return 1
	}
	return float32(x-from) / float32(to-from)
}

func orbitEase(v float32) float32 {
	v = clamp01(v)
	return v * v * (3 - 2*v)
}

func orbitTrackID(tr *netease.Track) int64 {
	if tr != nil {
		return tr.ID
	}
	return 0
}

// Cache actual shaped grapheme glyphs and the source word timing. Claddagh
// rotates these individually without recreating or shaping text each frame.
type orbitGlyph struct {
	shape      *ui.TextLayout
	w, h       float32
	advance    float32
	start, end time.Duration
	visible    bool
}

type orbitGlyphLine struct {
	index        int
	track        int64
	text, family string
	word         *lyrics.Word
	size         float32
	start, end   time.Duration
	glyphs       []orbitGlyph
	total        float32
}

type orbitGlyphPose struct {
	glyph                                        *orbitGlyph
	x, y, angle, scale, depth, opacity, progress float32
}

type orbitGlyphCache struct {
	lines []orbitGlyphLine
	poses []orbitGlyphPose
}

func orbitGraphemes(s string) []string {
	var seg segmenter.Segmenter
	seg.Init([]rune(s))
	it := seg.GraphemeIterator()
	out := make([]string, 0, len([]rune(s)))
	for it.Next() {
		out = append(out, string(it.Grapheme().Text))
	}
	return out
}

func (a *app) orbitGlyphLine(cache *orbitGlyphCache, track int64, index int, l lyrics.Line, size float32) *orbitGlyphLine {
	family := a.lyricFamily()
	var word *lyrics.Word
	if len(l.Words) > 0 {
		word = &l.Words[0]
	}
	for k := range cache.lines {
		v := &cache.lines[k]
		if v.index == index && v.track == track && v.text == l.Text && v.family == family && v.size == size && v.word == word && v.start == l.At && v.end == l.End {
			// Callers consume the entry before asking for another line.
			return v
		}
	}
	v := orbitGlyphLine{index: index, track: track, text: l.Text, family: family, word: word, size: size, start: l.At, end: l.End}
	font := ui.Font{Family: family, Size: size, Weight: 700, LineHeight: 1.12}
	// If a line is line-timed rather than word-timed, distributing its timing
	// across its own actual text is the same honest behavior as a line sweep.
	addWord := func(text string, from, to time.Duration) {
		parts := orbitGraphemes(text)
		if len(parts) == 0 {
			return
		}
		to = max(from+time.Millisecond, to)
		for j, part := range parts {
			start := from + (to-from)*time.Duration(j)/time.Duration(len(parts))
			end := from + (to-from)*time.Duration(j+1)/time.Duration(len(parts))
			g := orbitGlyph{start: start, end: end, visible: strings.TrimSpace(part) != ""}
			if g.visible {
				g.shape = ui.ShapeRichTextWith([]ui.Span{{Text: part}}, font, ui.TextShape{})
				g.w, g.h = g.shape.Size()
			}
			if g.w <= 0 {
				g.w = size * .32
			}
			if g.h <= 0 {
				g.h = size * 1.12
			}
			g.advance = g.w + size*.20
			v.glyphs = append(v.glyphs, g)
			v.total += g.advance
		}
	}
	if len(l.Words) > 0 {
		for _, w := range l.Words {
			addWord(w.Text, w.Start, w.End)
		}
	} else {
		addWord(l.Text, l.At, max(l.At+time.Second, l.End))
	}
	// The small cache is retained only by the mounted visualizer. A resize
	// or customized font doesn't leave old layouts indefinitely resident.
	if len(cache.lines) >= 12 {
		copy(cache.lines, cache.lines[1:])
		cache.lines = cache.lines[:11]
	}
	cache.lines = append(cache.lines, v)
	return &cache.lines[len(cache.lines)-1]
}

func orbitGlyphFocus(l *orbitGlyphLine, pos time.Duration) float32 {
	if len(l.glyphs) == 0 {
		return 0
	}
	var x float32
	for _, g := range l.glyphs {
		if pos <= g.end {
			return x + g.advance*(.5+orbitFraction(pos, g.start, g.end)*.5)
		}
		x += g.advance
	}
	return max(0, l.total-l.glyphs[len(l.glyphs)-1].advance*.5)
}

// In this shallow inclined orbit the near arc is large and focused while
// the opposite line reads as a small translucent return. Depth spacing keeps
// the type readable, and measured advance, not character count, sets distance.
func orbitProject(theta, radius, tilt float64, focus, lineFade, alpha float32) orbitGlyphPose {
	sn, cs := math.Sincos(theta)
	depth := float32((cs + 1) * .5)
	x := radius * sn * (.42 + .58*float64(depth))
	y := radius * .12 * cs
	s, c := math.Sincos(tilt)
	// tangent direction remains readable even on the return half
	tangent := math.Atan2(-.12*sn, cs) + tilt
	for tangent > math.Pi/2 {
		tangent -= math.Pi
	}
	for tangent < -math.Pi/2 {
		tangent += math.Pi
	}
	scale := (.24 + .79*depth) * (1 + focus)
	return orbitGlyphPose{
		x: float32(x*c - y*s), y: float32(x*s + y*c),
		angle: max(-38, min(38, float32(tangent*180/math.Pi))), scale: scale,
		depth: depth, opacity: lineFade * alpha * (.18 + .82*depth*depth),
	}
}

func orbitStroke(p *ui.Painter, x0, y0, x1, y1, width float32, ink ui.Color) {
	dx, dy := x1-x0, y1-y0
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < .01 {
		return
	}
	angle := float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
	p.Transform(ui.Rotation(angle), x0, y0, func() {
		p.Fill(ui.Rect{X: x0, Y: y0 - width*.5, W: length, H: width}, ink, width*.5)
	})
}

// Preserve measured kerning-like clearance when the focal characters
// magnify. On the narrow curved end this clamps only glyphs that would touch;
// depth and focus remain visible on real (including CJK) graphemes.
func orbitSeparateGlyphs(poses []orbitGlyphPose) {
	for i := 1; i < len(poses); i++ {
		u, v := &poses[i-1], &poses[i]
		d := float32(math.Hypot(float64(v.x-u.x), float64(v.y-u.y)))
		inkU := max(u.glyph.w, u.glyph.h*.72) * u.scale
		inkV := max(v.glyph.w, v.glyph.h*.72) * v.scale
		want := (inkU+inkV)*.55 + 3
		if d < want {
			f := max(.1, d/want)
			u.scale *= f
			v.scale *= f
		}
	}
}

func orbitMix(a, b ui.Color, f float32) ui.Color {
	f = clamp01(f)
	return ui.RGB(uint8(lerp(float32(a.R), float32(b.R), f)), uint8(lerp(float32(a.G), float32(b.G), f)), uint8(lerp(float32(a.B), float32(b.B), f)))
}

func (a *app) orbitMediaPower() float32 {
	if a.pl == nil || !a.pl.Playing() || (!a.foliaLyricsMotion() || a.motion == motionLite) {
		return 0
	}
	l, ok := a.pl.Levels()
	if !ok {
		return 0
	}
	var v float32
	for i := 0; i < min(5, len(l)); i++ {
		v += clamp01(l[i])
	}
	return v / 5
}

func (a *app) orbitPaintPos(p *ui.Painter, tr *netease.Track, fixed time.Duration) time.Duration {
	if a.pl != nil && tr != nil && a.pl.Current() != nil && a.pl.Current().ID == tr.ID {
		return a.lyricNow(p.Now(), a.pl)
	}
	return fixed
}

func (a *app) orbitIsPlaying() bool { return a.pl != nil && a.pl.Playing() }

func (a *app) foliaCladdagh(c *ui.Context, tr *netease.Track, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook) {
	host := ui.Box(c.Key("folia-claddagh")).Absolute().Left(room.X).Top(room.Y).Size(room.W, room.H).PassThrough()
	cache := ui.Local(host, "glyph-layouts", func() orbitGlyphCache { return orbitGlyphCache{} })
	s := a.settings.Visualizer
	moving := a.foliaLyricsMotion() && a.motion != motionLite
	scale := a.lyricScale()
	// Constrain the diagonal by the real available height as well as width.
	// This keeps a short window and a far-from-square one usable.
	theta := -foliaClamp(s.OrbitTilt, 0, 60, 45) * math.Pi / 180
	size := max(20, min(64, room.H*.09)) * scale
	size = min(size, min(room.W, room.H)*.18)
	rawR := float64(min(room.W*.44, 560)) * foliaClamp(s.OrbitRadius, .5, 1.5, 1)
	radius := min(rawR, float64(max(24, room.H*.40))/(math.Abs(math.Sin(theta))+.12))
	radius = min(radius, float64(max(26, room.W*.48))/(math.Abs(math.Cos(theta))+.10))
	focus := float32(foliaClamp(s.OrbitFocus, 0, 1.5, .65))
	if s.Mirror {
		theta = -theta
	}
	// Choose the nearest real line before a lyric begins or between lines.
	base := cur
	if base < 0 && len(lines) > 0 {
		base = 0
	}
	if base >= len(lines) {
		base = len(lines) - 1
	}
	if base >= 0 && s.ShowLyrics {
		host.Label(lines[base].Text)
	}
	var entries [3]*orbitGlyphLine
	// Allocate enough cache capacity before obtaining addresses into it;
	// no append can relocate these entries within this frame.
	if cap(cache.lines) < 12 {
		cache.lines = slices.Grow(cache.lines, 12-len(cache.lines))
	}
	if base >= 0 && s.ShowLyrics {
		// Copy entries (slice headers retain the shaped immutable glyphs) so a
		// bounded cache eviction during this same pass cannot alias two lines.
		for delta := -1; delta <= 1; delta++ {
			i := base + delta
			if i >= 0 && i < len(lines) {
				v := *a.orbitGlyphLine(cache, orbitTrackID(tr), i, lines[i], size)
				entries[delta+1] = &v
			}
		}
	}
	host.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 0, func() {
			now := a.orbitPaintPos(p, tr, pos)
			bass := a.orbitMediaPower()
			cx, cy := r.X+r.W*.5, r.Y+r.H*.48
			R := radius * (1 + float64(bass)*.09)
			if s.OrbitAxis {
				// Only a short cross-axis, not a fake circular equalizer.
				// Faded endpoints, enlarged slightly by real bass energy.
				axis := theta + math.Pi/2
				ln := float32(min(R*.64, 140)) * (1 + bass*.6)
				sn, cs := math.Sincos(axis)
				for j := 0; j < 12; j++ {
					x0 := -ln + 2*ln*float32(j)/12
					x1 := -ln + 2*ln*float32(j+1)/12
					f := 1 - abs32((x0+x1)/(2*ln))
					orbitStroke(p, cx+x0*float32(cs), cy+x0*float32(sn), cx+x1*float32(cs), cy+x1*float32(sn), 2.5+bass, orbitMix(look.Secondary, look.Accent, bass).Alpha(f*(.24+.24*bass)))
				}
			}
			if !s.ShowLyrics || base < 0 {
				return
			}
			// A half-turn follows the next line coming into focus; large seeks
			// land directly according to the correct media timestamp.
			turn := float64(0)
			if moving && base > 0 && now >= lines[base].At {
				turn = (1 - float64(orbitEase(orbitFraction(now, lines[base].At, lines[base].At+520*time.Millisecond)))) * math.Pi
			}
			cache.poses = cache.poses[:0]
			for offset, e := range entries {
				if e == nil || len(e.glyphs) == 0 {
					continue
				}
				d := offset - 1
				if d < 0 && turn < .01 {
					continue
				}
				center := e.total * .5
				if d == 0 && (moving || float64(e.total) > R*1.55) {
					center = orbitGlyphFocus(e, now)
					if !moving {
						// Reduced motion changes the excerpt at whole grapheme
						// boundaries without a continuous orbit or spinning.
						var at float32
						for _, g := range e.glyphs {
							center = at + g.advance*.5
							at += g.advance
							if now <= g.end {
								break
							}
						}
					}
				}
				if d != 0 && moving && entries[1] != nil {
					baseLine := entries[1]
					// Back arc follows part of the near line's advance.
					center += .23 * (orbitGlyphFocus(baseLine, now) - baseLine.total*.5)
				}
				// Compress unusually long lines to a bounded arc. Keep measured
				// widths and spaces; no splitting a combining glyph or emoji.
				interval := 1.48
				if float64(e.total) < R*1.7 {
					interval = min(interval, 3.2*R/float64(max(1, e.total)))
				}
				// Extremely long sentences use a moving, glyph-sized view
				// window instead of cramming all letters into the ellipse.
				// Every timed glyph enters the foreground as it is sung.
				startPose := len(cache.poses)
				fade := float32(1)
				if d < 0 {
					fade = float32(turn/math.Pi) * .85
				}
				if d > 0 {
					fade = .74 * (1 - float32(turn/math.Pi))
				}
				if fade < .025 {
					continue
				}
				var advance float32
				for j := range e.glyphs {
					g := &e.glyphs[j]
					distance := float64(advance+g.advance*.5-center) * interval / R
					advance += g.advance
					if !g.visible || math.Abs(distance) > 1.46 {
						continue
					}
					focal := float32(0)
					if d == 0 {
						focal = focus * max(0, 1-float32(math.Abs(distance))/.62)
					}
					pose := orbitProject(distance+float64(d)*math.Pi+turn, R, theta, focal, fade, 1)
					if pose.opacity < .027 {
						continue
					}
					// Long incoming lines have less visual weight until they turn.
					pose.scale *= float32(min(1., max(.72, interval)))
					pose.glyph = g
					pose.progress = orbitFraction(now, g.start, g.end)
					cache.poses = append(cache.poses, pose)
				}
				orbitSeparateGlyphs(cache.poses[startPose:])
			}
			// Far glyphs first, near glyphs remain clear rather than being
			// accidentally obscured by the returning text.
			slices.SortFunc(cache.poses, func(x, y orbitGlyphPose) int {
				if x.depth < y.depth {
					return -1
				}
				if x.depth > y.depth {
					return 1
				}
				return 0
			})
			for _, g := range cache.poses {
				px, py := cx+g.x, cy+g.y
				ink := orbitMix(look.Ink, look.Accent, g.progress*.76).Alpha(g.opacity)
				// Affine glyph transform only. No transformed clip masks or
				// per-frame glyph rasterization/resampling; the shape is cached.
				p.Transform(ui.Scaling(g.scale, g.scale).Then(ui.Rotation(g.angle)), px, py, func() {
					p.TextLayout(g.glyph.shape, px-g.glyph.w*.5, py-g.glyph.h*.5, ink)
				})
			}
			if a.orbitIsPlaying() && moving {
				p.AnimationFrameRate(60)
			}
		})
	})
	if s.ShowLyrics && base >= 0 {
		if sub := a.foliaSubtitle(lines[base]); sub != "" {
			// Reserve two caption lines above the expanded bottom capsule.
			f := min(max(12, min(23, size*.32))*float32(s.SubtitleScale), max(13, room.H*.055))
			h := f*2.45 + 12
			ui.Text(c.Key("orbit-subtitle"), sub).Absolute().Left(room.X + room.W*.1).
				Top(room.Y + max(0, room.H-h-12)).Width(room.W * .8).Height(h).
				FontSize(f).TextColor(look.Secondary).TextAlign(ui.Center).MaxLines(2).PassThrough()
		}
	}
	if len(lines) == 0 && s.ShowLyrics && tr != nil {
		ui.Text(c.Key("orbit-instrumental"), tr.Name).Absolute().Left(room.X + room.W*.15).Top(room.Y + room.H*.64).Width(room.W * .7).
			FontSize(max(17, min(26, room.H*.045))).TextColor(look.Secondary).TextAlign(ui.Center).MaxLines(2).PassThrough()
	}
}

type clockLineKey struct {
	track                 int64
	index                 int
	text, sub, family     string
	words                 *lyrics.Word
	size, width, subScale float32
	mirror                bool
}
type clockLineShape struct {
	key       clockLineKey
	main, sub *ui.TextLayout
	sweep     *sweepLayout
	mainH, h  float32
}

type foliaClockState struct {
	track       int64
	cached      []clockLineShape
	manual      int
	manualUntil time.Time
	last        int
	initialized bool
	turnAt      time.Time
	turnFrom    float32
	wheel       float32
	scroll      float32
	teeth       [3]*ui.Path
	teethRadius float32
}

func (a *app) clockLine(st *foliaClockState, tr *netease.Track, index int, line lyrics.Line, size, w float32, mirror bool) clockLineShape {
	k := clockLineKey{track: orbitTrackID(tr), index: index, text: line.Text, sub: a.foliaSubtitle(line), family: a.lyricFamily(), words: firstLyricWord(line.Words), size: size, width: w, subScale: float32(a.settings.Visualizer.SubtitleScale), mirror: mirror}
	for _, x := range st.cached {
		if x.key == k {
			return x
		}
	}
	weight := 600
	font := ui.Font{Family: k.family, Size: size, Weight: weight, LineHeight: 1.16}
	align := ui.Start
	if mirror {
		align = ui.End
	}
	x := clockLineShape{key: k}
	if len(line.Words) > 0 {
		x.sweep = layoutSweep(line.Words, font, w, npLyricSpacing, false)
		x.main = x.sweep.layout
		if mirror {
			spans := make([]ui.Span, len(line.Words))
			for i, word := range line.Words {
				spans[i] = ui.Span{Text: word.Text, LetterSpacing: npLyricSpacing}
			}
			x.main = ui.ShapeRichTextWith(spans, font, ui.TextShape{Width: w, Align: ui.End})
			x.sweep.layout = x.main
			x.sweep.words = make([][]sweepSeg, len(line.Words))
			var at int
			for i, word := range line.Words {
				end := at + len(utf16.Encode([]rune(word.Text[:lyrics.Inked(word.Text)])))
				for _, r := range x.main.SelectionRects(ui.TextInputRange{Start: at, End: end}) {
					if r.W > 0 {
						x.sweep.words[i] = append(x.sweep.words[i], sweepSeg{row: max(x.sweep.rowOf(r.Y+r.H/2), 0), x0: r.X, x1: r.X + r.W})
					}
				}
				slices.SortFunc(x.sweep.words[i], func(a, b sweepSeg) int {
					if a.row < b.row || a.row == b.row && a.x0 < b.x0 {
						return -1
					}
					if a.row == b.row && a.x0 == b.x0 {
						return 0
					}
					return 1
				})
				at += len(utf16.Encode([]rune(word.Text)))
			}
		}
	} else {
		x.main = ui.ShapeRichTextWith([]ui.Span{{Text: k.text}}, font, ui.TextShape{Width: w, Align: align})
	}
	_, x.mainH = x.main.Size()
	x.h = x.mainH
	if k.sub != "" {
		font.Size = max(12, size*.53) * float32(a.settings.Visualizer.SubtitleScale)
		font.Weight = 500
		font.LineHeight = 1.18
		x.sub = ui.ShapeRichTextWith([]ui.Span{{Text: k.sub}}, font, ui.TextShape{Width: w, Align: align})
		_, h := x.sub.Size()
		x.h += h + 4
	}
	if len(st.cached) >= 24 {
		copy(st.cached, st.cached[1:])
		st.cached = st.cached[:23]
	}
	st.cached = append(st.cached, x)
	return x
}

// Static vector profiles (not camera-sized images) keep a gear crisp and let
// the affine turn reuse the same path. The outline contains actual gear teeth.
func clockGearPath(count int, radius float32) *ui.Path {
	p := &ui.Path{}
	for i := 0; i < count*4; i++ {
		t := float64(i) * 2 * math.Pi / float64(count*4)
		r := radius
		if i%4 == 0 || i%4 == 3 {
			r *= .84
		}
		x, y := r*float32(math.Cos(t)), r*float32(math.Sin(t))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	return p.Close()
}
func clockCircle(p *ui.Painter, x, y, r, width float32, ink ui.Color) {
	if r > 0 {
		p.Stroke(ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}, ink, r, width)
	}
}
func clockGear(p *ui.Painter, shape *ui.Path, x, y, r, angle float32, ink ui.Color, spokes int) {
	p.Transform(ui.Rotation(angle).Then(ui.Translation(x, y)), 0, 0, func() {
		// The path already has the real dial size; only its affine turn changes.
		p.StrokePath(shape, 1.3, ink)
	})
	clockCircle(p, x, y, r*.72, 1, ink)
	clockCircle(p, x, y, r*.18, 1.2, ink)
	for i := 0; i < spokes; i++ {
		t := float64(angle)*math.Pi/180 + float64(i)*2*math.Pi/float64(spokes)
		s, c := math.Sincos(t)
		orbitStroke(p, x+r*.20*float32(c), y+r*.20*float32(s), x+r*.68*float32(c), y+r*.68*float32(s), 1, ink)
	}
}

type clockGeometry struct{ cx, cy, radius, rail, textW, side float32 }

func foliaClockGeometry(room ui.Rect, radius float64, mirror bool) clockGeometry {
	r := min(room.W, room.H) * float32(foliaClamp(radius, .25, .8, .42))
	// Preserve a usable focal text measure even at 600 DIP wide or in an
	// unusually large radius preference. The gear center remains near an edge.
	r = min(r, room.W*.55)
	rail := min(r+min(room.W, room.H)*.06, room.W*.59)
	cx, side := room.X+room.W*.02, float32(1)
	if mirror {
		cx, side = room.X+room.W*.98, -1
	}
	return clockGeometry{cx: cx, cy: room.Y + room.H*.50, radius: r, rail: rail, side: side, textW: max(36, room.W-rail-room.W*.075)}
}
func (g clockGeometry) point(angle float32) (x, y float32) {
	return g.cx + g.side*g.rail*float32(math.Cos(float64(angle))), g.cy + g.rail*float32(math.Sin(float64(angle)))
}

func (a *app) foliaPendolo(c *ui.Context, tr *netease.Track, art *artwork, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook) {
	host := ui.Box(c.Key("folia-pendolo")).Absolute().Left(room.X).Top(room.Y).Size(room.W, room.H)
	st := ui.Local(host, "clockwork", func() foliaClockState { return foliaClockState{manual: -1, last: -1} })
	if st.track != orbitTrackID(tr) {
		*st = foliaClockState{track: orbitTrackID(tr), manual: -1, last: -1}
	}
	s := a.settings.Visualizer
	motion := a.foliaLyricsMotion() && a.motion != motionLite
	g := foliaClockGeometry(ui.Rect{W: room.W, H: room.H}, s.ClockworkRadius, s.Mirror)
	if st.teeth[0] == nil || abs32(st.teethRadius-g.radius) > .5 {
		st.teethRadius = g.radius
		st.teeth = [3]*ui.Path{clockGearPath(42, g.radius*.68), clockGearPath(21, g.radius*.28), clockGearPath(14, g.radius*.20)}
	}

	base := cur
	if len(lines) > 0 {
		base = max(0, min(len(lines)-1, base))
	} else {
		base = 0
		if motion {
			base = int(max(0, pos) / (5 * time.Second))
			if a.orbitIsPlaying() {
				c.After(max(time.Millisecond, 5*time.Second-pos%(5*time.Second)))
			}
		}
	}
	if st.manual >= 0 {
		if c.Now().Before(st.manualUntil) {
			base = max(0, min(len(lines)-1, st.manual))
			c.After(max(time.Millisecond, st.manualUntil.Sub(c.Now())))
		} else {
			st.manual = -1
			st.scroll = 0
		}
	}
	var scrollRail func(ui.InputEvent) bool
	if len(lines) > 0 && s.ShowLyrics {
		scrollRail = func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputScroll || ev.Mods&ui.Ctrl != 0 || ev.DY == 0 {
				return false
			}
			st.scroll += ev.DY
			step := int(st.scroll / 52)
			anchor := base
			if st.manual >= 0 && ev.Time.Before(st.manualUntil) {
				anchor = st.manual
			}
			if step != 0 {
				st.scroll -= float32(step) * 52
				st.manual = max(0, min(len(lines)-1, anchor+max(-5, min(5, step))))
			} else if st.manual < 0 {
				st.manual = anchor
			}
			// Native input uses the event clock. A captured build Context's
			// timestamp is not necessarily the time the wheel was moved.
			st.manualUntil = ev.Time.Add(2500 * time.Millisecond)
			return true
		}
		host.HandleInput(scrollRail)
	}
	arcStep := float32(foliaClamp(s.ClockworkArc, 40, 160, 100) * math.Pi / 180 / 8)
	// Native clockwork's half-step settles by a single local clock, not an
	// overlapping scene transition or per-gear timers. A seek across many
	// lines snaps to the actual destination.
	if !st.initialized || abs32(float32(base-st.last)) > 1 || !motion {
		st.last = base
		st.turnAt = time.Time{}
		st.turnFrom = 0
		st.initialized = true
	} else if st.last != base {
		st.turnFrom = float32(base-st.last) * arcStep
		st.turnAt = c.Now()
		st.last = base
	}
	offset := float32(0)
	if !st.turnAt.IsZero() && motion {
		offset = st.turnFrom * (1 - orbitEase(float32(c.Now().Sub(st.turnAt))/float32(340*time.Millisecond)))
		if abs32(offset) > .002 {
			c.AnimationFrame()
		} else {
			st.turnAt = time.Time{}
			offset = 0
		}
	}
	// Cache static gear path objects and preserve the scene underneath.
	host.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 0, func() {
			x, y := r.X+g.cx, r.Y+g.cy
			R := g.radius
			clockTurn := float32(base)*arcStep*180/math.Pi - offset*180/math.Pi
			bass := a.orbitMediaPower()
			if s.ClockworkGradient {
				// Subtle radial light in the dial; no full-window blur or
				// per-frame texture. Layered circles are fixed geometry.
				for i := 8; i >= 1; i-- {
					d := R * float32(i) / 8
					p.Fill(ui.Rect{X: x - d, Y: y - d, W: 2 * d, H: 2 * d}, look.Accent.Alpha(.012), d)
				}
			}
			coverR := R * .45
			if s.ClockworkCover && art != nil && art.bmp != nil && coverR > 3 {
				p.Clip(ui.Rect{X: x - coverR, Y: y - coverR, W: 2 * coverR, H: 2 * coverR}, coverR, func() {
					p.Image(art.bmp, ui.Rect{X: x - coverR, Y: y - coverR, W: 2 * coverR, H: 2 * coverR}, ui.Cover)
				})
				clockCircle(p, x, y, coverR, 1.5, look.Secondary.Alpha(.45))
			}
			clockCircle(p, x, y, R*.96, 1.3, look.Secondary.Alpha(.37))
			clockCircle(p, x, y, R*.88, 1, look.Secondary.Alpha(.25))
			clockCircle(p, x, y, R*.68, 1, look.Secondary.Alpha(.19))
			// Physical indices and a stationary pointer to the focal line.
			for i := 0; i < 60; i++ {
				t := float64(i) * 2 * math.Pi / 60
				sn, cs := math.Sincos(t)
				d := R * .91
				inner := d - R*.028
				alpha := float32(.26)
				if i%5 == 0 {
					inner = d - R*.075
					alpha = .55
				}
				orbitStroke(p, x+float32(cs)*inner, y+float32(sn)*inner, x+float32(cs)*d, y+float32(sn)*d, 1, look.Secondary.Alpha(alpha))
			}
			if s.ClockworkGears != "none" {
				alpha := float32(.45)
				if s.ClockworkGears == "full" {
					alpha = .80
				}
				ink := look.Secondary.Alpha(alpha)
				clockGear(p, st.teeth[0], x, y, R*.68, clockTurn*g.side, ink, 6)
				clockGear(p, st.teeth[1], x+g.side*R*.36, y-R*.52, R*.28, -clockTurn*2*g.side, look.Accent.Alpha(alpha*.92), 4)
				clockGear(p, st.teeth[2], x+g.side*R*.40, y+R*.42, R*.20, clockTurn*3*g.side, ink, 3)
				// The balance escapement has a gentle real bass-driven twitch.
				clockCircle(p, x+g.side*R*.36, y-R*.52, R*.10, 1.2, look.Accent.Alpha(.52+bass*.24))
			}
			needle := look.Accent.Alpha(.78)
			tip := x + g.side*R*1.07
			orbitStroke(p, x+g.side*R*.66, y, tip, y, 2.4, needle)
			orbitStroke(p, tip, y, tip-g.side*R*.035, y-R*.026, 1.4, needle)
			orbitStroke(p, tip, y, tip-g.side*R*.035, y+R*.026, 1.4, needle)
			clockCircle(p, x, y, R*.05, 1.5, needle)
			p.Fill(ui.Rect{X: x - R*.023, Y: y - R*.023, W: R * .046, H: R * .046}, needle, R*.023)
			if a.orbitIsPlaying() && motion && s.ClockworkGears != "none" {
				// Playback and real audio levels own the only ongoing clock.
				p.AnimationFrameRate(30)
			}
		})
	})
	if !s.ShowLyrics {
		return
	}
	if len(lines) == 0 {
		if tr != nil {
			w := g.textW
			x, y := g.point(0)
			if g.side < 0 {
				x -= w
			}
			ui.Text(c.Key("clock-instrumental-title"), tr.Name).Absolute().Left(room.X + x).Top(room.Y + y - 22).Width(w).
				FontSize(min(30, max(17, room.H*.047)) * a.lyricScale()).FontWeight(700).
				TextColor(look.Ink).TextAlign(ui.Center).MaxLines(3).PassThrough()
		}
		return
	}

	// Real pre-measured blocks reserve angular spacing; long lines, subtitle
	// rows and large-font settings do not collide in the focal rail.
	type item struct {
		index        int
		angle, alpha float32
		shape        clockLineShape
	}
	var slots [17]item
	n := 0
	centerSlot := 8
	focusScale := float32(foliaClamp(s.ClockworkFocus, 1, 2, 1.25))
	fontSize := min(float32(28), max(15, min(room.W, room.H)*.052)) * a.lyricScale()
	fontSize = min(fontSize, max(13, g.textW*.13))
	for d := -8; d <= 8; d++ {
		i := base + d
		if i < 0 || i >= len(lines) {
			continue
		}
		f := fontSize * .78
		alpha := max(.13, 1-abs32(float32(d))*.19)
		if d == 0 {
			f = fontSize * focusScale
			alpha = 1
		}
		w := max(26, g.textW-8)
		m := a.clockLine(st, tr, i, lines[i], f, w, s.Mirror)
		maxH := room.H * .23
		if d == 0 {
			maxH = room.H * .49
		}
		for tries := 0; tries < 4 && m.h > maxH && f > 12.1; tries++ {
			f = max(12, f*max(.60, maxH/max(m.h, 1))*.96)
			m = a.clockLine(st, tr, i, lines[i], f, w, s.Mirror)
		}

		slots[d+centerSlot] = item{index: i, alpha: alpha, shape: m}
		n++
	}
	if n == 0 {
		return
	}
	for _, direction := range []int{-1, 1} {
		at, previous := float32(0), slots[centerSlot].shape.h
		for d := direction; abs32(float32(d)) <= 8; d += direction {
			i := centerSlot + d
			if slots[i].shape.main == nil {
				break
			}
			h := slots[i].shape.h
			// Reserve the larger of default tick pitch and actual text block
			// extents. At the edges the arc naturally culls whole lines.
			dy := (previous+h)*.5 + 12
			pitch := max(arcStep, dy/max(30, g.rail)*1.18)
			at += float32(direction) * pitch
			slots[i].angle = at
			previous = h
		}
	}
	host.Children(func() {
		for _, v := range slots {
			if v.shape.main == nil {
				continue
			}
			angle := v.angle + offset
			if abs32(angle) > 1.42 {
				continue
			}
			x, y := g.point(angle)
			w, h := v.shape.key.width, v.shape.h
			if y-h*.5 < 0 || y+h*.5 > room.H {
				continue
			}
			if g.side < 0 {
				x -= w
			}
			x = max(0, min(room.W-w, x))
			item := v
			l := lines[item.index]
			active := item.index == base
			isSinging := item.index == cur
			row := ui.ButtonBase(c.Key(item.index)).Absolute().Left(x).Top(y - h*.5).Width(w).Height(h).
				Background(ui.Transparent).FocusRing(false).Label(l.Text)
			if scrollRail != nil {
				row.HandleInput(scrollRail)
			}
			if row.Hovered() || row.FocusVisible() {
				row.Opacity(max(.80, item.alpha))
			} else {
				row.Opacity(item.alpha)
			}
			if row.Clicked() {
				st.manual = -1
				st.manualUntil = time.Time{}
				st.scroll = 0
				a.foliaSeek(c, tr, l)
			}
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				ink := look.Secondary
				if active {
					ink = look.Ink
				}
				if isSinging && item.shape.sweep != nil {
					now := a.orbitPaintPos(p, tr, pos)
					i, fraction := lyrics.SungAt(l.Words, now)
					line, x := item.shape.sweep.sweepTo(i, fraction)
					paintSweep(p, item.shape.sweep, ui.Point{X: r.X, Y: r.Y}, line, x, sweepPaint{dim: look.Secondary, bright: look.Ink, feather: sweepEdge(item.shape.key.size, item.shape.sweep.edgeRoom(i, line, x))})
					if a.orbitIsPlaying() && motion {
						p.AnimationFrameRate(60)
					}
				} else {
					p.TextLayout(item.shape.main, r.X, r.Y, ink)
				}
				if item.shape.sub != nil {
					p.TextLayout(item.shape.sub, r.X, r.Y+item.shape.mainH+4, look.Secondary.Alpha(.84))
				}
			})
		}
	})
}
