package app

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/qqmusic"
)

// qqLogin is the state of QQ Music's sign-in: the code to scan, what the
// scan has come to, and who signed in.
//
// The protocol is Lilt's (AGPL-3.0), ported into internal/qqmusic: a key,
// its image, then a poll that ends in the session QQ Music keeps.
type qqLogin struct {
	open bool
	key  string
	img  *ui.Bitmap
	// step is where the scan is: 0 waiting, 1 scanned, 2 signed in.
	step         int
	nickname     string
	avatar       string
	err          string
	gen          int
	busy         bool
	verified     bool
	verifyCancel context.CancelFunc
}

// qqSignedIn tells whether QQ Music's session was restored or made here.
func (a *app) qqSignedIn() bool { return qqName != "" }

// qqName is who signed in to QQ Music, empty when nobody has.
var qqName string

// openQQLogin asks QQ Music for a code and polls it until it is scanned.
func (a *app) openQQLogin() {
	if a.qq.verifyCancel != nil {
		a.qq.verifyCancel()
		a.qql.invalidateLibrary(true)
	}
	a.qq = qqLogin{open: true, gen: a.qq.gen + 1}
	gen := a.qq.gen
	go func() {
		key, err := qqmusic.QRKey()
		var bmp *ui.Bitmap
		if err == nil {
			var raw []byte
			raw, err = qqmusic.QRImage(key)
			if err == nil {
				if img, _, derr := image.Decode(bytes.NewReader(raw)); derr == nil {
					bmp = ui.NewBitmap(img)
				} else {
					err = derr
				}
			}
		}
		a.post(func() {
			if gen != a.qq.gen {
				return
			}
			if err != nil {
				a.qq.err = "QQ 音乐二维码读取失败，请重试"
				log.Printf("qq: %v", err)
				return
			}
			a.qq.key, a.qq.img = key, bmp
		})
		if err != nil {
			return
		}
		a.pollQQ(key, gen)
	}()
}

// pollQQ asks the code's state every two seconds, as the phone scans it.
func (a *app) pollQQ(key string, gen int) {
	for i := 0; i < 90; i++ {
		time.Sleep(2 * time.Second)
		code, _, nickname, avatar, err := qqmusic.QRCheck(key)
		// post() queues a window update; never inspect a bool that a
		// different goroutine has not set yet or poll a finished QR again.
		handled := make(chan bool, 1)
		a.post(func() {
			done := false
			defer func() { handled <- done }()
			if gen != a.qq.gen {
				done = true
				return
			}
			switch {
			case err != nil:
				a.qq.err = qqmusic.LoginErrorMessage(err)
				done = true
			case code == qqmusic.QRConfirmed:
				a.qql.availability = nil
				a.qql.membership = qqmusic.MembershipUnknown
				a.qq.step = 2
				a.qq.verified = false
				if nickname != "" {
					a.qq.nickname = nickname
				}
				a.qq.avatar = avatar
				// Provider confirmed the scan. The nickname is provisional
				// until the one account validation worker finishes.
				qqName = a.qq.qqDisplayName()
				a.verifyQQAuthorization(gen)
				done = true
			case code == qqmusic.QRScanned:
				a.qq.step = 1
			case code == qqmusic.QRExpired || code == qqmusic.QRWaiting:
				// The provider is still waiting.
			default:
				if code != 0 && code != qqmusic.QRWaiting {
					a.qq.err = "二维码已失效，请刷新"
					done = true
				}
			}
		})
		select {
		case done := <-handled:
			if done {
				return
			}
		case <-time.After(8 * time.Second):
			// The window was closed or its callback stopped. Do not
			// keep asking the provider about an abandoned QR.
			return
		}
	}
}

func (a *app) askQQSignOut() {
	a.signingOutQQ, a.signingOut = true, true
	a.redraw()
}

func (a *app) signOutQQ() {
	private := a.qql.openPrivate || a.currentPersonalOnlinePlaylist(browseQQ)
	if a.pl.Radio() == qqFMRadio || a.radioStarting == qqFMRadio {
		a.exitRadio()
	}
	if a.qq.verifyCancel != nil {
		a.qq.verifyCancel()
	}
	a.qql.invalidateLibrary(true)
	if a.qql.readCancel != nil {
		a.qql.readCancel()
	}
	qqmusic.Logout()
	qqName = ""
	a.qq = qqLogin{gen: a.qq.gen + 1}
	a.qql = qqLib{request: a.qql.request + 1, searchVersion: a.qql.searchVersion + 1, accountVersion: a.qql.accountVersion + 1}
	if a.route.page == pageQQPlaylist && private {
		a.open(route{page: pageQQ})
	} else if a.route.page == pageQQPlaylist || a.route.page == pageQQ {
		a.load(a.route)
	}
	a.say("sign-out", "已退出 QQ 音乐账号")
}

