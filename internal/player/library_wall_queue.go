package player

import "netease-music-mygo/internal/netease"

// AddForLater appends songs without ever starting or fetching audio.
// When the queue was empty, establish a paused, metadata-only current song
// so the regular transport, queue panel and persisted session can still
// see it. TogglePlay and Jump load the actual stream on explicit request.
func (p *Player) AddForLater(tracks []netease.Track) int {
	before := len(p.queue)
	p.appendTracks(tracks)
	added := len(p.queue) - before
	if added == 0 {
		return 0
	}
	if p.track == nil && len(p.order) > 0 {
		p.at = 0
		t := p.queue[p.order[p.at]]
		p.track = &t
		p.pending = 0
		p.loading, p.playing, p.err = false, false, ""
		p.lyrics, p.lyricsLoaded, p.lyricsErr = nil, false, nil
		p.announce(&t, nil)
	}
	p.sync()
	return added
}
