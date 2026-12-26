package app

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Cappella and Fume are native interpretations of Folia's conversation
// and printed-article stages. They use the same lyrics, timing, theme and
// player as all the other styles, never load a second audio or web engine.
func (a *app) drawFoliaExtraTextStyle(c *ui.Context, mode string, tr *netease.Track, art *artwork, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook) bool {
	if (mode == "cappella" || mode == "fume") && a.settings.Visualizer.ShowLyrics && a.pl.Playing() {
		pos = a.lyricNow(c.Now(), a.pl)
		cur = foliaTextVisibleLine(lines, pos)
		// Layout follows word time for bubble width and the printed
		// article camera; a bounded frame cadence avoids idle animation.
		if a.foliaLyricsMotion() {
			c.After(16 * time.Millisecond)
		} else {
			c.After(40 * time.Millisecond)
		}
	}
	switch mode {
	case "cappella":
		a.drawFoliaCappella(c, tr, art, lines, pos, cur, room, look)
	case "fume":
		a.drawFoliaFume(c, tr, lines, pos, cur, room, look)
	default:
		return false
	}
	return true
}

func foliaTextHash(text string, seed uint64) uint64 {
	// Deterministic per song/line; no random layout churn on seek/resize.
	h := seed ^ 0x6a09e667f3bcc909
	for _, r := range text {
		h ^= uint64(r) + 0x9e3779b97f4a7c15 + (h << 6) + (h >> 2)
		h ^= h >> 27
		h *= 0x94d049bb133111eb
	}
	return h
}

func foliaTextFingerprint(tr *netease.Track, lines []lyrics.Line) uint64 {
	var h uint64
	if tr != nil {
		h = foliaTextHash(tr.Name, uint64(tr.ID))
	}
	for _, line := range lines {
		h = foliaTextHash(line.Text, h^uint64(line.At)^uint64(line.End))
		for _, word := range line.Words {
			h = foliaTextHash(word.Text, h^uint64(word.Start)^uint64(word.End))
		}
	}
	return h
}

func foliaTextVisibleLine(lines []lyrics.Line, pos time.Duration) int {
	return sort.Search(len(lines), func(i int) bool { return lines[i].At > pos }) - 1
}

func foliaTextFraction(line lyrics.Line, pos time.Duration) float32 {
	if line.End <= line.At {
		if pos >= line.At {
			return 1
		}
		return 0
	}
	return max(0, min(1, float32(float64(pos-line.At)/float64(line.End-line.At))))
}

// Whole-line preference means no artificial karaoke timing. Where the
// provider supplies only line times, the existing app's evenly timed
// words are used as a visual printing clock (not audio analysis).
func (a *app) foliaPrintingWords(line lyrics.Line) []lyrics.Word {
	if a.settings.NpWholeLines {
		return nil
	}
	if len(line.Words) > 0 {
		var text strings.Builder
		for _, word := range line.Words {
			text.WriteString(word.Text)
		}
		if text.String() == line.Text {
			return line.Words
		}
	}
	if line.End <= line.At {
		return nil
	}
	// Fold combining signs into the preceding printed character.
	var units []string
	for _, ch := range line.Text {
		if len(units) > 0 && (unicode.Is(unicode.Mn, ch) || unicode.Is(unicode.Me, ch)) {
			units[len(units)-1] += string(ch)
		} else {
			units = append(units, string(ch))
		}
	}
	if len(units) == 0 {
		return nil
	}
	out := make([]lyrics.Word, len(units))
	for i, unit := range units {
		out[i] = lyrics.Word{Text: unit, Start: line.At + (line.End-line.At)*time.Duration(i)/time.Duration(len(units)), End: line.At + (line.End-line.At)*time.Duration(i+1)/time.Duration(len(units))}
	}
	return out
}

type foliaPrintShape struct {
	main       *ui.TextLayout
	swept      *sweepLayout
	words      []lyrics.Word
	w, h, font float32
}

