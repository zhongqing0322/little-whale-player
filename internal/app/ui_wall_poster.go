package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Each spread occupies four columns by three rows. Promote the playing
// or selected track by swapping just two slots, without repacking the queue.
var posterSlots = [...]ui.Rect{
	{X: 0, Y: 0, W: 2, H: 2}, {X: 2, Y: 0, W: 2, H: 1},
	{X: 2, Y: 1, W: 1, H: 1}, {X: 3, Y: 1, W: 1, H: 1},
	{X: 0, Y: 2, W: 1, H: 1}, {X: 1, Y: 2, W: 1, H: 1}, {X: 2, Y: 2, W: 2, H: 1},
}

const spreadSize = len(posterSlots)

type posterLayout struct {
	cols, rows, groups, origin int
	step                       float32
	center                     ui.Point
	bounds                     ui.Rect
}

func posterSheet(n, anchor int, w, h, zoom float32) posterLayout {
	groups := (n + spreadSize - 1) / spreadSize
	cols := min(groups, max(1, int(math.Ceil(math.Sqrt(float64(groups)*1.25)))))
	// Avoid long empty stretches in a partially filled bottom row.
	best := cols
	for k := max(2, cols*3/4); k <= min(groups, cols*5/4); k++ {
		cost := func(v int) int { return ((v-groups%v)%v)*3 + max(cols-v, v-cols) }
		if cost(k) < cost(best) {
			best = k
		}
	}
	cols = best
	rows := (groups + cols - 1) / cols
	step := max(116, min(224, w/6.7, h/2.85)) * zoom
	center := ui.Point{X: w / 2, Y: h / 2}
	origin := min(groups-1, rows/2*cols+cols/2)
	// Anchor once on entry. Track changes must not relocate other spreads.
	if groups > 1 {
		origin = (min(origin, groups-2) - min(anchor/spreadSize, groups-2) + groups - 1) % (groups - 1)
	}
	dx, dy := float32(cols*4-1)*step, float32(rows*3-1)*step
	return posterLayout{cols, rows, groups, origin, step, center, ui.Rect{X: center.X - step/2 - dx, Y: center.Y - step/2 - dy, W: dx, H: dy}}
}

func (l posterLayout) groupAt(pos int) int {
	if pos == l.groups-1 {
		return pos
	}
	return (pos - l.origin + l.groups - 1) % (l.groups - 1)
}

func (l posterLayout) slot(i, playing int) ui.Rect {
	g, k := i/spreadSize, i%spreadSize
	if g == playing/spreadSize && playing >= 0 {
		if k == 0 {
			k = playing % spreadSize
		} else if i == playing {
			k = 0
		}
	}
	pos := g
	if g < l.groups-1 {
		pos = (g + l.origin) % (l.groups - 1)
	}
	r := posterSlots[k]
	if l.groups == 1 {
		// Center the hero even when there is only one spread.
		return [...]ui.Rect{{X: 1, W: 2, H: 2}, {Y: 2, W: 2, H: 1}, {W: 1, H: 1}, {X: 3, W: 1, H: 1}, {Y: 1, W: 1, H: 1}, {X: 3, Y: 1, W: 1, H: 1}, {X: 2, Y: 2, W: 2, H: 1}}[k]
	}
	if g%2 != 0 {
		r.X = 4 - r.W - r.X
	}
	if g%4 >= 2 {
		r.Y = 3 - r.H - r.Y
	}
	r.X += float32(pos % l.cols * 4)
	r.Y += float32(pos / l.cols * 3)
	return r
}

func (l posterLayout) target(i, playing int) ui.Point {
	r := l.slot(i, playing)
	return ui.Point{X: l.center.X - (r.X+r.W/2)*l.step, Y: l.center.Y - (r.Y+r.H/2)*l.step}
}

func (l posterLayout) clamp(p ui.Point) ui.Point {
	return (wallLayout{bounds: l.bounds}).clamp(p)
}

type posterHit struct {
	index int
	rect  ui.Rect
}
type posterState struct {
	off, pan, shown    ui.Point
	zoom               float32
	playing, n, anchor int
	center             ui.Point
	hits               []posterHit
	first              *netease.Track
	pick               int
	pickedID           int64
	browsing           bool
	scrub              scrubState
}

