package qqmusic

import (
	"context"
	"iter"
	"sync"
)

func publishQQPlaylist(p *Playlist, publish func(*Playlist)) {
	if publish == nil {
		return
	}
	s := *p
	s.Tracks = append([]Track(nil), p.Tracks...)
	publish(&s)
}

func SongDetailsProgress(ctx context.Context, ids []int64, publish func([]Track)) ([]Track, error) {
	var tracks []Track
	for start := 0; start < len(ids); start += 20 {
		next, err := songDetails(ctx, ids[start:min(start+20, len(ids))])
		tracks = append(tracks, next...)
		if publish != nil {
			publish(append([]Track(nil), tracks...))
		}
		if err != nil {
			return tracks, err
		}
	}
	return tracks, nil
}

func ownedPlaylistSnapshot(id int64, first object, tracks []Track, total int) *Playlist {
	info := obj(first["dirinfo"])
	p := &Playlist{ID: id, Name: text(info, "title"), CoverURL: text(info, "picurl"), Description: text(info, "desc"), TrackCount: total, Tracks: tracks}
	p.Creator.Nickname = text(info, "host_nick")
	if p.TrackCount == 0 {
		p.TrackCount = len(tracks)
	}
	return p
}

// Keep the existing four-request bound, delivering pages in order as each is
// ready instead of holding every result until the complete playlist arrives.
func streamPlaylistPages(ctx context.Context, pages int, fetch func(context.Context, int) (object, []Track, int, error), hasMore func(object) bool) iter.Seq[playlistPageResult] {
	return func(yield func(playlistPageResult) bool) {
		for base := 0; base < pages; base += 4 {
			groupCtx, cancel := context.WithCancel(ctx)
			var wg sync.WaitGroup
			var pending []chan playlistPageResult
			for idx := base; idx < min(base+4, pages); idx++ {
				ch := make(chan playlistPageResult, 1)
				pending = append(pending, ch)
				wg.Go(func() {
					data, tracks, n, err := fetch(groupCtx, (idx+1)*playlistPageSize)
					ch <- playlistPageResult{data: data, tracks: tracks, rawCount: n, err: err}
				})
			}
			stop := false
			for _, ch := range pending {
				var res playlistPageResult
				select {
				case res = <-ch:
				case <-ctx.Done():
					res.err = ctx.Err()
				}
				if !yield(res) || res.err != nil || res.rawCount < playlistPageSize || !hasMore(res.data) {
					stop = true
					break
				}
			}
			cancel()
			wg.Wait()
			if stop {
				return
			}
		}
	}
}
