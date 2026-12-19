package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

type biliFavoriteState struct {
	open, create, busy, private bool
	name, query, err            string
	target                      int64
	tracks                      []netease.Track
}

func (a *app) setBiliFolderCover(id int64, cover string) {
	if cover == "" {
		return
	}
	for i := range a.bili.folders {
		if a.bili.folders[i].ID == id {
			a.bili.folders[i].Cover = cover
		}
	}
	if a.bili.openID == id {
		a.bili.openCover = cover
	}
}

func (a *app) loadBiliFolderCovers(account, request uint64) {
	l := &a.bili
	client := l.client
	var folders []bilibili.Folder
	for _, hidden := range []bool{false, true} {
		for _, folder := range l.folders {
			if a.settings.sidebarPlaylistHidden(a.biliSidebarRef(folder.ID, folder.Name)) == hidden {
				folders = append(folders, folder)
			}
		}
	}
	if l.coverCancel != nil {
		l.coverCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	l.coverCancel = cancel
	go func() {
		defer cancel()
		jobs := make(chan bilibili.Folder, len(folders))
		for _, f := range folders {
			if f.Cover == "" {
				jobs <- f
			}
		}
		close(jobs)
		var workers sync.WaitGroup
		for i := 0; i < 3; i++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				for folder := range jobs {
					if ctx.Err() != nil {
						return
					}
					cover := client.FolderCover(ctx, folder.ID, folder.Count)
					if cover != "" {
						a.post(func() {
							if l.accountVersion == account && l.folderRequest == request {
								a.setBiliFolderCover(folder.ID, cover)
							}
						})
					}
				}
			}()
		}
		workers.Wait()
	}()
}

func (a *app) newBiliFolder(tracks []netease.Track) {
	if a.bili.favorite.busy {
		return
	}
	a.openBiliFavorites(tracks)
	if a.bili.favorite.open {
		a.bili.favorite.create, a.bili.favorite.private = true, true
	}
}

func (a *app) openBiliFavorites(tracks []netease.Track) {
	a.initBili()
	l := &a.bili
	if !l.profile.LoggedIn {
		a.openBiliLogin()
		return
	}
	if l.favorite.busy {
		return
	}
	l.favorite = biliFavoriteState{open: true, tracks: append([]netease.Track(nil), tracks...)}
	a.loadBiliFolders()
}

func (a *app) refreshBiliFavorites(id int64) {
	l := &a.bili
	l.folderRequest++
	l.loaded, l.loading, l.err = false, false, ""
	a.loadBiliFolders()
	if a.route.page == pageBiliFolder && a.route.id == id {
		a.loadBiliFolder(id)
	}
}

func (a *app) submitBiliFavorite() {
	l, d := &a.bili, &a.bili.favorite
	if d.busy || !l.profile.LoggedIn || (!d.create && d.target <= 0) {
		return
	}
	name := strings.TrimSpace(d.name)
	if d.create && (name == "" || utf8.RuneCountInString(name) > 20) {
		d.err = "收藏夹名称请填写 1 至 20 个字"
		return
	}
	if !d.create {
		found := false
		for _, f := range l.folders {
			if f.ID == d.target {
				found = true
			}
		}
		if !found {
			d.err = "请选择当前账号的收藏夹"
			return
		}
	}
	client, account := l.client, l.accountVersion
	create, private, target := d.create, d.private, d.target
	tracks := append([]netease.Track(nil), d.tracks...)
	d.busy, d.err = true, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var created bilibili.Folder
		var err error
		if create {
			created, err = client.CreateFolder(ctx, name, private)
			target = created.ID
		}
		added := 0
		if err == nil {
			for _, track := range tracks {
				err = client.AddFavorite(ctx, track.BiliBVID, target)
				var api *bilibili.APIError
				if errors.As(err, &api) && api.Code == 11201 {
					err = nil
				}
				if err != nil {
					break
				}
				added++
			}
		}
		a.post(func() { a.finishBiliFavorite(account, created, target, tracks, added, err) })
	}()
}

