package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
)

// One per account in this app session. A search page is not a favorite
// folder and never replaces the user's previous favorites selection.
type biliBookNavState struct {
	version uint64
	uid     int64
	visited bool
	folder  int64 // zero is an explicitly chosen complete collection index
	pending bool  // only a deliberate first/restore entry awaiting its metadata
}

func (a *app) biliBookNavigation() *biliBookNavState {
	l, s := &a.bili, &a.biliBook
	if s.version != l.accountVersion || (s.uid != 0 && l.profile.UID != 0 && s.uid != l.profile.UID) {
		*s = biliBookNavState{version: l.accountVersion, uid: l.profile.UID}
	}
	if !l.profile.LoggedIn {
		*s = biliBookNavState{version: l.accountVersion}
	} else if s.uid == 0 {
		s.uid = l.profile.UID
	}
	return s
}

// The provider's list-all metadata exposes a title, id, count and cover,
// not a documented default-folder boolean. Do not assume the first folder
// or lowest id is the default; accept only a unique exact default name.
func defaultBiliBookFolder(folders []bilibili.Folder) (found bilibili.Folder, ok bool) {
	for _, f := range folders {
		if f.ID <= 0 || strings.TrimSpace(f.Name) != "默认收藏夹" {
			continue
		}
		if ok {
			return bilibili.Folder{}, false
		}
		found, ok = f, true
	}
	return
}

func (a *app) biliBookFolderTarget(s *biliBookNavState) (bilibili.Folder, bool) {
	if s.visited {
		if s.folder == 0 {
			return bilibili.Folder{}, false
		}
		for _, f := range a.bili.folders {
			if f.ID == s.folder && f.ID > 0 {
				return f, true
			}
		}
		// A removed folder cannot be re-opened. Use the real default
		// only if there is an unambiguous one in current account metadata.
	}
	return defaultBiliBookFolder(a.bili.folders)
}

// Commit only actual selected favorites routes. Searches, different sources
// and detail pages cancel an unfinished automatic entry without erasing
// the last genuine folder selected in this account.
func (a *app) noteBiliBookRoute(r route) {
	s := a.biliBookNavigation()
	if !a.bili.profile.LoggedIn {
		return
	}
	switch {
	case r.page == pageBiliFolder && r.id > 0:
		s.pending, s.visited, s.folder = false, true, r.id
	case r == browseLanding(browseBilibili):
		if !s.pending {
			s.visited, s.folder = true, 0
		}
	default:
		s.pending = false
	}
}

func (a *app) openBiliBookSource(selected bool) {
	a.initBili()
	st := &a.browseShell
	s := a.biliBookNavigation()
	overview := browseLanding(browseBilibili)
	if selected && a.route.page == pageBiliFolder {
		// The first-level icon is also the natural return to the complete
		// collection wall. Collapsing folders is the group arrow's job.
		*s = biliBookNavState{version: a.bili.accountVersion, uid: a.bili.profile.UID, visited: true}
		a.open(overview)
		return
	}
	if selected && a.route == overview {
		// A second explicit click accepts the overview even if a default
		// was still waiting for metadata. Never surprise the listener later.
		s.pending, s.visited, s.folder = false, true, 0
		st.folded = !st.folded
		return
	}
	if !a.settings.BrowseWall && !a.wallSearchRouteActive() {
		st.folded = false
	}
	st.scroll = ui.ScrollState{}
	if !a.bili.profile.LoggedIn {
		a.open(overview)
		return
	}
	if a.bili.loaded {
		if f, ok := a.biliBookFolderTarget(s); ok {
			a.openBiliFolder(f)
			return
		}
		s.pending, s.visited, s.folder = false, true, 0
	} else if !s.visited || s.folder != 0 {
		// Keep a usable overview while data is unavailable. It can be
		// replaced only for this still-current explicit entry, not in the
		// middle of another provider, search, settings or playback view.
		s.pending = true
	}
	a.open(overview)
}

// Called after the bounded, account-version-guarded folder loader has
// committed metadata. Replacing its temporary landing does not pollute
// Back with a second automatic page or alter the saved presentation mode.
func (a *app) finishBiliBookEntry() {
	s := a.biliBookNavigation()
	if !s.pending {
		return
	}
	s.pending = false
	if a.route != browseLanding(browseBilibili) || a.nowPlaying || a.settingsView.open || a.menu.open || a.batch.on {
		return
	}
	if f, ok := a.biliBookFolderTarget(s); ok {
		a.bili.openName, a.bili.openCover = f.Name, f.Cover
		target := route{page: pageBiliFolder, id: f.ID}
		a.noteBrowseAutomaticSourceLanding(target)
		a.show(target)
		return
	}
	s.visited, s.folder = true, 0
}
