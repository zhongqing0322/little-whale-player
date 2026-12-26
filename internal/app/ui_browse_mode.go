package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The cover browser is a second presentation of the library. The route,
// player and provider loaders are shared with the classic browser, never
// copied into a different playback session.
const wallCollections = "wall-collections"

type browseSource uint8

const (
	browseLocal browseSource = iota
	browseBilibili
	browseQQ
	browseNetease
)

var browseSources = [...]struct {
	name, short string
	icon        *ui.SVG
}{
	{"本地曲库", "本地", iconLibrary},
	{"哔哩哔哩", "哔哩", bookBili},
	{"QQ 音乐", "QQ音乐", bookQQ},
	{"网易云音乐", "网易云", bookNet},
}

type browseShellState struct {
	turn                                   bookSpineMotion
	onlineBooks                            [4]onlineBookNavState
	coverGlass                             pageGlass // shared by both presentations; only the playing track feeds it
	searchOpen, searchFocus, searchOpening bool
	searchQuery                            string
	searchBox                              ui.Handle
	searchCamera                           *bookSearchCamera
	folded, hidden                         bool
	dockOpen                               bool
	dockCompact, dockLayoutKnown           bool
	transport                              browseTransportState
	dockHover                              browseDockHoverState
	scroll                                 ui.ScrollState
	source                                 browseSource
	knownSource                            bool
	scrub                                  scrubState
	// Geometry belongs to the one visible spine, not to a presentation.
	seamX, seamW, seamWindowW, seamNominal float32
	seamKnown, modeKnown, modeWall         bool
	modeShiftAt                            time.Time
	modeShiftFrom, modeShiftTo             float32
}

func browseSourceFor(r route) browseSource {
	switch r.page {
	case pageBilibili, pageBiliFolder:
		return browseBilibili
	case pageQQ, pageQQPlaylist:
		return browseQQ
	case pageWhaleLibrary, pageWhaleFavorites, pageWhaleRecent, pageWhalePlaylist, pageWhaleStats, pageLocal, pageDownloads, pageRecent:
		return browseLocal
	case pageDaily:
		if r.text == dailyQQSource || r.text == qqRadarSource {
			return browseQQ
		}
	}
	return browseNetease
}

func browseLanding(s browseSource) route {
	switch s {
	case browseBilibili:
		return route{page: pageBilibili}
	case browseQQ:
		return route{page: pageQQ}
	case browseNetease:
		return route{page: pageHome, text: wallCollections}
	default:
		return route{page: pageWhaleLibrary, text: wallCollections}
	}
}

func (a *app) coverBrowseActive() bool {
	// The user's explicit mode owns its shell. Unsupported tile routes
	// retain the spine and render their native feature page in a detail leaf.
	return a.settings.BrowseWall
}

func (a *app) chooseBrowseMode(wall bool) {
	if !wall {
		a.playingWallLocate = nil
	}
	first := a.settings.ModeOnboardPending
	old := a.settings.BrowseWall
	if !wall && a.browseShell.searchOpen {
		draft := a.browseShell.searchQuery
		a.closeBookSearch()
		if draft != "" {
			a.query = draft
			a.wallSearchFocus = true
		}
	}
	a.settings.BrowseWall, a.settings.ModeOnboardPending = wall, false
	// Old empty landing routes had no search results and do not belong to
	// the traditional workspace. Actual three-provider result routes stay.
	if !wall && a.route.page == pageWallSearch {
		if len(a.history) > 0 {
			a.back()
		} else {
			a.show(browseLanding(browseLocal))
		}
	}
	// A first visit to the wall starts in the collection gallery, rather than
	// a flat wall of every local track. Subsequent switches keep the route.
	if first && wall && a.route.page == pageWhaleLibrary {
		a.route.text = wallCollections
	}
	if old != wall {
		a.switchClassicOnlineRoot(wall)
	}
	a.splashed = a.splashed || first
	if err := a.settings.save(); err != nil {
		a.say("browse-mode", "界面已切换，但无法保存设置")
	} else if first || old != wall {
		if wall {
			a.say("browse-mode", "已切换到封面墙模式")
		} else {
			a.say("browse-mode", "已切换到经典模式")
		}
	}
	a.redraw()
}

func (a *app) settingsBrowseMode(k *settingsKit) {
	k.group("选歌界面", func() {
		k.row("选歌界面", "经典列表与沉浸封面墙共用同一套曲库、队列和播放状态；可随时切换。", func() {
			i := 0
			if a.settings.BrowseWall {
				i = 1
			}
			if k.pick("browse-mode", "选歌界面", &i, "经典模式", "封面墙模式") {
				a.chooseBrowseMode(i == 1)
			}
		})
	})
}

