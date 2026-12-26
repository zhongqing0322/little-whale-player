package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// Restore the original Hot Comments setting in the shared visualizer
// without bringing back another player layout. The real lyric scene
// fades to the existing comment-card component and is never interactive
// underneath it. An empty or unsupported comment feed leaves lyrics on.
func (a *app) drawFoliaPlaybackSceneWithHot(c *ui.Context, tr *netease.Track, art *artwork, w, h, calm float32) {
	host := ui.Box(c.Key("folio-scene-hot-host")).Absolute().Top(0).Bottom(0).Left(0).Right(0).PassThrough()
	hot := a.settings.HotComments && commentable(tr)
	if a.quiet.track != tr.ID {
		a.quiet.cm = nil
	}
	target := float32(0)
	if hot {
		lines, loaded := a.shownLyrics()
		cm, next := a.quietComment(tr, lines, loaded, a.pl.Position())
		if cm != nil {
			a.quiet.cm = cm
			target = 1
		}
		if a.pl.Playing() && next > 0 {
			c.After(next + 20*time.Millisecond)
		}
	}
	dim := target
	if a.foliaLyricsMotion() {
		dim = host.AnimateTo("quiet", target, ui.Animation{Duration: 400 * time.Millisecond, Ease: ui.EaseOut})
	} else {
		dim = host.Jump("quiet", target)
	}
	host.Children(func() {
		scene := ui.Box(c.Key("folio-lyric-content")).Absolute().Top(0).Bottom(0).Left(0).Right(0).PassThrough().Opacity(1 - dim)
		if dim > .05 {
			scene.Inert()
		}
		scene.Children(func() { a.drawFoliaPlaybackScene(c, tr, art, w, h, calm) })
		if dim <= .005 || a.quiet.cm == nil {
			return
		}
		look := a.foliaAppearance()
		ui.Column(c.Key("folio-hot-comments")).Absolute().Top(max(30, h*.09)).Bottom(max(100, h*.15)).Left(0).Right(0).Center().PassThrough().Children(func() {
			a.hotCard(c, dim, min(34, max(18, w*.028)), func(card ui.Element) { card.Width(min(760, max(1, w*.75))) }, look.Ink)
		})
	})
}
