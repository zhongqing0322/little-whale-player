package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

const biliFolderCacheAge = 5 * time.Minute

// Tracks are append-only while loading. Published prefixes remain immutable,
// so the UI does not need to copy a growing collection on every page.
type biliFolderSnapshot struct {
	info            bilibili.Folder
	tracks          []netease.Track
	nextPage        int
	complete        bool
	savedAt, usedAt time.Time
}

func readBiliFolderPages(ctx context.Context, client *bilibili.Client, id int64, seed biliFolderSnapshot, publish func(biliFolderSnapshot)) error {
	tracks, info := seed.tracks, seed.info
	for page := max(1, seed.nextPage); page <= 500; page++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		resources, err := client.FolderResources(ctx, id, page)
		if err != nil {
			return err
		}
		if page == 1 {
			info = resources.Info
			info.ID = id
			if info.Name == "" {
				info.Name = seed.info.Name
			}
			if info.Cover == "" {
				info.Cover = seed.info.Cover
			}
			if info.Count == 0 && len(resources.Items) > 0 {
				info.Count = seed.info.Count
			}
		}
		videos := make([]bilibili.SearchVideo, 0, len(resources.Items))
		for _, v := range resources.Items {
			videos = append(videos, bilibili.SearchVideo{ID: v.ID, BVID: v.BVID, Title: v.Title, Cover: v.Cover, Artist: v.Upper.Name, Duration: fmt.Sprintf("%d:%02d", v.Duration/60, v.Duration%60)})
		}
		tracks = append(tracks, biliTracks(videos)...)
		complete := !resources.HasMore || len(resources.Items) == 0
		now := time.Now()
		publish(biliFolderSnapshot{info: info, tracks: tracks, nextPage: page + 1, complete: complete, savedAt: now, usedAt: now})
		if complete {
			return nil
		}
	}
	return errors.New("收藏夹内容过多，暂未能完整读取")
}

func (a *app) applyBiliFolderSnapshot(account, request uint64, id int64, snapshot biliFolderSnapshot) {
	l := &a.bili
	if account != l.accountVersion || request != l.request || id != l.openID {
		return
	}
	wasLoading := l.tracksLoading
	l.progress.received, l.progress.total = len(snapshot.tracks), max(snapshot.info.Count, len(snapshot.tracks))
	l.tracksLoading, l.progress.loading = !snapshot.complete, !snapshot.complete
	if !showPlaylistProgress(l.tracks, snapshot.tracks, snapshot.complete) {
		return
	}
	if l.folderCache == nil {
		l.folderCache = make(map[int64]biliFolderSnapshot)
	}
	// If playback started from the still-loading list, extend that unchanged
	// queue as pages arrive. Never replace playback or undo a listener's edits.
	if a.pl != nil && wasLoading && a.wh.playlistSource == whale.SourceBilibili && a.wh.playlistID == fmt.Sprint(id) {
		if more := biliQueueExtension(l.tracks, snapshot.tracks, a.pl.Queue()); len(more) > 0 {
			a.pl.AddToQueue(a.annotateLibrarySource(route{page: pageBiliFolder, id: id}, more, snapshot.tracks))
		}
	}
	l.folderCache[id] = snapshot
	l.tracks, l.tracksLoaded, l.tracksLoading = snapshot.tracks, true, !snapshot.complete
	l.folderTotal = max(snapshot.info.Count, len(snapshot.tracks))
	if snapshot.info.Name != "" {
		l.openName = snapshot.info.Name
	}
	if snapshot.info.Cover != "" {
		l.openCover = snapshot.info.Cover
	} else if len(snapshot.tracks) > 0 {
		l.openCover = snapshot.tracks[0].Album.PicURL
	}
	a.setBiliFolderCover(id, l.openCover)
	a.trimBiliFolderCache()
}

func biliQueueExtension(before, next, queue []netease.Track) []netease.Track {
	if len(before) == 0 || len(queue) != len(before) || len(next) <= len(before) {
		return nil
	}
	for i := range before {
		if keyOfTrack(&before[i]) != keyOfTrack(&queue[i]) || keyOfTrack(&before[i]) != keyOfTrack(&next[i]) {
			return nil
		}
	}
	return next[len(before):]
}

func (a *app) trimBiliFolderCache() {
	l := &a.bili
	for {
		tracks := 0
		var oldest int64
		var at time.Time
		for id, entry := range l.folderCache {
			tracks += len(entry.tracks)
			if id != l.openID && (oldest == 0 || entry.usedAt.Before(at)) {
				oldest, at = id, entry.usedAt
			}
		}
		if oldest == 0 || len(l.folderCache) <= 12 && tracks <= 20000 {
			return
		}
		delete(l.folderCache, oldest)
	}
}

func (a *app) refreshBiliFolder() {
	id := a.bili.openID
	if cached, ok := a.bili.folderCache[id]; ok {
		cached.savedAt = time.Time{}
		a.bili.folderCache[id] = cached
	}
	a.bili.client.InvalidateFolder(id)
	a.loadBiliFolder(id)
}
