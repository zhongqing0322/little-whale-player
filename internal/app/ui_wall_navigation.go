package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
)

// The mode chooses the shell, not which routes are allowed. Pages with no
// tile equivalent (stats, downloads, FM, editors...) live inside the same
// book; headers, dialogs, batch actions and provider controls remain real.
func (a *app) wallUsesDetail() bool {
	return !a.settings.BrowseWall || a.wallSearchRouteActive() || a.batch.on || a.pageCommentsOut() || !a.libraryWallSupports(a.route)
}

func (a *app) returnFromWallDetail() {
	switch {
	case a.batch.on:
		a.cancelBatch()
	case a.pageCommentsOut():
		a.more.social.out = false
	case len(a.history) > 0:
		a.back()
	default:
		a.open(browseLanding(browseSourceFor(a.route)))
	}
	a.redraw()
}

// Static list/detail routes dock the book at the very left. Their leaf
// fills the entire remainder, never the smaller or larger arbitrary side
// of a previous panned poster seam.
func sharedLeafBounds(w, seamX, seamW float32) (left, right float32) {
	if seamW < 1 {
		return 0, 0
	}
	return max(0, min(w, seamX+seamW)), 0
}

func (a *app) drawWallDetail(c *ui.Context, w, seamWidth float32) (float32, float32) {
	left := float32(0)
	_, h := c.Size()
	a.drawSharedClassicContent(c, w, h, left, seamWidth)
	return left, seamWidth
}

func (a *app) drawSharedClassicContent(c *ui.Context, w, h, seamX, seamWidth float32) {
	left, right := sharedLeafBounds(w, seamX, seamWidth)
	room := max(1, w-left-right)
	classic := !a.settings.BrowseWall
	paneTop := float32(0)
	if !classic {
		paneTop = a.wallChromeSafeTop(c)
	}
	pane := ui.Box(c.Key("detail-leaf")).Absolute().Left(left).Right(right).Top(paneTop).Bottom(0).Clip()
	// Search and listening statistics read the same whole-window
	// field as the rail, irrespective of browsing mode. Other poster
	// detail routes retain their own paper.
	// Respect the listener's individual content-glass setting.
	if (!classic && !a.browseDetailUsesSharedField()) || (!a.settings.mainGlass() && a.settings.sidebarGlass() && !a.pageImageOn()) {
		pane.Background(a.pal.bg)
	}
	a.browseVisual.leafRect = pane.LayoutBounds()
	a.pageDrawerStep(pane)
	pane.Children(func() {
		a.wallDetailRoom = room
		defer func() { a.wallDetailRoom = 0 }()
		a.content(c.Key("body"), 1)
		a.pageDrawer(c.Key("drawer"), 1)
		a.batchBar(c.Key("batch-bar"), 1)
		if classic {
			// Keep Whale's original search field in its native page
			// focus scope. The presentation's opaque reveal now separates
			// the scenes, so no detached/duplicate toolbar is necessary.
			a.pageTop(c.Key("classic-normal-toolbar"),1)
			if a.wallSearchFocus && !a.browseVisual.modeActive {
				a.wallSearchFocus=false
				a.searchBox.Focus(c)
			}
			return
		}
		k := a.browsePaper()
		b := ui.ButtonBase(c.Key("return")).Absolute().Top(4).Left(12).Height(30).PaddingX(9).Gap(5).AlignItems(ui.Center).Radius(8).Label("返回选歌").Tooltip("返回上一层")
		if b.Hovered() {
			b.Background(k.wash)
		}
		b.Children(func() {
			ui.Icon(c, iconBack).Size(15, 15).TextColor(k.graphite)
			ui.Text(c, "返回选歌").FontSize(12).FontWeight(600).TextColor(k.graphite).SingleLine()
		})
		if b.Clicked() {
			a.returnFromWallDetail()
		}
		if classic || a.wallSearchRouteActive() {
			// Same traditional search field, no duplicate selectors.
			// On normal lists, omit it only if there is not even enough
			// space for a usable field; the first-level search stays.
			if room >= 240 {
				fieldWidth := max(60, min(440, room-122))
				if !a.wallSearchRouteActive() && room >= 510 {
					fieldWidth = min(fieldWidth, 292)
				}
				ui.Row(c.Key("search-main-field")).Absolute().Top(2).Left(110).Right(12).Height(34).AlignItems(ui.Center).Gap(10).Children(func() {
					a.searchField(c.Key("field"), fieldWidth)
					if spare := room - 122 - fieldWidth - 10; spare >= 106 && !a.wallSearchRouteActive() {
						a.playlistTop(c, min(320, spare))
					}
				})
				if a.wallSearchFocus {
					a.wallSearchFocus = false
					a.searchBox.Focus(c)
				}
			}
		} else if room >= 250 {
			ui.Row(c.Key("detail-page-title")).Absolute().Top(2).Left(110).Right(12).Height(34).AlignItems(ui.Center).Children(func() { a.playlistTop(c, min(320, room-122)) })
		}
	})
}

// Shared first-level collection routes keep their identity across a mode
// switch. The classic presentation is a real collection index, not a
// forced redirect to a different page of all tracks.
func (a *app) classicIndexRoute() bool {
	return a.route.text == wallCollections && (a.route.page == pageHome ||
		(a.settings.BrowseWall && a.route.page == pageWhaleLibrary))
}