// aim brings a poster to the middle. On a long trip, skip the part whose
// covers would flash by unread, then glide the last leg from where it shows.
func (s *posterState) aim(l posterLayout, i, hero int, w, h float32, instant bool) {
	goal := l.target(i, hero)
	if instant {
		s.pan = subPoint(goal, s.off)
		s.hits = nil
	} else {
		delta := subPoint(goal, addPoint(s.shown, s.pan))
		dist := max(abs32(delta.X)/max(w, 1), abs32(delta.Y)/max(h, 1))
		if dist > 1.2 {
			s.pan = addPoint(s.pan, ui.Point{X: delta.X * (1 - 0.6/dist), Y: delta.Y * (1 - 0.6/dist)})
			s.hits = nil
		}
	}
	s.off = subPoint(goal, s.pan)
}

func (s *posterState) clearPick() {
	s.pick, s.pickedID = -1, 0
}

// An explicit play command ends browsing and asks the next frame to
// center the playing poster, even if it was already the current song.
func (s *posterState) followPlaying() {
	s.clearPick()
	s.browsing = false
	s.playing = -1
}

func (a *app) posterWall(c *ui.Context, w, h float32) bool {
	ws := &a.wallState
	s, f := &ws.poster, &ws.find
	q := a.pl.Queue()
	if len(q) == 0 {
		return true
	}
	playing := -1
	if order, at := a.pl.PlayOrder(); at >= 0 && at < len(order) {
		playing = order[at]
	}
	if s.zoom == 0 {
		s.zoom = 1
	}
	newQueue := ws.track == 0 || s.n != len(q) || s.first != &q[0]
	if newQueue {
		s.anchor = max(0, playing)
		s.clearPick()
		s.browsing = false
	} else if s.pick >= 0 && (s.pick >= len(q) || q[s.pick].ID != s.pickedID) {
		// The queue may have been reordered while the wall was visible.
		s.clearPick()
	}
	h = max(1, h)
	l := posterSheet(len(q), s.anchor, w, h, s.zoom)
	f.search(q)
	found := f.current()
	if !f.finding() {
		f.shown = -1
		found = -1
	}
	reduced := a.motion != motionFull || c.Preferences().ReduceMotion
	glide := wallGlide
	angle := float32(-3.2)
	if reduced {
		glide = ui.Animation{Duration: time.Millisecond}
		angle = 0
	}
	track := int64(0)
	if tr := a.pl.Current(); tr != nil {
		track = tr.ID
	}
	reset := newQueue || s.center != l.center
	searchJump := found >= 0 && found != f.shown
	if searchJump {
		s.clearPick()
		s.browsing = true
	}
	hero := playing
	if s.pick >= 0 {
		hero = s.pick
	}
	// Do not pull the camera out of a user's exploration when the player
	// advances underneath it. Search continues to own its destination.
	trackChanged := track != ws.track || playing != s.playing
	if reset || searchJump || found < 0 && trackChanged && !s.browsing {
		i := max(0, hero)
		if found >= 0 {
			i = found
			f.shown = found
		}
		s.aim(l, i, hero, w, h, reset || reduced)
	}
	s.n, s.center, s.playing, ws.track, s.first = len(q), l.center, playing, track, &q[0]
	area := ui.Box(c.Key("poster-area")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip()
	area.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll && ev.Kind != ui.InputZoom {
			return false
		}
		at := addPoint(s.shown, s.pan)
		// The pointer is in viewport coordinates; undo the rotation about its center.
		sin, cos := math.Sincos(float64(-angle) * math.Pi / 180)
		rotate := func(x, y float32) ui.Point {
			return ui.Point{X: x*float32(cos) - y*float32(sin), Y: x*float32(sin) + y*float32(cos)}
		}
		s.off = s.shown
		s.browsing = true
		// Like a physical poster wall, the wheel moves the view. Only an
		// intentional Ctrl-wheel or native pinch magnifies around the cursor.
		if ev.Kind == ui.InputScroll && ev.Mods&ui.Ctrl == 0 {
			at = l.clamp(subPoint(at, rotate(ev.DX, ev.DY)))
		} else {
			factor := ev.Scale
			if ev.Kind == ui.InputScroll {
				factor = float32(math.Exp(float64(max(-120, min(120, -ev.DY))) * 0.0018))
			}
			if factor <= 0 {
				return true
			}
			zoom := max(float32(0.68), min(1.65, s.zoom*factor))
			pivot := addPoint(l.center, rotate(ev.X-l.center.X, ev.Y-l.center.Y))
			ratio := zoom / s.zoom
			at = posterSheet(len(q), s.anchor, w, h, zoom).clamp(ui.Point{X: pivot.X + (at.X-pivot.X)*ratio, Y: pivot.Y + (at.Y-pivot.Y)*ratio})
			s.zoom = zoom
		}
		s.pan = subPoint(at, s.shown)
		return true
	})
	area.Children(func() {
		view := ui.Box(c.Key("poster-view")).Absolute().Left(0).Top(0).Size(w, h).Rotate(angle)
		if !reduced {
			pose := ui.Pose{}
			if a.pl.Playing() && !s.browsing {
				x, turn := rowSwayTarget(0, c.Now())
				pose.X, pose.Y = x/6, -x/9
				c.After(turn)
				view.AnimatePose(pose, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})
			} else {
				view.AnimatePose(pose, ui.Animation{Duration: 850 * time.Millisecond, Ease: ui.EaseInOut})
			}
		}
		view.Children(func() {
			bounds := l.bounds
			bounds.X -= s.pan.X
			bounds.Y -= s.pan.Y
			pad := max(w, h)
			plane := ui.Box(c.Key("poster-plane")).Absolute().Left(-pad).Top(-pad).
				Size(float32(l.cols*4)*l.step+2*pad, float32(l.rows*3)*l.step+2*pad).
				Translate(s.pan.X, s.pan.Y).Draggable(&s.off, ui.DraggableOptions{Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return p }, Animation: glide})
			s.shown = plane.DragOffset()
			if plane.Dragging() {
				s.browsing = true
			}
			at := addPoint(s.shown, s.pan)
			if plane.Transitioning() {
				c.After(16 * time.Millisecond)
			}
			// PointerPosition already inverts the parent pose, rotation, pan and drag.
			// Test the last painted rectangles front to back, including the hover lift.
			hover := -1
			_, ay, inside := area.PointerPosition()
			if x, y, ok := plane.PointerPosition(); ok && inside && ay < h && plane.Hovered() && !plane.Dragging() {
				x -= pad
				y -= pad
				for j := len(s.hits) - 1; j >= 0; j-- {
					hit := s.hits[j]
					r := hit.rect
					if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
						hover = hit.index
						break
					}
				}
			}
			if hover >= 0 {
				plane.Cursor(ui.CursorPointer)
				a.songContext(plane, &q[hover], 0)
				if plane.Clicked() {
					if f.finding() {
						a.closeWallFind()
					}
					// Selection is a camera action, not a player action.
					// Promote just the chosen tile; its own explicit button
					// (or search's Enter) is what may start playing.
					s.pick, s.pickedID, s.browsing = hover, q[hover].ID, true
					s.aim(l, hover, hover, w, h, reduced)
					c.Invalidate()
				}
			}
			s.hits = s.hits[:0]
			plane.Children(func() {
				// Bound both enumeration and artwork requests by the visible area.
				margin := float32(28) + 0.06*max(w, h)
				left, right := -at.X-margin, w-at.X+margin
				up, down := -at.Y-margin, h-at.Y+margin
				draw := func(i int) {
					r := l.slot(i, hero)
					if (r.X+r.W)*l.step < left || r.X*l.step > right || (r.Y+r.H)*l.step < up || r.Y*l.step > down {
						return
					}
					look := wallLook{playing: i == playing, caption: i == hover, at: i == found, match: f.hit[i], dim: f.finding() && !f.hit[i] && i != hover}
					a.posterTile(c, &q[i], i, r, l.step, pad, look, reduced, plane.Pressed(), at, l.center, i == s.pick, i == hero)
				}
				for row := max(0, int(up/(3*l.step))); row <= min(l.rows-1, int(down/(3*l.step))); row++ {
					for col := max(0, int(left/(4*l.step))); col <= min(l.cols-1, int(right/(4*l.step))); col++ {
						pos := row*l.cols + col
						if pos >= l.groups {
							break
						}
						first := l.groupAt(pos) * spreadSize
						for i := first; i < min(first+spreadSize, len(q)); i++ {
							if i != hover && i != playing && i != s.pick {
								draw(i)
							}
						}
					}
				}
				if playing >= 0 && playing != hover && playing != s.pick {
					draw(playing)
				}
				if s.pick >= 0 && s.pick != hover {
					draw(s.pick)
				}
				if hover >= 0 {
					draw(hover)
				}
			})
		})
	})
	// Keep the pointer sensor on the wall while the navigation is unmounted.
	// The little player, unlike navigation, follows the actual track at all times.
	_, py, over := area.PointerPosition()
	nav := f.open || over && py < topBar(c)+npTabsHeight+26
	alpha := func(key string, on bool) float32 {
		if reduced {
			return b2f(on)
		}
		return clamp01(area.AnimateTo(key, b2f(on), ui.Animation{Duration: 155 * time.Millisecond, Ease: ui.EaseInOut}))
	}
	a.posterDock(c, w)
	if playing >= 0 {
		locate := iconButton(c.Key("poster-locate"), iconLocate, 18, white, "定位到正在播放").Absolute().Right(18).Bottom(25).Size(44, 44).
			Tooltip("定位到正在播放 · 滚轮移动，Ctrl+滚轮缩放")
		a.pane(locate, 999, true)
		if locate.Clicked() {
			if f.open {
				a.closeWallFind()
			}
			s.clearPick()
			s.browsing = false
			s.aim(l, playing, playing, w, h, reduced)
			c.Invalidate()
		}
	}
	if k := alpha("navigation", nav); k > 0 {
		ui.Box(c.Key("poster-shade")).Absolute().Top(0).Left(0).Right(0).Height(topBar(c)+npTabsHeight+48).Gradient(ui.RGBA(7, 14, 26, .86*k), ui.RGBA(7, 14, 26, 0), 180).PassThrough()
	}
	return nav

}

