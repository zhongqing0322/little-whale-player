package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/releasecheck"
)

type whaleUpdateState struct {
	stop                               context.CancelFunc
	open, checking, checked, available bool
	release                            releasecheck.Release
	err                                string
}

var checkWhaleRelease = func(ctx context.Context, version string) (releasecheck.Release, bool, error) {
	return releasecheck.Check(ctx, &http.Client{Timeout: 20 * time.Second}, releasecheck.Endpoint, version)
}

func whaleUpdateDue(disabled bool, checked int64, now time.Time) bool {
	return !disabled && (checked <= 0 || now.Unix() < checked || now.Sub(time.Unix(checked, 0)) >= 24*time.Hour)
}

func (a *app) startWhaleUpdates() {
	if isolatedProfile {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.whaleUpdate.stop = cancel
	go func() {
		timer := time.NewTimer(12 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			a.post(func() {
				if !a.quitting && whaleUpdateDue(a.settings.DisableWhaleUpdateChecks, a.settings.WhaleUpdateChecked, time.Now()) {
					a.checkWhaleUpdates(true)
				}
			})
			timer.Reset(time.Hour)
		}
	}()
}

func (a *app) checkWhaleUpdates(auto bool) {
	u := &a.whaleUpdate
	if !auto {
		u.open = true
	}
	if u.checking {
		return
	}
	u.checking, u.err = true, ""
	version := appVersion()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		release, available, err := checkWhaleRelease(ctx, version)
		a.post(func() {
			u.checking, u.checked, u.available = false, true, available
			u.release = release
			if err != nil {
				u.err = err.Error()
			} else {
				a.settings.WhaleUpdateChecked = time.Now().Unix()
				a.settings.save()
			}
			if auto && available && !a.settings.DisableWhaleUpdateChecks {
				u.open = true
			}
			a.redraw()
		})
	}()
}

func (a *app) whaleUpdateSettings(k *settingsKit) {
	k.group("软件更新", func() {
		k.row("自动检查更新", "启动后在后台检查正式版，有更新时提醒", func() {
			on := !a.settings.DisableWhaleUpdateChecks
			k.toggle("whale-auto-update", "自动检查更新", &on, false, func() { a.settings.DisableWhaleUpdateChecks = !on })
		})
		desc, label := "从 Whale 的 GitHub 发布页获取更新信息", "立即检查"
		if a.whaleUpdate.checking {
			label = "正在检查…"
		}
		if a.settings.WhaleUpdateChecked > 0 {
			desc = "上次检查：" + time.Unix(a.settings.WhaleUpdateChecked, 0).Format("2006-01-02 15:04")
		}
		k.row("检查新版本", desc, func() {
			if k.button("whale-check-update", label, iconRefresh, a.whaleUpdate.checking, false).Clicked() {
				a.checkWhaleUpdates(false)
			}
		})
	})
}

func (a *app) whaleUpdateDialog(c *ui.Context) {
	u := &a.whaleUpdate
	a.dialog(c, "whale-release", .35, &u.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(460)
		ink := a.inkOn(false)
		title, sub := "暂未发现更新的正式版本", "当前版本 "+appVersion()
		switch {
		case u.checking:
			title = "正在检查更新"
		case u.err != "":
			title, sub = "暂时无法检查更新", u.err
		case u.available:
			title = "发现新版本 " + strings.TrimPrefix(u.release.Tag, "v")
		}
		dialogHeader(c, ink, title, sub, func() { u.open = false })
		if !u.checking && u.available && u.err == "" {
			ui.Column(c).Padding(0, 28).Children(func() { a.notesBox(c, u.release.Tag, u.release.Notes, ink) })
		}
		dialogFooter(c, func() {
			if settingButton(c.Key("whale-update-close"), ink, "关闭", nil, false, false).Clicked() {
				u.open = false
			}
			if u.checking {
				return
			}
			label, url := "查看发布记录", releasecheck.LatestURL
			if u.available && u.err == "" {
				label, url = "前往下载新版", u.release.URL()
			}
			if primaryButton(c.Key("whale-update-download"), label, iconExternal, a.pal, false).Clicked() {
				openLink(url)
			}
		})
	})
}
