package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// First use is a single native choice, not a second player. Its previews
// are original, silent schematic illustrations of the current two-mode
// interface. They never access the listener's artwork, accounts or songs.
type modeOnboardingState struct {
	introAt, chooseAt time.Time
	introSet          bool
	choosing          bool
	choice            int
	committed         bool
}

const (
	modeIntroTime  = 340 * time.Millisecond
	modeDriftTime  = 490 * time.Millisecond // complete entrance, including stagger
	modeChooseTime = 420 * time.Millisecond
)

type modeChooserRects struct {
	cards  [2]ui.Rect
	footer ui.Rect
}

// A centered, equal-weight pair at desktop sizes; stacked only when the
// window is actually portrait or too narrow for two useful previews. The
// smallest window still has two real selectable cards and a safe footer.
func modeChooserLayout(w, h, top float32) modeChooserRects {
	w, h = max(1, w), max(1, h)
	stack := w < 710 || w < h*.82
	edge := min(40, max(12, w*.043))
	width := max(1, min(1024, w-edge*2))
	if stack {
		width = min(width, 592)
	}
	gap := min(24, max(9, width*.022))
	safe := max(6, min(top, h*.15))
	after := min(16, max(5, h*.018))
	footerH := min(42, max(20, h*.057))
	lower := min(22, max(5, h*.028))
	room := max(2, h-safe-after-footerH-lower)
	cardH := min(372, room)
	if stack {
		cardH = min(292, max(1, (room-gap)/2))
	}
	occupied := cardH
	if stack {
		occupied = 2*cardH + gap
	}
	// The two choices and their footer are one centered composition.
	// No reserved header slot (or invisible title) is left above them.
	x := (w - width) / 2
	start := safe + max(0, (room-occupied)/2)
	l := modeChooserRects{}
	if stack {
		l.cards = [2]ui.Rect{{X: x, Y: start, W: width, H: cardH}, {X: x, Y: start + cardH + gap, W: width, H: cardH}}
	} else {
		cw := max(1, (width-gap)/2)
		l.cards = [2]ui.Rect{{X: x, Y: start, W: cw, H: cardH}, {X: x + cw + gap, Y: start, W: cw, H: cardH}}
	}
	l.footer = ui.Rect{X: x, Y: start + occupied + after, W: width, H: footerH}
	return l
}

type modeCardRects struct {
	preview, copy ui.Rect
	compact       bool
}

func modeChooserCardLayout(w, h float32) modeCardRects {
	pad := min(14, max(6, min(w*.029, h*.1)))
	if h < 153 && w > 220 {
		pw := min(w*.43, max(54, (h-pad*2)*1.95))
		gap := min(12, max(7, w*.022))
		return modeCardRects{
			preview: ui.Rect{X: pad, Y: pad, W: pw, H: max(1, h-pad*2)},
			copy:    ui.Rect{X: pad + pw + gap, Y: pad, W: max(1, w-pad*2-pw-gap), H: max(1, h-pad*2)},
			compact: true,
		}
	}
	gap := min(10, max(5, h*.026))
	ch := min(84, max(42, h*.25))
	ph := max(1, h-pad*2-gap-ch)
	return modeCardRects{
		preview: ui.Rect{X: pad, Y: pad, W: max(1, w-pad*2), H: ph},
		copy:    ui.Rect{X: pad, Y: pad + ph + gap, W: max(1, w-pad*2), H: max(1, h-pad*2-ph-gap)},
		compact: h < 235,
	}
}

func modePlace(el ui.Element, r ui.Rect) ui.Element {
	return el.Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H)
}

func (a *app) startModeChoice(c *ui.Context, index int) {
	s := &a.modeOnboarding
	if s.choosing || s.committed || !a.settings.ModeOnboardPending {
		return
	}
	s.choice, s.choosing, s.chooseAt = index, true, c.Now()
	if a.motion == motionOff || a.settings.PowerSaver || c.Preferences().ReduceMotion {
		a.finishModeChoice(c)
		return
	}
	c.Invalidate()
}

func (a *app) finishModeChoice(c *ui.Context) {
	s := &a.modeOnboarding
	if s.committed {
		return
	}
	s.committed = true
	a.chooseBrowseMode(s.choice == 1)
	c.Invalidate()
}

