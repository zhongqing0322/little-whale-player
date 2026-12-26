package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// A listening spread: a lyric sheet and an album sleeve on the same surface.
// The queue and controls occupy the sleeve's space only when requested.
type npStudioState struct {
	active, hidden bool
	page           int // 0: sleeve; 1: queue; 2: controls
	list           ui.ListState
	at             int
}
type npStudioLayout struct{ stage, panel, dock ui.Rect }

func npStudioFits(w, h float32) bool { return w >= 1000 && h >= 620 && w >= h*1.1 }

func layoutNpStudio(w, h, bar, drawer float32, panel bool) npStudioLayout {
	pad := max(34, min(104, w*.064))
	top := bar + npTabsHeight + max(28, min(h*.056, 66))
	bottom := h - max(98, min(h*.115, 132))
	right := max(pad+380, w-pad-drawer)
	available := right - pad
	gap := max(30, min(92, w*.048))
	cw := float32(0)
	stageW := available
	if panel && available >= 820 {
		cw = min(620, min(available*.425, available-gap-440))
		stageW = available - gap - cw
	}
	dockW := min(670, available)
	return npStudioLayout{
		stage: ui.Rect{X: pad, Y: top, W: stageW, H: max(1, bottom-top)},
		panel: ui.Rect{X: right - cw, Y: top, W: cw, H: max(1, bottom-top)},
		dock:  ui.Rect{X: pad + (available-dockW)/2, Y: h - 78, W: dockW, H: 56},
	}
}

// An inky edge for type, shifting to a lighter wash towards the sleeve.
// The listener's selected backdrop remains beneath it. It does not animate
// independently or allocate an extra blurred fullscreen layer.
func npStudioWash(c *ui.Context, accent ui.Color) {
	ui.Box(c.Key("studio-wash")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{Angle: 105, Stops: []ui.GradientStop{
				{At: 0, Color: ui.RGB(11, 12, 20).Alpha(.71)},
				{At: .43, Color: ui.RGB(13, 21, 34).Alpha(.36)},
				{At: 1, Color: accent.Alpha(.36)},
			}}, 0)
		})
}

func studioFolio(c *ui.Context, key, label string, accent ui.Color) {
	ui.Row(c.Key(key)).Height(19).AlignItems(ui.Center).Gap(11).Children(func() {
		ui.Box(c).Size(25, 1).Background(accent.Alpha(.82))
		ui.Text(c, label).FontSize(10.5).FontWeight(600).LetterSpacing(2.2).TextColor(white.Alpha(.69)).SingleLine()
	})
}

func (a *app) npStudioView(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h, calm float32) {
	st := &a.more.npStudio
	lines, loaded := a.shownLyrics()
	instrumental := loaded && len(lines) == 0
	drawer := float32(0)
	if w >= 1100 {
		drawer = a.npDrawer * (npDrawerWidth(w) + 24)
	}
	l := layoutNpStudio(w, h, topBar(c), drawer, !st.hidden && a.npDrawer < .01 && !a.npCommentsOut())
	show := l.panel.W > 0
	if !show || st.page != 1 {
		st.at = -1
	}
	// A focused sheet has a comfortable measure even on an ultrawide display.
	measure := min(l.stage.W, max(720, w*.59))
	a.more.npPaneW = measure
	titleSize := max(33, min(54, measure*.077))
	stack := ui.Column(c.Key("studio-stage")).Absolute().Left(l.stage.X).Top(l.stage.Y).Size(measure, l.stage.H).Gap(12)
	stack.Children(func() {
		studioFolio(c, "studio-folio", "WHALE   /   LISTENING ROOM", accent)
		ui.Row(c.Key("studio-masthead")).AlignItems(ui.Center).Gap(17).MinWidth(0).Children(func() {
			if !show {
				a.npCover(c, tr, art, 64)
			}
			ui.Column(c.Key("studio-masthead-meta")).Grow(1).MinWidth(0).Gap(5).Children(func() {
				a.npInfo(c, tr, titleSize)
			})
		})
		ui.Box(c.Key("studio-hairline")).Height(1).Background(white.Alpha(.15))
		if instrumental {
			box := ui.Box(c.Key("studio-rest")).Grow(1).MinHeight(0)
			dim, _ := a.quietShown(c, box, tr, nil, true)
			box.Children(func() {
				caption := ui.Column(c.Key("studio-rest-copy")).Absolute().Left(0).Top(max(20, (l.stage.H-182)*.28)).Gap(12)
				quietUnder(caption, dim)
				caption.Children(func() {
					ui.Text(c, "♪").FontSize(32).TextColor(accent.Alpha(.7))
					ui.Text(c, a.lyricUnavailable()).FontSize(24).FontWeight(550).TextColor(white.Alpha(.62))
				})
				a.stageQuiet(c, dim, 44, measure)
			})
		} else {
			tools := lyricToolsNone
			ui.Column(c.Key("studio-lyrics")).Grow(1).MinHeight(0).MinWidth(0).Basis(0).Clip().Padding(0, 0, 36, 0).Children(func() {
				tools = a.lyricsPane(c, tr, h)
			})
			if tools != lyricToolsNone && calm < .5 {
				a.lyricTools(c, tr.ID, ui.Rect{X: 0, Y: l.stage.H - 40, W: measure}, tools)
			}
		}
	})
	if show {
		a.npStudioPanel(c, tr, art, l.panel, accent, calm)
	}
	a.npStudioDock(c, tr, l.dock, accent, calm)
}

