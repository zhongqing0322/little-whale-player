package app

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// A queue entry keeps its own source, including duplicate occurrence.
// This is metadata on a copied queued track, not a guess from the
// current browsing provider or the mutable listening-statistics source.
type wallLocateIdentity struct {
	provider, media, path string
	id, program, sub      int64
}

func wallLocateKey(t *netease.Track) wallLocateIdentity {
	if t == nil {
		return wallLocateIdentity{}
	}
	if t.LocalPath != "" {
		return wallLocateIdentity{provider: "local", path: strings.ToLower(filepath.Clean(t.LocalPath))}
	}
	if t.BiliBVID != "" || t.Provider == "bilibili" {
		return wallLocateIdentity{provider: "bilibili", media: t.BiliBVID, id: t.ID, sub: t.BiliCID}
	}
	if t.QQID != 0 || t.QQMID != "" {
		return wallLocateIdentity{provider: "qq", id: t.QQID, media: t.QQMID}
	}
	return wallLocateIdentity{provider: "netease", id: t.ID, program: t.ProgramID}
}
func (a *app) libraryOrigin(r route) *netease.LibraryOrigin {
	o := &netease.LibraryOrigin{Nth: -1}
	switch r.page {
	case pageBiliFolder:
		if r.id <= 0 || !a.bili.profile.LoggedIn || a.bili.profile.UID <= 0 {
			return nil
		}
		o.Kind, o.ID, o.Account = "bili-folder", strconv.FormatInt(r.id, 10), a.bili.profile.UID
	case pageQQPlaylist:
		if r.id <= 0 || a.qql.uid <= 0 || qqName == "" {
			return nil
		}
		o.Kind, o.ID, o.Account = "qq-playlist", strconv.FormatInt(r.id, 10), a.qql.uid
	case pagePlaylist:
		if r.id <= 0 {
			return nil
		}
		o.Kind, o.ID = "netease-playlist", strconv.FormatInt(r.id, 10)
		if a.profile != nil {
			o.Account = a.profile.UserID
		}
	case pageWhaleLibrary:
		o.Kind = "local-all"
	case pageWhaleFavorites:
		o.Kind = "local-favorites"
	case pageWhaleRecent:
		o.Kind = "local-recent"
	case pageWhalePlaylist:
		if r.text == "" {
			return nil
		}
		o.Kind, o.ID = "local-playlist", r.text
	case pageLocal:
		o.Kind = "local-folders"
	default:
		return nil
	}
	return o
}
func (a *app) originRoute(o *netease.LibraryOrigin) (route, bool) {
	if o == nil {
		return route{}, false
	}
	id, _ := strconv.ParseInt(o.ID, 10, 64)
	switch o.Kind {
	case "bili-folder":
		return route{page: pageBiliFolder, id: id}, id > 0 && a.bili.profile.LoggedIn && o.Account > 0 && a.bili.profile.UID == o.Account
	case "qq-playlist":
		return route{page: pageQQPlaylist, id: id}, id > 0 && qqName != "" && o.Account > 0 && a.qql.uid == o.Account
	case "netease-playlist":
		ok := o.Account == 0 || a.profile != nil && a.profile.UserID == o.Account
		return route{page: pagePlaylist, id: id}, id > 0 && ok
	case "local-all":
		return route{page: pageWhaleLibrary}, true
	case "local-favorites":
		return route{page: pageWhaleFavorites}, true
	case "local-recent":
		return route{page: pageWhaleRecent}, true
	case "local-folders":
		return route{page: pageLocal}, true
	case "local-playlist":
		return route{page: pageWhalePlaylist, text: o.ID}, o.ID != ""
	}
	return route{}, false
}

// The normal page loaders own credentials, pagination and requests.
// This lookup never initiates a service call or scans the disk.
func (a *app) locatorSourceTracks(r route) ([]netease.Track, bool) {
	switch r.page {
	case pageBiliFolder:
		if a.bili.openID == r.id {
			return a.bili.tracks, a.bili.tracksLoaded && !a.bili.tracksLoading && a.bili.trackErr == ""
		}
		if s, ok := a.bili.folderCache[r.id]; ok {
			return s.tracks, s.complete
		}
	case pageQQPlaylist:
		if a.qql.openID == r.id {
			return a.qqDisplayedTracks(), a.qql.tracksIn && !a.qql.playlistLoading.loading && a.qql.trackErr == "" && a.qql.playlistLoading.err == ""
		}
		if s, ok := a.qql.playlistCache[r.id]; ok && s.list != nil {
			return qqTracks(s.list.Tracks), s.complete
		}
	case pagePlaylist:
		if p := a.playlists[r.id]; p != nil {
			complete := !a.loadingPl[r.id] && a.plErr[r.id] == "" && len(p.Tracks) >= p.TrackCount
			if s := a.playlistLoads[r.id]; s != nil {
				complete = complete && !s.loading && s.err == ""
			}
			return p.Tracks, complete
		}
	case pageWhaleLibrary:
		scanning, _, _ := a.scanningLibrary()
		return a.whaleLibraryTracks(), a.wh.loaded && a.lib.loaded && !scanning && a.wh.err == "" && a.lib.err == ""
	case pageLocal:
		scanning, _, _ := a.scanningLibrary()
		return a.lib.tracks, a.lib.loaded && !scanning && a.lib.err == ""
	case pageWhaleFavorites:
		return a.whaleFavorites(), a.wh.loaded && a.wh.err == ""
	case pageWhaleRecent:
		if a.recent.loaded {
			return a.whaleRecent(), a.wh.loaded && a.wh.err == ""
		}
	case pageWhalePlaylist:
		return a.whalePlaylistTracks(r.text), a.wh.loaded && a.wh.err == ""
	}
	return nil, false
}

