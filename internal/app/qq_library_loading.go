package app

import (
	"context"
	"errors"
	"net"
	"time"

	"netease-music-mygo/internal/qqmusic"
)

const qqLibraryDeadline = 35 * time.Second
const qqVerifyDeadline = 30 * time.Second

type qqLibraryTicket struct{ account, request uint64 }
type qqLibraryReply struct {
	profile     *qqmusic.Profile
	made, saved []qqmusic.Playlist
	err         error
	checking    bool
	saveFailed  bool
}

// The app deadline is independent of the provider's own per-request
// timeouts: even a wedged system credential-store write must not keep the
// UI spinner permanent. Its eventual result has no UI callback of its own.
func boundedQQRead[T any](ctx context.Context, work func() T, failed func(error) T) T {
	ch := make(chan T, 1)
	go func() { ch <- work() }()
	select {
	case r := <-ch:
		if err := ctx.Err(); err != nil {
			return failed(err)
		}
		return r
	case <-ctx.Done():
		return failed(ctx.Err())
	}
}

func (l *qqLib) invalidateLibrary(clear bool) {
	l.libraryRequest++
	if l.libraryCancel != nil {
		l.libraryCancel()
		l.libraryCancel = nil
	}
	l.loading, l.loaded, l.libraryChecking, l.libraryNeedsLogin = false, false, false, false
	l.err = ""
	if clear {
		l.made, l.saved = nil, nil
	}
}
func (l *qqLib) ownsLibrary(ticket qqLibraryTicket) bool {
	return l.loading && l.accountVersion == ticket.account && l.libraryRequest == ticket.request
}

func (a *app) beginQQPlaylistRead(timeout time.Duration) (context.Context, qqLibraryTicket, bool) {
	l := &a.qql
	if qqName == "" || a.qq.busy || l.loaded || l.loading || l.err != "" {
		return nil, qqLibraryTicket{}, false
	}
	l.libraryRequest++
	l.loading, l.libraryChecking = true, true
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	l.libraryCancel = cancel
	return ctx, qqLibraryTicket{l.accountVersion, l.libraryRequest}, true
}

func (a *app) loadQQPlaylists() {
	// Views may build before NewWindow has returned. A callback sent
	// then would be dropped by post(), leaving loading stuck forever.
	if a.win == nil {
		return
	}
	ctx, ticket, ok := a.beginQQPlaylistRead(qqLibraryDeadline)
	if !ok {
		return
	}
	go func() {
		reply := boundedQQRead(ctx, func() qqLibraryReply {
			prof, err := qqmusic.AccountContext(ctx)
			if prof == nil || err != nil {
				return qqLibraryReply{profile: prof, err: err, checking: true}
			}
			a.post(func() {
				if a.qql.ownsLibrary(ticket) {
					a.qql.libraryChecking = false
				}
			})
			made, saved, err := qqmusic.UserPlaylistsContext(ctx, prof.UserID)
			return qqLibraryReply{profile: prof, made: made, saved: saved, err: err}
		}, func(err error) qqLibraryReply { return qqLibraryReply{err: err} })
		a.post(func() { a.finishQQPlaylistRead(ticket, reply) })
	}()
}

// Provider details (request URL, account identity, raw response and
// credential material) must never be displayed or printed here.
func qqLibraryError(r qqLibraryReply) (message string, needsLogin bool) {
	if r.err == nil && r.profile == nil {
		return "QQ 音乐授权尚未验证，请重新扫码登录", true
	}
	if qqmusic.SessionNeedsLogin(r.err) {
		return "QQ 音乐登录已失效，请重新扫码", true
	}
	var network net.Error
	if errors.Is(r.err, context.DeadlineExceeded) || (errors.As(r.err, &network) && network.Timeout()) {
		return "QQ 音乐读取超时，请检查网络后重试", false
	}
	if r.checking || r.profile == nil {
		if errors.Is(r.err, qqmusic.ErrLoginRequired) {
			return "QQ 音乐账号续期未完成，请重试或重新登录", false
		}
		return "QQ 音乐账号验证未完成，请稍后重试", false
	}
	return "QQ 音乐歌单读取失败，可稍后重试", false
}

func (a *app) qqLibraryLoadingLabel() string {
	if a.qq.busy || a.qql.libraryChecking {
		return "正在验证 QQ 音乐账号…"
	}
	return "正在读取 QQ 音乐歌单…"
}