func (a *app) npStudioPanel(c *ui.Context, tr *netease.Track, art *artwork, r ui.Rect, accent ui.Color, calm float32) {
	st := &a.more.npStudio
	ink := a.inkOn(true)
	panel := ui.Column(c.Key("studio-panel")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Gap(10).TextColor(ink.text).Label("播放面板")
	panel.Children(func() {
		npFade(ui.Row(c.Key("studio-panel-nav")), npCalmFade(calm)).AlignItems(ui.Center).Gap(12).Children(func() {
			before := st.page
			parts := ui.SegmentedBase(c.Key("studio-panel-mode"), &st.page, 3)
			parts.Track.Height(34).Label("播放面板内容").Children(func() {
				for i, label := range []string{"唱片", "队列", "控制"} {
					seg := parts.Segment(i).Width(56).Height(34).Center().Radius(8).Label(label)
					fg := ink.muted
					weight := 500
					bg := ui.Transparent
					if st.page == i {
						fg = ink.text
						weight = 700
					} else if seg.Hovered() {
						bg = white.Alpha(.07)
						fg = ink.text
					}
					seg.Background(seg.AnimateColor("bg", bg, motionHover)).Children(func() {
						ui.Text(c, label).FontSize(13.5).FontWeight(weight).TextColor(fg)
						if st.page == i {
							ui.Box(c).Absolute().Bottom(0).Left(22).Size(12, 2).Radius(1).Background(accent)
						}
					})
				}
			})
			if before != st.page {
				st.at = -1
				c.Invalidate()
			}
			ui.Spacer(c)
			if iconButton(c.Key("studio-panel-hide"), iconForward, 15, ink.muted, "收起播放面板").Clicked() {
				st.hidden = true
				st.at = -1
			}
		})
		if st.page == 0 {
			// No permanent control card. Let the artwork occupy the facing page.
			// Leave equal breathing room around the sleeve at both small & 4K sizes.
			cover := min(r.W, min(590, r.H-136))
			cover = max(110, cover)
			ui.Column(c.Key("studio-sleeve")).Grow(1).MinHeight(0).Center().Children(func() {
				ui.Column(c.Key("studio-print")).Width(cover).Gap(9).Children(func() {
					a.npCover(c, tr, art, cover)
					ui.Row(c.Key("studio-print-caption")).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, "COVER").FontSize(10).LetterSpacing(1.9).FontWeight(600).TextColor(ink.muted)
						ui.Box(c).Height(1).Grow(1).Background(white.Alpha(.16))
						order, ix := a.pl.PlayOrder()
						if ix >= 0 && ix < len(order) {
							ui.Text(c, fmt.Sprintf("%02d  /  %02d", ix+1, len(order))).FontSize(11).FontFeatures("tnum").TextColor(ink.muted)
						}
					})
				})
			})
			return
		}
		body := ui.Column(c.Key("studio-panel-body")).Grow(1).MinHeight(0).Padding(18).Gap(14).Radius(17).
			Background(ui.RGB(12, 17, 24).Alpha(.44)).Border(1, white.Alpha(.11))
		body.Children(func() {
			ui.Row(c.Key("studio-queue-track")).Height(60).Gap(12).AlignItems(ui.Center).Children(func() {
				a.npCover(c, tr, art, 54)
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, tr.Name).FontSize(16).FontWeight(650).SingleLine()
					a.artistLinks(c, tr, ink.muted, ink.text).FontSize(12.5).SingleLine()
				})
			})
			ui.Box(c).Height(1).Background(ink.line)
			if st.page == 1 {
				a.queueRows(c, &st.list, &st.at, queueLook{text: ink.text, head: ink.muted, artist: ink.muted, time: ink.faint, on: accent.Alpha(.14), hover: ink.hover, pill: ink.hover, dark: true}, 52, 36)
				return
			}
			studioFolio(c, "studio-control-label", "PLAYBACK", accent)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "音量").FontSize(14).FontWeight(600)
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf("%d%%", int(a.volume*100+.5))).FontSize(13).FontFeatures("tnum").TextColor(ink.muted)
			})
			a.npVolume(c, 18, ink.text, white.Alpha(.18), ink.muted)
			ui.Box(c).Height(1).Background(ink.line)
			ui.Row(c.Key("studio-actions")).AlignItems(ui.Center).Gap(7).Children(func() {
				a.npActions(c, tr, 18)
				a.songMenu(c.Key("studio-more"), tr, 18, ink.muted)
			})
			ui.Spacer(c)
			ui.Row(c.Key("studio-panel-bottom")).AlignItems(ui.Center).Gap(9).Children(func() {
				if pillButton(c.Key("studio-stage-link"), iconLyrics, "律动舞台", ink.hover, ink.text).Clicked() {
					a.choosePane(paneStage)
				}
				if pillButton(c.Key("studio-wall-link"), iconQueue, "海报墙", ink.hover, ink.text).Clicked() {
					a.choosePane(paneWall)
				}
			})
		})
	})
}

