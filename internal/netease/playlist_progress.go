package netease

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"sync"
)

// PlaylistDetailProgress publishes independent snapshots, beginning with the
// playlist response itself, then ordered batches of song details.
func PlaylistDetailProgress(ctx context.Context, id int64, publish func(*Playlist)) (*Playlist, error) {
	var res struct {
		Playlist   Playlist    `json:"playlist"`
		Privileges []Privilege `json:"privileges"`
	}
	if err := getContext(ctx, "/api/v6/playlist/detail", url.Values{"id": {strconv.FormatInt(id, 10)}, "n": {strconv.Itoa(playlistTrackLimit)}}, &res); err != nil {
		return nil, err
	}
	p := res.Playlist
	if p.ID == 0 {
		p.ID = id
	}
	withPrivileges(p.Tracks, res.Privileges)
	emit := func() {
		if publish != nil {
			s := p
			s.Tracks = append([]Track(nil), p.Tracks...)
			publish(&s)
		}
	}
	emit()
	ids := make([]int64, 0, max(len(p.Tracks), len(p.TrackIDs)))
	for _, tr := range p.Tracks {
		ids = append(ids, tr.ID)
	}
	if len(p.Tracks) < len(p.TrackIDs) {
		for _, tr := range p.TrackIDs[len(p.Tracks):min(len(p.TrackIDs), playlistTrackLimit)] {
			ids = append(ids, tr.ID)
		}
	}
	return completePlaylistDetails(ctx, &p, ids, func() { emit() })
}

// Workers may finish out of order; only the coordinator publishes. A failure
// retains earlier songs and does not allow a later batch to reorder them.
func completePlaylistDetails(ctx context.Context, p *Playlist, ids []int64, publish func()) (*Playlist, error) {
	if err := ctx.Err(); err != nil {
		return p, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		tracks []Track
		err    error
	}
	var errs []error
	for start := 0; start < len(ids); start += songDetailBatch * songDetailsAtOnce {
		end := min(len(ids), start+songDetailBatch*songDetailsAtOnce)
		var pending []chan result
		var wg sync.WaitGroup
		for begin := start; begin < end; begin += songDetailBatch {
			batch := ids[begin:min(end, begin+songDetailBatch)]
			ch := make(chan result, 1)
			pending = append(pending, ch)
			wg.Go(func() { tracks, err := playlistDetailBatch(ctx, batch); ch <- result{tracks, err} })
		}
		for _, ch := range pending {
			select {
			case got := <-ch:
				if got.err != nil {
					errs = append(errs, got.err)
					continue
				}
				byID := make(map[int64]int, len(p.Tracks))
				for i, tr := range p.Tracks {
					byID[tr.ID] = i
				}
				for _, tr := range got.tracks {
					if at, ok := byID[tr.ID]; ok {
						if tr.Privilege != nil {
							p.Tracks[at].Privilege = tr.Privilege
						}
					} else {
						byID[tr.ID] = len(p.Tracks)
						p.Tracks = append(p.Tracks, tr)
					}
				}
				if publish != nil {
					publish()
				}
			case <-ctx.Done():
				cancel()
				wg.Wait()
				return p, ctx.Err()
			}
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return p, err
		}
	}
	return p, errors.Join(errs...)
}

var playlistDetailBatch = songDetailBatchContext
