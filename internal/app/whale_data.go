package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"netease-music-mygo/internal/whale"
)

var candidateData, candidateProfile string

func prepareWhaleData() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if isolatedProfile {
		candidateData = filepath.Join(os.Getenv("CLOUDY_MCP_PROFILE"), "播放器资料")
	} else {
		config, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		candidateData = filepath.Join(config, "DeepSeek", "小鲸鱼播放器")
	}
	profiles := filepath.Join(candidateData, "曲库")
	name := "迁移副本"
	if data, err := os.ReadFile(filepath.Join(candidateData, "active-profile.txt")); err == nil {
		value := strings.TrimSpace(string(data))
		if filepath.IsLocal(value) && filepath.Base(value) == value && strings.HasPrefix(value, "恢复-") {
			name = value
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	candidateProfile = filepath.Join(profiles, name)
	if err := os.MkdirAll(filepath.Join(candidateProfile, "Profile", "Library"), 0700); err != nil {
		return err
	}
	if !filepath.IsAbs(os.Getenv("CLOUDY_RESOURCES")) {
		mygo.App.SetPath(mygo.PathResources, filepath.Dir(exe))
	}
	if isolatedProfile {
		return nil
	}
	for key, path := range map[mygo.PathName]string{
		mygo.PathUserData: filepath.Join(candidateProfile, "Native"),
		mygo.PathCache:    filepath.Join(candidateData, "缓存"),
		mygo.PathLogs:     filepath.Join(candidateData, "日志"),
	} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return err
		}
		mygo.App.SetPath(key, path)
	}
	return nil
}

func whaleSourceLicense() (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	license := filepath.Join(filepath.Dir(filepath.Dir(exe)), "源码", "LICENSE")
	info, err := os.Stat(license)
	return license, err == nil && info.Mode().IsRegular()
}

func (a *app) whaleDataSettings(k *settingsKit) {
	k.group("资料", func() {
		k.row("备份资料", "备份歌曲、歌单、统计和本机偏好", func() {
			if k.button("data-backup", "保存备份…", nil, a.wh.dataBusy, false).Clicked() {
				a.whaleDataJob("backup")
			}
		})
		k.row("恢复资料", "在新目录核验备份，重启后启用恢复的资料", func() {
			if k.button("data-restore", "选择备份…", nil, a.wh.dataBusy, false).Clicked() {
				a.whaleDataJob("restore")
			}
		})
		k.row("迁移资料副本", "读取含有 Profile 的资料副本，重启后启用", func() {
			if k.button("data-migrate", "选择资料副本…", nil, a.wh.dataBusy, false).Clicked() {
				a.whaleDataJob("migrate")
			}
		})
		if filepath.Base(candidateProfile) != "迁移副本" {
			k.row("切回起始副本", "重启后使用验证版最初的资料", func() {
				if k.button("data-reset-pointer", "切回…", nil, a.wh.dataBusy, false).Clicked() {
					err := writeFileAtomic(filepath.Join(candidateData, "active-profile.txt"), []byte("迁移副本"), 0600)
					if err == nil {
						a.say("whale-data", "重启播放器后切回起始副本")
					} else {
						a.say("whale-data", err.Error())
					}
				}
			})
		}
	})
}

func (a *app) whaleDataJob(operation string) {
	if a.wh.dataBusy || a.win == nil {
		return
	}
	title := "选择备份保存位置"
	switch operation {
	case "restore":
		title = "选择含有 snapshot.json 的备份文件夹"
	case "migrate":
		title = "选择含有 Profile 的资料副本"
	}
	if operation == "backup" {
		a.sampleWhaleListening()
		a.saveWhaleListening()
		a.saveSession()
	}
	a.wh.dataBusy = true
	win, profile, root := a.win, candidateProfile, candidateData
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: title, Directory: true, CreateDirectories: operation == "backup"})
		message := ""
		if err == nil && len(dirs) > 0 {
			stamp := time.Now().Format("20060102-150405.000000")
			if operation == "backup" {
				var report whale.Snapshot
				report, err = whale.CreateSnapshot(profile, filepath.Join(dirs[0], "小鲸鱼备份-"+stamp))
				message = fmt.Sprintf("备份完成 · %d 首歌曲", report.Songs)
			} else {
				name := "恢复-" + stamp
				destination := filepath.Join(root, "曲库", name)
				var report whale.Snapshot
				if operation == "migrate" {
					report, err = whale.MigrateSnapshot(dirs[0], destination)
				} else {
					report, err = whale.RestoreSnapshot(dirs[0], destination)
				}
				if err == nil {
					err = writeFileAtomic(filepath.Join(root, "active-profile.txt"), []byte(name), 0600)
				}
				message = fmt.Sprintf("已核验 %d 首歌曲，重启播放器后启用", report.Songs)
			}
		}
		a.post(func() {
			a.wh.dataBusy = false
			if err != nil {
				a.say("whale-data", err.Error())
			} else if message != "" {
				a.say("whale-data", message)
			}
		})
	}()
}