// The transport belongs to the window, not any artwork. It keeps the
// original scrubber (choruses, seek, smoke), modes, play, next/previous,
// volume and queue. Calming only fades secondary controls; progress stays.
func (a *app) npStudioDock(c *ui.Context, tr *netease.Track, r ui.Rect, accent ui.Color, calm float32) {
	a.tickTimes(c)
	pl, ink, st := a.pl, a.inkOn(true), &a.more.npStudio
	dock := ui.Row(c.Key("studio-dock")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).
		Padding(6, 15).Gap(10).AlignItems(ui.Center).TextColor(ink.text).Label("播放控制")
	dock.Radius(28).Background(ui.RGB(17, 22, 31).Alpha(.76)).Border(1, white.Alpha(.14))
	dock.Shadow(0, 7, 20, -7, ui.RGBA(0, 0, 0, .25))
	dock.Children(func() {
		npFade(ui.Box(c.Key("studio-transport")), npCalmFade(calm)).Children(func() {
			a.playFlies = a.flown
			a.transport(c, ink.text, ink.muted, accent, 17)
			a.playFlies = nil
			a.npSpot.play = a.playSpot
		})
		ui.Column(c.Key("studio-timeline")).Grow(1).Basis(0).MinWidth(80).Gap(4).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, clock(pl.Position())).FontSize(11).FontFeatures("tnum").TextColor(ink.muted)
				scrub := a.scrubber(c.Key("studio-scrub"), &a.npScrub, a.npSpot.track, a.npSpot.fill, 12, a.npSpot.smoke).Grow(1).Basis(0).MinWidth(0)
				a.npSpot.scrub = scrub.LayoutBounds()
				a.flown(scrub)
				label := clock(pl.Duration())
				if pl.Loading() {
					label = "缓冲"
				}
				ui.Text(c, label).FontSize(11).FontFeatures("tnum").TextColor(ink.muted)
			})
		})
		npFade(ui.Row(c.Key("studio-dock-tools")), npCalmFade(calm)).Gap(2).AlignItems(ui.Center).Children(func() {
			a.qualityBadge(c)
			a.volumeButton(c, ink.muted, 16)
			if iconButton(c.Key("studio-dock-queue"), iconQueue, 16, ink.muted, "打开播放队列").Clicked() {
				st.at, st.page, st.hidden = -1, 1, false
				a.npComments = false
			}
			label, icon := "收起播放面板", iconForward
			if st.hidden {
				label, icon = "展开播放面板", iconBack
			}
			if iconButton(c.Key("studio-dock-panel"), icon, 16, ink.muted, label).Clicked() {
				st.hidden = !st.hidden
				if !st.hidden {
					a.npComments = false
				}
			}
		})
	})
}

// Negative space above the active verse should not scale without bound on a
// large monitor. The upper margin still leaves enough room to see a previous
// line and to clear the native scroll-edge fade.
func npStudioLyricAnchor(height float32) float32 {
	return min(height*.32, max(64, min(90, height*.16)))
}
