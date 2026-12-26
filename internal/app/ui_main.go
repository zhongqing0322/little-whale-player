package app

import (
	"context"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// sidebarWidth is the sidebar's width until the listener drags its edge.
const sidebarWidth = 190 // 小鲸鱼播放器侧栏的宽度

func (a *app) view(c *ui.Context) {
	a.mk.frame++
	a.mk.cards = 0
	// Poll quietly while the real window is open. Testers do not start
	// background account requests just by drawing a frame.
	if a.win != nil && a.profile != nil {
		a.pollPersonal(c.Now())
		c.After(30 * time.Second)
	}
	// The desktop asking for opaque surfaces makes the app's own glass solid.
	a.settings.opaque = a.sysOpaque && !a.settings.IgnoreSystemTransparency
	t := *c.Theme()
	a.pal = paletteFor(&t)
	if accent := a.chosenAccent(); accent != "" {
		// The color the listener chose: the buttons take it, and the window
		// and the sidebar a breath of it.
		a.pal = themeAccent(a.pal, accent)
	}
	a.motion = a.motionLevel(c)
	if a.settings.Visualizer.Version == 0 {
		a.settings.Visualizer = defaultFoliaPlaybackSettings()
	}
	a.settings.syncFoliaSubtitle()
	a.followCover()
	if accent, ok := a.coverAccent(); ok && a.settings.AccentCover {
		a.pal.accent = accent
	}
	p := a.pal
	t.Accent, t.AccentText = p.accent, p.onAccent
	if accent, ok := a.coverAccent(); ok && (a.settingsView.open || a.settingsView.drawn) {
		// The settings' switches take the color of what plays, a little
		// quieter, not to outshine the rest of the pane: as the pane goes
		// too, whose switches showed the listener's own color for its
		// exit (#97).
		t.Accent = accent.Mix(ui.RGB(128, 128, 128), 0.22)
	}
	t.Selection = p.accent.Alpha(0.3)
	t.Font = a.fontFamily()
	// The control center's scroll thumb is a restrained fine indicator,
	// not a thick app-wide stripe. Restore the native browsing theme
	// outside the open playback companion.
	if a.nowPlaying && (a.more.npImmersive.panelOpen || a.more.npImmersive.appearanceOpen) {
		t.ScrollbarWidth = 3
		t.Scrollbar = a.foliaAppearance().Ink.Alpha(.22)
	} else if t.ScrollbarWidth == 3 {
		t.ScrollbarWidth = 0
		if t.Dark {
			t.Scrollbar = ui.DarkTheme().Scrollbar
		} else {
			t.Scrollbar = ui.LightTheme().Scrollbar
		}
	}
	c.SetTheme(&t)
	a.zoom(c)
	a.revealFrame(c)
	a.advanceBrowseModeMotion(c)
	a.prepareNpMinimalHeader(c)
	a.prepareWindowChrome(c)

	if a.settings.ModeOnboardPending {
		// The first-run choice is modal; hidden pages don't render or get keys.
		a.splashed = true
		a.modeOnboardingView(c)
		a.drawWindowChrome(c)
		return
	}

	a.prepareClassicOnlineEntry(c)
	a.shortcuts(c)
	a.syncThumbs()
	// The bar says where its button is, if it shows it this frame.
	a.deskBtn = ui.Rect{}

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	root := ui.Box(c).Fill()
	npOpen, npSettled := a.npState(c)
	a.npK = a.npProgress(root, npOpen)
	foreground := float32(1)
	background := float32(1)
	if a.settings.GlobalGlass {
		// Give the two layers of text separate halves of the transition.
		foreground = 1 - easeRange(a.npK, 0, npTextStart)
		background = npPageBackground(a.npK)
	}
	root.Children(func() {
		page := ui.Row(c).Fill().AlignItems(ui.Stretch).Opacity(background)
		if npOpen {
			// The old scene can paint during the handoff, but cannot capture
			// a second input under the shared playback sheet.
			page.Inert()
		}
		page.Children(func() {
			if npOpen && (npSettled || a.npK == 1) {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageScroll, navScroll,
				// trackList), so it shows again as it was.
				return
			}
			a.coverBrowse(c, foreground)
		})
		a.coverFlightView(c)
		a.nowPlayingLayer(c, npOpen, npSettled)
		a.splash(c)
	})
	a.dialogsUp = 0 // counted as they are built, for the keys after (seekKeys)
	// Under the dialogs its songs' menus open.
	a.songRecognitionDialog(c)
	a.loginDialog(c)
	a.qqLoginDialog(c)
	a.biliLoginDialog(c)
	a.biliFavoriteDialog(c)
	a.playlistNameDialog(c)
	a.whalePlaylistDialog(c)
	a.qqPlaylistEditDialog(c)
	a.stylePickerDialog(c)
	a.deletePlaylistDialog(c)
	a.downloadDeleteDialog(c)
	a.localMusicRemoveDialog(c)
	a.downloadConfirmDialog(c)
	a.cloudDeleteDialog(c)
	a.settingsPanel(c)
	a.privateMessagesPanel(c)
	a.globalGlassDialog(c)
	a.automixDownloadDialog(c)
	a.signOutDialog(c)
	a.whaleDataSwitchDialog(c)
	a.introDialog(c)
	a.accentDialog(c)
	a.updateDialog(c)
	a.whaleUpdateDialog(c)
	a.channelDialog(c)
	a.whatsNewDialog(c)
	a.supportCodeDialog(c)
	a.supportWallDialog(c)
	a.shortcutEditorDialog(c)
	a.fontPickerDialog(c)
	a.effectsDialog(c)
	a.lyricDownloadDialog(c)
	a.togetherDialog(c)
	a.menuOverlay(c)
	a.downloadQueueDialog(c)
	a.uploadQueueDialog(c)
	a.paneToasts(c)
	// From an unfocused main window, Tab still starts at the search input.
	if !a.nowPlaying && a.dialogsUp == 0 && !a.menu.open && !root.FocusWithin() && c.Resolve(a.searchBox).Valid() {
		c.OnShortcut(0, ui.KeyTab, func() { a.searchBox.Focus(c) })
	}
	// A retained Handle may stay focused after its input is omitted. Check
	// this build, after the page and foreground panels have bound their inputs.
	editing := false
	for _, field := range []ui.Handle{a.searchBox, a.browseShell.searchBox, a.filterBox, a.dl.box, a.mineView.box, a.settingsView.searchBox, a.dm.searchBox, a.dm.composer, a.comments.draft.box, a.more.social.cs.draft.box, a.wallState.find.box} {
		if c.Focused(field) && c.Resolve(field).Valid() {
			editing = true
		}
	}
	if a.libraryWallEditFocused(c) {
		editing = true
	}
	if !editing && a.keys.setup.recording == "" {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		a.seekKeys(c)
	}
	if a.toast != "" {
		if a.toastAs != "" {
			// What it says replaces what the last of its kind said, in
			// its place, rather than stacking over it.
			c.AddToast(ui.Toast{ID: a.toastAs, Title: a.toast})
		} else {
			c.Toast(a.toast)
		}
		a.toast, a.toastAs = "", ""
	}
	a.drawWindowChrome(c)
	a.settleQueueTakeOut()
	a.syncWindows()
}

// glassPageBackdrop shares the cached, blurred cover across both panes.
// Only the image and a tint are painted; no full-window refraction runs.
func (a *app) glassPageBackdrop(page ui.Element) {
	g := &a.pageGlass
	url := ""
	if tr := a.pl.Current(); tr != nil {
		url = tr.Album.PicURL
	}
	// The cover of the next song shows once it is ready, faded over the
	// one before, which stays till then: a cover on its way has neither
	// colors nor a backdrop, and would show the plain page between them.
	switch {
	case url == "":
		g.to(nil)
	default:
		if cover := a.art.get(netease.Sized(url, 600), true); cover != nil && cover.failed {
			g.to(nil)
		} else if cover != nil && cover.backdrop != nil {
			g.to(cover)
		}
	}
	a.paintPageGlass(page, g, false)
}

// paintPageGlass is the original classic cover treatment, shared between the
// page and the book binding: cached blurred pixels, the vivid-color gradient,
// the light theme's cover veil and the same 700ms crossfade.
func (a *app) paintPageGlass(page ui.Element, g *pageGlass, plainWhenIdle bool) {
	tint := a.pal.bg
	if g.shown != nil {
		tint = g.shown.tint
	} else if a.chosenAccent() != "" {
		tint = a.pal.accent
	}
	light := !a.pal.dark
	if light {
		tint = liftTint(tint)
	}
	if !plainWhenIdle || a.motion != motionOff {
		tint = page.AnimateColor("glass-tint", tint, ui.Animation{Duration: backdropFade})
	}
	at, still := g.at, a.motion == motionOff
	if still || time.Since(at) >= backdropFade {
		g.before = nil
	}
	shown, before := backdrop(g.shown), backdrop(g.before)
	page.Draw(func(p *ui.Painter, r ui.Rect) {
		// How far the cover has come, in each frame painted.
		k := float32(1)
		if !still {
			if k = min(float32(time.Since(at))/float32(backdropFade), 1); k < 1 {
				k = 1 - (1-k)*(1-k)*(1-k) // eased out, as Now Playing's backdrop fades
			}
		}
		strength := float32(1)
		if plainWhenIdle {
			if shown == nil {
				strength = 1 - k
			} else if before == nil {
				strength = k
			}
		}
		p.FillGradient(r, ui.LinearGradient{Angle: 180, From: tint.Alpha(0.28 * strength), To: tint.Alpha(0.04 * strength)}, 0)
		if before != nil {
			p.ImageRegion(before, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(0.32 * (1 - k))})
		}
		if shown != nil {
			p.ImageRegion(shown, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(0.32 * k)})
		}
		if light {
			// A dark cover would darken the light page as a whole: as
			// dark as it is, a white veil lifts it back to a pastel of
			// itself, keeping its colors.
			if v := coverVeil(g.shown)*k + coverVeil(g.before)*(1-k); v > 0.005 {
				p.Fill(r, white.Alpha(v), 0)
			}
		}
		if k < 1 {
			p.AnimationFrame()
		}
	})
}