func (a *app) foliaMakePrintShape(line lyrics.Line, width, size float32, weight int, leading float32) foliaPrintShape {
	font := ui.Font{Family: a.lyricFamily(), Size: size, Weight: weight, LineHeight: leading}
	// Measure an unwrapped line first so short chat messages fit tightly.
	flat := ui.ShapeText(line.Text, font, 0)
	w, _ := flat.Size()
	w = max(1, min(width, w+1))
	s := foliaPrintShape{font: size, words: a.foliaPrintingWords(line)}
	if len(s.words) > 0 {
		s.swept = layoutSweep(s.words, font, w, 0, false)
		s.main = s.swept.layout
	} else {
		s.main = ui.ShapeText(line.Text, font, w)
	}
	s.w, s.h = s.main.Size()
	s.w, s.h = max(1, s.w), max(size, s.h)
	return s
}

func (s foliaPrintShape) draw(p *ui.Painter, x, y float32, pos time.Duration, ink ui.Color, active bool) {
	if active && s.swept != nil {
		i, fraction := lyrics.SungAt(s.words, pos)
		row, edge := s.swept.sweepTo(i, fraction)
		paintSweep(p, s.swept, ui.Point{X: x, Y: y}, row, edge, sweepPaint{
			dim: ink.Alpha(.24), bright: ink,
			feather: max(.5, min(s.font*.12, sweepEdge(s.font, s.swept.edgeRoom(i, row, edge)))),
		})
	} else if s.main != nil {
		p.TextLayout(s.main, x, y, ink)
	}
}

func foliaClockLabel(at time.Duration) string {
	seconds := int(max(0, at) / time.Second)
	mm, ss := strconv.Itoa(seconds/60), strconv.Itoa(seconds%60)
	if len(ss) < 2 {
		ss = "0" + ss
	}
	return mm + ":" + ss
}

func (a *app) foliaTextSeek(row ui.Element, c *ui.Context, tr *netease.Track, line lyrics.Line) {
	if a.more.npCalm.calm {
		row.Cursor(ui.CursorNone)
	}
	if !row.Clicked() || tr == nil {
		return
	}
	a.foliaSeek(c, tr, line)
}

// Caption is separate from the moving scene, like Folia's subtitle
// overlay, so the translated text never changes the article/chat geometry.
func (a *app) foliaTextCaption(c *ui.Context, line lyrics.Line, room ui.Rect, look foliaPlaybackLook) float32 {
	if a.settings.Visualizer.SubtitleMode == "none" || room.H < 125 {
		return 0
	}
	size := max(11, min(22, 14*float32(a.settings.Visualizer.SubtitleScale)*a.lyricScale()))
	h := min(room.H*.22, size*2.65+10)
	sub := a.foliaSubtitle(line)
	if sub != "" {
		layout := ui.ShapeRichTextWith([]ui.Span{{Text: sub}}, ui.Font{Family: a.lyricFamily(), Size: size, Weight: 500, LineHeight: 1.24}, ui.TextShape{Width: max(1, room.W*.94), Align: ui.Center})
		_, lh := layout.Size()
		ui.Box(c.Key("text-style-caption")).Absolute().Left(room.X+room.W*.03).Top(room.Y+room.H-h).Size(room.W*.94, h).PassThrough().Clip().Label(sub).
			Draw(func(p *ui.Painter, r ui.Rect) { p.TextLayout(layout, r.X, r.Y+max(0, (r.H-lh)/2), look.Ink.Alpha(.79)) })
	}
	return h + 5
}

type cappellaShapeKey struct {
	index  int
	active bool
}
type cappellaShapeCache struct {
	fingerprint uint64
	width, font float32
	family      string
	whole       bool
	values      map[cappellaShapeKey]foliaPrintShape
}
type cappellaBubble struct {
	index                  int
	text                   string
	line                   lyrics.Line
	shape                  foliaPrintShape
	active, right          bool
	sender                 uint64
	height, width, padding float32
}