func (a *app) classicBrowseSwitch(c *ui.Context) {
	p := a.pal
	label := "切换到封面墙模式"
	if a.settings.BrowseWall {
		label = "返回封面墙"
	}
	b := ui.ButtonBase(c.Key("cover-browser-switch")).Height(35).Radius(9).
		AlignItems(ui.Center).PaddingX(9).Gap(8).Label(label).FocusRing(false)
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Icon(c, iconLibrary).Size(15, 15).TextColor(p.accent)
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(p.muted).Grow(1).SingleLine()
		ui.Icon(c, iconForward).Size(12, 12).TextColor(p.faint)
	})
	if b.Clicked() {
		if a.settings.BrowseWall {
			// A classic-only detail or edit was being shown: leave the edit
			// safely, and open the current provider's wall landing.
			if a.batch.on {
				a.cancelBatch()
			}
			a.open(browseLanding(browseSourceFor(a.route)))
		} else {
			a.chooseBrowseMode(true)
			if !a.libraryWallSupports(a.route) {
				a.open(browseLanding(browseSourceFor(a.route)))
			}
		}
	}
}

// The book spine occupies an actual band in wall coordinates. Folding leaves
// its route rail in place; hiding closes the band and leaves only an edge tab.
type browseNavLayout struct {
	x, rail, panel, top, bottom float32
}

func browseNavGeometry(w, h float32) browseNavLayout {
	// Set a gutter in type-measure units, not a fixed sidebar width. At
	// desktop sizes the wall remains visible on *both* sides of the index.
	x := min(float32(234), max(26, w*.143))
	rail := min(float32(87), max(64, w*.058))
	panel := min(float32(245), max(177, w*.162))
	if w < 760 {
		x = max(7, w*.038)
		rail = 49
		panel = min(166, max(127, w*.23))
	}
	return browseNavLayout{x: x, rail: rail, panel: panel}
}

func (a *app) syncBookSource(src browseSource) {
	st := &a.browseShell
	if st.knownSource && src == st.source {
		return
	}
	st.source, st.knownSource = src, true
	st.scroll = ui.ScrollState{}
	a.navScroll = ui.ScrollState{}
	a.mineSidebar.drag = 0
}

func (a *app) coverBrowse(c *ui.Context, foreground float32) {
	p := a.pal
	w, h := c.Size()
	g := browseNavGeometry(w, h)
	st := &a.browseShell
	src := browseSourceFor(a.route)
	if !a.settings.BrowseWall || a.motion == motionOff || !st.turn.known {
		a.syncBookSource(src)
	}
	root := ui.Box(c.Key("cover-browser")).Grow(1).Clip().Background(p.bg)
	if foreground <= 0 {
		return
	}
	searchOpen := a.settings.BrowseWall && st.searchOpen
	width := float32(0)
	if searchOpen {
		width = max(0, bookSearchWidth(w, g.rail+g.panel)-g.rail)
	} else if !st.folded && !a.wallSearchRouteActive() {
		width = g.panel
	}
	switch a.motion {
	case motionFull:
		width = root.AnimateTo("browse-nav-width", width, ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut})
	case motionLite:
		width = root.AnimateTo("browse-nav-width", width, ui.Animation{Duration: 130 * time.Millisecond})
	}
	root.Children(func() {
		// Render the split wall and obtain the screen edge of its actual
		// world-space seam. The index is the missing band in the mosaic,
		// not a floating panel that occludes its artwork and hit targets.
		seamWidth := g.rail + width
		if st.hidden && !searchOpen {
			seamWidth = 0
		}
		// One reversible clock is sampled at the frame head. The book
		// and the visible wall plate now travel on the same sheet.
		v := &a.browseVisual
		wall := v.modeWall
		graphic := wall && !a.wallUsesDetail()
		shifting := v.modeActive || v.modeFinished
		shiftX := float32(0)
		if shifting && !st.hidden {
			shiftX = max(0, min(w-seamWidth, v.seamNow))
		}
		seamX, actualW := shiftX, min(w-shiftX, max(0, seamWidth))
		if !wall || v.modeActive || a.browseDetailUsesSharedField() {
			a.drawSharedClassicBackdrop(c.Key("shared-book-background"))
		}
		if !wall && !v.modeActive {
			a.drawClassicFrostBase(c.Key("classic-frost"))
		}
		a.browseContentTransition(c.Key("content-transition"), w, seamX, actualW, func() {
			if graphic {
				p := a.libraryWallPage()
				preferred := g.x
				if shifting {
					p.modeSeamHold = true
					p.bookSeamLeft, p.bookSeamKnown = shiftX, true
					preferred = shiftX
					if p.initialized && seamWidth > 0 {
						p.reopenSeam = true
						p.focusPending = false
					}
				} else if p.bookSeamKnown {
					preferred = p.bookSeamLeft
				} else if r := &a.browseRouteVisual; r.inFlight && !p.initialized && st.seamKnown && seamWidth > 0 {
					preferred = max(0, min(w-seamWidth, r.seamFrom))
				}
				if searchOpen && !shifting {
					preferred = a.prepareBookSearchSeam(p, w, preferred, seamWidth)
				}
				_, seamX, actualW = a.drawLibraryWall(c.Key("gallery"), w, h, preferred, seamWidth)
				if !v.modeActive {
					p.modeSeamHold = false
					if shifting {
						p.bookSeamKnown = false
					}
				}
			} else {
				if r := &a.browseRouteVisual; wall && !shifting && r.inFlight && seamWidth > 0 {
					seamX = max(0, min(w-seamWidth, lerp(r.seamFrom, 0, r.alpha)))
					actualW = min(w-seamX, seamWidth)
				}
				// Lay the classical sheet out at its final dock, not with
				// changing responsive breakpoints on every animation frame.
				// The wall's opaque reveal window hides the part not yet open.
				if !wall {
					a.drawSharedClassicContent(c.Key("gallery"), w, h, 0, seamWidth)
				} else {
					a.drawSharedClassicContent(c.Key("gallery"), w, h, seamX, actualW)
				}
			}
		})
		// A loading graphic route has not yet painted a new wall. Keep
		// the old physical reserved band with its old retained wall and
		// do not slide a book over the still-visible posters. Once ready,
		// the actual target wall's split geometry owns the seam again.
		if _, turning, waiting := a.browseRouteTurn(); wall && !shifting && turning && waiting && st.seamKnown && !searchOpen && !st.hidden {
			seamX = max(0, min(w, a.browseRouteVisual.seamFrom))
			actualW = max(0, min(w-seamX, st.seamW))
			seamWidth = st.seamNominal
			width = max(0, seamWidth-g.rail)
		}
		st.seamX, st.seamW, st.seamWindowW, st.seamNominal = seamX, actualW, w, seamWidth
		st.seamKnown, st.modeKnown, st.modeWall = true, true, wall
		g.x = seamX
		a.browseNavigation(c.Key("browse-navigation"), g, width, actualW, browseSourceFor(a.route))
		a.drawSharedBrowseTransport(c.Key("shared-playback"), w, h, seamX, actualW, seamWidth)
	})
}

