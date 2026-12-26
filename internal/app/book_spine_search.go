package app

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

// Search is UI state in the seam, not a navigation route. The same
// underlying world and selection stay mounted until a query is committed.
type bookSearchCamera struct {
	at             ui.Point
	route          route
	col            int
	preferred      float32
	preferredKnown bool
}

func bookSearchWidth(w, normal float32) float32 {
	// Wide enough for history chips, a real input and a submit button,
	// while preserving a usable strip of artwork even on smaller windows.
	return max(normal, min(w-50, min(420, max(292, w*.25))))
}

func (a *app) prepareBookSearchSeam(p *libraryWallPageState, w, preferred, seamWidth float32) float32 {
	st := &a.browseShell
	if !st.searchOpening || seamWidth <= 0 {
		return preferred
	}
	h := float32(0)
	g := browseNavGeometry(w, h)
	goalWidth := bookSearchWidth(w, g.rail+g.panel)
	if p.initialized && p.layout.step > 0 {
		at := addPoint(p.shown, p.pan)
		fold := p.layout.withSeam(p.seamCol, seamWidth, w, preferred+seamWidth/2).seam(at)
		if fold.width < seamWidth-.6 {
			// Only shift the camera when the opening cannot fit at an
			// edge. Restore exactly this camera when the search closes.
			if st.searchCamera == nil {
				st.searchCamera = &bookSearchCamera{at: at, route: a.route, col: p.seamCol, preferred: p.bookSeamLeft, preferredKnown: p.bookSeamKnown}
			}
			margin := min(float32(14), max(0, (w-seamWidth)/2))
			preferred = max(margin, min(w-seamWidth-margin, g.x))
			p.bookSeamLeft, p.bookSeamKnown = preferred, true
			p.reopenSeam = true
		}
	}
	if abs32(seamWidth-goalWidth) < .6 {
		st.searchOpening = false
	}
	return preferred
}

func (a *app) closeBookSearch() {
	st := &a.browseShell
	if saved := st.searchCamera; saved != nil {
		if p := a.libraryWall.pages[saved.route]; p != nil {
			p.seamCol = saved.col
			p.off = p.shown
			p.pan = subPoint(saved.at, p.shown)
			p.reopenSeam = false
			p.bookSeamLeft, p.bookSeamKnown = saved.preferred, saved.preferredKnown
		}
	}
	st.searchOpen, st.searchFocus, st.searchOpening = false, false, false
	st.searchCamera = nil
	st.searchQuery = ""
	st.searchBox = ui.Handle{}
	a.redraw()
}

func (a *app) submitBookSearch(query string) {
	query = strings.TrimSpace(query)
	if query == "" || !a.browseShell.searchOpen {
		return
	}
	// The existing search path records history, chooses the previous
	// provider, warms the other providers, and draws their original tabs.
	a.closeBookSearch()
	a.query = query
	a.search(query)
}