// qqLoginDialog shows the code to scan with QQ or WeChat.
func (a *app) qqLoginDialog(c *ui.Context) {
	p := a.pal
	q := &a.qq
	if !q.open {
		return
	}
	a.dialog(c, "qq-login", 0.35, &q.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(340).Padding(28, 28, 26, 28).Gap(6).AlignItems(ui.Center)
		title, sub := "登录 QQ 音乐", "用手机 QQ 或微信扫一扫"
		switch {
		case q.step == 2 && q.busy:
			title, sub = "扫码已确认", "正在验证 QQ 音乐账号，请稍候…"
		case q.step == 2 && q.verified:
			title, sub = "登录成功", "欢迎回来，"+q.qqDisplayName()
		case q.step == 2:
			title, sub = "账号验证未完成", q.err
		case q.err != "":
			sub = q.err
		case q.step == 1:
			title, sub = "扫描成功", "请在手机上确认登录"
		}
		ui.Text(c, title).FontSize(20).FontWeight(700)
		ui.Text(c, sub).FontSize(13).TextColor(p.muted).TextAlign(ui.Center).Margin(0, 0, 14, 0)
		ui.Box(c).Size(212, 212).Radius(14).Background(ui.RGB(255, 255, 255)).Border(1, p.hairline).Children(func() {
			if q.img != nil {
				opacity := float32(1)
				if q.step > 0 || q.err != "" {
					opacity = 0.16
				}
				ui.Image(c, q.img).Fill().Opacity(opacity).Fit(ui.Contain).Padding(10, 10, 10, 10)
			} else if q.err == "" {
				s := shimmer{base: ui.RGBA(0, 0, 0, 0.08), sheen: ui.RGBA(0, 0, 0, 0.03)}.in(c)
				qrSkeleton(c, s, 14).Absolute().Top(0).Left(0).Right(0).Bottom(0)
			}
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).Children(func() {
				if q.err != "" {
					if q.step == 2 && !a.qql.libraryNeedsLogin {
						if pillButton(c.Key("qq-verify-retry"), iconRefresh, "重试验证", p.accent, p.onAccent).Clicked() {
							a.verifyQQAuthorization(q.gen)
						}
					} else if pillButton(c.Key("qq-refresh"), iconRefresh, "刷新二维码", p.accent, p.onAccent).Clicked() {
						a.openQQLogin()
					}
				}
			})
		})
		ui.Text(c, "未登录也能听 QQ 音乐允许匿名收听的歌曲；会员与版权由 QQ 音乐服务决定").
			FontSize(11.5).TextColor(p.faint).TextAlign(ui.Center).Margin(14, 0, 0, 0)
	})
}

// qqDisplayName is who signed in, or QQ 音乐 while nobody has.
func (q *qqLogin) qqDisplayName() string {
	if q.nickname != "" {
		return q.nickname
	}
	return "QQ 音乐用户"
}

// qqRestore brings back the session QQ Music kept, if any, before the
// window shows the account row.
func (a *app) qqRestore() {
	if os.Getenv("WHALE_QQ_DEMO") != "" {
		go func() {
			time.Sleep(1500 * time.Millisecond)
			a.post(func() { a.openQQLogin() })
		}()
		return
	}
	if !providerSessionRestoreAllowed() {
		return
	}
	gen := a.qq.gen
	go func() {
		ok, err := qqmusic.RestoreSession()
		if err != nil || !ok {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), qqVerifyDeadline)
		defer cancel()
		profile, err := qqmusic.AccountContext(ctx)
		if err != nil || profile == nil {
			return
		}
		a.post(func() {
			if gen == a.qq.gen {
				a.applyQQProfile(profile)
			}
		})
	}()
}

func (a *app) applyQQProfile(profile *qqmusic.Profile) {
	if profile.Nickname != "" {
		a.qq.nickname = profile.Nickname
	}
	if profile.AvatarURL != "" {
		a.qq.avatar = profile.AvatarURL
	}
	if a.qql.uid != profile.UserID {
		wasPersonal := a.qql.uid != 0 && a.currentPersonalOnlinePlaylist(browseQQ)
		// Changing identity invalidates every earlier collection ticket,
		// and MUST release its loading gate before advancing the version.
		a.qql.invalidateLibrary(true)
		if a.qql.readCancel != nil {
			a.qql.readCancel()
		}
		a.qql.accountVersion++
		a.qql.availability = nil
		a.qql.membership = qqmusic.MembershipUnknown
		if a.win != nil {
			version := a.qql.accountVersion
			go func() {
				level, err := qqmusic.UserMembership()
				if err == nil {
					a.post(func() {
						if version == a.qql.accountVersion {
							a.qql.membership = level
						}
					})
				}
			}()
		}
		a.qql.request++
		a.qql.playlistCache = nil
		a.qql.playlistLoading = playlistLoadingState{}
		a.qql.renderedTracks = nil
		a.qql.likes = nil
		a.qql.daily = qqDailyRecommendations{}
		a.qql.home = qqHomeBrowse{deck: qqDiscovery{tab: a.qql.home.deck.tab}}
		a.qql.collection, a.qql.artist = nil, nil
		a.qql.uid = profile.UserID
		if wasPersonal {
			a.qql.tracks, a.qql.tracksIn = nil, false
			a.show(browseLanding(browseQQ))
		} else if a.win != nil && a.route.page == pageQQPlaylist {
			a.qql.tracks, a.qql.tracksIn = nil, false
			a.startQQPlaylist(qqmusic.Playlist{ID: a.route.id, Name: "QQ 音乐歌单"}, true)
		}
	}
	qqName = a.qq.qqDisplayName()
	a.qq.verified = true
	if a.qq.step == 2 {
		a.qq.err = ""
	}
	a.qql.libraryNeedsLogin = false
	if a.pl.Radio() == qqFMRadio {
		a.pl.AttachRadio(qqFMRadio, a.qqFMFeed(false))
	}
}