// Quiet typography does most of the work here. The canvas and the index
// shouldn't look like two unrelated windows placed on the same desktop.
type browsePaper struct {
	sheet, edge, ink, graphite, caption, rule, accent, wash ui.Color
}

func (a *app) browsePaper() browsePaper {
	if a.pal.dark {
		return browsePaper{a.pal.sidebar, ui.RGBA(224, 233, 240, 0.051), ui.Hex("#edf0f4"), ui.Hex("#bbc3ce"), ui.Hex("#a0adbc"), ui.RGBA(193, 204, 218, 0.157), a.pal.accent.Mix(ui.Hex("#b8cafe"), .38), ui.RGBA(218, 228, 244, 0.078)}
	}
	return browsePaper{a.pal.sidebar, ui.RGBA(190, 197, 208, 0.173), ui.Hex("#192433"), ui.Hex("#506071"), ui.Hex("#637181"), ui.RGBA(78, 94, 116, 0.204), a.pal.accent.Mix(ui.Hex("#324568"), .34), ui.RGBA(54, 76, 105, 0.075)}
}

func (a *app) browseTop(c *ui.Context) {
	// No floating toolbar over the posters. History lives in the colophon;
	// native window buttons and a drag region keep their normal positions.
	ui.Box(c.Key("drag")).Absolute().Top(0).Left(0).Right(0).Height(topBar(c)).DragWindow()
}

func browseMicro(c *ui.Context, label string, color ui.Color) ui.Element {
	return ui.Text(c, label).FontSize(9).FontWeight(650).LetterSpacing(1.35).SingleLine().TextColor(color)
}

func browseSection(c *ui.Context, label string, k browsePaper) {
	ui.Row(c).Height(18).AlignItems(ui.Center).Gap(9).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(650).LetterSpacing(.65).TextColor(k.caption).SingleLine()
		ui.Box(c).Height(1).Grow(1).Background(k.rule)
	})
}

