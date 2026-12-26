package app

import (
	"context"
	"fmt"
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

type qqPlaylistSnapshot struct {
	list            *qqmusic.Playlist
	complete        bool
	savedAt, usedAt time.Time
}

var fetchQQPlaylistProgress = qqmusic.PlaylistDetailProgress

func (a *app) qqDisplayedTracks() []netease.Track {
	l := &a.qql
	var source *qqmusic.Track
	if len(l.tracks) > 0 {
		source = &l.tracks[0]
	}
	if source != l.renderedSource || len(l.tracks) != l.renderedLength || l.renderedTracks == nil {
		l.renderedTracks = qqTracks(l.tracks)
		l.renderedSource = source
		l.renderedLength = len(l.tracks)
	}
	return l.renderedTracks
}

func (a *app) startQQPlaylist(pl qqmusic.Playlist, force bool) {
	l := &a.qql
	if !force && l.openID == pl.ID && l.playlistLoading.loading {
		return
	}
	if l.readCancel != nil {
		l.readCancel()
	}
	var seed *qqmusic.Playlist
	if old, ok := l.playlistCache[pl.ID]; ok {
		seed = old.list
	}
	if seed == nil && l.openID == pl.ID && l.tracksIn {
		seed = &qqmusic.Playlist{ID: l.openID, Name: l.openName, CoverURL: l.openCover, Tracks: l.tracks}
		seed.Creator.Nickname = l.openCreator
		seed.Description = l.openDescription
	}
	if seed == nil && len(pl.Tracks) > 0 {
		copy := pl
		seed = &copy
	}
	l.request++
	request, account, uid := l.request, l.accountVersion, l.uid
	wasPrivate := l.openID == pl.ID && l.openPrivate
	l.openID, l.openName, l.openCover, l.openPrivate = pl.ID, pl.Name, qqCover(pl), pl.Privacy == 10 || wasPrivate
	l.tracks, l.tracksIn, l.trackErr, l.renderedTracks = nil, false, "", nil
	l.openCreator, l.openDescription = pl.Creator.Nickname, qqBrowseDescription(pl.Description)
	l.playlistLoading = playlistLoadingState{total: pl.TrackCount}
	if seed != nil {
		a.applyQQPlaylistProgress(account, request, uid, seed, false)
	}
	if cached, ok := l.playlistCache[pl.ID]; ok && !force && cached.complete && time.Since(cached.savedAt) < providerPlaylistCacheAge {
		cached.usedAt = time.Now()
		l.playlistCache[pl.ID] = cached
		return
	}
	// A caller may already have supplied a complete playlist (for example a
	// newly returned library entry); cache it without a redundant network read.
	if !force && seed != nil && len(pl.Tracks) > 0 && len(pl.Tracks) >= max(pl.TrackCount, seed.TrackCount) {
		a.applyQQPlaylistProgress(account, request, uid, seed, true)
		return
	}
	l.playlistLoading.loading = true
	l.playlistLoading.refreshing = l.tracksIn
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	l.readCancel = cancel
	post := a.postQuiet(func() bool { return a.route.page == pageQQPlaylist && a.route.id == pl.ID })
	go func() {
		defer cancel()
		detail, err := fetchQQPlaylistProgress(ctx, pl.ID, func(snapshot *qqmusic.Playlist) {
			post(func() { a.applyQQPlaylistProgress(account, request, uid, snapshot, false) })
		})
		if err == nil && detail != nil && len(detail.Tracks) == 0 && len(detail.TrackIDs) > 0 {
			ids := make([]int64, 0, len(detail.TrackIDs))
			for _, entry := range detail.TrackIDs {
				ids = append(ids, entry.ID)
			}
			detail.Tracks, err = qqmusic.SongDetailsProgress(ctx, ids, func(tracks []qqmusic.Track) {
				snapshot := *detail
				snapshot.Tracks = tracks
				post(func() { a.applyQQPlaylistProgress(account, request, uid, &snapshot, false) })
			})
		}
		post(func() {
			if account != l.accountVersion || uid != l.uid || request != l.request {
				return
			}
			if err == nil && detail != nil {
				a.applyQQPlaylistProgress(account, request, uid, detail, true)
			} else {
				l.trackErr = "歌单读取未完成，已保留现有歌曲，请稍后重试"
				l.playlistLoading.err = l.trackErr
			}
			l.playlistLoading.loading = false
		})
	}()
}

func (a *app) applyQQPlaylistProgress(account, request uint64, uid int64, pl *qqmusic.Playlist, complete bool) {
	l := &a.qql
	if pl == nil || account != l.accountVersion || uid != l.uid || request != l.request || pl.ID != l.openID {
		return
	}
	l.playlistLoading.received = len(pl.Tracks)
	l.playlistLoading.total = max(pl.TrackCount, len(pl.Tracks))
	next := qqTracks(pl.Tracks)
	before := a.qqDisplayedTracks()
	if !showPlaylistProgress(before, next, complete) {
		return
	}
	if a.wh.playlistSource == whale.SourceQQ && a.wh.playlistID == fmt.Sprint(pl.ID) {
		if more := biliQueueExtension(before, next, a.pl.Queue()); len(more) > 0 {
			a.pl.AddToQueue(a.annotateLibrarySource(route{page: pageQQPlaylist, id: pl.ID}, more, next))
		}
	}
	l.tracks, l.tracksIn, l.renderedTracks = pl.Tracks, true, next
	if len(pl.Tracks) > 0 {
		l.renderedSource = &pl.Tracks[0]
	} else {
		l.renderedSource = nil
	}
	l.renderedLength = len(pl.Tracks)
	if pl.Name != "" {
		l.openName = pl.Name
	}
	if cover := qqCover(*pl); cover != "" {
		l.openCover = cover
	}
	if pl.Creator.Nickname != "" {
		l.openCreator = pl.Creator.Nickname
	}
	if pl.Description != "" {
		l.openDescription = qqBrowseDescription(pl.Description)
	}
	if l.playlistCache == nil {
		l.playlistCache = make(map[int64]qqPlaylistSnapshot)
	}
	// Preserve an existing complete cache while merely restoring it to screen.
	old, exists := l.playlistCache[pl.ID]
	if complete || !exists || old.list != pl {
		now := time.Now()
		l.playlistCache[pl.ID] = qqPlaylistSnapshot{list: pl, complete: complete, savedAt: now, usedAt: now}
	}
	trimMap(l.playlistCache, 12, func(id int64) time.Time { return l.playlistCache[id].usedAt }, func(id int64, _ qqPlaylistSnapshot) bool { return id == l.openID })
}