func (a *app) drawFoliaCappella(c *ui.Context, tr *netease.Track, art *artwork, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook) {
	if !a.settings.Visualizer.ShowLyrics || room.W < 1 || room.H < 1 {
		return
	}
	visible := foliaTextVisibleLine(lines, pos)
	caption := lyrics.Line{}
	if visible >= 0 {
		caption = lines[visible]
	}
	room.H -= a.foliaTextCaption(c, caption, room, look)
	stageW := max(1, min(896, room.W-24))
	stageX := room.X + (room.W-stageW)/2
	stageH := max(1, room.H-12)
	stageY := room.Y + min(10, room.H*.06)
	font := max(12, min(29, 18*a.lyricScale()))
	if room.H < 300 {
		font = max(12, min(font, 16))
	}
	avatar := max(23, min(39, stageW*.075))
	outerGap := max(6, min(12, stageH*.026))
	width := max(48, stageW*.72-avatar-24)
	host := ui.Box(c.Key("cappella-chat")).Absolute().Left(stageX).Top(stageY).Size(stageW, stageH).Clip()
	cache := ui.Local(host, "bubble-shapes", func() cappellaShapeCache { return cappellaShapeCache{} })
	fp := foliaTextFingerprint(tr, lines)
	family := a.lyricFamily()
	if cache.values == nil || cache.fingerprint != fp || cache.width != width || cache.font != font || cache.family != family || cache.whole != a.settings.NpWholeLines || len(cache.values) > 88 {
		*cache = cappellaShapeCache{fingerprint: fp, width: width, font: font, family: family, whole: a.settings.NpWholeLines, values: map[cappellaShapeKey]foliaPrintShape{}}
	}
	title := "正在播放"
	if tr != nil && strings.TrimSpace(tr.Name) != "" {
		title = tr.Name
	}
	// Retain the most recent messages that actually fit. The title is the
	// first right-hand message, not a permanent banner above the chat.
	messages := make([]cappellaBubble, 0, 20)
	running := float32(0)
	for i := visible; i >= -1 && len(messages) < 20; i-- {
		line := lyrics.Line{Text: title}
		if i >= 0 {
			line = lines[i]
		}
		if strings.TrimSpace(line.Text) == "" {
			continue
		}
		active := i >= 0 && i == visible && i == cur
		key := cappellaShapeKey{i, active}
		sh, ok := cache.values[key]
		pad := float32(9)
		size := font * .92
		weight := 450
		if active {
			pad = 13
			size = font * 1.12
			weight = 580
		}
		if i < 0 {
			size = font
			weight = 600
		}
		if !ok {
			sh = a.foliaMakePrintShape(line, width-2*pad, size, weight, 1.28)
			cache.values[key] = sh
		}
		seed := foliaTextHash(line.Text, fp^uint64(i+1)*0x85ebca77)
		right := i < 0 || i%4 == 3 || (i >= 0 && i%4 == 1 && seed%5 == 1)
		if a.settings.Visualizer.Mirror {
			right = !right
		}
		bh := max(avatar, sh.h+2*pad)
		if i >= 0 && !active {
			bh += 10
		}
		bh = min(stageH, bh)
		if running+bh > stageH && len(messages) > 0 {
			break
		}
		messages = append(messages, cappellaBubble{index: i, text: line.Text, line: line, shape: sh, active: active, right: right, sender: seed, height: bh, width: sh.w + 2*pad, padding: pad})
		running += bh + outerGap
	}
	// Top-anchored scrolling conversation, with a short bottom-safe margin.
	host.Children(func() {
		y := float32(0)
		for n := len(messages) - 1; n >= 0; n-- {
			m := messages[n]
			bw := min(m.width, stageW-avatar-9)
			if m.active && m.shape.swept != nil && a.foliaLyricsMotion() {
				// The bubble eases wider before the next glyph appears;
				// existing wrapping is retained while the words print.
				i, f := lyrics.SungAt(m.shape.words, pos+170*time.Millisecond)
				r, edge := m.shape.swept.sweepTo(i, f)
				if r <= 0 {
					bw = min(bw, max(52, edge+2*m.padding))
				}
			}
			rowW, rowX := bw+avatar+9, float32(0)
			boxX, avatarX := avatar+9, float32(0)
			if m.right {
				rowX = stageW - rowW
				boxX = 0
				avatarX = bw + 9
			}
			row := ui.ButtonBase(c.Key(m.index)).Absolute().Top(y).Left(rowX).Size(rowW, m.height).Label(m.text).FocusRing(false)
			if m.index >= 0 {
				a.foliaTextSeek(row, c, tr, m.line)
			} else {
				row.PassThrough()
			}
			// One real node per message, no retained outgoing copy.
			if a.foliaLyricsMotion() {
				anim := ui.Animation{Duration: 190 * time.Millisecond, Ease: motionEase}
				at := row.AnimateTo("chat-y", y, anim)
				row.Translate(0, at-y)
			}
			hot := row.Hovered() || row.FocusVisible()
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				actualH := min(m.height, max(avatar, m.shape.h+2*m.padding))
				pill := ui.Rect{X: r.X + boxX, Y: r.Y, W: bw, H: actualH}
				av := ui.Rect{X: r.X + avatarX, Y: r.Y + 2, W: avatar, H: avatar}
				fill := look.Accent.Alpha(.14 + float32(m.sender%4)*.025).Over(look.Panel)
				ink := look.Ink
				if m.right {
					fill = look.Accent.Alpha(.90).Over(look.BG)
					ink = inkOnAccent(fill)
				}
				if m.active || hot {
					p.Shadow(pill, 13, 0, 3, 10, -3, look.Accent.Alpha(.18))
				}
				p.Fill(pill, fill, 13)
				if m.active || hot {
					p.Stroke(pill, look.Accent.Alpha(.47), 13, 1)
				}
				// The tiny avatars are original native symbols, not
				// Folia's copyrighted emoji/avatar image pack.
				tone := look.Secondary.Alpha(.38).Over(look.Panel)
				tone = look.Accent.Alpha(.24 + float32(m.sender%5)*.12).Over(tone)
				p.Fill(av, tone, 9)
				if m.right && bitmap(art) != nil {
					p.Clip(av, 9, func() { p.Image(bitmap(art), av, ui.Cover) })
				} else {
					p.Icon(iconNote, ui.Rect{X: av.X + avatar*.24, Y: av.Y + avatar*.24, W: avatar * .52, H: avatar * .52}, inkOnAccent(tone).Alpha(.86))
				}
				p.Clip(pill, 13, func() { m.shape.draw(p, pill.X+m.padding, pill.Y+m.padding, pos, ink, m.active) })
				if m.index >= 0 && !m.active {
					stamp := folioTextStamp(m.line.At)
					tx := pill.X
					if m.right {
						tw, _ := stamp.Size()
						tx = pill.X + pill.W - tw
					}
					p.TextLayout(stamp, tx, pill.Y+pill.H+2, look.Secondary.Alpha(.57))
				}
			})
			y += m.height + outerGap
		}
	})
}