// One uninterrupted vertical binding, not a stack of box-shaped icon cards.
// Latin ligatures are kept together; CJK characters remain upright.
func (a *app) browseNavigation(c *ui.Context, g browseNavLayout, width, actualW float32, src browseSource) {
	k := a.browsePaper()
	st := &a.browseShell
	w, h := c.Size()
	modeK, morphing := a.browseModeMotion()
	posterK := modeK
	a.syncBookCover()
	// Submitted results and statistics are list/detail pages, not song
	// posters. Keep physical navigation/turn semantics; their paper
	// reads the single classic color field shared by both columns.
	if a.browseDetailUsesSharedField() {
		posterK = 0
	}
	// No full-height color wash in the settled classic or result view:
	// all areas read the exact same backplate, with hairlines only.
	railWash := ui.RGBA(k.edge.R, k.edge.G, k.edge.B, float32(k.edge.A)/255*posterK)
	divider := a.pal.hairline.Mix(k.rule, posterK)
	safeTop := a.wallChromeSafeTop(c)
	paneH := max(1, h-safeTop)
	// The footer is always above the largest capsule in poster mode,
	// even when the book is far from the center or the dock is closed.
	// Its vertical rhythm depends on the window, not the moving seam X.
	footExtra := max(0, a.wallDockSafeFoot(w, 12)-12)
	compact := paneH < 625
	searchActive := a.wallSearchRouteActive()
	searchOpen := a.settings.BrowseWall && st.searchOpen
	hidden := st.hidden && !searchOpen
	nominal := g.rail + width
	faceWidth := g.rail
	if searchOpen {
		faceWidth = bookSearchWidth(w, g.rail+g.panel)
	} else if !st.folded && !searchActive {
		faceWidth += g.panel
	}
	// The established classic and classical/poster mode slide retain
	// their own original continuous width layout; don't turn them.
	flipGeometry := a.settings.BrowseWall && !morphing && a.motion != motionOff
	if !flipGeometry {
		faceWidth = nominal
		if searchOpen {
			faceWidth = actualW
		}
	}
	// Keep the display identity and the physical opening separate. A
	// turning face retains its own measured layout until the edge-on swap.
	turn := a.bookSpineFrame(c, a.bookFaceIdentity(src, searchOpen, searchActive), faceWidth, w, h, !hidden && actualW >= max(1, g.rail*.65))
	if turn.phase == 3 {
		// Still waiting for real target metadata: the flat old navigation
		// is a live directory, not a disabled ghost. Don't reset its scroll
		// or change its visible source before the shared turn starts.
		src = turn.rendered.source
		searchOpen, searchActive = turn.rendered.search, turn.rendered.results
	} else if turn.phase != 1 && !searchOpen && !searchActive {
		a.syncBookSource(src)
	}
	// The moving seam narrows near a window edge. The full brochure is
	// laid out at its intended width and clipped by the actual opening;
	// its buttons never reflow onto adjacent artwork during a camera move.
	// A small tab is the sole affordance once the seam has closed.
	track := ui.Box(c.Key("seam-track")).Absolute().Top(g.top).Left(g.x).Bottom(g.bottom).
		Width(max(0, actualW)).Clip()
	if hidden || actualW < max(2, nominal*.85) {
		// Old edge position tells which side to place the reopen handle.
		// Keep the handle itself on-screen; membership of the two tile
		// worlds still belongs solely to the wall's anchor.
		x := float32(6)
		glyph := iconForward
		if !hidden && g.x >= w/2 {
			x = w - 40
			glyph = iconBack
		}
		tab := ui.ButtonBase(c.Key("reopen")).Absolute().Left(x).Top(max(52, h*.44)).Size(34, 54).
			Radius(10).Background(k.sheet).Border(1, k.rule).Center().Label("重新打开导航").Tooltip("重新打开书脊导航")
		if tab.Hovered() {
			tab.Background(k.sheet.Mix(k.ink, .09))
		}
		tab.Children(func() { ui.Icon(c, glyph).Size(16, 16).TextColor(k.ink) })
		if tab.Clicked() {
			if !searchOpen {
				st.hidden = false
			} else {
				st.searchOpening = true
			}
			if a.settings.BrowseWall && !a.wallUsesDetail() {
				a.libraryWallReopenSeam()
			}
			a.redraw()
		}
	}
	if hidden || actualW < 1 {
		return
	}
	track.Children(func() {
		a.paintBrowseBinding(c.Key("binding-field"), g, w, h, posterK, morphing, k)
		a.drawBookSpineFace(c.Key("turning-book"), turn, actualW, func(c *ui.Context, faceW float32) {
			faceFolded := st.folded
			if turn.phase == 3 {
				faceFolded = turn.rendered.folded
			}
			if searchOpen {
				a.drawBookSearchPane(c.Key("book-search-pane"), faceW, safeTop, a.wallDockSafeFoot(w, 0))
				return
			}
			panel := ui.Row(c.Key("spine")).Absolute().Top(0).Bottom(0).Left(0).
				Width(faceW).AlignItems(ui.Stretch).
				Opacity(max(0, min(1, (actualW/faceW-.38)/.62)))
			if actualW < faceW*.85 {
				panel.Inert()
			}
			panel.Children(func() {
				padTop := float32(21)
				if compact {
					padTop = 8
				}
				// Keep the sheet full-height; merge its original internal
				// padding with the stationary caption safety line.
				contentTop := bookChromeContentTop(safeTop, padTop)
				col := ui.Column(c.Key("providers")).Width(g.rail).Shrink(0).Background(railWash).Padding(safeTop, 0, footExtra, 0).Clip()
				col.Children(func() {
					// Both presentations have the same one live primary
					// directory. Only its sources scroll in short windows;
					// statistics and the four lower tools never scroll off.
					inner := ui.Column(c.Key("rail-content"))
					inner.Grow(1).MinHeight(0).Padding(max(0, contentTop-safeTop), 2, 12, 2).AlignItems(ui.Center).Children(func() {
						foldGlyph, foldLabel := bookFold, "收起导航"
						if faceFolded || searchActive {
							foldGlyph, foldLabel = bookUnfold, "展开导航"
						}
						foldTip := foldLabel
						if searchActive {
							foldTip = "搜索为独立页面，无需二级导航"
						}
						fold := iconButton(c.Key("fold"), foldGlyph, bookRailControlIconSize, k.graphite, foldLabel).Size(32, 30).Tooltip(foldTip).Margin(4, 0, 4, 0).Disabled(searchActive)
						if !searchActive && fold.Clicked() {
							st.folded = !faceFolded
						}
						ui.Box(c).Height(1).Width(19).Background(k.rule).Margin(4, 0, 8, 0)
						gap := bookRailGap(paneH, a.settings.BrowseIconsOnly)
						navRoute := a.route
						if turn.phase == 3 {
							navRoute = turn.rendered.layer
						}
						statsActive := navRoute.page == pageWhaleStats
						buildDirectory := func() {
							searchK, moving := a.browseModeMotion()
							if searchK > .001 {
								rowH := float32(55)
								if compact || a.settings.BrowseIconsOnly {
									rowH = 38
								}
								// The poster-only entry grows on the same mode clock as
								// the rest of the book. Classic reserves no empty row.
								holder := ui.Column(c.Key("primary-search-holder")).Width(g.rail).Height((rowH + gap) * searchK).Shrink(0).AlignItems(ui.Center).Clip().Opacity(searchK)
								if moving || searchK < .99 {
									holder.Inert()
								}
								holder.Children(func() { a.bookSearchButton(c.Key("primary-search"), g, compact, searchActive) })
							}
							ui.Column(c.Key("primary-entries")).Shrink(0).AlignItems(ui.Center).Gap(gap).Children(func() {
								for i := range browseSources {
									source := browseSource(i)
									a.bookSourceButton(c.Key(i), source, !searchActive && !statsActive && source == src, g, compact)
								}
							})
						}
						ui.Scroll(c.Key("rail-directory")).TrackScroll(&st.scroll).Width(g.rail - 4).Grow(1).MinHeight(0).AlignItems(ui.Center).Children(buildDirectory)
						// One global statistics destination in both modes.
						// Keep the same live element directly above the shared
						// footer rule during a presentation switch.
						statsH := bookPrimaryHeight(compact, a.settings.BrowseIconsOnly)
						holder := ui.Column(c.Key("primary-stats-holder")).Width(g.rail - 4).
							Height(statsH).Shrink(0).AlignItems(ui.Center).Clip()
						holder.Children(func() {
							a.bookStatsButton(c.Key("primary-stats"), g, compact, statsActive)
						})
						ui.Box(c).Height(1).Width(19).Background(k.rule).Margin(6, 0, 6, 0)
						a.bookTools(c.Key("tools"), compact, paneH)
					})
				})
				if searchActive || faceFolded && (flipGeometry || width <= .5) {
					return
				}
				ui.Box(c).Width(1).Shrink(0).Background(divider)
				pad := min(float32(17), max(8, g.panel*.067))
				// Both presentations use the same final baseline and
				// actual height of the vertical primary tools. The wall
				// safety line follows its maximum expanded capsule; the
				// classic leaf retains its small normal bottom inset.
				detailFoot := a.wallDockSafeFoot(w, 12)
				pageToolH := bookToolHeight(compact, paneH, a.settings.BrowseIconsOnly)
				body := ui.Column(c.Key("details")).Width(g.panel-1).Shrink(0).Padding(contentTop, pad, detailFoot, pad).Gap(8).MinHeight(0)
				body.Children(func() {
					ui.Scroll(c.Key("routes")).TrackScroll(&a.navScroll).Grow(1).MinHeight(0).Gap(4).Children(func() {
						a.browseNavRoutes(c, src)
					})
					_, onlineRoot := onlineBookProviderRoot(a.route)
					pageTools := a.libraryWallAvailable() && !a.batch.on && !a.pageCommentsOut() &&
						(a.settings.BrowseWall || !onlineRoot)
					if paneH >= 495 {
						browseSection(c.Key("tool-heading"), "本页工具", k)
					}
					if pageTools || modeK > .001 {
						filterTip := "筛选当前页"
						if !pageTools {
							filterTip = "当前页面不支持筛选"
						}
						a.browseIndexActionHeight(c.Key("filter-current"), bookFilter, "筛选当前页", "", false, pageTools, filterTip, pageToolH, func() { a.sharedPageFilter(c) })
					}
					on := a.settings.BrowseHomeFinite
					glyph := iconLock
					if on {
						glyph = iconCheck
					}
					enabled := a.libraryWallFiniteToolAvailable()
					tip := "有限墙模式"
					if !a.settings.BrowseWall {
						tip = "切换到封面墙模式后可用"
					} else if !enabled {
						tip = "当前页面没有封面墙"
					} else if p := a.libraryWall.pages[a.route]; p != nil && (p.asked != "" || p.query != "") {
						tip = "筛选期间保持有限墙，清除筛选后恢复此设置"
					}
					a.browseIndexActionHeight(c.Key("finite-wall"), glyph, "有限墙模式", "", on, enabled, tip, pageToolH, a.toggleLibraryWallHomeFinite, on)
					if pageTools || modeK > .001 {
						showWall := pageTools && a.settings.BrowseWall && !a.wallUsesDetail()
						tip := "展开 / 收起列表"
						if !a.settings.BrowseWall {
							tip = "经典模式已经显示列表"
						} else if !showWall {
							tip = "当前页面没有封面墙"
						}
						a.browseIndexActionHeight(c.Key("list-toggle"), iconQueue, "展开 / 收起列表", "", false, showWall, tip, pageToolH, a.libraryWallToggleList)
					}
				})
			})
		})
	})
}