type modeWelcomeColors struct {
	ice, warm, card, preview, text, muted, rule, accent, onAccent, shadow ui.Color
	rail, surface, selected                                               ui.Color
}

func modeWelcomePalette(p palette) modeWelcomeColors {
	if p.dark {
		return modeWelcomeColors{
			ice: p.bg.Mix(ui.Hex("#23334b"), .52), warm: p.bg.Mix(ui.Hex("#392f43"), .44),
			card: p.bg.Mix(ui.Hex("#2b3342"), .64), preview: ui.Hex("#252b37"),
			text: p.text, muted: p.muted, rule: ui.Hex("#3e4656"), accent: p.accent, onAccent: p.onAccent,
			shadow: ui.RGBA(3, 8, 18, .27), rail: ui.Hex("#29313e"), surface: ui.Hex("#1e2430"),
			selected: p.accent.Alpha(.17),
		}
	}
	return modeWelcomeColors{
		ice: p.bg.Mix(ui.Hex("#e3edfc"), .72), warm: p.bg.Mix(ui.Hex("#f7ece5"), .63),
		card: ui.Hex("#ffffff"), preview: ui.Hex("#eef3fb"),
		text: ui.Hex("#172333"), muted: ui.Hex("#657184"), rule: ui.Hex("#dce2eb"),
		accent: p.accent, onAccent: p.onAccent, shadow: ui.RGBA(45, 60, 95, .12),
		rail: ui.Hex("#f2f5fa"), surface: ui.Hex("#f9fafc"), selected: p.accent.Alpha(.105),
	}
}

func modeEntrance(now, start time.Time, delay time.Duration, moving bool) float32 {
	if !moving {
		return 1
	}
	return easeOutCubic(clamp01(float32(now.Sub(start)-delay) / float32(modeIntroTime)))
}

// The native chooser and its accessibility actions are independent of
// every music account, and ordinary player dialogs are not built below.
func (a *app) modeOnboardingView(c *ui.Context) {
	if !a.settings.ModeOnboardPending {
		return
	}
	s, now := &a.modeOnboarding, c.Now()
	if !s.introSet {
		s.introAt, s.introSet = now, true
	}
	moving := a.motion != motionOff && !a.settings.PowerSaver && !c.Preferences().ReduceMotion
	full := moving && a.motion == motionFull
	duration := modeChooseTime
	if !full {
		duration = 160 * time.Millisecond
	}
	choose := float32(0)
	if s.choosing {
		choose = clamp01(float32(now.Sub(s.chooseAt)) / float32(duration))
		if !moving {
			choose = 1
		}
	}
	finish := s.choosing && choose >= 1
	if moving && ((!s.choosing && now.Sub(s.introAt) < modeDriftTime) || s.choosing && !finish) {
		c.AnimationFrame()
	}
	delay := func(d time.Duration) time.Duration {
		if full {
			return d
		}
		return 0
	}
	in := func(d time.Duration) float32 { return modeEntrance(now, s.introAt, delay(d), moving) }
	// Confirm the selected card, then gently dissolve the whole chooser
	// into the normal window color. There is no full-window preview flight,
	// second live page, or expensive projective/scale mask.
	fade := easeRange(choose, .58, 1)
	alpha := 1 - fade
	if !s.choosing {
		c.OnShortcut(0, ui.Key1, func() { a.startModeChoice(c, 0) })
		c.OnShortcut(0, ui.Key2, func() { a.startModeChoice(c, 1) })
		c.OnShortcut(0, ui.KeyEscape, func() { a.startModeChoice(c, 0) })
	}
	w, h := c.Size()
	l := modeChooserLayout(w, h, topBar(c))
	colors := modeWelcomePalette(a.pal)
	root := ui.Box(c.Key("mode-onboarding-root")).Fill().Background(a.pal.bg)
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{Angle: 30, From: colors.ice.Mix(a.pal.bg, fade), To: colors.warm.Mix(a.pal.bg, fade)}, 0)
	})
	root.Children(func() {
		for i := range l.cards {
			r := l.cards[i]
			k := in((20 + time.Duration(i)*65) * time.Millisecond)
			// The centered short/portrait layout may have no spare
			// vertical room. Bound the original rise by the neighboring
			// card/footer gap so the entrance can never cover a control.
			lower := l.footer.Y
			if i == 0 && l.cards[1].Y > r.Y {
				lower = min(lower, l.cards[1].Y)
			}
			clearance := max(0, lower-r.Y-r.H-2)
			if full {
				r.Y += (1 - k) * min(11, clearance)
			}
			emphasis := float32(0)
			cardAlpha := (.12 + .88*k) * alpha
			if s.choosing {
				q := easeOutCubic(clamp01(choose / .5))
				if s.choice == i {
					emphasis = q
					if full {
						r.Y = max(max(6, min(topBar(c), h*.15)), r.Y-3*q)
					}
				} else {
					cardAlpha *= 1 - .66*q
					if full {
						r.Y = min(lower-r.H-2, r.Y+3*q)
					}
				}
			}
			a.modeChooserCard(c, r, i, cardAlpha, emphasis, full, colors)
		}
		f := l.footer
		footK := in(150 * time.Millisecond)
		footer := modePlace(ui.Row(c.Key("welcome-footer")), f).AlignItems(ui.Center).Gap(7).Opacity((.2 + .8*footK) * alpha)
		footer.Children(func() {
			if f.W >= 550 {
				ui.Icon(c, bookSidebar).Size(15, 15).TextColor(colors.muted)
				ui.Text(c, "以后可在侧栏或设置中切换").FontSize(12.5).TextColor(colors.muted).SingleLine()
			} else {
				ui.Text(c, "之后仍可切换").FontSize(11).TextColor(colors.muted).SingleLine()
			}
			ui.Box(c).Grow(1).MinWidth(0)
			if f.W >= 620 {
				ui.Text(c, "按 1 / 2 选择").FontSize(12).TextColor(colors.muted).SingleLine()
				ui.Box(c).Width(8)
			}
			skip := ui.ButtonBase(c.Key("skip-default")).Height(min(30, f.H)).PaddingX(7).Radius(7).AlignItems(ui.Center).Gap(5).Label("暂用经典模式").Tooltip("Esc · 暂用经典模式")
			if s.choosing {
				skip.Inert()
			}
			if skip.Hovered() || skip.Focused() {
				skip.Background(colors.accent.Alpha(.09))
			}
			skip.Children(func() {
				ui.Text(c, "暂用经典模式").FontSize(12).FontWeight(580).TextColor(colors.muted).SingleLine()
				ui.Icon(c, iconForward).Size(12, 12).TextColor(colors.muted)
			})
			if !s.choosing && skip.Clicked() {
				a.startModeChoice(c, 0)
			}
		})
	})
	if finish {
		a.finishModeChoice(c)
	}
}

