package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// A truly unconfigured local source has no imported songs or watched
// folders once both stores finished reading. Listening history may include
// online tracks and is not evidence of imported local music. The direct
// history/favorite/download/playlist routes and their actual data still exist.
func (a *app) localPosterLibraryUnconfigured() bool {
	if !a.settings.BrowseWall || a.route.page != pageWhaleLibrary || a.route.text != wallCollections {
		return false
	}
	if !a.wh.loaded || !a.lib.loaded || a.wh.loading || a.wh.dataBusy || a.wh.err != "" || a.lib.err != "" {
		return false
	}
	if scanning, _, _ := a.scanningLibrary(); scanning {
		return false
	}
	return len(a.settings.LocalFolders) == 0 && len(a.whaleLibraryTracks()) == 0
}

func (a *app) localPosterHasUserCollections() bool {
	l := a.wh.Lib()
	return l != nil && len(l.Catalog.Playlists) > 0
}

func (d libraryWallData) isLocalEmptyWall(p *libraryWallPageState) bool {
	return d.localLandingEmpty && d.len() == 0 && !d.loading && d.err == "" && p.asked == "" && p.query == ""
}

// Empty seats are geometry only. The same Bravais-inspired sheet addresses
// as a populated poster wall are culled against the actual viewport. Never
// manufacture item indices/collections, artwork, hover, selection or counts.
func emptyLocalWallRects(l libraryWallLayout, at ui.Point, w, h float32, draw func(ui.Rect)) {
	if l.step <= 0 || w <= 0 || h <= 0 {
		return
	}
	fold := l.seam(at)
	bw, bh := float64(l.step*posterSheetW), float64(l.step*posterSheetH)
	x0 := int(math.Floor(float64(-at.X-fold.shift) / bw))
	x1 := int(math.Floor(float64(w-at.X+fold.shift) / bw))
	y0 := int(math.Floor(float64(-at.Y) / bh))
	y1 := int(math.Floor(float64(h-at.Y) / bh))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for k := range posterSheetSlots {
				r := fold.project(l.homeRaw(homeWorldSlot{x, y, k}))
				r.X += at.X
				r.Y += at.Y
				if r.X+r.W <= 0 || r.Y+r.H <= 0 || r.X >= w || r.Y >= h {
					continue
				}
				draw(r)
			}
		}
	}
}

func (a *app) drawLocalEmptyWall(canvas ui.Element, l libraryWallLayout, at ui.Point, w, h float32) {
	// The existing camera plane owns input. This is a single cheap paint
	// surface before its children, not piles of fake interactive tiles.
	ink := a.pal
	lineAlpha := float32(.068)
	if ink.dark {
		lineAlpha = .095
	}
	bg := ink.bg.Mix(ink.text, .018)
	rule := ink.text.Alpha(lineAlpha)
	gap := max(float32(3.5), min(float32(8), l.step*.062))
	canvas.Draw(func(p *ui.Painter, bounds ui.Rect) {
		p.Fill(bounds, bg, 0)
		emptyLocalWallRects(l, at, w, h, func(r ui.Rect) {
			r.X += bounds.X + gap/2
			r.Y += bounds.Y + gap/2
			r.W -= gap
			r.H -= gap
			if r.W <= 0 || r.H <= 0 {
				return
			}
			p.Stroke(r, rule, 0, .8)
		})
	})
}

// Source reference: Folia BravaisWallHint & bravaisFrame.wallHintSpan,
// fixed commit a5e21ea2. It is inert text on the larger physical leaflet
// (right on tie), never a white modal/card or a new layer covering the seam.
// The real import command remains in the book's navigation.
func (a *app) posterLocalEmptyHint(c *ui.Context, w, h float32, fold libraryWallSeam) {
	leaf := libraryNoticeLeaf(w, fold, 0)
	if leaf.W <= 1 {
		return
	}
	top := max(float32(72), a.wallChromeSafeTop(c))
	bottom := max(float32(112), a.wallDockViewportSafeFoot(w))
	avail := h - top - bottom
	if avail < 24 {
		top = max(0, min(top, h*.2))
		bottom = max(0, min(bottom, h*.27))
		avail = h - top - bottom
	}
	if avail <= 1 {
		return
	}
	pad := min(max(float32(20), w*.04), min(float32(64), leaf.W*.12))
	room := max(1, leaf.W-2*pad)
	titleSize := max(float32(24), min(float32(48), w*.032))
	titleSize = min(titleSize, max(float32(16), room/8.6), max(float32(16), avail*.22))
	bodySize := max(float32(13), min(float32(16), w*.011))
	bodySize = min(bodySize, max(float32(10), avail*.09))
	ink := a.pal
	ui.Box(c.Key("local-empty-wall-hint")).Absolute().Left(leaf.X).Top(top).Width(leaf.W).Height(avail).Center().PassThrough().Children(func() {
		ui.Column(c.Key("hint-text")).Width(min(room, titleSize*28)).MinWidth(0).AlignItems(ui.Center).Gap(titleSize * .36).Label("本地音乐空墙说明").PassThrough().Children(func() {
			ui.Text(c.Key("title"), "还没有导入本地音乐").FontSize(titleSize).FontWeight(700).
				TextColor(ink.text.Alpha(.25)).MaxWidth(room).MaxLines(3).TextAlign(ui.Center).PassThrough()
			ui.Text(c.Key("body"), "在书脊导航中选择「导入文件夹」，文件夹里的音乐将铺满这面墙。").
				FontSize(bodySize).TextColor(ink.text.Alpha(.48)).MaxWidth(min(room, bodySize*33)).MaxLines(4).TextAlign(ui.Center).PassThrough()
		})
	})
}