// One glass capsule is enough: its identity and progress are the current
// player, never the other poster the listener is examining.
func (a *app) posterDock(c *ui.Context, w float32) {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	a.tickTimes(c)
	ink := a.inkOn(true)
	dockW := min(float32(468), max(1, w-100))
	row := ui.Column(c.Key("poster-dock")).Absolute().Left((w-dockW)/2).Bottom(16).Width(dockW).
		Padding(8, 16).Gap(4)
	a.pane(row, 26, true)
	row.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, tr.Name).FontSize(14).FontWeight(700).TextColor(ink.text).SingleLine()
				ui.Text(c, tr.ArtistNames()).FontSize(11.5).TextColor(ink.muted).SingleLine()
			})
			a.transportRow(c, ink.text, ink.muted, ink.text, 18, true)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, clock(a.pl.Position())).FontSize(11).FontFeatures("tnum").TextColor(ink.muted)
			a.scrubber(c.Key("poster-scrub"), &a.wallState.poster.scrub, ink.line, ink.text, 10, ui.Transparent).Grow(1).MinWidth(0)
			ui.Text(c, clock(a.pl.Duration())).FontSize(11).FontFeatures("tnum").TextColor(ink.muted)
		})
	})
}

func (a *app) posterTile(c *ui.Context, tr *netease.Track, i int, r ui.Rect, step, pad float32, look wallLook, reduced, pressed bool, at, center ui.Point, selected, hero bool) {
	s := &a.wallState.poster
	tile := ui.Box(c.Key(i)).Absolute().Label(tr.Name)
	big := r.H == 2
	lift := float32(0)
	if look.caption {
		lift = 1
		if pressed {
			lift = -0.3
		}
	}
	if !reduced {
		move := ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.EaseInOut}
		r = ui.Rect{X: tile.AnimateTo("x", r.X, move), Y: tile.AnimateTo("y", r.Y, move), W: tile.AnimateTo("w", r.W, move), H: tile.AnimateTo("h", r.H, move)}
		lift = tile.AnimateTo("lift", lift, motionHover)
	} else {
		lift = 0
	}
	gap := max(3, min(7, step*.029))
	r.X = r.X*step + gap/2 - lift*4
	r.Y = r.Y*step + gap/2 - lift*7
	r.W = r.W*step - gap + lift*8
	r.H = r.H*step - gap + lift*8
	s.hits = append(s.hits, posterHit{i, r})
	tile.Left(pad+r.X).Top(pad+r.Y).Size(r.W, r.H).Radius(4)
	if lift > 0 {
		tile.Shadow(0, 10*lift, 24*lift, 0, ui.RGBA(0, 0, 0, .42*lift))
	}
	if look.dim {
		tile.Opacity(wallDim)
	} else if !a.rowPlayable(tr) {
		tile.Opacity(.52)
	}
	ink := ui.RGB(16, 33, 42)
	paper := ui.RGB(249, 250, 248)
	tile.Children(func() {
		card := ui.Box(c.Key("print")).Size(r.W, r.H)
		px := 240
		if big {
			px = 640
		}
		bmp := a.coverBitmap(card, false, tr.Album.PicURL, px, 240)
		in := artIn(card, bmp)
		card.Children(func() {
			if in < 1 {
				tones := [...]ui.Color{ui.RGB(123, 169, 204), ui.RGB(185, 159, 179), ui.RGB(91, 157, 160), ui.RGB(208, 152, 134)}
				ui.Box(c).Absolute().Left(0).Top(0).Size(r.W, r.H).Gradient(tones[i%4], paper, 155).Center().Children(func() {
					ui.Icon(c, iconNote).Size(r.H*.29, r.H*.29).TextColor(white.Alpha(.52))
				})
			}
			fs := max(13, min(36, r.H*.102))
			inset := max(7, min(18, r.H*.055))
			// Crop in source pixels. No per-card clip layer or oversized image.
			ui.Box(c.Key("sleeve")).Absolute().Top(0).Left(0).Size(r.W, r.H).Draw(func(p *ui.Painter, dst ui.Rect) {
				if bmp != nil && in > 0 {
					bw, bh := bmp.Size()
					sw, sh := float32(bw), float32(bh)
					scale := min(sw/dst.W, sh/dst.H)
					x, y := float32(.5), float32(.5)
					if !reduced {
						scale *= .94
						x += .44 * (2*clamp01((at.X+r.X+r.W/2)/(2*center.X)) - 1)
						y += .14 * (2*clamp01((at.Y+r.Y+r.H/2)/(2*center.Y)) - 1)
					}
					src := ui.Rect{W: dst.W * scale, H: dst.H * scale}
					src.X, src.Y = (sw-src.W)*x, (sh-src.H)*y
					p.ImageRegion(bmp, src, dst, ui.ImageOptions{Tint: white.Alpha(in)})
				}
				shade := dst
				shade.H = min(dst.H, fs*4.9)
				shade.Y += dst.H - shade.H
				p.FillGradient(shade, ui.LinearGradient{From: paper, To: paper.Alpha(0), Start: .28, End: 1}, 0)
			})
			right := inset
			if hero && big {
				right += 46 // Leave space for the explicit play control.
			}
			ui.Column(c).Absolute().Bottom(inset).Left(inset).Right(right).Gap(1).TextColor(ink).Children(func() {
				title := ui.Text(c, tr.Name).FontSize(fs).FontWeight(850).LetterSpacing(-.35)
				if r.H > 155 {
					title.MaxLines(2)
				} else {
					title.SingleLine()
				}
				if names := tr.ArtistNames(); names != "" {
					ui.Text(c, names).FontWeight(600).FontSize(max(10, min(16, fs*.65))).TextColor(ink.Alpha(.85)).SingleLine()
				}
				if hero && big && look.playing {
					lines, _ := a.pl.Lyrics()
					pos := a.pl.Position()
					cur := lyrics.Index(lines, pos)
					if cur >= 0 && cur < len(lines) {
						ui.Text(c, lines[cur].Text).FontSize(14).FontWeight(700).TextColor(ink.Alpha(.8)).SingleLine()
					}
					if a.pl.Playing() && cur+1 < len(lines) {
						c.After(max(20*time.Millisecond, lines[cur+1].At-pos+20*time.Millisecond))
					}
				}
			})
			if hero && big && a.rowPlayable(tr) {
				icon, label := iconPlay, "播放所选歌曲"
				if look.playing {
					label = "播放当前歌曲"
					if a.pl.Playing() {
						icon, label = iconPause, "暂停当前歌曲"
					}
				}
				play := iconButton(c.Key("poster-play"), icon, 20, paper, label).Absolute().Bottom(inset).Right(inset).
					Size(42, 42).Background(ink).Tooltip(label)
				if play.Clicked() {
					if look.playing {
						a.pl.TogglePlay()
					} else {
						a.closeWallFind()
						s.clearPick()
						s.browsing = false
						a.pl.Jump(i)
					}
					c.Invalidate()
				}
			}
			if selected && big {
				close := iconButton(c.Key("poster-close"), iconX, 12, ink, "收起所选海报").Absolute().Top(inset).Right(inset).
					Size(28, 28).Background(paper.Alpha(.86)).Tooltip("收起海报")
				if close.Clicked() {
					s.clearPick()
					c.Invalidate()
				}
			}
			tag := fmt.Sprintf("%03d", i+1)
			fg, bg := ink, paper.Alpha(.86)
			if look.playing {
				fg, bg = white, ink
				tag += "   •  当前"
			} else if selected {
				fg, bg = white, ink
				tag += "   •  已选"
			}
			ui.Box(c).Absolute().Top(inset).Left(inset).Radius(3).Padding(3, 7).Background(bg).Children(func() {
				ui.Text(c, tag).FontFeatures("tnum").FontWeight(750).FontSize(max(10, min(13, step*.066))).TextColor(fg)
			})
			if look.playing || selected || look.at || look.caption {
				border := white
				if selected {
					border = a.pal.accent
				}
				if look.at {
					border = ui.RGB(255, 202, 85)
				}
				ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Border(3, border).PassThrough()
			}
		})
	})
}