// A sorted list retains duplicate relative order. If a partial filter or
// subset omits some occurrences, we deliberately mark its occurrence
// unknown; a later locator may only select a unique exact match.
func (a *app) annotateLibrarySource(r route, tracks, source []netease.Track) []netease.Track {
	o := a.libraryOrigin(r)
	if o == nil || len(tracks) == 0 {
		return tracks
	}
	counts := map[wallLocateIdentity]int{}
	offered := map[wallLocateIdentity]int{}
	for i := range source {
		counts[wallLocateKey(&source[i])]++
	}
	for i := range tracks {
		offered[wallLocateKey(&tracks[i])]++
	}
	seen := map[wallLocateIdentity]int{}
	out := append([]netease.Track(nil), tracks...)
	for i := range out {
		k := wallLocateKey(&out[i])
		n := *o
		if counts[k] == 1 {
			n.Nth = 0
		} else if counts[k] > 0 && offered[k] == counts[k] {
			n.Nth = seen[k]
		}
		if counts[k] > 0 {
			out[i].LibraryOrigin = &n
		}
		seen[k]++
	}
	return out
}
func (a *app) annotatePickedLibrary(tracks []netease.Track) []netease.Track {
	orig, _ := a.locatorSourceTracks(a.route)
	return a.annotateLibrarySource(a.route, tracks, orig)
}
func locateOccurrence(tracks []netease.Track, k wallLocateIdentity, nth int) int {
	found := -1
	n := 0
	for i := range tracks {
		if wallLocateKey(&tracks[i]) != k {
			continue
		}
		if nth >= 0 && n == nth {
			return i
		}
		if nth < 0 {
			if found >= 0 {
				return -1
			}
			found = i
		}
		n++
	}
	return found
}

func (a *app) drawPlayingWallLocateButton(c *ui.Context, p *libraryWallPageState, d libraryWallData, h float32) {
	const label = "定位正在播放的歌曲"
	ink := a.pal
	b := iconButton(c.Key("library-wall-locate"), iconLocate, 17, ink.text, label).Absolute().Right(18).Bottom(min(float32(27), h*.065)).Size(39, 39).Radius(20).Background(ink.bg.Alpha(.94)).Border(1, ink.text.Alpha(.12)).Tooltip(label).Disabled(a.pl.Current() == nil)
	if b.Clicked() {
		a.requestPlayingWallLocate(c, p, d)
	}
}

type playingWallLocate struct {
	route route
	song  wallLocateIdentity
	nth   int
	at    time.Time
}

// Select only; do not play, seek or replace/reorder the queue.
func (a *app) requestPlayingWallLocate(c *ui.Context, p *libraryWallPageState, d libraryWallData) {
	a.playingWallLocate = nil
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	key := wallLocateKey(tr)
	r, nth := a.route, -1
	if tr.LibraryOrigin != nil {
		var ok bool
		r, ok = a.originRoute(tr.LibraryOrigin)
		if !ok {
			a.say("wall-locate", "无法确认当前歌曲的原始歌单账号")
			return
		}
		nth = tr.LibraryOrigin.Nth
		if known, complete := a.locatorSourceTracks(r); complete && locateOccurrence(known, key, nth) < 0 {
			a.say("wall-locate", "原歌单已没有这首歌或无法确认对应位置")
			return
		}
	} else {
		// Older sessions have no trustworthy provenance. A unique
		// occurrence on the actual current list can still be located.
		if d.collections || locateOccurrence(d.tracks, key, -1) < 0 {
			a.say("wall-locate", "无法确认这首歌的原始歌单")
			return
		}
	}
	if r != a.route {
		a.open(r)
	}
	a.playingWallLocate = &playingWallLocate{route: r, song: key, nth: nth, at: c.Now()}
	c.Invalidate()
}
func (a *app) advancePlayingWallLocate(c *ui.Context, p *libraryWallPageState, d libraryWallData) {
	q := a.playingWallLocate
	if q == nil {
		return
	}
	if q.route != a.route || !a.settings.BrowseWall || a.pl.Current() == nil || wallLocateKey(a.pl.Current()) != q.song {
		a.playingWallLocate = nil
		return
	}
	if c.Now().Sub(q.at) >= 20*time.Second {
		a.playingWallLocate = nil
		a.say("wall-locate", "读取原歌单超时，未改变当前播放")
		return
	}
	if a.browseRouteVisual.inFlight || a.browseVisual.modeActive {
		c.After(50 * time.Millisecond)
		return
	}
	i := locateOccurrence(d.tracks, q.song, q.nth)
	if d.collections || i < 0 {
		if d.loading && c.Now().Sub(q.at) < 20*time.Second {
			c.After(250 * time.Millisecond)
			return
		}
		a.playingWallLocate = nil
		a.say("wall-locate", "原歌单已没有这首歌或无法确认对应位置")
		return
	}
	// A filter is kept unless it excludes this exact occurrence.
	if p.viewIndex(i) < 0 {
		p.query = ""
		p.filterFocus = false
		p.sync(d)
	}
	p.routeSourceSeam = nil
	p.modeSeamHold = false
	p.selectTrack(d, i)
	if p.listOpen {
		p.listScroll.ScrollIntoView(max(0, p.viewIndex(i)))
	}
	a.playingWallLocate = nil
	c.Invalidate()
}