func (a *app) markQQLibraryLoginRequired(message string) {
	wasPersonal := a.currentPersonalOnlinePlaylist(browseQQ)
	// Don't silently delete saved credentials on a transient error.
	// Only the verified absent/unusable case hides the signed-in UI.
	l := &a.qql
	l.invalidateLibrary(true)
	l.accountVersion++
	if l.readCancel != nil {
		l.readCancel()
		l.readCancel = nil
	}
	l.request++
	l.uid = 0
	l.playlistCache = nil
	l.playlistLoading = playlistLoadingState{}
	l.tracks, l.renderedTracks = nil, nil
	l.tracksIn = false
	l.libraryNeedsLogin, l.err = true, message
	qqName = ""
	a.qq.nickname, a.qq.avatar = "", ""
	a.qq.verified = false
	a.qq.err = message
	if wasPersonal {
		a.show(browseLanding(browseQQ))
	}
}

func (a *app) finishQQPlaylistRead(ticket qqLibraryTicket, r qqLibraryReply) {
	l := &a.qql
	if !l.ownsLibrary(ticket) {
		return
	}
	// Clear the owner first. applyQQProfile may legitimately advance the
	// accountVersion while applying the first known UID of this account.
	// Any other in-flight result was already invalidated by its ticket.
	l.loading, l.libraryChecking = false, false
	if l.libraryCancel != nil {
		l.libraryCancel()
		l.libraryCancel = nil
	}
	if r.profile != nil {
		a.applyQQProfile(r.profile)
	}
	if r.err != nil || r.profile == nil {
		message, needsLogin := qqLibraryError(r)
		if needsLogin {
			a.markQQLibraryLoginRequired(message)
			return
		}
		l.loaded, l.err = false, message
		return
	}
	l.uid, l.made, l.saved, l.loaded, l.err = r.profile.UserID, r.made, r.saved, true, ""
	l.libraryNeedsLogin = false
}

func (a *app) retryQQPlaylists() {
	if a.qql.libraryNeedsLogin {
		a.openSettingsAt(settingsAccount)
		return
	}
	if a.qql.loading || a.qq.busy {
		return
	}
	a.qql.err = ""
	a.qql.loaded = false
	a.loadQQPlaylists()
	a.redraw()
}

// QR confirmation obtains a real provider session but does not by
// itself prove that its personal library can be read. Validate once,
// then allow the library loader to start. No competing account callback
// may orphan the loading flag.
func (a *app) verifyQQAuthorization(gen int) {
	q := &a.qq
	if q.gen != gen {
		return
	}
	if q.verifyCancel != nil {
		q.verifyCancel()
	}
	q.busy = true
	q.err = ""
	a.qql.invalidateLibrary(true)
	ctx, cancel := context.WithTimeout(context.Background(), qqVerifyDeadline)
	q.verifyCancel = cancel
	go func() {
		r := boundedQQRead(ctx, func() qqLibraryReply {
			saveErr := qqmusic.SaveSessionContext(ctx)
			profile, err := qqmusic.AccountContext(ctx)
			return qqLibraryReply{profile: profile, err: err, checking: true, saveFailed: saveErr != nil}
		}, func(err error) qqLibraryReply { return qqLibraryReply{err: err, checking: true} })
		a.post(func() { a.finishQQAuthorization(gen, r) })
	}()
}

func (a *app) finishQQAuthorization(gen int, r qqLibraryReply) {
	q := &a.qq
	if gen != q.gen || !q.busy {
		return
	}
	q.busy = false
	if q.verifyCancel != nil {
		q.verifyCancel()
		q.verifyCancel = nil
	}
	if r.err != nil || r.profile == nil {
		message, needsLogin := qqLibraryError(r)
		if needsLogin {
			a.markQQLibraryLoginRequired(message)
			return
		}
		q.verified = false
		q.err = message
		a.qql.err = message
		return
	}
	a.applyQQProfile(r.profile)
	q.verified = true
	q.err = ""
	if r.saveFailed {
		a.say("qq-session", "QQ 音乐账号已验证，但登录状态未能保存")
	}
	// If a QQ route is currently on screen, its existing real view will
	// start the collection read now. Other sources are left untouched.
}