func folioTextStamp(at time.Duration) *ui.TextLayout {
	return ui.ShapeText(foliaClockLabel(at), ui.Font{Size: 9, Weight: 500}, 0)
}

type fumePrintBlock struct {
	index int
	line  lyrics.Line
	hero  bool
	box   ui.Rect
	shape foliaPrintShape
}
type fumeZoomTextKey struct{ index, zoom int }

type fumePrintArticle struct {
	fingerprint   uint64
	width, height float32
	family        string
	scale         float32
	whole         bool
	blocks        []fumePrintBlock
	index         map[int]int
	paper         ui.Rect
	sharp         map[fumeZoomTextKey]foliaPrintShape
}

// Lay the song out once into a stable shuffled newspaper of varying
// typographic sizes. The listening camera, not the arrangement of words,
// moves on playback. On resize or real text/font changes we remeasure.
func (a *app) foliaFumeArticle(tr *netease.Track, lines []lyrics.Line, room ui.Rect, fp uint64) fumePrintArticle {
	paperW := max(640, min(2000, room.W*1.75))
	columns := 3
	if paperW >= 1080 {
		columns = 4
	}
	if room.W < 460 {
		columns = 2
	}
	gap := max(11, min(20, paperW*.012))
	colW := (paperW - gap*float32(columns-1)) / float32(columns)
	scale := a.lyricScale()
	article := fumePrintArticle{fingerprint: fp, width: room.W, height: room.H, family: a.lyricFamily(), scale: scale, whole: a.settings.NpWholeLines, index: map[int]int{}}
	order := make([]int, 0, len(lines))
	for i, l := range lines {
		if strings.TrimSpace(l.Text) != "" {
			order = append(order, i)
		}
	}
	if len(order) == 0 {
		return article
	}
	sort.SliceStable(order, func(i, j int) bool {
		return foliaTextHash(lines[order[i]].Text, fp^uint64(order[i]+1)) < foliaTextHash(lines[order[j]].Text, fp^uint64(order[j]+1))
	})
	heights := make([]float32, columns)
	for ordinal, i := range order {
		line := lines[i]
		count := utf8.RuneCountInString(strings.TrimSpace(line.Text))
		hero := count <= 28 && (ordinal%6 == 2 || len(order) < 3 && ordinal == 0)
		span := 1
		if hero {
			span = min(2, columns)
		}
		col, y := 0, float32(math.MaxFloat32)
		for c := 0; c+span <= columns; c++ {
			candidate := float32(0)
			for j := c; j < c+span; j++ {
				candidate = max(candidate, heights[j])
			}
			if candidate < y {
				col, y = c, candidate
			}
		}
		bw := colW*float32(span) + gap*float32(span-1)
		font := max(17, min(31, colW/(max(3, float32(math.Sqrt(float64(max(1, count)))))*2.8))) * scale
		weight := 550
		if hero {
			font = max(27, min(54, bw/(max(3, float32(math.Sqrt(float64(max(1, count)))))*2.4))) * scale
			weight = 740
		}
		sh := a.foliaMakePrintShape(line, bw, font, weight, 1.18)
		height := max(font*1.18, sh.h)
		r := ui.Rect{X: float32(col) * (colW + gap), Y: y, W: max(1, sh.w), H: height}
		article.index[i] = len(article.blocks)
		article.blocks = append(article.blocks, fumePrintBlock{index: i, line: line, hero: hero, box: r, shape: sh})
		for j := col; j < col+span; j++ {
			heights[j] = y + height + gap
		}
	}
	ph := float32(0)
	for _, h := range heights {
		ph = max(ph, h)
	}
	article.paper = ui.Rect{W: paperW, H: max(1, ph-gap)}
	return article
}