func (a *app) browseAction(c *ui.Context, glyph *ui.SVG, label string, selected bool, run func()) {
	a.browseIndexAction(c, glyph, label, "", selected, run)
}

func (a *app) browseIndexAction(c *ui.Context, glyph *ui.SVG, label, index string, selected bool, run func()) {
	a.browseIndexActionEnabled(c, glyph, label, index, selected, true, label, run)
}

func (a *app) browseIndexActionEnabled(c *ui.Context, glyph *ui.SVG, label, index string, selected, enabled bool, tip string, run func(), checked ...bool) {
	h := float32(29)
	if index != "" {
		h = 33
	}
	a.browseIndexActionHeight(c, glyph, label, index, selected, enabled, tip, h, run, checked...)
}

func (a *app) browseIndexActionHeight(c *ui.Context, glyph *ui.SVG, label, index string, selected, enabled bool, tip string, h float32, run func(), checked ...bool) {
	k := a.browsePaper()
	b := ui.ButtonBase(c).Height(h).Shrink(0).Radius(6).PaddingX(7).Gap(7).AlignItems(ui.Center).Label(label).Tooltip(tip).Disabled(!enabled)
	if len(checked) > 0 {
		b.Role(ui.RoleCheckBox).Checked(checked[0])
	}
	ink, bg := k.graphite, ui.Transparent
	if selected {
		ink, bg = k.accent, k.accent.Alpha(.11)
	} else if b.Hovered() {
		ink, bg = k.ink, k.wash
	}
	b.Background(b.AnimateColor("ink", bg, motionHover))
	b.Children(func() {
		if index != "" {
			number := k.caption
			if selected {
				number = k.accent
			}
			ui.Text(c, index).Width(18).FontSize(11).FontWeight(640).FontFeatures("tnum").TextColor(number).SingleLine()
		} else {
			ui.Icon(c, glyph).Size(14, 14).TextColor(ink)
		}
		weight := 480
		size := float32(14)
		if selected || index != "" {
			weight = 640
			size = 15
		}
		ui.Text(c, label).FontSize(size).FontWeight(weight).TextColor(ink).Grow(1).MinWidth(0).SingleLine()
		if index != "" {
			ui.Icon(c, glyph).Size(14, 14).TextColor(ink.Alpha(.75))
		}
	})
	if enabled && b.Clicked() {
		run()
	}
}