func (a *app) modeChooserCard(c *ui.Context, r ui.Rect, i int, alpha, emphasis float32, full bool, col modeWelcomeColors) {
	title, desc, short := "经典模式", "歌曲列表、快速筛选与排序", "歌曲列表 · 快速筛选"
	if i == 1 {
		title, desc, short = "封面墙模式", "沉浸探索，拖动与缩放封面墙", "封面探索 · 自由拖动"
	}
	radius := min(21, max(11, r.H*.075))
	b := modePlace(ui.ButtonBase(c.Key(fmt.Sprintf("mode-choice-%d", i))), r).Radius(radius).Label("选择" + title).FocusRing(false)
	focused := b.Focused() && !a.modeOnboarding.choosing
	hotTarget := b2f((b.Hovered() || focused) && !a.modeOnboarding.choosing)
	hot := hotTarget
	if full && !a.modeOnboarding.choosing {
		hot = b.AnimateTo("welcome-hot", hotTarget, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut})
	}
	hot = max(hot, emphasis)
	// Hover is a mild elevation and a precise accent outline; the
	// content stays the same native vector layout, no image rerender.
	b.Opacity(alpha).Background(col.card.Mix(col.accent, .018*hot)).
		Border(1+.65*hot, col.rule.Mix(col.accent, .83*hot)).
		Shadow(0, 5+4*hot, 16+5*hot, 0, col.shadow.Alpha(.80+.20*hot))
	if a.modeOnboarding.choosing {
		b.Inert()
	}
	parts := modeChooserCardLayout(r.W, r.H)
	b.Children(func() {
		preview := modePlace(ui.Box(c.Key("mode-preview")), parts.preview).PassThrough()
		preview.Draw(func(p *ui.Painter, rect ui.Rect) { drawModePreview(p, rect, i == 1, hot, col, a.pal.dark) })
		copy := modePlace(ui.Row(c.Key("mode-copy")), parts.copy).AlignItems(ui.Center).Gap(8).PassThrough()
		copy.Children(func() {
			text := ui.Column(c.Key("mode-labels")).Grow(1).MinWidth(0).Gap(min(6, parts.copy.H*.12))
			text.Children(func() {
				size := min(23, max(15, min(parts.copy.H*.38, parts.copy.W*.075)))
				row := ui.Row(c).AlignItems(ui.Center).Gap(8)
				row.Children(func() {
					ui.Text(c, title).FontSize(size).FontWeight(710).TextColor(col.text).SingleLine()
					if i == 0 && parts.copy.W > 192 {
						ui.Box(c).Radius(9).Padding(3, 7).Background(col.accent.Alpha(.10)).Children(func() {
							ui.Text(c, "默认").FontSize(10.5).FontWeight(620).TextColor(col.accent).SingleLine()
						})
					}
				})
				detail := desc
				if parts.copy.W < 235 {
					detail = short
				}
				if parts.copy.H >= 32 {
					ui.Text(c, detail).FontSize(min(13, max(10, parts.copy.H*.22))).TextColor(col.muted).SingleLine().Shrink(1).MinWidth(0)
				}
			})
			size := min(38, max(21, min(parts.copy.H*.75, parts.copy.W*.17)))
			arrow := ui.Box(c.Key("choice-confirm")).Size(size, size).Shrink(0).Radius(size/2).Center().
				Border(1, col.rule.Mix(col.accent, .7*hot)).Background(col.preview.Mix(col.accent, .92*hot)).PassThrough()
			arrow.Children(func() {
				glyph := iconForward
				if emphasis > .15 {
					glyph = iconCheck
				}
				ink := col.accent.Mix(col.onAccent, hot)
				ui.Icon(c, glyph).Size(size*.48, size*.48).TextColor(ink)
			})
		})
	})
	if !a.modeOnboarding.choosing && b.Clicked() {
		a.startModeChoice(c, i)
	}
}