// coverLiftFrom is how light a cover may be, on the whole, before the light
// page lifts it; coverVeilMost is the most white it lays over the darkest.
const (
	coverLiftFrom = 0.6
	coverVeilMost = 0.5
)

// coverVeil is how much white lifts art, a cover the light page shows.
func coverVeil(art *artwork) float32 {
	if art == nil || art.backdrop == nil {
		return 0
	}
	d := clamp01((coverLiftFrom - art.light) / coverLiftFrom)
	return coverVeilMost * d
}

// liftTint is c, a cover's color laid over the light page, mixed with white
// until it is at least as light as a pastel: a black cover's grey would
// make the whole page dim.
func liftTint(c ui.Color) ui.Color {
	const least = 0.72
	l := luminance(c)
	if l >= least {
		return c
	}
	t := (least - l) / (1 - l)
	mix := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*t + 0.5) }
	return ui.RGBA(mix(c.R), mix(c.G), mix(c.B), float32(c.A)/255)
}

// pageGlass is the cover the cover backgrounds show, and the one it fades
// from, as the song changes.
type pageGlass struct {
	shown, before *artwork
	at            time.Time // when shown came
}

// to shows art from now, fading over what showed.
func (g *pageGlass) to(art *artwork) {
	if art == g.shown {
		return
	}
	g.before, g.shown, g.at = g.shown, art, time.Now()
}