type fumePrintCamera struct{ x, y, z float32 }

func (a fumePrintArticle) block(i int) (fumePrintBlock, bool) {
	if n, ok := a.index[i]; ok {
		return a.blocks[n], true
	}
	return fumePrintBlock{}, false
}

func (a fumePrintArticle) overview(room ui.Rect) fumePrintCamera {
	return fumePrintCamera{x: a.paper.W / 2, y: a.paper.H / 2, z: max(.08, min(room.W*.90/max(1, a.paper.W), room.H*.84/max(1, a.paper.H)))}
}

func fumeMixCamera(from, to fumePrintCamera, p float32) fumePrintCamera {
	p = max(0, min(1, p))
	p = p * p * (3 - 2*p)
	return fumePrintCamera{x: lerp(from.x, to.x, p), y: lerp(from.y, to.y, p), z: lerp(from.z, to.z, p)}
}

func (a fumePrintArticle) focus(i int, progress float32, room ui.Rect, moving bool) fumePrintCamera {
	b, ok := a.block(i)
	if !ok {
		return a.overview(room)
	}
	z := max(.72, min(2.18, min(room.W*.82/max(b.box.W, b.shape.font*2), room.H*.42/max(b.box.H, b.shape.font))))
	z = min(z, max(.86, min(2.18, min(room.W, room.H)*.12/max(1, b.shape.font))))
	x, y := b.box.X+b.box.W*.5, b.box.Y+b.box.H*.5
	if moving {
		// Track the pen while keeping the active line inside a central
		// reading field. The nearby printed blocks provide spatial context.
		x += (progress - .5) * min(b.box.W*.46, room.W*.22/z)
	}
	return fumePrintCamera{x: x, y: y, z: z}
}