func modeFracRect(r ui.Rect, x, y, w, h float32) ui.Rect {
	return ui.Rect{X: r.X + r.W*x, Y: r.Y + r.H*y, W: r.W * w, H: r.H * h}
}
func modeMiniDisc(p *ui.Painter, b ui.Rect, x, y, d float32, col ui.Color) {
	sz := min(b.W, b.H) * d
	p.Fill(ui.Rect{X: b.X + b.W*x - sz/2, Y: b.Y + b.H*y - sz/2, W: sz, H: sz}, col, sz/2)
}
func modeMiniPoly(p *ui.Painter, b ui.Rect, col ui.Color, xy ...float32) {
	if len(xy) < 6 {
		return
	}
	path := (&ui.Path{}).MoveTo(b.X+xy[0]*b.W, b.Y+xy[1]*b.H)
	for i := 2; i+1 < len(xy); i += 2 {
		path.LineTo(b.X+xy[i]*b.W, b.Y+xy[i+1]*b.H)
	}
	p.FillPath(path.Close(), col)
}
func modeMiniText(p *ui.Painter, r ui.Rect, x, y, sz float32, name string, col ui.Color, weight int) {
	if sz < 6 {
		return
	}
	// Rich spans inherit the main window's line metrics even at a
	// tiny span size. Use true small painter text for mini controls so
	// labels sit within their pills and rows instead of falling below.
	if sz < 13 {
		p.Text(r.X+r.W*x, r.Y+r.H*y, name, sz, col)
		return
	}
	p.RichText(r.X+r.W*x, r.Y+r.H*y, 0, ui.Span{Text: name, Size: sz, Color: col, Weight: weight})
}
func modeMiniIcon(p *ui.Painter, r ui.Rect, cx, cy, size float32, glyph *ui.SVG, ink ui.Color) {
	if size < 1 {
		return
	}
	box := ui.Rect{X: r.X + r.W*cx - size/2, Y: r.Y + r.H*cy - size/2, W: size, H: size}
	p.Icon(glyph, box, ink)
}
func modeMiniBrand(p *ui.Painter, r ui.Rect, cx, cy, size float32, glyph *ui.SVG) {
	if size < 1 {
		return
	}
	p.Image(glyph, ui.Rect{X: r.X + r.W*cx - size/2, Y: r.Y + r.H*cy - size/2, W: size, H: size}, ui.Contain)
}