// The primary rail picks the provider; its secondary pane is the original
// Whale navigation for that provider. Reuse the real disclosure headers,
// covers, context menus, selected pills, row sizing and visibility prefs
// rather than rendering a second abbreviated imitation of the playlists.
func (a *app) browseNavRoutes(c *ui.Context, src browseSource) {
	action := func(key string, glyph *ui.SVG, label string, destination route) {
		a.navItem(c.Key(key), glyph, label, destination, a.route == destination)
	}
	// Fixed per-source actions remain accessible no matter how the
	// listener customizes its directory. They are not draggable rows.
	if src == browseQQ {
		action("qq-daily", iconNote, "每日推荐", route{page: pageDaily, text: dailyQQSource})
		if qqName != "" {
			a.loadQQPlaylists()
		}
	}
	netDaily := func() { action("net-daily", iconNote, "每日推荐", route{page: pageDaily}) }
	dailyShown := false
	n := 0
	for _, id := range a.settings.bookSideIDs(src) {
		if !a.settings.sideOn(id) {
			continue
		}
		if src == browseNetease && !dailyShown && n >= 2 {
			netDaily()
			dailyShown = true
		}
		switch id {
		case "whale-local":
			a.navItem(c.Key("local-songs"), iconNote, "全部歌曲", route{page: pageWhaleLibrary}, a.route == (route{page: pageWhaleLibrary}) || a.classicLocalLibraryRoot())
		case "whale-favorites":
			action("local-like", iconHeart, "我喜欢的音乐", route{page: pageWhaleFavorites})
		case "whale-recent":
			action("local-recent", iconHistory, "最近播放", route{page: pageWhaleRecent})
		case "recent":
			action("local-recent-device", iconHistory, "本机播放记录", route{page: pageRecent})
		case "downloads":
			action("local-download", iconDownload, "下载歌曲", route{page: pageDownloads})
		case "local":
			action("local-files", iconFolder, "本地文件夹", route{page: pageLocal})
		case "whale-lists":
			a.whalePlaylistGroup(c.Key("local-playlists"), "本地歌单", &a.whaleListsCollapsed)
		case "bilibili-folders":
			if a.bili.profile.LoggedIn {
				a.biliSidebar(c.Key("bili-folders"), "bilibili · 收藏夹")
			}
		case "qq-mine":
			if qqName != "" {
				a.qqSidebarPlaylists(c.Key("qq-mine"), "QQ 音乐 · 我的歌单", a.qql.made, &a.qqMineCollapsed, func() { a.editQQPlaylist(0, "") })
			}
		case "qq-saved":
			if qqName != "" {
				a.qqSidebarPlaylists(c.Key("qq-saved"), "QQ 音乐 · 收藏歌单", a.qql.saved, &a.qqSavedCollapsed)
			}
		case "home":
			action("net-recommend", iconHome, "为你推荐", route{page: pageHome})
		case "charts":
			action("net-charts", iconCharts, "排行榜", route{page: pageCharts})
		case "fm":
			action("net-fm", iconRadio, "私人 FM", route{page: pageFM})
		case "podcasts":
			action("net-podcasts", iconPodcast, "播客", route{page: pagePodcasts})
		case "cloud":
			if a.profile != nil {
				action("net-cloud", iconCloud, "音乐云盘", route{page: pageCloud})
			}
		case "mine":
			if a.profile != nil {
				a.myPlaylists(c.Key("net-mine"), "网易云 · 我的歌单", a.mine, true, &a.mineCollapsed)
			}
		case "saved":
			if a.profile != nil {
				a.myPlaylists(c.Key("net-saved"), "网易云 · 收藏歌单", a.saved, false, &a.savedCollapsed)
			}
		case "albums":
			if a.profile != nil {
				a.myAlbumsSection(c.Key("net-albums"))
			}
		}
		n++
	}
	switch src {
	case browseLocal:
		a.browseAction(c.Key("import-local"), iconUpload, "导入歌曲", false, a.importWhaleSongs)
		// A genuinely untouched landing offers both real file and folder
		// entry points, outside the configurable directory rows.
		if a.localPosterLibraryUnconfigured() && !a.localPosterHasUserCollections() {
			a.browseAction(c.Key("import-local-folder"), iconFolder, "导入文件夹", false, a.pickLibraryFolder)
			a.browseAction(c.Key("refresh-local-folder"), iconRefresh, "刷新本地曲库", false, a.scanLibraryLater)
		}
	case browseBilibili:
		if !a.bili.profile.LoggedIn {
			a.browseAction(c.Key("bili-login"), iconUser, "登录 B站", false, func() { a.openSettingsAt(settingsAccount) })
		}
	case browseQQ:
		if qqName == "" {
			a.browseAction(c.Key("qq-login"), iconUser, "登录 QQ 音乐", false, func() { a.openSettingsAt(settingsAccount) })
		}
	case browseNetease:
		if !dailyShown {
			netDaily()
		}
		if a.profile == nil {
			a.browseAction(c.Key("net-login"), iconUser, "登录网易云", false, func() { a.openSettingsAt(settingsAccount) })
		}
	}
}

