package player

import "netease-music-mygo/internal/netease"

// NoteCurrentLibraryOrigin records a real click on an already queued
// occurrence without altering the active decoder, queue or playback.
func (p *Player) NoteCurrentLibraryOrigin(o *netease.LibraryOrigin) {
	if p.track == nil || p.at < 0 || p.at >= len(p.order) {
		return
	}
	i := p.order[p.at]
	if i < 0 || i >= len(p.queue) {
		return
	}
	p.track.LibraryOrigin = o
	p.queue[i].LibraryOrigin = o
}