// Original cover illustrations: restrained blue, violet, mint and warm
// pigments and broad shapes. No text printed into the artwork, source
// references or protected album covers. Shapes remain inside each tile;
// no per-cover clip or scaled offscreen scene is needed.
func modePreviewArt(p *ui.Painter, r ui.Rect, index int, radius float32) {
	if r.W <= 1 || r.H <= 1 {
		return
	}
	switch index % 6 {
	case 0:
		p.FillGradient(r, ui.LinearGradient{Angle: 90, From: ui.Hex("#84abc6"), To: ui.Hex("#d0e5e9")}, radius)
		modeMiniDisc(p, r, .69, .30, .36, ui.Hex("#fff0c8"))
		modeMiniPoly(p, r, ui.Hex("#527e9a"), .04, .72, .28, .47, .49, .62, .71, .42, .96, .66, .96, .94, .04, .94)
		modeMiniPoly(p, r, ui.Hex("#305771"), .04, .83, .27, .65, .52, .78, .74, .58, .96, .82, .96, .94, .04, .94)
	case 1:
		p.FillGradient(r, ui.LinearGradient{Angle: 30, From: ui.Hex("#d2c5e8"), To: ui.Hex("#9faddb")}, radius)
		modeMiniDisc(p, r, .55, .47, .66, ui.Hex("#f5edf8"))
		modeMiniDisc(p, r, .57, .48, .52, ui.Hex("#c4b4de"))
		modeMiniDisc(p, r, .63, .39, .26, ui.Hex("#8e9acc"))
		modeMiniPoly(p, r, ui.Hex("#6675aa").Alpha(.8), .05, .75, .32, .40, .69, .72, .95, .44, .95, .94, .05, .94)
	case 2:
		p.FillGradient(r, ui.LinearGradient{Angle: 45, From: ui.Hex("#eadabf"), To: ui.Hex("#f4e9d5")}, radius)
		modeMiniDisc(p, r, .72, .28, .29, ui.Hex("#efc69d"))
		modeMiniPoly(p, r, ui.Hex("#7da6a0"), .04, .76, .63, .46, .95, .69, .95, .94, .04, .94)
		modeMiniPoly(p, r, ui.Hex("#325d6a"), .53, .26, .53, .74, .20, .74)
		modeMiniPoly(p, r, ui.Hex("#fffbef"), .56, .34, .83, .74, .56, .74)
	case 3:
		p.FillGradient(r, ui.LinearGradient{Angle: 25, From: ui.Hex("#b6d4c6"), To: ui.Hex("#d4e2cf")}, radius)
		modeMiniDisc(p, r, .69, .30, .30, ui.Hex("#fff5d1"))
		modeMiniPoly(p, r, ui.Hex("#87afa2"), .04, .70, .27, .47, .48, .64, .72, .42, .96, .65, .96, .94, .04, .94)
		modeMiniPoly(p, r, ui.Hex("#456f72"), .04, .84, .33, .69, .59, .75, .81, .62, .96, .73, .96, .94, .04, .94)
	case 4:
		p.FillGradient(r, ui.LinearGradient{Angle: 35, From: ui.Hex("#e2b5c7"), To: ui.Hex("#f3d6c9")}, radius)
		for _, xy := range [][2]float32{{.50, .30}, {.66, .43}, {.57, .62}, {.37, .59}, {.30, .41}} {
			modeMiniDisc(p, r, xy[0], xy[1], .37, ui.Hex("#bf819d").Alpha(.78))
		}
		modeMiniDisc(p, r, .49, .46, .15, ui.Hex("#fff1db"))
	default:
		p.FillGradient(r, ui.LinearGradient{Angle: 35, From: ui.Hex("#667691"), To: ui.Hex("#a5afc8")}, radius)
		modeMiniDisc(p, r, .50, .50, .70, ui.Hex("#33485e"))
		modeMiniDisc(p, r, .50, .50, .56, ui.Hex("#526c81"))
		modeMiniDisc(p, r, .50, .50, .31, ui.Hex("#e4ba9e"))
		modeMiniDisc(p, r, .50, .50, .08, ui.Hex("#33485e"))
	}
}