// Small persistent player capsule with real shared controls. Tapping the
// current track opens the existing playback stage; browsing alone never
// changes the queue or the playing track.
func (a *app) browseDock(c *ui.Context, w, seamLeft, seamRight float32) {
	a.browseDockMode(c, w, seamLeft, seamRight, a.settings.BrowseWall)
}

func (a *app) browseDockMode(c *ui.Context, w, seamLeft, seamRight float32, fixed bool) {
	st := &a.browseShell
	tr := a.pl.Current()
	a.tickTimes(c)
	if fixed {
		a.drawWallFoliaDock(c, w)
		return
	}
	// The classic narrow-window fallback keeps its existing composition
	// and larger clear interval beside the binding.
	lo, hi := seamRight+10, w-10
	if seamLeft > w-seamRight {
		lo, hi = 10, seamLeft-10
	}
	bottom := float32(18)

	available := max(1, hi-lo)
	row := ui.Column(c.Key("capsule"))
	reveal := float32(0)
	target := float32(312)
	if st.dockOpen {
		target = 397
		reveal = 1
	}
	if a.motion != motionOff && !c.Preferences().ReduceMotion {
		motion := ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
		if a.motion == motionLite {
			motion.Duration = 100 * time.Millisecond
		}
		reveal = row.AnimateTo("deck-reveal", reveal, motion)
		target = row.AnimateTo("deck-width", target, motion)

	}
	dw := min(target, available)
	if reveal < .01 || tr == nil {
		a.barSpot.title = ui.Rect{}
	}
	if reveal < .01 || dw < 205 || tr == nil {
		a.barSpot.cover = ui.Rect{}
	}
	// Outer positioning is not part of the animated deck: the two sides
	// grow equally around the window center and the bottom edge stays put.
	x := (w - dw) * .5
	x = max(lo, min(x, hi-dw))
	row.Absolute().Left(x).Bottom(bottom).Width(dw)
	a.paintTransportSurface(row, a.pal.dark, a.pal.bg, 21, reveal, true)
	a.barBox = row.LayoutBounds()
	a.browseDockContents(c, row, dw, reveal)
}

