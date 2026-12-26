package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// Personal collections have different entry semantics in the two
// presentations. The collection wall stays a collection wall; the
// classic provider entry takes the listener directly into useful songs.
// Memory is restricted to genuine playlists of the current account.
type onlineBookNavState struct {
	version uint64
	uid     int64
	lastID  int64
	// bridge is a playlist reached implicitly from the provider's root,
	// not a user-selected collection. Switching back to posters should
	// restore that root (including its independently cached camera).
	bridge route
}

func onlineBookProviderRoot(r route) (browseSource, bool) {
	switch {
	case r == browseLanding(browseQQ):
		return browseQQ, true
	case r == browseLanding(browseNetease):
		return browseNetease, true
	}
	return browseLocal, false
}

func (a *app) onlineBookNavigation(src browseSource) *onlineBookNavState {
	var version uint64
	var uid int64
	var signed bool
	switch src {
	case browseQQ:
		version, uid = a.qql.accountVersion, a.qql.uid
		signed = qqName != "" && !a.qql.libraryNeedsLogin
	case browseNetease:
		version = uint64(a.accountGen)
		if a.profile != nil {
			signed, uid = true, a.profile.UserID
		}
	}
	s := &a.browseShell.onlineBooks[src]
	if !signed || s.version != version || s.uid != uid {
		*s = onlineBookNavState{version: version, uid: uid}
	}
	return s
}

// The provider parsers already mark the account's liked playlist
// SpecialType=5. Prefer the real ID returned by that account; never
// infer it from a name or a magic playlist ID. If a previous personal
// playlist no longer belongs to the account, use the liked playlist,
// then a genuine owned/saved collection in the provider's normal order.
func (a *app) classicOnlineTarget(src browseSource) route {
	s := a.onlineBookNavigation(src)
	var first, liked, previous int64
	visit := func(id int64, special int, owned bool) {
		if id <= 0 {
			return
		}
		if first == 0 {
			first = id
		}
		if liked == 0 && owned && special == 5 {
			liked = id
		}
		if id == s.lastID {
			previous = id
		}
	}
	page := pageQQPlaylist
	switch src {
	case browseQQ:
		if qqName == "" || a.qql.libraryNeedsLogin || a.qq.busy {
			return route{}
		}
		for _, pl := range a.qql.made {
			visit(pl.ID, pl.SpecialType, true)
		}
		for _, pl := range a.qql.saved {
			visit(pl.ID, pl.SpecialType, false)
		}
	case browseNetease:
		page = pagePlaylist
		if a.profile == nil {
			return route{}
		}
		for _, pl := range a.mine {
			visit(pl.ID, pl.SpecialType, true)
		}
		for _, pl := range a.saved {
			visit(pl.ID, pl.SpecialType, false)
		}
	default:
		return route{}
	}
	id := previous
	if id == 0 {
		id = liked
	}
	if id == 0 {
		id = first
	}
	if id == 0 {
		return route{}
	}
	return route{page: page, id: id}
}

func (a *app) personalOnlinePlaylist(r route) (browseSource, bool) {
	switch r.page {
	case pageQQPlaylist:
		if qqName != "" && !a.qql.libraryNeedsLogin && r.id > 0 {
			_, ok := a.qql.playlistInfo(r.id)
			return browseQQ, ok
		}
	case pagePlaylist:
		if a.profile != nil && r.id > 0 {
			for _, group := range [][]netease.Playlist{a.mine, a.saved} {
				for _, pl := range group {
					if pl.ID == r.id {
						return browseNetease, true
					}
				}
			}
		}
	}
	return browseLocal, false
}

// During account replacement the directory may already have been
// invalidated, but an actual previously selected personal route must not
// be reloaded with the new account or left showing old private metadata.
func (a *app) currentPersonalOnlinePlaylist(src browseSource) bool {
	if found, ok := a.personalOnlinePlaylist(a.route); ok && found == src {
		return true
	}
	s := &a.browseShell.onlineBooks[src]
	switch src {
	case browseQQ:
		return a.route.page == pageQQPlaylist && a.route.id > 0 && s.lastID == a.route.id &&
			a.qql.uid != 0 && s.uid == a.qql.uid && s.version == a.qql.accountVersion
	case browseNetease:
		return a.route.page == pagePlaylist && a.route.id > 0 && s.lastID == a.route.id &&
			a.profile != nil && s.uid == a.profile.UserID && s.version == uint64(a.accountGen)
	}
	return false
}