func (a *app) shortcuts(c *ui.Context) {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	// As the global key, for when those are off.
	c.OnShortcut(ui.Cmd|ui.Alt, ui.KeyV, a.likeCurrent)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		if a.dialogsUp > 0 || a.menu.open || a.settingsView.open {
			return
		}
		if a.nowPlaying && a.npPane == paneWall && a.pl.Current() != nil {
			a.openWallFind()
			return
		}
		a.nowPlaying = false
		if a.settings.BrowseWall {
			a.openWallSongSearch()
		} else {
			// Resolve after the original classic toolbar has rebuilt
			// its input, including when Now Playing just closed.
			a.wallSearchFocus = true
			a.redraw()
		}
	})
	if !a.nowPlaying && !a.chrome.wallFull {
		a.setNpFull(false)
	}
	if !a.nowPlaying && !a.menu.open && !a.settingsView.open && !a.more.queue.open && a.dialogsUp == 0 {
		c.OnShortcut(0, ui.KeyF11, func() { a.setWallFullscreen(!a.npFull) })
		if a.chrome.wallFull && !a.browseShell.searchOpen {
			c.OnShortcut(0, ui.KeyEscape, func() { a.setWallFullscreen(false) })
		}
		c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyF, func() { a.sharedPageFilter(c) })
		if a.settings.BrowseWall && a.browseShell.searchOpen {
			c.OnShortcut(0, ui.KeyEscape, a.closeBookSearch)
		} else if a.settings.BrowseWall {
			if !a.wallUsesDetail() {
				if !a.chrome.wallFull {
					c.OnShortcut(0, ui.KeyEscape, func() { a.closeLibraryWallSelection() })
				}
			} else if !a.chrome.wallFull && !a.batch.on && !a.pageCommentsOut() {
				c.OnShortcut(0, ui.KeyEscape, a.returnFromWallDetail)
			}
		}
	}
	if !a.nowPlaying && a.batch.order && !a.menu.open && !a.songDrag.moving() {
		c.OnShortcut(0, ui.KeyEscape, a.cancelBatch)
	}
	if a.nowPlaying {
		c.OnShortcut(0, ui.KeyF11, func() { a.setNpFull(!a.npFull) })
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.wallState.find.open {
				a.closeWallFind()
			} else if a.npPane == paneWall && !a.wallState.grid && a.wallState.poster.pick >= 0 {
				// In the poster wall, dismiss the expanded poster first.
				a.wallState.poster.clearPick()
			} else if a.npImmersiveActive() && a.npCommentsOut() {
				// The current song's original comments drawer is a popup,
				// not a second playback page.
				a.npComments = false
			} else if a.npImmersiveActive() && a.backOrCloseNpImmersivePanel() {
				// First Escape closes the optional panel, not the player.
			} else if a.npFull {
				a.setNpFull(false)
			} else {
				a.nowPlaying = false
			}
		})
		// The earlier shortcuts reach the new real visualizer styles.
		// Podcasts still use their own description/caption shortcuts.
		if a.npImmersiveActive() {
			ids := []string{"still", "classic", "monet", "partita", "tilt", "fume", "cappella", "claddagh", "pendolo"}
			for i, id := range ids {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.setFoliaStyle(id) })
			}
		} else if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying = false
	// A link in the dialog opens the page it covers.
	a.closeSongRecognition()
	if r == a.route || a.sameClassicLocalSongs(r) {
		return
	}
	// Replace the empty search landing when the first real query arrives.
	// Back now restores the page and camera from which search was entered.
	if a.route.page != pageWallSearch || !r.isSongSearch() {
		a.pushHistory(a.route)
	}
	a.forward = nil
	a.keepPage()
	a.keepRow = 0
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	r, implicitOnline := a.normalizeClassicOnlineRoute(r)
	a.noteBrowseRouteDeparture(r)
	if r != a.route && a.browseShell.searchOpen {
		a.closeBookSearch()
	}
	if a.batch.on {
		keep := false
		switch {
		case a.batch.songs:
			keep = r == a.batch.at
		case a.batch.downloads:
			keep = r.page == pageDownloads
		default:
			keep = r.page == pagePlaylist && r.id == a.batch.playlist
		}
		if !keep {
			a.batch = batchSelection{}
		}
	}
	// Another page does not show the comments, nor this one gone back to.
	if r != a.route {
		a.more.social.out = false
	}
	a.pageDir = pageLevel(r) - pageLevel(a.route)
	// The page left keeps its songs no longer: shownTracks shares the list
	// the page cache holds, which may go before the next page lists one.
	a.shownTracks = nil
	if a.route.page == pageBiliFolder && r.page != pageBiliFolder && a.bili.readCancel != nil {
		a.bili.readCancel()
		a.bili.request++
		a.bili.tracksLoading = false
		if a.win != nil && a.bili.loaded && !a.bili.client.CoolingDown() {
			a.loadBiliFolderCovers(a.bili.accountVersion, a.bili.folderRequest)
		}
	}
	a.route = r
	a.noteBiliBookRoute(r)
	a.noteOnlineBookRoute(r, implicitOnline)
	if r.isSongSearch() {
		a.query, a.searched = r.query, r
		source := "netease"
		switch r.page {
		case pageQQ:
			source = "qq"
		case pageBilibili:
			source = "bilibili"
		default:
			a.lastNetSearch = r
		}
		if a.settings.SearchSource != source {
			a.settings.SearchSource = source
			a.settings.save()
		}
	}
	a.seePage(r)
	a.load(r)
	if r.isSongSearch() && a.win != nil {
		// A submitted query warms the other platforms without changing the active tab.
		if r.page != pageSearch {
			if a.lastNetSearch.query != r.query {
				a.lastNetSearch = route{page: pageSearch, query: r.query, kind: netease.SearchSongs}
			}
			a.loadSearch(a.lastNetSearch, false)
		}
		if r.page != pageQQ && a.qql.searchRoute.query != r.query {
			a.fetchQQSearch(route{page: pageQQ, query: r.query, kind: netease.SearchSongs}, false)
		}
		if r.page != pageBilibili && a.bili.searchQuery != r.query {
			a.searchBili(r.query, false)
		}
	}
	// Pages shown long ago go, and once browsing stops a while, the
	// memory the pages left took.
	a.trimPageCaches()
	a.releaseAfter(pageDelay, eventWorth)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageBilibili:
		if r.query != "" {
			if a.bili.searchQuery != r.query {
				a.searchBili(r.query, false)
			}
		} else {
			a.loadBiliFolders()
		}
	case pageBiliFolder:
		a.loadBiliFolder(r.id)
	case pageQQ:
		l := &a.qql
		if r.query == "" {
			l.searchMode = false
			if isQQCollection(r) {
				a.loadQQCollection(r)
			}
		} else {
			l.query = r.query
			l.searchMode = true
			if l.searchRoute != r {
				a.searchQQ(r.query, false)
			}
		}
	case pageQQPlaylist:
		a.showQQPlaylist(r.id)
	case pageHome:
		if r.text == wallCollections {
			a.refreshLibrary(time.Now())
		} else {
			a.freshenHome()
		}
	case pagePlaylist:
		a.refreshLibrary(time.Now())
		a.loadPlaylist(r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.id)
	case pageAlbum:
		a.loadAlbum(r.id)
		a.loadAlbumCounts(r.id)
	case pageUser:
		if a.profile != nil && r.id == a.profile.UserID {
			a.refreshLibrary(time.Now())
		}
		a.loadUser(r.id)
	case pagePodcast:
		a.loadPodcast(r.id)
	case pagePodcasts:
		a.loadPodcastTab()
	case pageDownloads:
		a.loadDownloads(false)
	case pageRecent:
		a.recent.sure = false
	case pageWeek:
		a.syncListening(false)
		if a.week.tab == weekTabAll {
			a.loadAllListening()
		}
	case pageHistoryDaily:
		a.loadHistoryDays()
	case pageCloud:
		a.loadCloud(false)
	case pageLocal:
		a.loadLibrary(false)
	case pageWhaleLibrary, pageWhaleFavorites, pageWhaleRecent:
		a.loadWhale(false)
	case pageWhalePlaylist:
		a.loadWhale(false)
	case pageWhaleStats:
		a.loadWhale(false)
	case pageStyle:
		if !a.style.loaded {
			a.loadStyle()
		}
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		a.nowPlaying = false
		return
	}
	if _, open := a.albumOpen(); open && a.plView.route == a.route {
		a.closeAlbum()
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	// Kept while the page gone back to is still in the history, which the
	// keeps of pages no longer to be gone to are dropped by.
	a.keepPage()
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.flyBack(r)
	a.noteBrowseHistoryTurn(r, true)
	a.show(r)
	a.restorePage(a.route)
	a.pageDir = -1
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.pushHistory(a.route)
	a.keepPage()
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.noteBrowseHistoryTurn(r, false)
	a.show(r)
	a.restorePage(a.route)
	a.pageDir = 1
}

