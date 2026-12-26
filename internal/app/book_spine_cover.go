package app

import (
	"github.com/egoist/mygo/ui"
	"time"
)

// followCover already resolves the current player's cover once per frame,
// retaining the last one while the next is loading. Do not peek at the
// selected playlist, card, route, or mode (and do not load a second copy).
func (a *app) syncBookCover() *pageGlass {
	g := &a.browseShell.coverGlass
	art := a.npArt
	if art == nil || art.failed || art.backdrop == nil {
		art = nil
	}
	g.to(art)
	if a.motion == motionOff || time.Since(g.at) >= backdropFade {
		g.before = nil
	}
	return g
}

// Results intentionally use Whale's original list presentation, even
// when the navigation beneath them belongs to the poster-wall mode.
// Only the submitted-result route adopts the full-window paper. Merely
// opening the search form inside an actual wall keeps its physical binding.
func (a *app) browseSearchUsesSharedField() bool {
	return a.route.isSongSearch()
}

// Statistics is a list/detail leaf in either browsing mode, not a
// sheet of posters. The real shared playing-cover field runs beneath
// its content and both navigation columns, just as for search results.
func (a *app) browseDetailUsesSharedField() bool {
	return a.browseSearchUsesSharedField() || a.route.page == pageWhaleStats
}

// Paint the one full-window traditional background, independent of the
// content leaf. Both navigation columns and the page normally reveal this
// field; they must not stretch the cover into different rectangles.
func (a *app) paintSharedClassicBackdrop(bg ui.Element) {
	bg.Background(a.pal.bg)
	g := a.syncBookCover()
	if a.pageImageOn() {
		a.imagePageBackdrop(bg)
	} else if (a.settings.mainGlass() || a.settings.sidebarGlass()) && (g.shown != nil || g.before != nil) {
		a.paintPageGlass(bg, g, true)
	}
}

func (a *app) drawSharedClassicBackdrop(c *ui.Context) {
	a.paintSharedClassicBackdrop(ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Right(0).PassThrough())
}

// Only the poster mode needs its own full-opacity sheet. It keeps the
// original book treatment, including the local tint over theme sidebar.
func (a *app) paintSpineCover(c *ui.Context) {
	g := a.syncBookCover()
	if !a.settings.sidebarGlass() || (g.shown == nil && g.before == nil) {
		return
	}
	surface := ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Right(0).PassThrough()
	a.paintPageGlass(surface, g, true)
}

// In the moving band, use a clipped piece of that same classic coordinate
// field under the emerging poster ink. The solid matte prevents a retained
// outgoing wall frame showing through the book during the presentation morph.
// Once classic is settled, omit it entirely: one backplate does all the work.
func (a *app) paintBrowseBinding(c *ui.Context, geo browseNavLayout, fullW, fullH, posterK float32, morphing bool, paper browsePaper) {
	classicSideOpaque := !a.settings.sidebarGlass() && a.settings.mainGlass() && !a.pageImageOn()
	if posterK < 1 && (morphing || posterK > 0 || classicSideOpaque) {
		matte := ui.Box(c.Key("classic-matte")).Absolute().Top(-geo.top).Left(-geo.x).Size(fullW, fullH).PassThrough()
		if classicSideOpaque {
			matte.Background(a.pal.bg)
		} else {
			a.paintSharedClassicBackdrop(matte)
		}
	}
	if posterK > 0 {
		ui.Box(c.Key("poster-paper")).Absolute().Top(0).Bottom(0).Left(0).Right(0).
			Background(paper.sheet).Opacity(posterK).PassThrough().Children(func() {
			a.paintSpineCover(c.Key("playing-cover"))
		})
	}
}