func (a *app) normalizeClassicOnlineRoute(r route) (route, bool) {
	if a.settings.BrowseWall {
		return r, false
	}
	src, ok := onlineBookProviderRoot(r)
	if !ok {
		return r, false
	}
	if target := a.classicOnlineTarget(src); target.id > 0 {
		return target, true
	}
	return r, false
}

func (a *app) noteOnlineBookRoute(r route, implicit bool) {
	src, ok := a.personalOnlinePlaylist(r)
	if !ok {
		return
	}
	s := a.onlineBookNavigation(src)
	s.lastID = r.id
	if implicit {
		s.bridge = r
	} else if r != s.bridge || a.settings.BrowseWall {
		s.bridge = route{}
	}
}

// A late metadata reply is allowed to replace only the exact still
// visible provider landing. It cannot steal a search, other provider,
// settings edit, batch selection, or playback stage. A root replaced in
// this way is not a separate user navigation in Back/Forward history.
func (a *app) prepareClassicOnlineEntry(c *ui.Context) {
	if a.settings.BrowseWall || a.nowPlaying || a.settingsView.open || a.settingsView.drawn ||
		a.login.open || a.qq.open || a.menu.open || a.batch.on || c.Focused(a.searchBox) {
		return
	}
	if target, changed := a.normalizeClassicOnlineRoute(a.route); changed && target != a.route {
		a.show(a.route)
	}
}

func (a *app) switchClassicOnlineRoot(wall bool) {
	if !wall {
		if _, changed := a.normalizeClassicOnlineRoute(a.route); changed {
			a.keepPage()
			a.show(a.route)
			a.restorePage(a.route)
		}
		return
	}
	if src, ok := a.personalOnlinePlaylist(a.route); ok {
		s := a.onlineBookNavigation(src)
		if s.bridge == a.route {
			s.bridge = route{}
			a.keepPage()
			a.show(browseLanding(src))
			a.restorePage(a.route)
		}
	}
}

// A provider directory in classic mode is only a temporary loading,
// error or truly empty state. It never duplicates the secondary
// playlist navigation, account nickname, or global search toolbar.
func (a *app) classicOnlineRoot(c *ui.Context, src browseSource) {
	notice, _ := a.emptyLibraryLanding()
	if src == browseQQ && qqName != "" {
		a.loadQQPlaylists()
		l := &a.qql
		switch {
		case l.err != "":
			notice = libraryLandingNotice{icon: iconNote, title: l.err, primary: landingAction{"重试", a.retryQQPlaylists}}
		case a.qq.busy || l.loading || !l.loaded:
			notice = libraryLandingNotice{icon: iconNote, title: a.qqLibraryLoadingLabel()}
		case a.classicOnlineTarget(src).id > 0:
			// Normally the route has already been resolved above.
			// While an overlay or input is active, do not redirect.
			notice = libraryLandingNotice{icon: iconNote, title: "从导航选择歌单"}
		}
	}
	if src == browseNetease && a.profile != nil {
		switch {
		case a.librarySync.busy:
			notice = libraryLandingNotice{icon: iconNote, title: "正在读取网易云音乐歌单…"}
		case a.librarySync.listsError != "":
			notice = libraryLandingNotice{icon: iconNote, title: a.librarySync.listsError, primary: landingAction{"重试", func() {
				a.librarySync.at = time.Time{}
				a.refreshLibrary(time.Now())
				a.redraw()
			}}}
		case a.classicOnlineTarget(src).id > 0:
			notice = libraryLandingNotice{icon: iconNote, title: "从导航选择歌单"}
		}
	}
	a.classicLibraryLanding(c, notice)
}