// A created folder is retained on partial failure, so retry only adds the remaining videos.
func (a *app) finishBiliFavorite(account uint64, created bilibili.Folder, target int64, tracks []netease.Track, added int, err error) {
	l, d := &a.bili, &a.bili.favorite
	if account != l.accountVersion {
		return
	}
	d.busy = false
	if created.ID > 0 {
		found := false
		for i := range l.folders {
			if l.folders[i].ID == created.ID {
				l.folders[i] = created
				found = true
				break
			}
		}
		if !found {
			l.folders = append(l.folders, created)
		}
		d.create, d.target, d.query = false, created.ID, ""
	}
	if err != nil {
		d.tracks = tracks[added:]
		d.err = err.Error()
		if created.ID > 0 {
			d.err = "收藏夹已创建；添加稿件失败：" + d.err
		}
		if added > 0 {
			d.err = fmt.Sprintf("已同步 %d 条，其余可重试：", added) + d.err
		}
		if !d.open {
			a.say("bili-favorite", d.err)
		}
		if created.ID > 0 || added > 0 {
			a.refreshBiliFavorites(target)
		}
		return
	}
	d.open = false
	a.refreshBiliFavorites(target)
	if created.ID > 0 {
		a.openBiliFolder(created)
	}
	message := "收藏夹已创建并同步到 B 站"
	if len(tracks) > 0 {
		message = fmt.Sprintf("已将 %d 条稿件添加到 B 站收藏夹", added)
	}
	a.say("bili-favorite", message)
}

func (a *app) biliFavoriteDialog(c *ui.Context) {
	l, d := &a.bili, &a.bili.favorite
	a.dialog(c, "bili-favorite", .35, &d.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(440).TextColor(a.inkOn(false).text)
		ink := a.inkOn(false)
		title, sub, action := "添加到 B 站收藏夹", fmt.Sprintf("选中的 %d 条稿件将同步到 B 站", len(d.tracks)), "添加并同步"
		if d.create {
			title, sub, action = "新建 B 站收藏夹", "创建后同步到当前 B 站账号", "创建并同步"
		}
		if d.busy {
			action = "正在同步…"
		}
		dialogHeader(c, ink, title, sub, func() { d.open = false })
		ui.Column(c).Padding(0, 28).Gap(10).Children(func() {
			if d.create {
				in := ui.TextInput(c.Key("bili-folder-name"), &d.name).Placeholder("收藏夹名称（最多 20 字）").Label("收藏夹名称").AutoFocus().Disabled(d.busy)
				if in.Submitted() {
					a.submitBiliFavorite()
				}
				label := "私密收藏夹"
				if !d.private {
					label = "公开收藏夹"
				}
				if settingButton(c.Key("bili-folder-privacy"), ink, label, iconLock, d.busy, false).Clicked() {
					d.private = !d.private
				}
			} else {
				ui.TextInput(c.Key("bili-folder-search"), &d.query).Placeholder("搜索收藏夹").Label("搜索收藏夹").Disabled(d.busy)
				if settingButton(c.Key("bili-folder-create"), ink, "新建收藏夹…", iconPlus, d.busy, false).Clicked() {
					d.create, d.private, d.err = true, true, ""
				}
				ui.Scroll(c.Key("bili-folder-pick")).Height(240).Children(func() {
					ui.Column(c).Gap(4).Children(func() {
						for _, folder := range l.folders {
							if !strings.Contains(strings.ToLower(folder.Name), strings.ToLower(strings.TrimSpace(d.query))) {
								continue
							}
							row := ui.ButtonBase(c.Key(folder.ID)).Label(folder.Name).Height(46).Gap(10).Padding(0, 10).AlignItems(ui.Center).Radius(10).Disabled(d.busy)
							if d.target == folder.ID {
								row.Background(a.pal.accent.Alpha(.12))
							} else if row.Hovered() {
								row.Background(a.pal.hover)
							}
							row.Children(func() {
								a.cover(c, folder.Cover, 80, 30, 6)
								ui.Text(c, folder.Name).Grow(1)
								if d.target == folder.ID {
									ui.Text(c, "✓").TextColor(a.pal.accent)
								}
							})
							if row.Clicked() {
								d.target = folder.ID
							}
						}
						if l.loading {
							ui.Text(c, "正在读取收藏夹…").TextColor(ink.muted)
						}
						if l.err != "" {
							ui.Text(c, l.err).FontSize(12).TextColor(ink.muted)
							if ui.Button(c, "重试读取收藏夹").Clicked() {
								l.err = ""
								a.loadBiliFolders()
							}
						}
					})
				})
			}
			if d.err != "" {
				ui.Text(c, d.err).FontSize(12).TextColor(ink.muted).LineHeight(1.4)
			}
		})
		dialogFooter(c, func() {
			if settingButton(c.Key("bili-favorite-cancel"), ink, "取消", nil, false, false).Clicked() {
				d.open = false
			}
			disabled := d.busy || (!d.create && (d.target <= 0 || len(d.tracks) == 0)) || (d.create && (strings.TrimSpace(d.name) == "" || utf8.RuneCountInString(strings.TrimSpace(d.name)) > 20))
			if primaryButton(c.Key("bili-favorite-submit"), action, nil, a.pal, disabled).Clicked() {
				a.submitBiliFavorite()
			}
		})
	})
}