// Frame the miniature like today's native window, preserving a sensible
// aspect ratio even inside a tall/narrow stacked choice. The title bar,
// two-level navigation, provider marks and capsules below are semantic
// visual analogues of the real app, not mock search or playback actions.
func drawModePreview(p *ui.Painter, r ui.Rect, wall bool, hot float32, col modeWelcomeColors, dark bool) {
	if r.W <= 2 || r.H <= 2 {
		return
	}
	tint1, tint2 := col.preview.Mix(col.ice, .26), col.preview.Mix(col.warm, .42)
	if wall {
		tint1 = col.preview.Mix(col.warm, .22)
		tint2 = col.preview.Mix(ui.Hex("#d7d9f6"), .20)
		if dark {
			tint2 = col.preview.Mix(ui.Hex("#414366"), .25)
		}
	}
	rad := min(14, r.H*.12)
	p.FillGradient(r, ui.LinearGradient{Angle: 26, From: tint1, To: tint2}, rad)
	inset := min(13, max(3, min(r.W, r.H)*.055))
	roomW, roomH := max(1, r.W-2*inset), max(1, r.H-2*inset)
	mw := min(roomW, roomH*1.82)
	mh := min(roomH, mw/1.82)
	mw *= 1 + .012*hot
	mh *= 1 + .012*hot
	frame := ui.Rect{X: r.X + (r.W-mw)/2, Y: r.Y + (r.H-mh)/2, W: mw, H: mh}
	fr := min(10, max(2, mh*.035))
	p.Shadow(frame, fr, 0, 3, 8, 0, col.shadow)
	// One axis-aligned rounded outer clip, no perspective or layered
	// full-viewport masks even during the entrance and choice animation.
	p.Clip(frame, fr, func() {
		if wall {
			drawModePreviewWall(p, frame, col, dark)
		} else {
			drawModePreviewList(p, frame, col)
		}
	})
	p.Stroke(frame, col.rule.Mix(col.accent, .13*hot), fr, .8)
}

