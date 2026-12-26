package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/qqmusic"
)

func TestQQLibraryAccountVersionReleasesLoader(t *testing.T) {
	before := qqName
	qqName = "已扫码的合成账号"
	t.Cleanup(func() { qqName = before })
	a := newTestApp()
	// Reproduce folia17's race: the old list worker has already begun,
	// then the independent account callback first learns the UID.
	ctx, old, ok := a.beginQQPlaylistRead(time.Second)
	if !ok || !a.qql.loading {
		t.Fatal("did not simulate old collection request")
	}
	a.applyQQProfile(&qqmusic.Profile{UserID: 42, Nickname: "合成账号"})
	if a.qql.loading || a.qql.loaded || a.qql.accountVersion == old.account {
		t.Fatal("account handoff stranded or reused old loading state")
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("old request not cancelled")
	}
	_, current, ok := a.beginQQPlaylistRead(time.Second)
	if !ok {
		t.Fatal("new account's list could not start")
	}
	a.finishQQPlaylistRead(old, qqLibraryReply{profile: &qqmusic.Profile{UserID: 15}, made: []qqmusic.Playlist{{ID: 999, Name: "过期合成歌单"}}})
	if !a.qql.loading || a.qql.uid != 42 || len(a.qql.made) > 0 {
		t.Fatal("late reply corrupted new account")
	}
	a.finishQQPlaylistRead(current, qqLibraryReply{profile: &qqmusic.Profile{UserID: 42}, made: []qqmusic.Playlist{{ID: 1, Name: "本次合成歌单"}}})
	if a.qql.loading || !a.qql.loaded || len(a.qql.made) != 1 || a.qql.made[0].ID != 1 {
		t.Fatal("new account list did not finish")
	}
}

func TestQQConfirmedScanSerializesVerificationAndRead(t *testing.T) {
	before := qqName
	qqName = "待确认合成账号"
	t.Cleanup(func() { qqName = before })
	a := newTestApp()
	a.qq = qqLogin{gen: 10, step: 2, busy: true}
	if _, _, ok := a.beginQQPlaylistRead(time.Second); ok {
		t.Fatal("library started before login validation")
	}
	a.finishQQAuthorization(10, qqLibraryReply{profile: &qqmusic.Profile{UserID: 42, Nickname: "验证后的合成账号"}})
	if a.qq.busy || !a.qq.verified || a.qql.uid != 42 {
		t.Fatal("valid authorization not recognized")
	}
	_, ticket, ok := a.beginQQPlaylistRead(time.Second)
	if !ok {
		t.Fatal("library did not start after account verification")
	}
	a.finishQQPlaylistRead(ticket, qqLibraryReply{profile: &qqmusic.Profile{UserID: 42}, saved: []qqmusic.Playlist{{ID: 2, Name: "模拟已保存列表"}}})
	if !a.qql.loaded || a.qql.loading || len(a.qql.saved) != 1 {
		t.Fatal("confirmed account did not finish library")
	}

	// A transient provider failure is not an invalid password or an
	// instruction to rescan. It is a visible, retryable error.
	a.qql.invalidateLibrary(true)
	a.qq.busy = true
	a.qq.gen = 11
	a.finishQQAuthorization(11, qqLibraryReply{checking: true, err: context.DeadlineExceeded})
	if a.qq.busy || a.qq.verified || a.qql.err == "" || qqName == "" {
		t.Fatal("temporary verification failure lost its clear retry state")
	}
}

