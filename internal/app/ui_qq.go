package app

import (
	"bytes"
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
	step     int
	nickname string
	avatar   string
	err      string
	gen      int
	busy     bool
}

// qqSignedIn tells whether QQ Music's session was restored or made here.
func (a *app) qqSignedIn() bool { return qqName != "" }

// qqName is who signed in to QQ Music, empty when nobody has.
var qqName string

// openQQLogin asks QQ Music for a code and polls it until it is scanned.
func (a *app) openQQLogin() {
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
		done := false
		a.post(func() {
			if gen != a.qq.gen {
				done = true
				return
			}
			switch {
			case err != nil:
				a.qq.err = qqmusic.LoginErrorMessage(err)
				done = true
			case code == 803:
				a.qql.availability = nil
				a.qql.membership = qqmusic.MembershipUnknown
				a.qq.step = 2
				if nickname != "" {
					a.qq.nickname = nickname
				}
				a.qq.avatar = avatar
				qqName = a.qq.nickname
				if qqName == "" {
					qqName = "QQ 音乐用户"
				}
				a.qq.busy = true
				go func() {
					if err := qqmusic.SaveSession(); err != nil {
						log.Printf("qq: 会话保存失败：%v", err)
					}
					profile, _ := qqmusic.Account()
					a.post(func() {
						if gen != a.qq.gen {
							return
						}
						a.qq.busy = false
						if profile != nil {
							a.applyQQProfile(profile)
						}
					})
				}()
				done = true
			case code == 802:
				a.qq.step = 1
			case code == 800 || code == 801:
				// Still waiting: 801, or a code just made.
			default:
				if code != 0 && code != 801 {
					a.qq.err = "二维码已失效，请刷新"
					done = true
				}
			}
		})
		if done {
			return
		}
	}
}

func (a *app) askQQSignOut() {
	a.signingOutQQ, a.signingOut = true, true
	a.redraw()
}

func (a *app) signOutQQ() {
	private := a.qql.openPrivate
	if a.pl.Radio() == qqFMRadio || a.radioStarting == qqFMRadio {
		a.exitRadio()
	}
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
		case q.step == 2:
			title, sub = "登录成功", "欢迎回来，"+q.qqDisplayName()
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
					if pillButton(c.Key("qq-refresh"), iconRefresh, "刷新二维码", p.accent, p.onAccent).Clicked() {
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
	if isolatedProfile {
		return
	}
	gen := a.qq.gen
	go func() {
		ok, err := qqmusic.RestoreSession()
		if err != nil || !ok {
			return
		}
		profile, err := qqmusic.Account()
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
		if a.win != nil && a.route.page == pageQQPlaylist {
			a.qql.tracks, a.qql.tracksIn = nil, false
			a.startQQPlaylist(qqmusic.Playlist{ID: a.route.id, Name: "QQ 音乐歌单"}, true)
		}
	}
	qqName = a.qq.qqDisplayName()
	if a.pl.Radio() == qqFMRadio {
		a.pl.AttachRadio(qqFMRadio, a.qqFMFeed(false))
	}
}