// The same visual hierarchy as Whale's current shared book spine. The
// real provider vectors are embedded with the application, not fetched.
func drawModePreviewRail(p *ui.Painter, r ui.Rect, x, w float32, wall bool, col modeWelcomeColors) {
	n := modeFracRect(r, x, 0, w, 1)
	p.Fill(n, col.rail, 0)
	railW := n.W * .28
	rail := ui.Rect{X: n.X, Y: n.Y, W: railW, H: n.H}
	list := ui.Rect{X: rail.X + rail.W, Y: n.Y, W: n.W - rail.W, H: n.H}
	p.Fill(ui.Rect{X: rail.X + rail.W - .65, Y: n.Y, W: .65, H: n.H}, col.rule, 0)
	p.Fill(ui.Rect{X: n.X + n.W - .65, Y: n.Y, W: .65, H: n.H}, col.rule, 0)
	size := max(3, min(rail.W*.43, n.H*.066))
	modeMiniIcon(p, rail, .5, .068, size, bookFold, col.muted)
	p.Fill(modeFracRect(rail, .32, .106, .36, .004), col.rule, 0)
	y := float32(.162)
	gap := float32(.115)
	if wall {
		gap = .105
		modeMiniIcon(p, rail, .5, y, size, iconSearch, col.muted)
		y += gap
	}
	pick := modeFracRect(rail, .08, y-.035, .84, .07)
	p.Fill(pick, col.selected, max(1, size*.32))
	p.Fill(modeFracRect(rail, .01, y-.024, .05, .048), col.accent, 1)
	modeMiniIcon(p, rail, .5, y, size, iconLibrary, col.accent)
	for i, logo := range []*ui.SVG{bookBili, bookQQ, bookNet} {
		modeMiniBrand(p, rail, .5, y+gap*float32(i+1), size, logo)
	}
	for i, g := range []*ui.SVG{iconSun, bookSidebar, iconMore, bookHide} {
		modeMiniIcon(p, rail, .5, .76+float32(i)*.067, size*.82, g, col.muted)
	}
	fs := min(n.H*.035, list.W*.106)
	rows := []struct {
		icon *ui.SVG
		text string
	}{{iconNote, "全部歌曲"}, {iconHeart, "我喜欢的音乐"}, {iconHistory, "最近播放"}, {iconDownload, "下载歌曲"}}
	for i, row := range rows {
		yy := .095 + float32(i)*.101
		if i == 0 {
			p.Fill(modeFracRect(list, .05, yy-.021, .89, .066), col.selected, max(1, size*.27))
		}
		modeMiniIcon(p, list, .14, yy+.012, size*.86, row.icon, col.muted)
		modeMiniText(p, list, .25, yy-.012, fs, row.text, col.text, 500)
		if fs < 6 {
			p.Fill(modeFracRect(list, .27, yy, .54, .016), col.muted.Alpha(.45), 1)
		}
	}
	if fs >= 6 {
		modeMiniText(p, list, .10, .538, fs*.90, "本地歌单", col.muted, 600)
		modeMiniText(p, list, .10, .76, fs*.90, "本页工具", col.muted, 600)
	}
	p.Fill(modeFracRect(list, .10, .795, .78, .004), col.rule, 0)
	modeMiniIcon(p, list, .15, .835, size*.82, bookFilter, col.muted)
	if fs >= 6 {
		modeMiniText(p, list, .25, .814, fs*.9, "筛选当前页", col.muted, 480)
	}
	modeMiniIcon(p, list, .75, .954, size*.74, iconBack, col.muted)
	modeMiniIcon(p, list, .88, .954, size*.74, iconForward, col.muted)
}
func drawModePreviewList(p *ui.Painter, r ui.Rect, col modeWelcomeColors) {
	p.Fill(r, col.surface, 0)
	drawModePreviewRail(p, r, 0, .258, false, col)
	b := modeFracRect(r, .258, 0, .742, 1)
	u := min(r.W, r.H)
	fs := u * .038
	small := u < 125
	search := modeFracRect(b, .245, .029, .47, .075)
	p.Fill(search, col.rail, search.H/2)
	p.Stroke(search, col.rule, search.H/2, .6)
	modeMiniIcon(p, search, .08, .5, u*.039, iconSearch, col.muted)
	if !small {
		modeMiniText(p, search, .16, .25, fs*.88, "搜索歌曲、歌手、视频", col.muted, 470)
	}
	modeMiniIcon(p, b, .051, .067, u*.052, iconBack, col.muted)
	modeMiniIcon(p, b, .94, .067, u*.050, iconSettings, col.muted)
	cover := modeFracRect(b, .06, .15, .19, .29)
	cover.W = min(cover.W, cover.H)
	cover.H = cover.W
	modePreviewArt(p, cover, 0, 2.6)
	modeMiniText(p, b, .30, .153, fs*.89, "歌单", col.accent, 580)
	modeMiniText(p, b, .30, .220, u*.074, "我的收藏", col.text, 710)
	if !small {
		modeMiniText(p, b, .30, .325, fs*.90, "8 首歌曲", col.muted, 480)
	}
	play := modeFracRect(b, .30, .373, .195, .072)
	p.Fill(play, col.accent, play.H/2)
	modeMiniIcon(p, play, .25, .5, u*.042, iconPlay, col.onAccent)
	if !small {
		modeMiniText(p, play, .43, .22, fs*.94, "播放", col.onAccent, 650)
	}
	random := modeFracRect(b, .515, .373, .22, .072)
	p.Fill(random, col.rail, random.H/2)
	modeMiniIcon(p, random, .22, .5, u*.039, iconShuffle, col.muted)
	if !small {
		modeMiniText(p, random, .38, .22, fs*.84, "随机播放", col.text, 550)
	}
	filter := modeFracRect(b, .70, .475, .25, .058)
	p.Fill(filter, col.rail, filter.H/2)
	modeMiniIcon(p, filter, .12, .5, u*.033, iconSearch, col.muted)
	if !small {
		modeMiniText(p, filter, .22, .18, fs*.77, "列表内搜索", col.muted, 480)
	}
	names := []string{"潮汐来信", "夜航微光", "晴日散步", "云端日记"}
	for i, name := range names {
		yy := .545 + float32(i)*.075
		sq := u * .055
		if i == 0 {
			p.Fill(modeFracRect(b, .04, yy-.006, .91, .069), col.selected, 2)
		}
		thumb := ui.Rect{X: b.X + b.W*.073, Y: b.Y + b.H*yy, W: sq, H: sq}
		modePreviewArt(p, thumb, i, 1.7)
		xx := float32(.073) + sq/b.W + .025
		modeMiniText(p, b, xx, yy+.002, fs*.94, name, col.text, 570)
		modeMiniText(p, b, .80, yy+.007, fs*.80, fmt.Sprintf("0%d:2%d", 3+i%2, i), col.muted, 450)
		if small {
			p.Fill(modeFracRect(b, xx, yy+.010, .35, .013), col.muted.Alpha(.5), 1)
		}
	}
	// Classical capsule is docked to the remaining right-hand leaf,
	// just like the current actual player, not a full-width old bar.
	drawModePreviewCapsule(p, modeFracRect(b, .037, .879, .935, .102), false, col)
}
func drawModePreviewWall(p *ui.Painter, r ui.Rect, col modeWelcomeColors, dark bool) {
	p.Fill(r, col.surface, 0)
	type tile struct {
		x, y, w, h float32
		id         int
		name       string
	}
	tiles := []tile{
		{0, 0, .148, .475, 3, "晴日收藏"}, {0, .482, .148, .518, 5, "夜航微光"},
		{.414, 0, .322, .53, 0, "潮汐来信"}, {.742, 0, .258, .315, 4, "花间"},
		{.742, .322, .258, .357, 2, "云端日记"}, {.414, .537, .164, .463, 1, "月光档案"},
		{.585, .537, .151, .463, 3, "海岸"}, {.742, .687, .258, .313, 5, "微风"},
	}
	for _, tile := range tiles {
		box := modeFracRect(r, tile.x, tile.y, tile.w, tile.h)
		modePreviewArt(p, box, tile.id, 0)
		label := modeFracRect(box, 0, .68, 1, .32)
		p.FillGradient(label, ui.LinearGradient{Angle: 90, From: col.surface.Alpha(0), To: col.surface.Alpha(.90)}, 0)
		fs := min(r.H*.047, box.W*.11)
		modeMiniText(p, box, .065, .80, fs, tile.name, col.text, 650)
	}
	// The physical seam occupies a reserved horizontal band; no art
	// lies over or below it. Search appears only on the poster rail.
	drawModePreviewRail(p, r, .15, .258, true, col)
	dock := modeFracRect(r, .384, .894, .255, .078)
	drawModePreviewCapsule(p, dock, true, col)
	d := min(r.H*.065, r.W*.038)
	focus := ui.Rect{X: r.X + r.W*.947 - d/2, Y: r.Y + r.H*.935 - d/2, W: d, H: d}
	p.Fill(focus, col.card, d/2)
	modeMiniIcon(p, focus, .5, .5, d*.47, iconSearch, col.muted)
}
func drawModePreviewCapsule(p *ui.Painter, b ui.Rect, compact bool, col modeWelcomeColors) {
	rad := min(b.H*.36, b.W*.11)
	if compact {
		rad = b.H / 2
	}
	p.Shadow(b, rad, 0, 1.5, 4, 0, col.shadow)
	p.Fill(b, col.card, rad)
	p.Stroke(b, col.rule, rad, .6)
	size := b.H * .45
	if compact {
		modeMiniIcon(p, b, .12, .5, size, iconPlay, col.text)
		p.Fill(modeFracRect(b, .275, .48, .57, .07), col.rule, 1)
		p.Fill(modeFracRect(b, .275, .48, .21, .07), col.accent, 1)
		modeMiniIcon(p, b, .92, .5, size*.7, iconForward, col.muted)
		return
	}
	sq := b.H * .73
	modePreviewArt(p, ui.Rect{X: b.X + b.W*.018, Y: b.Y + (b.H-sq)/2, W: sq, H: sq}, 0, 2)
	if b.H >= 14 {
		modeMiniText(p, b, .12, .31, b.H*.28, "潮汐来信", col.text, 570)
	}
	modeMiniIcon(p, b, .426, .36, size*.77, iconPrev, col.text)
	modeMiniIcon(p, b, .5, .36, size, iconPlay, col.text)
	modeMiniIcon(p, b, .574, .36, size*.77, iconNext, col.text)
	p.Fill(modeFracRect(b, .31, .703, .38, .048), col.rule, 1)
	p.Fill(modeFracRect(b, .31, .703, .13, .048), col.accent, 1)
	modeMiniIcon(p, b, .85, .5, size*.76, iconQueue, col.muted)
	modeMiniIcon(p, b, .93, .5, size*.76, iconVolume, col.muted)
}