func (a *app) classicCollectionIndex(c *ui.Context) {
	p := a.libraryWallPage()
	d := a.libraryWallData(p)
	p.sync(d)
	if notice,ok:=a.libraryLandingFromData(d,p);ok {
		a.classicLibraryLanding(c,notice)
		return
	}
	a.scrollPage(c, func() {
		a.heading(c, d.title, d.sub)
		if p.filterOpen {
			ui.Row(c.Key("collection-filter")).Height(34).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("filter"), &p.query).Bind(&p.filterBox).Placeholder("筛选当前页").Label("在列表内搜索").Grow(1).MinWidth(0)
				if p.filterFocus {
					p.filterFocus = false
					p.filterBox.Focus(c)
				}
				if iconButton(c.Key("clear"), iconX, 14, a.pal.muted, "关闭筛选").Clicked() {
					p.filterOpen = false
					p.query = ""
				}
			})
		}
		fill, edge := a.cardColors()
		ui.Column(c.Key("collections")).Radius(13).Background(fill).Border(1, edge).Clip().Children(func() {
			for vi := 0; vi < p.visibleCount(d); vi++ {
				i := p.sourceIndex(vi)
				if i < 0 || i >= len(d.cards) {
					continue
				}
				card := d.cards[i]
				b := ui.ButtonBase(c.Key(i)).Height(57).PaddingX(12).Gap(12).AlignItems(ui.Center).Label(card.title)
				if b.Hovered() {
					b.Background(a.pal.hover)
				}
				b.Children(func() {
					a.cover(c, card.cover, 96, 40, 5)
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, card.title).FontSize(14).FontWeight(600).SingleLine()
						sub := card.sub
						if card.count > 0 {
							sub += fmt.Sprintf(" · %d 首", card.count)
						}
						ui.Text(c, sub).FontSize(11.5).TextColor(a.pal.muted).SingleLine()
					})
					ui.Icon(c, iconForward).Size(14, 14).TextColor(a.pal.muted)
				})
				if b.Clicked() {
					if card.open != nil {
						card.open()
					} else {
						a.open(card.target)
					}
				}
			}
		})
		if d.loading {
			ui.Text(c, "正在读取歌单…").TextColor(a.pal.muted)
		}
		if d.err != "" {
			ui.Text(c, d.err).TextColor(a.pal.muted)
			if d.retry != nil && ui.Button(c.Key("retry"), "重试").Clicked() {
				d.retry()
			}
		} else if p.visibleCount(d) == 0 && !d.loading {
			message := d.empty
			if p.query != "" {
				message = "没有匹配的歌单"
			}
			a.empty(c, message)
		}
		if d.action != nil && ui.Button(c.Key("action"), d.actionLabel).Clicked() {
			d.action()
		}
	})
}

func (a *app) sharedPageFilter(c *ui.Context) {
	if !a.wallUsesDetail() || a.classicIndexRoute() {
		a.libraryWallSearch(c)
		return
	}
	if c.Resolve(a.filterBox).Valid() {
		a.filterBox.Focus(c)
		return
	}
	a.say("page-filter", "当前页面没有可筛选的歌曲列表")
}

// The landing entry is separate from all provider libraries, and real
// search result routes share this entry's active navigation state.
func (a *app) wallSearchRouteActive() bool {
    return a.settings.BrowseWall&&(a.route.page==pageWallSearch||a.route.isSongSearch())
}

func (a *app) openWallSongSearch() {
    if a.settingsView.open||a.menu.open{return}
    a.nowPlaying=false
    if !a.settings.BrowseWall {
        // The original classic toolbar owns search. Never manufacture a
        // separate search workspace just to focus its original input.
        a.wallSearchFocus=true
        a.redraw()
        return
    }
    st:=&a.browseShell
    if !st.searchOpen {
        st.searchOpen,st.searchOpening=true,true
        st.searchQuery=""
        st.searchCamera=nil
        a.dismissSuggestions()
    }
    st.searchFocus=true
    a.redraw()
}

// Before a keyword is submitted, offer the shared search input rather
// than asking the listener to pick a source. Once submitted, searchPage,
// qqSearchPage and biliPage handle the results and switching provider.
func (a *app) wallSearchLanding(c *ui.Context) {
	top, bottom := a.insets(c)
	k := a.browsePaper()
	ui.Column(c.Key("search-landing")).Fill().Padding(top+24, 24, bottom, 24).Gap(18).Children(func() {
		ui.Text(c, "搜索歌曲").FontSize(30).FontWeight(730).TextColor(k.ink)
		ui.Text(c, "输入一次歌名、歌手或视频名称，查看三个音乐平台的结果。").FontSize(14).TextColor(k.caption).LineHeight(1.4)
		ui.Row(c.Key("search-providers")).Wrap().Gap(18).Children(func() {
			for _, src := range []browseSource{browseNetease, browseQQ, browseBilibili} {
				s := browseSources[src]
				ui.Row(c.Key(int(src))).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, s.icon).Size(18, 18).TextColor(k.graphite)
					ui.Text(c, s.name).FontSize(13).FontWeight(570).TextColor(k.graphite)
				})
			}
		})
	})
}