func (a *app) forgetBookSearchHistory(query string) {
	history := make([]string, 0, len(a.settings.SearchHistory))
	for _, item := range a.settings.SearchHistory {
		if item != query {
			history = append(history, item)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
	a.redraw()
}

func (a *app) drawBookSearchPane(c *ui.Context, width, safeTop, safeFoot float32) {
	st, k := &a.browseShell, a.browsePaper()
	if width < 110 {
		return
	}
	pad := min(float32(24), max(12, width*.065))
	ui.Scroll(c.Key("search-scroll")).Absolute().Top(safeTop).Bottom(max(0, safeFoot-18)).Left(0).Right(0).
		Padding(max(8, bookChromeContentTop(safeTop, 22)-safeTop), pad, 18, pad).Gap(12).Children(func() {
		ui.Row(c.Key("header")).Height(28).AlignItems(ui.Center).Gap(6).Children(func() {
			crumb := ui.ButtonBase(c.Key("library-crumb")).Height(26).PaddingX(3).Radius(5).Center().Label("返回书库")
			if crumb.Hovered() {
				crumb.Background(k.wash)
			}
			crumb.Children(func() { ui.Text(c, "书库").FontSize(12).TextColor(k.caption).SingleLine() })
			if crumb.Clicked() {
				a.closeBookSearch()
			}
			ui.Icon(c, iconForward).Size(11, 11).TextColor(k.caption)
			ui.Text(c, "搜索").FontSize(12).FontWeight(600).TextColor(k.graphite).Grow(1).MinWidth(0).SingleLine()
			b := ui.ButtonBase(c.Key("close")).Height(29).PaddingX(4).Radius(6).Center().Label("关闭搜索").Tooltip("关闭搜索 (Esc)")
			if b.Hovered() {
				b.Background(k.wash)
			}
			b.Children(func() { ui.Text(c, "关闭搜索").TextColor(k.graphite).FontSize(12).SingleLine() })
			if b.Clicked() {
				a.closeBookSearch()
			}
		})
		field := ui.Row(c.Key("query-frame")).Height(46).Shrink(0).Radius(10).PaddingX(11).Gap(8).AlignItems(ui.Center).Background(k.wash).Border(1, k.rule)
		if c.Focused(st.searchBox) {
			field.Border(1, k.accent)
		}
		field.Children(func() {
			ui.Icon(c, iconSearch).Size(17, 17).TextColor(k.graphite)
			in := ui.TextInputBase(c.Key("query"), &st.searchQuery).Bind(&st.searchBox).Grow(1).MinWidth(0).
				Placeholder("搜索在线平台").FontSize(14).TextColor(k.ink).Label("搜索在线平台")
			if st.searchFocus && width >= 160 {
				st.searchFocus = false
				st.searchBox.Focus(c)
			}
			if in.Submitted() {
				a.submitBookSearch(st.searchQuery)
			}
			if iconButton(c.Key("clear-query"), iconX, 14, k.graphite, "清除搜索关键词").Size(25, 25).Tooltip("清除输入").KeepFocus().Disabled(st.searchQuery == "").Clicked() {
				st.searchQuery = ""
				st.searchFocus = true
				a.redraw()
			}
		})
		ui.Text(c, "联网搜索歌曲、歌手或视频，结果将在搜索页打开，不会收窄当前封面墙。").FontSize(12).TextColor(k.caption).LineHeight(1.45)
		ui.Row(c.Key("submit-row")).AlignItems(ui.Center).Children(func() {
			ready := strings.TrimSpace(st.searchQuery) != ""
			b := ui.ButtonBase(c.Key("submit")).Height(40).PaddingX(16).Gap(8).Radius(10).AlignItems(ui.Center).Label("提交歌曲搜索").Disabled(!ready).Background(k.ink.Alpha(.10))
			if ready && b.Hovered() {
				b.Background(k.accent.Alpha(.15))
			}
			b.Children(func() {
				ui.Icon(c, iconSearch).Size(16, 16).TextColor(k.ink)
				ui.Text(c, "搜索").FontSize(14).FontWeight(580).TextColor(k.ink).SingleLine()
			})
			if ready && b.Clicked() {
				a.submitBookSearch(st.searchQuery)
			}
		})
		if len(a.settings.SearchHistory) == 0 {
			return
		}
		ui.Row(c.Key("history-head")).Height(24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "搜索历史").Grow(1).FontSize(12).TextColor(k.caption)
			b := ui.ButtonBase(c.Key("clear-history")).Height(25).PaddingX(5).Radius(5).Center().Label("清空搜索历史")
			if b.Hovered() {
				b.Background(k.wash)
			}
			b.Children(func() { ui.Text(c, "清空").FontSize(12).TextColor(k.caption) })
			if b.Clicked() {
				a.clearSearchHistory()
				a.redraw()
			}
		})
		ui.Row(c.Key("history-chips")).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
			for i, item := range append([]string(nil), a.settings.SearchHistory...) {
				ui.Row(c.Key(i)).MaxWidth(max(60, width-2*pad)).Height(30).PaddingX(6).Gap(4).AlignItems(ui.Center).
					Background(k.wash).Border(1, k.rule).Radius(15).Children(func() {
					pick := ui.ButtonBase(c.Key("pick")).MaxWidth(max(30, width-2*pad-42)).Height(27).PaddingX(4).
						AlignItems(ui.Center).Radius(10).Label("搜索历史：" + item).Tooltip(item)
					if pick.Hovered() {
						pick.Background(k.accent.Alpha(.10))
					}
					pick.Children(func() {
						ui.Text(c, item).MaxWidth(max(28, width-2*pad-52)).MinWidth(0).FontSize(13).TextColor(k.ink).SingleLine()
					})
					if pick.Clicked() {
						a.submitBookSearch(item)
					}
					remove := iconButton(c.Key("remove"), iconX, 11, k.caption, "删除搜索历史："+item).Size(18, 23).Tooltip("删除此条历史")
					if remove.Clicked() {
						a.forgetBookSearchHistory(item)
					}
				})
			}
		})
	})
}