func (a fumePrintArticle) camera(lines []lyrics.Line, pos time.Duration, visible int, room ui.Rect, moving bool) fumePrintCamera {
	if visible < 0 || len(a.blocks) == 0 {
		return a.overview(room)
	}
	target := a.focus(visible, foliaTextFraction(lines[visible], pos), room, moving)
	if !moving {
		return target
	}
	age := pos - lines[visible].At
	if visible > 0 && age >= 0 && age < 320*time.Millisecond {
		prior := a.focus(visible-1, 1, room, moving)
		target = fumeMixCamera(prior, target, float32(float64(age)/float64(320*time.Millisecond)))
	}
	if visible == len(lines)-1 && foliaTextFraction(lines[visible], pos) > .58 {
		target = fumeMixCamera(target, a.overview(room), (foliaTextFraction(lines[visible], pos)-.58)/.42)
	}
	return target
}

func fumeProjectedRect(b ui.Rect, cam fumePrintCamera, room ui.Rect, mirror bool) ui.Rect {
	x := room.W*.5 + (b.X-cam.x)*cam.z
	if mirror {
		x = room.W - x - b.W*cam.z
	}
	return ui.Rect{X: x, Y: room.H*.48 + (b.Y-cam.y)*cam.z, W: b.W * cam.z, H: b.H * cam.z}
}

func foliaTextOnscreen(r ui.Rect, w, h float32) bool {
	return r.X+r.W > 0 && r.Y+r.H > 0 && r.X < w && r.Y < h
}