// Backing and body are independent: the mode animation uses this exact
// compact body inside the single interpolated transport surface.
func (a *app) browseDockContents(c *ui.Context, row ui.Element, dw, reveal float32) {
	k := a.browsePaper()
	st := &a.browseShell
	tr := a.pl.Current()
	pad := float32(14)
	gap := float32(8)
	if dw < 215 {
		pad, gap = 7, 4
	}
	row.Padding(5, pad).Gap(2)
	row.Children(func() {
		if reveal > .005 {
			deck := ui.Row(c.Key("deck")).Height(36 * reveal).Opacity(reveal).AlignItems(ui.Center).Gap(gap)
			if reveal < .995 {
				deck.Clip()
			}
			deck.Children(func() {
				if tr != nil {
					song := ui.ButtonBase(c.Key("open-player")).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(7).Label("打开正在播放").Tooltip(tr.Name)
					a.noteDockKeyFocus(song)
					song.Children(func() {
						if dw >= 205 {
							art := a.cover(c.Key("art"), tr.Album.PicURL, 96, 29, 4).Shrink(0)
							a.barSpot.cover = art.LayoutBounds()
							a.lifted(art)
						}
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							t := ui.Text(c, tr.Name).FontSize(12).FontWeight(700).TextColor(k.ink).SingleLine()
							a.barSpot.title = t.LayoutBounds()
							if artist := tr.ArtistNames(); artist != "" {
								ui.Text(c, artist).FontSize(10).TextColor(k.graphite).SingleLine()
							}
						})
					})
					if song.Clicked() {
						a.nowPlaying = true
					}
					if dw >= 260 {
						prevBtn := iconButton(c.Key("prev"), iconPrev, 13, k.ink, "上一首").Size(25, 25)
						a.noteDockKeyFocus(prevBtn)
						if prevBtn.Clicked() {
							a.pl.Prev()
						}
						btn := iconButton(c.Key("next"), iconNext, 13, k.ink, "下一首").Size(25, 25)
						a.noteDockKeyFocus(btn)
						if btn.Clicked() {
							a.pl.Next()
						}
					}
					if dw >= 340 {
						a.volumeButton(c, k.graphite, 14)
					}
				} else {
					ui.Text(c, "还没有播放歌曲").FontSize(12).TextColor(k.graphite).Grow(1).MinWidth(0).SingleLine()
				}
				a.queueButton(c, k.graphite, 14)
			})
			ui.Box(c).Height(1).Background(k.rule)
		}
		ui.Row(c.Key("transport")).Height(29).Gap(gap).AlignItems(ui.Center).Children(func() {
			if tr != nil {
				play := playButton(c.Key("play"), a.pl.Playing(), 12, k.ink).Size(24, 24)
				a.barSpot.play = play.LayoutBounds()
				a.noteDockKeyFocus(play)
				if st.transport.passive {
					play.Opacity(0)
				}
				if play.Clicked() {
					a.pl.TogglePlay()
				}
				stamp := func(s string) {
					ui.Text(c, s).FontSize(10).FontFeatures("tnum").TextColor(k.graphite).SingleLine().Shrink(0).Opacity(b2f(!st.transport.passive))
				}
				if dw >= 190 {
					stamp(clock(a.pl.Position()))
				}
				bar := a.scrubber(c.Key("progress"), &st.scrub, k.rule, k.accent, 8, ui.Transparent).Grow(1).MinWidth(0)
				a.barSpot.scrub = bar.LayoutBounds()
				if st.transport.passive {
					bar.Opacity(0)
				}
				a.barSpot.radius, a.barSpot.track, a.barSpot.fill, a.barSpot.smoke = 6, k.rule, k.accent, ui.Transparent
				if dw >= 190 {
					stamp(clock(a.pl.Duration()))
				}
			} else {
				ui.Icon(c, iconAlbum).Size(15, 15).TextColor(k.graphite)
				ui.Text(c, "选择一首歌曲").FontSize(12).TextColor(k.graphite).Grow(1).MinWidth(0).SingleLine()
			}
			glyph, label := iconUp, "展开播放控件"
			if st.dockOpen {
				glyph, label = iconDown, "收起播放控件"
			}
			toggle := iconButton(c.Key("deck-toggle"), glyph, 13, k.graphite, label).Size(25, 25).Tooltip(label)
			a.noteDockKeyFocus(toggle)
			if toggle.Clicked() {
				a.toggleWallDockManual(c, st.dockHover.building)
			}
		})
	})
}
