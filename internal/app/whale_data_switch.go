package app

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/whale"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type whaleDataSwitch struct {
	open                       bool
	name, current, target, err string
}

func dataSettingsRow(k *settingsKit, label, desc string, control func()) {
	k.row(label, desc, control)
	// Account settings use compact rows, whose descriptions otherwise disappear.
	if k.plain && !k.probe && !k.searching {
		ui.Text(k.c, desc).FontSize(12.5).TextColor(k.ink.muted).LineHeight(1.4).Padding(0, 20, 14, 20)
	}
}

func whaleDataSummary(profile string) (string, error) {
	info, err := os.Stat(filepath.Join(profile, "Profile", "Library"))
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("资料曲库目录不存在，不能切换")
	}
	if raw, e := os.ReadFile(filepath.Join(profile, "Profile", "catalog.json")); e == nil {
		var catalog map[string]json.RawMessage
		if json.Unmarshal(raw, &catalog) != nil {
			return "", fmt.Errorf("歌单资料无法核验")
		}
	}
	lib, err := whale.Load(filepath.Join(profile, "Profile"))
	if err != nil {
		return "", err
	}
	watched := 0
	if raw, e := os.ReadFile(filepath.Join(profile, "Native", "local-music.json")); e == nil {
		var tracks []json.RawMessage
		if json.Unmarshal(raw, &tracks) != nil {
			return "", fmt.Errorf("关联歌曲资料无法读取")
		}
		watched = len(tracks)
	}
	stats := whale.LoadStats(profile)
	if len(stats.Warnings) > 0 {
		return "", fmt.Errorf("统计资料无法完整核验，请先检查备份")
	}
	sum := stats.Summary(whale.Range{Source: "all"}, time.Now())
	minutes := int(sum.TotalMS / 60000)
	return fmt.Sprintf("本地歌曲 %d 首（导入 %d 首、关联文件夹 %d 首）\n本地歌单 %d 个 · 累计听歌 %d 小时 %d 分钟 · 听歌记录 %d 天", len(lib.Songs)+watched, len(lib.Songs), watched, len(lib.Catalog.Playlists), minutes/60, minutes%60, sum.ListenedDays), nil
}

func (a *app) prepareWhaleDataSwitch(name string) {
	if a.wh.dataBusy {
		return
	}
	if !filepath.IsLocal(name) || filepath.Base(name) != name || (name != "迁移副本" && !strings.HasPrefix(name, "恢复-")) {
		a.say("whale-data", "所选资料名称无效")
		return
	}
	a.sampleWhaleListening()
	a.saveWhaleListening()
	a.saveSession()
	a.wh.dataBusy = true
	current, target := candidateProfile, filepath.Join(candidateData, "曲库", name)
	go func() {
		before, err := whaleDataSummary(current)
		after := ""
		if err == nil {
			after, err = whaleDataSummary(target)
		}
		a.post(func() {
			a.wh.dataBusy = false
			if err != nil {
				a.say("whale-data", "无法核验资料，未切换："+err.Error())
				return
			}
			a.wh.dataSwitch = whaleDataSwitch{open: true, name: name, current: before, target: after}
		})
	}()
}

func (a *app) whaleDataSwitchDialog(c *ui.Context) {
	d := &a.wh.dataSwitch
	a.dialog(c, "whale-data-switch", .35, &d.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(570)
		dialogHeader(c, a.inkOn(false), "确认切换正在使用的资料", "这不是合并操作。重启后将显示目标资料的歌曲、歌单和统计。", func() {
			if !a.wh.dataBusy {
				d.open = false
			}
		})
		ui.Column(c).Padding(0, 24).Gap(12).Children(func() {
			ui.Text(c, "当前资料\n"+d.current).FontSize(13).LineHeight(1.5)
			ui.Text(c, "准备改用的资料\n"+d.target).FontSize(13).LineHeight(1.5)
			ui.Text(c, "切换后，当前这份资料的歌曲和听歌统计不会自动出现在目标资料中。原资料保留；确认后会先自动备份当前资料。取消不会改变资料指向。").FontSize(13).LineHeight(1.5)
			if d.err != "" {
				ui.Text(c, d.err).FontSize(12)
			}
		})
		dialogFooter(c, func() {
			if ui.Button(c.Key("cancel"), "取消，不切换").Disabled(a.wh.dataBusy).Clicked() {
				d.open = false
			}
			if primaryButton(c, "先备份，再切换", nil, a.pal, a.wh.dataBusy).Clicked() {
				a.confirmWhaleDataSwitch()
			}
		})
	})
}

func (a *app) confirmWhaleDataSwitch() {
	d := &a.wh.dataSwitch
	if !d.open || a.wh.dataBusy {
		return
	}
	a.sampleWhaleListening()
	a.saveWhaleListening()
	a.saveSession()
	a.wh.dataBusy = true
	name, root, profile := d.name, candidateData, candidateProfile
	go func() {
		stamp := time.Now().Format("20060102-150405.000000")
		_, err := whale.CreateSnapshot(profile, filepath.Join(root, "切换前备份", stamp))
		a.post(func() {
			a.wh.dataBusy = false
			if !d.open || d.name != name {
				return
			}
			if err == nil {
				err = writeFileAtomic(filepath.Join(root, "active-profile.txt"), []byte(name), 0600)
			}
			if err != nil {
				d.err = "未切换资料：" + err.Error()
				return
			}
			d.open = false
			a.say("whale-data", "当前资料已保存到资料目录的“切换前备份”；完全退出 Whale 再打开后，将使用目标资料")
		})
	}()
}