func TestQQCollectionDeadlineLateReplyAndRetry(t *testing.T) {
	before := qqName
	qqName = "合成账号"
	t.Cleanup(func() { qqName = before })
	a := newTestApp()
	a.applyQQProfile(&qqmusic.Profile{UserID: 42})
	ctx, ticket, ok := a.beginQQPlaylistRead(25 * time.Millisecond)
	if !ok {
		t.Fatal("test request did not start")
	}
	release, workerDone := make(chan struct{}), make(chan struct{})
	defer close(release)
	r := boundedQQRead(ctx, func() qqLibraryReply {
		defer close(workerDone)
		<-release // deliberately ignore context, like a stuck storage API
		return qqLibraryReply{profile: &qqmusic.Profile{UserID: 42}, made: []qqmusic.Playlist{{ID: 99}}}
	}, func(err error) qqLibraryReply { return qqLibraryReply{err: err} })
	if !errors.Is(r.err, context.DeadlineExceeded) {
		t.Fatal("UI watchdog did not end blocked request")
	}
	a.finishQQPlaylistRead(ticket, r)
	if a.qql.loading || a.qql.loaded || a.qql.err != "QQ 音乐读取超时，请检查网络后重试" {
		t.Fatal("timeout left spinner or false success")
	}
	a.retryQQPlaylists()
	_, next, ok := a.beginQQPlaylistRead(time.Second)
	if !ok {
		t.Fatal("retry did not acquire new ticket")
	}
	a.finishQQPlaylistRead(next, qqLibraryReply{profile: &qqmusic.Profile{UserID: 42}, made: []qqmusic.Playlist{{ID: 8}}})
	a.finishQQPlaylistRead(ticket, qqLibraryReply{profile: &qqmusic.Profile{UserID: 42}, made: []qqmusic.Playlist{{ID: 99}}})
	if !a.qql.loaded || a.qql.loading || a.qql.made[0].ID != 8 {
		t.Fatal("stale response overwrote successful retry")
	}
}

func TestQQLibraryRetryCardAtRealEntry(t *testing.T) {
	oldQQ := qqName
	t.Cleanup(func() { qqName = oldQQ })
	for _, wall := range []bool{false, true} {
		t.Run(fmt.Sprint(wall), func(t *testing.T) {
			qqName = "合成账号"
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			a.settings.BrowseWall = wall
			a.route = browseLanding(browseQQ)
			a.wh.loaded, a.lib.loaded, a.bili.loaded = true, true, true
			a.qql.uid = 42
			_, ticket, ok := a.beginQQPlaylistRead(time.Minute)
			if !ok {
				t.Fatal("no test request")
			}
			tt := ui.NewTester(a.view, 1160, 760)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			tt.Frame()
			if !tt.HasText("正在验证 QQ 音乐账号…") {
				t.Fatal("account verification and list loading not distinguished")
			}
			a.qql.libraryChecking = false
			tt.Frame()
			if !tt.HasText("正在读取 QQ 音乐歌单…") {
				t.Fatal("specific collection read missing")
			}
			a.finishQQPlaylistRead(ticket, qqLibraryReply{err: context.DeadlineExceeded})
			tt.Frame()
			tt.Frame()
			if !tt.HasText("QQ 音乐读取超时，请检查网络后重试") {
				t.Fatal("timeout error was not actually rendered")
			}
			if err := tt.Click("重试"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.qql.err != "" {
				t.Fatal("real retry action did not clear the failed read")
			}
			_, next, ok := a.beginQQPlaylistRead(time.Second)
			if !ok {
				t.Fatal("retry gate still stuck")
			}
			a.finishQQPlaylistRead(next, qqLibraryReply{profile: &qqmusic.Profile{UserID: 42}, made: []qqmusic.Playlist{{ID: 12, Name: "恢复的合成歌单", TrackCount: 1, Tracks: []qqmusic.Track{{ID: 9001, Name: "合成曲目", Duration: 120000}}}}})
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			if !a.qql.loaded || a.qql.loading || !tt.HasText("恢复的合成歌单") {
				t.Fatal("successful retry did not render real collection")
			}
			a.markQQLibraryLoginRequired("QQ 音乐登录已失效，请重新扫码")
			tt.Frame()
			if _, ok := tt.Find("账号登录"); !ok {
				t.Fatal("invalid authorization did not show real login action")
			}
			if a.pl.Playing() {
				t.Fatal("fixture began playback")
			}
		})
	}
}