func (a *app) drawFoliaFume(c *ui.Context, tr *netease.Track, lines []lyrics.Line, pos time.Duration, cur int, room ui.Rect, look foliaPlaybackLook) {
	if !a.settings.Visualizer.ShowLyrics || room.W < 1 || room.H < 1 {
		return
	}
	visible := foliaTextVisibleLine(lines, pos)
	caption := lyrics.Line{}
	if visible >= 0 {
		caption = lines[visible]
	}
	room.H -= a.foliaTextCaption(c, caption, room, look)
	host := ui.Box(c.Key("fume-article")).Absolute().Left(room.X).Top(room.Y).Size(max(1, room.W), max(1, room.H)).Clip()
	if len(lines) == 0 {
		host.Children(func() {
			title := "纯音乐，请欣赏"
			if tr != nil && strings.TrimSpace(tr.Name) != "" {
				title = tr.Name
			}
			ui.Box(c.Key("fume-empty")).Fill().Center().Children(func() {
				ui.Text(c, title).FontSize(max(17, min(42, room.W*.042))).FontWeight(650).TextColor(look.Ink.Alpha(.82)).TextAlign(ui.Center)
			})
		})
		return
	}
	article := ui.Local(host, "article-layout", func() fumePrintArticle { return fumePrintArticle{} })
	fp := foliaTextFingerprint(tr, lines)
	if article.index == nil || article.fingerprint != fp || article.width != room.W || article.height != room.H || article.family != a.lyricFamily() || article.scale != a.lyricScale() || article.whole != a.settings.NpWholeLines {
		*article = a.foliaFumeArticle(tr, lines, room, fp)
	}
	cam := article.camera(lines, pos, visible, room, a.foliaLyricsMotion())
	mirror := a.settings.Visualizer.Mirror
	host.Children(func() {
		if !a.settings.Visualizer.DisableGeometry {
			ui.Box(c.Key("fume-paper-marks")).Fill().PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
				// Sparse print-registration marks and geometric outlines,
				// in world coordinates. No full-screen blur/raster rebuild.
				mark := look.Secondary.Alpha(.12)
				for i := range 11 {
					x := float32(i%4)*article.paper.W*.33 - 60
					y := float32(i/4)*max(90, article.paper.H*.43) - 50
					sz := float32(24 + (i%3)*15)
					v := fumeProjectedRect(ui.Rect{X: x, Y: y, W: sz, H: sz}, cam, room, mirror)
					if !foliaTextOnscreen(v, r.W, r.H) {
						continue
					}
					v.X += r.X
					v.Y += r.Y
					p.Stroke(v, mark, 0, 1)
					p.Line(v.X-6, v.Y, v.X+6, v.Y, 1, mark)
					p.Line(v.X, v.Y-6, v.X, v.Y+6, 1, mark)
				}
			})
		}
		for _, block := range article.blocks {
			b := block
			r := fumeProjectedRect(b.box, cam, room, mirror)
			if !foliaTextOnscreen(r, room.W, room.H) {
				continue
			}
			active := b.index == visible && cur == visible
			passed := b.index < visible || b.index == visible && !active
			if !active && !passed {
				// Unprinted type has a subtle paper trace, not exposed
				// future words or a noisy fake lyric list.
				if !a.settings.Visualizer.DisableGeometry {
					ui.Box(c.Key("print-trace-"+strconv.Itoa(b.index))).Absolute().Left(r.X).Top(r.Y).Size(r.W, max(1, r.H)).PassThrough().Draw(func(p *ui.Painter, q ui.Rect) {
						p.Line(q.X, q.Y+q.H*.82, q.X+q.W, q.Y+q.H*.82, 1, look.Secondary.Alpha(.12))
					})
				}
				continue
			}
			// Shape at the displayed font size, rather than stretching
			// low-resolution world glyphs by up to 2.2x. A small zoom
			// bucket cache keeps the camera smooth and the glyphs crisp.
			zoomBucket := max(1, int(cam.z*25+.5))
			zoom := float32(zoomBucket) / 25
			zoomKey := fumeZoomTextKey{b.index, zoomBucket}
			if article.sharp == nil || len(article.sharp) > 96 {
				article.sharp = make(map[fumeZoomTextKey]foliaPrintShape)
			}
			sharp, ok := article.sharp[zoomKey]
			if !ok {
				weight := 550
				if b.hero {
					weight = 740
				}
				sharp = a.foliaMakePrintShape(b.line, b.box.W*zoom+1, b.shape.font*zoom, weight, 1.18)
				article.sharp[zoomKey] = sharp
			}
			row := ui.ButtonBase(c.Key(b.index)).Absolute().Left(r.X).Top(r.Y).Size(max(1, r.W), max(1, r.H)).Label(b.line.Text).FocusRing(false)
			a.foliaTextSeek(row, c, tr, b.line)
			hot := row.Hovered() || row.FocusVisible()
			row.Draw(func(p *ui.Painter, rr ui.Rect) {
				lit := look.Ink
				if !active {
					aOf := float32(.60)
					if b.hero {
						aOf = .75
					}
					aOf -= min(.22, float32(max(0, pos-b.line.End).Seconds()/80))
					lit = lit.Alpha(aOf)
				} else if hot {
					lit = look.Accent
				}
				// Affine camera transform on the glyphs only; the stage
				// has a single axis-aligned clip.
				ratio := cam.z / zoom
				p.Transform(ui.Scaling(ratio, ratio), rr.X, rr.Y, func() { sharp.draw(p, rr.X, rr.Y, pos, lit, active) })
				if active && a.foliaLyricsMotion() {
					p.Fill(ui.Rect{X: rr.X - 6, Y: rr.Y + rr.H*.12, W: 2, H: max(2, rr.H*.76)}, look.Accent.Alpha(.78), 1)
				}
			})
		}
	})
}
