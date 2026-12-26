package app

import (
	"fmt"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
)

func (a *app) applyNeteasePlaylistProgress(id int64, pl *netease.Playlist, complete bool) {
	if pl == nil {
		return
	}
	old := a.playlists[id]
	if state := a.playlistLoads[id]; state != nil {
		state.received = len(pl.Tracks)
		state.total = pl.TrackCount
	}
	if old != nil && !showPlaylistProgress(old.Tracks, pl.Tracks, complete) {
		return
	}
	if old != nil && a.pl != nil && a.wh.playlistSource == whale.SourceNetease && a.wh.playlistID == fmt.Sprint(id) {
		if more := biliQueueExtension(old.Tracks, pl.Tracks, a.pl.Queue()); len(more) > 0 {
			a.pl.AddToQueue(a.annotateLibrarySource(route{page: pagePlaylist, id: id}, more, pl.Tracks))
		}
	}
	a.playlists[id] = pl
}