func (a *app) sidebar(c *ui.Context, foreground float32) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow().Opacity(foreground).Children(func() {
		if foreground == 0 {
			a.mineSidebar.drag = 0
			// Keep the sidebar's box and window drag region, but not its
			// fully transparent controls. Scroll and collapsed groups live
			// in app state, as when Now Playing covers the entire page.
			return
		}
		a.sidebarBrand(c.Key("sidebar-brand"))

		// The scroll reaches into the sidebar's margin at the right, as far
		// as its bar is wide, the rows where they were: the bar, wider under
		// the pointer, lay over the rows' ends, the section heads' ＋ and
		// their hover.
		nav := ui.Box(c.Key("nav-box")).Grow(1).MinHeight(0).Margin(0, -14, 0, -6)
		nav.Children(func() {
			nav := ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Fill().Padding(0, 14, 0, 6).Gap(4)
			top := easeRange(a.navScroll.Y, 0, 16)
			bottom := easeRange(a.navScroll.MaxY-a.navScroll.Y, 0, 16)
			if top > 0 || bottom > 0 {
				nav.Effect(scrollEdgeFade{depth: 34, top: top, bottom: bottom})
			}
			nav.Children(func() {
				a.sideList(c)
			})
		})
		// A right press where nothing of the sidebar's own takes it: to
		// edit what it shows.
		a.contextMenu(nav, false, func() [][]menuAction { return a.sideMenu("") }, nil)

		a.classicBrowseSwitch(c)

		// What plays, as a card at the foot of the sidebar, over who listens.
		// Not with the bar of glass, which says as much, and more, beside it.
		if tr := a.pl.Current(); tr != nil && !a.settings.barFloats() {
			a.sidebarNowPlaying(c, tr)
		}
		// 账号统一在设置里管理（网易云与 QQ 音乐并排），主界面左下角
		// 不再单独放一个登录入口。
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route, selectedOverride ...bool) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying
	if len(selectedOverride) > 0 {
		selected = selectedOverride[0] && !a.nowPlaying
	}
	d := a.side()
	b := ui.ButtonBase(c.Key(label)).Height(d.row).Radius(8).FocusRing(false)
	bg := ui.Transparent
	if b.Hovered() && !selected {
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	color := p.text
	if selected {
		color = p.accent
	}
	// The icon takes its color as the pill slides to it, in step, rather
	// than before it gets there.
	color = b.AnimateColor("ink", color, navMotion(a.motion))
	a.navRowContent(c, b, selected, 10, func() {
		ui.Icon(c, icon).Size(d.icon, d.icon).TextColor(color)
		ui.Text(c, label).FontSize(d.navText).FontWeight(500).TextColor(p.text)
	})
	if b.Clicked() {
		a.open(r)
	}
	a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(label) }, nil)
}

func (a *app) sidebarNowPlaying(c *ui.Context, tr *netease.Track) {
	p := a.pal
	card := ui.ButtonBase(c.Key("np-card")).Gap(10).Padding(8).Radius(14).AlignItems(ui.Center).FocusRing(false).Label("正在播放")
	bg := p.hover
	if card.Hovered() {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, motionHover))
	card.Children(func() {
		a.cover(c, tr.Album.PicURL, 96, 40, 8).Shadow(0, 2, 6, 0, p.cardShade)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, tr.Name).FontSize(12.5).FontWeight(600).SingleLine()
			a.artistLinks(c, tr, p.muted, p.text).FontSize(11.5).SingleLine()
		})
	})
	if card.Clicked() {
		a.nowPlaying = true
	}
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 82 // 小鲸鱼播放器底部播放条的高度

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	top = topBar(c)
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	a.headGone = 0
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
		a.headGone = top + pageGap - b.Y
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark(c *ui.Context) {
	b := ui.Box(c.Key("end-mark")).Height(0).Bounds()
	if b.W > 0 {
		_, h := c.Size()
		_, bottom := a.insets(c)
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// topVeilIdle is how much of the edge over the top shows at rest with
// TopVeil, over a page with a cover behind the strip (PR #40, mengzi0771).
const topVeilIdle = 0.5

// topShade returns how much of the scroll edge over el shows: all of it once
// content is under the bar; at rest, with TopVeil, a veil of it over a page
// whose cover's colors are behind the strip, where the window's own buttons
// would read against them otherwise (#35); none over a page of the plain
// color. Without TopVeil it is edgeShown.
func (a *app) topShade(el ui.Element) float32 {
	target := float32(0)
	switch {
	case a.underTop:
		target = 1
	case a.settings.TopVeil && a.hasTopVeilCover():
		target = topVeilIdle
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is a fixed toolbar. Page content is clipped below its bottom edge.
func (a *app) pageTop(c *ui.Context, foreground float32) {
	top, _ := a.insets(c)
	// Explicitly opaque detail leaves have their own background matte.
	// In the usual shared-glass leaf the single full-window layer is
	// already beneath us; do not double-blur the search field.
	if !a.settings.mainGlass() && a.settings.sidebarGlass() && !a.pageImageOn() {
		a.drawClassicFrostBase(c.Key("leaf-frost"))
	}
	drag := ui.Box(c.Key("top-drag")).Absolute().Top(0).Left(0).Right(0).Height(top)
	if !a.chrome.locked && !a.npFull {
		drag.DragWindow()
	}
	// The five actual window buttons are provided by drawWindowChrome,
	// which stays at the viewport edge. Theme/settings are now in the
	// book's primary tool gear, not duplicated here.
	const (
		leftInset    = 20
		historyWidth = 64
		gap          = 10
	)
	right := a.classicCaptionReserve(c) + 8
	width, _ := c.Size()
	contentWidth := width - a.sideWidth(width)
	if a.wallDetailRoom > 0 {
		contentWidth = a.wallDetailRoom
	}
	room := contentWidth - leftInset - right - historyWidth - gap
	ui.Row(c.Key("top-search")).Absolute().Top(0).Left(leftInset).Right(right).Height(a.windowChromeHeight(c)).
		Gap(gap).AlignItems(ui.Center).Opacity(foreground).PassThrough().Children(func() {
		ui.Row(c.Key("navigation")).Width(historyWidth).Shrink(0).AlignItems(ui.Center).PassThrough().Children(func() {
			if len(a.history) == 0 && len(a.forward) == 0 {
				return
			}
			back := iconButton(c.Key("back"), iconBack, 16, a.pal.muted, "返回").Size(28, 28).Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				back.Opacity(0.35)
			}
			if back.Clicked() {
				a.back()
			}
			if len(a.forward) > 0 && iconButton(c.Key("forward"), iconForward, 16, a.pal.muted, "前进").Size(28, 28).Clicked() {
				a.goForward()
			}
		})
		searchWidth := min(float32(292), max(100, room))
		a.searchField(c.Key("field"), searchWidth, min(34, a.windowChromeHeight(c)-4))
		if extra := room - searchWidth - gap; extra >= 106 {
			a.playlistTop(c, min(320, extra-90))
		}
	})
}

func (a *app) content(c *ui.Context, foreground float32) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	if a.scrolled != a.route {
		a.trackList, a.pageScroll, a.scrolled = ui.ListState{}, ui.ScrollState{}, a.route
		a.listScroll, a.listLocate = ui.ScrollState{}, -1
		a.pageScroll.Y, a.restoreY = a.restoreY, 0
	}
	a.headAt = ui.Rect{}
	a.mk.cards = 0
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	// Far away, unless its start is built, as it isn't scrolled out of view.
	a.headGone = 1 << 20
	// Keyed by its route, the page before leaves as this one comes.
	w, _ := c.Size()
	top, _ := a.insets(c)
	viewport := ui.Box(c.Key("page-viewport")).Absolute().Top(top).Left(0).
		Right(a.pageRoomNow(w - a.sideWidth(w))).Bottom(0).Clip()
	viewport.Children(func() {
		// Retain page coordinates and scroll offsets while clipping both paint and
		// input at the toolbar boundary. Existing headers keep their original spacing.
		page := ui.Box(c.Key(a.route)).Absolute().Top(-top).Left(0).Right(0).Bottom(0).Opacity(foreground)
		a.pageMotion(page)
		if foreground == 0 {
			// Global glass has already faded this page out. Keep its keyed
			// shell and transition, but do not build invisible rows and text
			// on every frame of Now Playing's reveal. The app owns scrolling
			// and selection, just as when the settled playback view covers it.
			return
		}
		if url := a.pageArt(); url != "" && !a.settings.mainGlass() {
			a.pageAura(page, url)
		}
		page.Children(func() {
			if src, ok := onlineBookProviderRoot(a.route); ok && !a.settings.BrowseWall {
				a.classicOnlineRoot(c, src)
				return
			}
			if a.classicIndexRoute() {
				a.classicCollectionIndex(c)
				return
			}
			switch a.route.page {
			case pageHome:
				a.homePage(c)
			case pageDaily:
				a.dailyPage(c)
			case pageCharts:
				a.chartsPage(c)
			case pagePlaylist:
				a.playlistPage(c)
			case pageSearch:
				a.searchPage(c)
			case pageWallSearch:
				a.wallSearchLanding(c)
			case pageFM:
				a.fmPage(c)
			case pageArtist:
				a.artistPage(c)
			case pageAlbum:
				a.albumPage(c)
			case pageUser:
				a.userPage(c)
			case pagePodcast:
				a.podcastPage(c)
			case pagePodcasts:
				a.podcastsPage(c)
			case pageDownloads:
				a.downloadsPage(c)
			case pageRecent:
				a.recentPage(c)
			case pageCloud:
				a.cloudPage(c)
			case pageLocal:
				a.localPage(c)
			case pageStyle:
				a.stylePage(c)
			case pageWeek:
				a.weekPage(c)
			case pageHistoryDaily:
				a.historyPage(c)
			case pageWhaleLibrary:
				a.whaleLibraryPage(c)
			case pageWhaleFavorites:
				a.whaleFavoritesPage(c)
			case pageWhaleRecent:
				a.whaleRecentPage(c)
			case pageWhalePlaylist:
				a.whalePlaylistPage(c)
			case pageWhaleStats:
				a.whaleStatsPage(c)
			case pageQQ:
				a.qqPage(c)
			case pageQQPlaylist:
				a.qqPlaylistPage(c)
			case pageBilibili:
				a.biliPage(c)
			case pageBiliFolder:
				a.biliFolderPage(c)
			}
		})
	})
	// Fade only the scrollable layer into the shared backdrop. The toolbar and
	// its hit areas remain outside this layer, and the clip still stops rows.
	if shown := easeRange(a.headGone, 0, 24); a.underTop && shown > 0 {
		viewport.Effect(scrollEdgeFade{depth: 24, top: shown})
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		mascotView(c, 96)
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(13)
		if retry != nil && ui.Button(c, "重试").Clicked() {
			retry()
		}
	})
}

// Loading what the pages show.

func (a *app) loadHome() {
	a.homeLoading, a.homeErr = true, ""
	a.style.loaded = false
	a.loadStyle()
	a.radar.lists = nil
	a.loadRadars()
	a.syncListening(false)
	a.filteredPlaylists = [len(playlistFilters)]*playlistBrowseData{}
	signedIn := a.profile != nil
	at := time.Now()
	a.homeGen++
	gen := a.homeGen
	go func() {
		r := fetchHome(signedIn)
		a.post(func() { a.homeAnswered(gen, at, r) })
	}()
}

// homeReply is what the home page shows, as NetEase answered, and err if
// none of it came.
type homeReply struct {
	featured, charts, rec []netease.Playlist
	daily                 []netease.Track
	err                   error
}

// fetchHome asks NetEase for the home page; tests replace it.
var fetchHome = func(signedIn bool) homeReply {
	var r homeReply
	var err1, err2 error
	r.featured, err1 = netease.FeaturedPlaylists(30)
	r.charts, err2 = netease.Charts()
	r.daily, _ = netease.DailySongs()
	if signedIn {
		r.rec, _ = netease.RecommendedPlaylists()
	}
	if err1 != nil && err2 != nil {
		r.err = err1
	}
	return r
}

// homeAnswered shows the home page asked for at at, unless it was asked for
// again since, as another listener signed in or out.
func (a *app) homeAnswered(gen int, at time.Time, r homeReply) {
	if gen != a.homeGen {
		return
	}
	a.homeLoading = false
	if len(r.daily) > 0 {
		a.daily = r.daily
	}
	if r.err != nil {
		// Loading the new day's again, what shows stays, to try
		// once more.
		if len(a.featured) == 0 && len(a.charts) == 0 {
			a.homeErr = "无法连接网易云音乐，请检查网络"
		}
		return
	}
	a.featured, a.charts, a.daily, a.recPlaylists = r.featured, r.charts, r.daily, r.rec
	a.homeAt = at
}

// freshenHome loads the home page again once NetEase has picked the day's
// songs anew since it last did: the app may stay open overnight.
func (a *app) freshenHome() {
	if !a.homeLoading && !a.homeAt.IsZero() && dailyRenewed(a.homeAt, time.Now()) {
		a.loadHome()
	}
}

// beijing is NetEase's time, without daylight saving.
var beijing = time.FixedZone("CST", 8*60*60)

// dailyRenewed reports whether NetEase has picked new daily songs between
// loaded and now. It does at 6:00, Beijing time.
func dailyRenewed(loaded, now time.Time) bool {
	b := now.In(beijing)
	six := time.Date(b.Year(), b.Month(), b.Day(), 6, 0, 0, 0, beijing)
	if b.Before(six) {
		six = six.AddDate(0, 0, -1)
	}
	return loaded.Before(six)
}

func (a *app) loadPlaylist(id int64, thenPlay bool) {
	if thenPlay {
		a.playlistPlay = &playlistPlay{id, a.requestPlay()}
		if a.playlists[id] != nil {
			a.playWanted(id)
			return
		}
	}
	a.askPlaylist(id)
}

// askPlaylist asks for playlist id, unless it is on its way or came a moment
// ago.
func (a *app) askPlaylist(id int64) {
	if a.isLikedPlaylist(id) && (len(a.likeEdits) != 0 || a.likeBatches != 0) && !a.wantsPlaylist(id) {
		return
	}
	if a.playlists[id] != nil && time.Since(a.playlistAt[id]) < personalRefreshGap {
		return
	}
	if a.loadingPl[id] {
		return
	}
	a.loadingPl[id] = true
	if a.playlistLoads == nil {
		a.playlistLoads = make(map[int64]*playlistLoadingState)
	}
	load := &playlistLoadingState{loading: true, refreshing: a.playlists[id] != nil}
	a.playlistLoads[id] = load
	delete(a.plErr, id)
	gen := a.accountGen
	revision, order := a.likeRevision, a.orderRevision
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		var pl *netease.Playlist
		var err error
		if fetchPlaylistProgress != nil {
			pl, err = fetchPlaylistProgress(ctx, id, func(snapshot *netease.Playlist) {
				a.postQuiet(func() bool { return a.route.page == pagePlaylist && a.route.id == id })(func() {
					if gen != a.accountGen || a.playlistLoads[id] != load || order != a.orderRevision || a.orderEdits[id] != nil || revision != a.likeRevision && a.isLikedPlaylist(id) {
						return
					}
					a.applyNeteasePlaylistProgress(id, snapshot, false)
				})
			})
		} else {
			pl, err = fetchPlaylist(id)
		}
		a.post(func() {
			if gen == a.accountGen && a.playlists[id] != nil && (order != a.orderRevision || a.orderEdits[id] != nil) {
				// Songs moved meanwhile: what came may be from before.
				delete(a.loadingPl, id)
				load.loading = false
				a.playWanted(id)
				return
			}
			if gen == a.accountGen && revision != a.likeRevision && a.isLikedPlaylist(id) {
				delete(a.loadingPl, id)
				load.loading = false
				// Keep a local edit on screen; an initial load can ask again.
				if a.playlists[id] == nil {
					a.askPlaylist(id)
				} else {
					a.playWanted(id)
				}
				return
			}
			a.playlistAnswered(gen, id, pl, err)
		})
	}()
}

// say shows msg as a toast saying the state of what, a switch turned or a
// mode chosen: turned again, the next toast takes the place of the last
// one about it, rather than stacking over it.
func (a *app) say(what, msg string) {
	a.toast, a.toastAs = msg, "state:"+what
}

func firstPlayable(tracks []netease.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}

// playlistAnswered applies a reply only to the login that requested it.
func (a *app) playlistAnswered(gen int, id int64, pl *netease.Playlist, err error) {
	if gen != a.accountGen {
		return
	}
	delete(a.loadingPl, id)
	if state := a.playlistLoads[id]; state != nil {
		state.loading = false
		state.err = ""
		if err != nil {
			state.err = "歌单读取未完成，已保留现有歌曲，请稍后重试"
		}
	}
	if err != nil {
		if a.wantsPlaylist(id) {
			a.playlistPlay = nil
		}
		a.plErr[id] = "歌单加载失败"
		return
	}
	a.applyNeteasePlaylistProgress(id, pl, true)
	if a.playlistAt == nil {
		a.playlistAt = map[int64]time.Time{}
	}
	a.playlistAt[id] = time.Now()
	a.playWanted(id)
}
