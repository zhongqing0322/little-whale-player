package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/whale"
	"rsc.io/qr"
)

type biliMusicState struct {
	history                 biliHistorySync
	initialized             bool
	client                  *bilibili.Client
	profile                 bilibili.Profile
	folders                 []bilibili.Folder
	collapsed               bool
	loaded, loading         bool
	err                     string
	accountVersion          uint64
	folderRequest           uint64
	favorite                biliFavoriteState
	query                   string
	search                  []netease.Track
	searching, searchLoaded bool
	searchErr               string
	searchPage, total       int
	searchQuery             string
	searchOrder             int
	searchVersion           uint64
	openID                  int64
	openName, openCover     string
	tracks                  []netease.Track
	tracksLoaded            bool
	tracksLoading           bool
	folderTotal             int
	folderCache             map[int64]biliFolderSnapshot
	progress                playlistLoadingState
	trackErr                string
	request                 uint64
	readCancel              context.CancelFunc
	coverCancel             context.CancelFunc
	login                   biliLoginState
}
type biliLoginState struct {
	open        bool
	gen         uint64
	code        *qr.Code
	status, err string
	cancel      context.CancelFunc
}

var biliCredentialPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	return filepath.Join(dir, "bilibili-session.json"), err
}

func readBiliCredential() (bilibili.Session, error) {
	var s bilibili.Session
	var raw []byte
	var err error
	if mygo.IsDev() {
		var path string
		path, err = biliCredentialPath()
		if err == nil {
			raw, err = os.ReadFile(path)
		}
	} else {
		raw, err = mygo.Secrets.Get("little-whale-bilibili")
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	return s, err
}
func saveBiliCredential(s bilibili.Session) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if !mygo.IsDev() {
		return mygo.Secrets.Set("little-whale-bilibili", raw)
	}
	path, err := biliCredentialPath()
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0600)
}
func deleteBiliCredential() error {
	if !mygo.IsDev() {
		err := mygo.Secrets.Delete("little-whale-bilibili")
		if errors.Is(err, mygo.ErrSecretNotFound) {
			return nil
		}
		return err
	}
	path, err := biliCredentialPath()
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func (a *app) initBili() {
	l := &a.bili
	if l.initialized {
		return
	}
	l.initialized = true
	l.client = bilibili.Default
	if session, err := readBiliCredential(); err == nil && session.UID > 0 && len(session.Cookies) > 0 {
		l.client.Restore(session)
		l.profile = bilibili.Profile{Name: session.Name, UID: session.UID, Face: session.Face, LoggedIn: true}
	}
}
func (a *app) saveBiliSession() {
	s := a.bili.client.Session()
	s.Name, s.UID = a.bili.profile.Name, a.bili.profile.UID
	s.Face = a.bili.profile.Face
	if err := saveBiliCredential(s); err != nil {
		a.say("bili-save", "登录成功，但 bilibili 登录状态未能保存")
	}
}

func (a *app) openBiliLogin() {
	a.initBili()
	l := &a.bili
	if l.login.cancel != nil {
		l.login.cancel()
	}
	gen := l.login.gen + 1
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	l.login = biliLoginState{open: true, gen: gen, cancel: cancel, status: "正在获取二维码…"}
	go func() {
		defer cancel()
		client := bilibili.New()
		v, err := client.BeginLogin(ctx)
		var code *qr.Code
		if err == nil {
			code, err = qr.Encode(v.URL, qr.M)
		}
		a.post(func() {
			if l.login.gen != gen || !l.login.open {
				return
			}
			if err != nil {
				l.login.err = err.Error()
				return
			}
			l.login.code = code
			l.login.status = "用 bilibili 手机端扫码，并确认登录"
		})
		if err != nil {
			return
		}
		for {
			select {
			case <-ctx.Done():
				a.biliLoginError(gen, "二维码已过期，请刷新")
				return
			case <-time.After(2 * time.Second):
			}
			state, err := client.PollLogin(ctx, v.Key)
			if err != nil {
				a.biliLoginError(gen, err.Error())
				return
			}
			switch state {
			case 0:
				profile, err := client.Account(ctx)
				if err != nil || !profile.LoggedIn {
					a.biliLoginError(gen, "bilibili 账号信息读取失败，请重试")
					return
				}
				a.post(func() {
					if l.login.gen != gen || !l.login.open {
						return
					}
					l.history.stop()
					l.client.Restore(client.Session())
					l.profile = profile
					l.login.open = false
					l.accountVersion++
					l.request++
					if l.readCancel != nil {
						l.readCancel()
					}
					l.folders, l.tracks = nil, nil
					l.folderCache = nil
					if a.route.page == pageBiliFolder {
						a.open(route{page: pageBilibili})
					}
					l.loaded = false
					l.loading = false
					l.err = ""
					a.saveBiliSession()
					a.loadBiliFolders()
					a.say("bili-login", "已登录 bilibili")
				})
				return
			case 86038:
				a.biliLoginError(gen, "二维码已过期，请刷新")
				return
			case 86090:
				a.post(func() {
					if l.login.gen == gen && l.login.open {
						l.login.status = "扫描成功，请在手机上确认"
					}
				})
			}
		}
	}()
}
func (a *app) biliLoginError(gen uint64, message string) {
	a.post(func() {
		if a.bili.login.gen == gen && a.bili.login.open {
			a.bili.login.err = message
		}
	})
}
func (a *app) biliLoginDialog(c *ui.Context) {
	q := &a.bili.login
	if !q.open {
		if q.cancel != nil {
			q.cancel()
			q.cancel = nil
		}
		return
	}
	p := a.pal
	a.dialog(c, "bili-login", 0.35, &q.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(340).Padding(28, 28, 26, 28).Gap(6).AlignItems(ui.Center)
		ui.Text(c, "登录 bilibili").FontSize(20).FontWeight(700)
		sub := q.status
		if q.err != "" {
			sub = q.err
		}
		ui.Text(c, sub).FontSize(13).TextColor(p.muted).TextAlign(ui.Center).Margin(0, 0, 14, 0)
		ui.Box(c.Key("bili-qr")).Size(212, 212).Radius(14).Background(white).Border(1, p.hairline).Label("bilibili 登录二维码").Children(func() {
			if q.code != nil {
				opacity := float32(1)
				if q.err != "" {
					opacity = 0.12
				}
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Opacity(opacity).Draw(func(pt *ui.Painter, r ui.Rect) { drawQR(pt, r, q.code, 14) })
			} else if q.err == "" {
				s := shimmer{base: ui.RGBA(0, 0, 0, 0.08), sheen: ui.RGBA(0, 0, 0, 0.03)}.in(c)
				qrSkeleton(c, s, 14).Absolute().Top(0).Left(0).Right(0).Bottom(0)
			}
			if q.err != "" {
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Children(func() {
					if pillButton(c.Key("bili-refresh"), iconRefresh, "刷新二维码", p.accent, p.onAccent).Clicked() {
						a.openBiliLogin()
					}
				})
			}
		})
		ui.Text(c, "登录后，你的收藏夹将在左侧显示").FontSize(11.5).TextColor(p.faint).Margin(16, 0, 0, 0)
	})
}

func (a *app) signOutBili() {
	a.initBili()
	l := &a.bili
	if err := deleteBiliCredential(); err != nil {
		a.say("bili-logout", "登录状态未能清除，请重试")
		return
	}
	if l.login.cancel != nil {
		l.login.cancel()
	}
	if l.readCancel != nil {
		l.readCancel()
	}
	if l.coverCancel != nil {
		l.coverCancel()
	}
	l.login.gen++
	l.login.open = false
	l.request++
	l.accountVersion++
	l.searchVersion++
	l.searchQuery = ""
	l.history.stop()
	l.client.Logout()
	l.profile = bilibili.Profile{}
	l.favorite = biliFavoriteState{}
	l.folders = nil
	l.folderCache = nil
	l.tracks, l.tracksLoading = nil, false
	l.loaded, l.loading = false, false
	l.err = ""
	l.searching = false
	if a.route.page == pageBiliFolder {
		a.open(route{page: pageBilibili})
		l.tracks = nil
	}
	a.say("bili-logout", "已退出 bilibili 账号")
}
func (a *app) loadBiliFolders() {
	// A first frame can be built before NewWindow returns. Do not start a
	// request whose completion would be dropped by post without a window.
	if a.win == nil {
		return
	}
	a.initBili()
	l := &a.bili
	if !l.profile.LoggedIn || l.loaded || l.loading || l.err != "" {
		return
	}
	l.loading = true
	l.folderRequest++
	request := l.folderRequest
	version := l.accountVersion
	client := l.client
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		profile, err := client.Account(ctx)
		var folders []bilibili.Folder
		if err == nil && profile.LoggedIn {
			folders, err = client.Folders(ctx, profile.UID)
		} else if err == nil {
			err = errors.New("bilibili 登录已失效，请重新扫码登录")
		}
		a.post(func() {
			if version != l.accountVersion || request != l.folderRequest {
				return
			}
			l.loading = false
			if profile.LoggedIn {
				l.profile = profile
				a.saveBiliSession()
			}
			if err != nil {
				l.err = err.Error()
				var api *bilibili.APIError
				if errors.As(err, &api) && api.Code == -101 {
					l.profile = bilibili.Profile{}
					l.folders = nil
					l.client.Logout()
				}
				return
			}
			l.profile = profile
			l.folders, l.loaded = folders, true
			a.finishBiliBookEntry()
			if !l.tracksLoading {
				a.loadBiliFolderCovers(version, request)
			}
		})
	}()
}
func (a *app) biliSidebar(c *ui.Context, title string) {
	a.initBili()
	l := &a.bili
	if !l.profile.LoggedIn {
		return
	}
	a.loadBiliFolders()
	a.sidebarPlaylistHeader(c, title, &l.collapsed, func() { a.newBiliFolder(nil) }, "新建收藏夹")
	if l.collapsed {
		return
	}
	rows := ui.Column(c.Key(title + "-rows")).Gap(sidePlaylistGap)
	if a.motion > motionOff {
		rows.Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}})
	}
	rows.Children(func() {
		if l.err != "" {
			if ui.Button(c.Key("bili-folder-retry"), "重试收藏夹").Clicked() {
				l.err = ""
				a.loadBiliFolders()
			}
			return
		}
		if len(l.folders) == 0 {
			message := "暂无收藏夹"
			if l.loading {
				message = "正在读取…"
			}
			ui.Text(c, message).FontSize(11.5).TextColor(a.pal.faint).Padding(6, 10)
		}
		for _, entry := range l.folders {
			folder := entry
			if a.settings.sidebarPlaylistHidden(a.biliSidebarRef(folder.ID, folder.Name)) {
				continue
			}
			selected := a.route.page == pageBiliFolder && a.route.id == folder.ID && !a.nowPlaying
			button := a.sidebarPlaylistButton(c.Key(folder.ID), folder.Name, folder.Cover, selected, false)
			a.contextMenu(button, false, func() [][]menuAction {
				return [][]menuAction{{a.sidebarPlaylistVisibilityAction(a.biliSidebarRef(folder.ID, folder.Name))}}
			}, nil)
			if button.Clicked() {
				a.openBiliFolder(folder)
			}
		}
	})
}
func (a *app) openBiliFolder(folder bilibili.Folder) {
	a.bili.openName, a.bili.openCover = folder.Name, folder.Cover
	a.open(route{page: pageBiliFolder, id: folder.ID})
}
func (a *app) loadBiliFolder(id int64) {
	a.initBili()
	l := &a.bili
	if l.openID == id && l.tracksLoaded {
		if _, ok := l.folderCache[id]; !ok {
			if l.folderCache == nil {
				l.folderCache = make(map[int64]biliFolderSnapshot)
			}
			l.folderCache[id] = biliFolderSnapshot{info: bilibili.Folder{ID: id, Name: l.openName, Cover: l.openCover, Count: l.folderTotal}, tracks: l.tracks, complete: !l.tracksLoading, nextPage: 1}
		}
	}
	if l.readCancel != nil {
		l.readCancel()
	}
	l.request++
	request, account := l.request, l.accountVersion
	l.openID = id
	l.tracks, l.tracksLoaded, l.tracksLoading, l.trackErr, l.folderTotal = nil, false, false, "", 0
	info := bilibili.Folder{ID: id, Name: l.openName, Cover: l.openCover}
	for _, folder := range l.folders {
		if folder.ID == id {
			info = folder
			break
		}
	}
	l.openName, l.openCover, l.folderTotal = info.Name, info.Cover, info.Count
	seed := biliFolderSnapshot{info: info, nextPage: 1}
	l.progress = playlistLoadingState{total: info.Count}
	if cached, ok := l.folderCache[id]; ok {
		cached.usedAt = time.Now()
		a.applyBiliFolderSnapshot(account, request, id, cached)
		if time.Since(cached.savedAt) < biliFolderCacheAge {
			seed = cached
			if seed.complete {
				return
			}
		}
	}
	l.progress = playlistLoadingState{loading: true, refreshing: l.tracksLoaded, total: l.folderTotal, received: len(l.tracks)}
	// Visible contents take priority over optional sidebar cover lookups.
	if l.coverCancel != nil {
		l.coverCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	l.readCancel, l.tracksLoading = cancel, true
	client := l.client
	post := a.postQuiet(func() bool { return a.route.page == pageBiliFolder && a.route.id == id })
	go func() {
		defer cancel()
		err := readBiliFolderPages(ctx, client, id, seed, func(snapshot biliFolderSnapshot) {
			post(func() { a.applyBiliFolderSnapshot(account, request, id, snapshot) })
		})
		post(func() {
			if account != l.accountVersion || request != l.request || id != l.openID {
				return
			}
			l.tracksLoading = false
			l.progress.loading = false
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					l.trackErr = "读取超时，已保留读到的歌曲，请稍后继续"
				} else if !errors.Is(err, context.Canceled) {
					l.trackErr = err.Error()
				}
			}
			l.progress.err = l.trackErr
			if l.loaded && !client.CoolingDown() {
				a.loadBiliFolderCovers(account, l.folderRequest)
			}
		})
	}()
}
func biliTracks(videos []bilibili.SearchVideo) []netease.Track {
	out := make([]netease.Track, 0, len(videos))
	for _, v := range videos {
		id := bilibili.BVID(v.BVID)
		key := id
		if key == "" {
			if v.ID == 0 {
				continue
			}
			key = fmt.Sprintf("unavailable:%d", v.ID)
		}
		var seconds int64
		for _, part := range strings.Split(v.Duration, ":") {
			n, _ := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			seconds = seconds*60 + n
		}
		out = append(out, netease.Track{ID: whale.ID("bilibili:" + key), Provider: "bilibili", BiliBVID: id, BiliViews: v.Views, BiliPublished: v.Published, Name: v.Title, Artists: []netease.Artist{{Name: v.Artist}}, Album: netease.Album{PicURL: v.Cover}, Duration: seconds * 1000})
	}
	return out
}
func (a *app) biliFolderPage(c *ui.Context) {
	l := &a.bili
	state := l.progress
	state.loading, state.err = l.tracksLoading, l.trackErr
	if state.received == 0 && l.tracksLoaded {
		state.received = len(l.tracks)
	}
	meta := playlistProgressMeta(l.folderTotal, len(l.tracks), state)
	header := func(c *ui.Context) {
		a.playlistDetailHeader(c, "bilibili 收藏夹", l.openName, meta, "", func() {
			a.whaleListCover(c, fmt.Sprintf("bilibili:%d", a.route.id), l.openCover, a.whaleListCount(whale.SourceBilibili, strconv.FormatInt(a.route.id, 10)))
		}, func() {
			a.providerPlaylistControls(c, l.tracks, [][]menuAction{{{label: "刷新收藏夹", icon: iconRefresh, do: a.refreshBiliFolder}}}, nil)
		}, nil)
	}
	footer := func(c *ui.Context) {
		a.playlistLoadingFooter(c, state, "收藏夹", func() { a.loadBiliFolder(a.route.id) })
	}
	a.toolRows(c, l.tracks, true, header, footer)
}
func (a *app) openBiliSearch(query string) {
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}
	a.rememberSearch(query)
	a.dismissSuggestions()
	r := route{page: pageBilibili, query: query, kind: netease.SearchSongs}
	if a.route == r {
		a.searchBili(query, false)
	} else {
		a.open(r)
	}
}
func (a *app) searchBili(query string, more bool) {
	a.initBili()
	l := &a.bili
	if more && l.searching {
		return
	}
	l.searchVersion++
	version := l.searchVersion
	l.searching = true
	l.searchErr = ""
	if !more {
		if query != l.searchQuery {
			l.searchOrder = 0
		}
		l.searchQuery = query
		l.search = nil
		l.searchPage = 0
		l.searchLoaded = false
	}
	order := []string{"", "click", "pubdate"}[l.searchOrder]
	page := l.searchPage + 1
	client := l.client
	go func() {
		var videos []bilibili.SearchVideo
		var err error
		total := 0
		if id := bilibili.BVID(query); id != "" {
			var v bilibili.Video
			v, err = client.Video(context.Background(), id)
			if err == nil {
				videos = []bilibili.SearchVideo{{BVID: v.BVID, Title: v.Title, Artist: v.Owner.Name, Cover: v.Cover, Duration: fmt.Sprintf("%d:%02d", v.Duration/60, v.Duration%60)}}
				total = 1
			}
		} else {
			videos, total, err = client.SearchOrdered(context.Background(), query, page, order)
		}
		a.post(func() {
			if version != l.searchVersion {
				return
			}
			l.searching = false
			if err != nil {
				l.searchErr = err.Error()
				return
			}
			seen := make(map[int64]bool, len(l.search))
			for _, track := range l.search {
				seen[track.ID] = true
			}
			before := len(l.search)
			for _, track := range biliTracks(videos) {
				if !seen[track.ID] {
					l.search = append(l.search, track)
					seen[track.ID] = true
				}
			}
			l.searchPage, l.total, l.searchLoaded = page, max(total, len(l.search)), true
			if len(l.search) == before {
				l.total = len(l.search)
			}
		})
	}()
}
func (a *app) biliPage(c *ui.Context) {
	a.initBili()
	l := &a.bili
	if a.route.query != "" {
		r := a.route
		a.toolRows(c, l.search, true, func(c *ui.Context) { a.searchControls(c, r, l.searchLoaded, len(l.search) > 0, l.total) }, func(c *ui.Context) {
			if a.route != r || l.searchQuery != r.query {
				return
			}
			pg := paged{loaded: l.searchLoaded, loading: l.searching, err: l.searchErr, more: l.searchLoaded && len(l.search) < l.total}
			if pg.loading || pg.more || pg.err != "" {
				a.pageFoot(c, &pg, func() { a.searchBili(r.query, l.searchPage > 0) })
			} else if pg.loaded && len(l.search) == 0 {
				a.empty(c, "没有找到相关视频")
			}
		})
		return
	}
	if !l.profile.LoggedIn {
		if notice, ok := a.emptyLibraryLanding(); ok {
			a.classicLibraryLanding(c, notice)
			return
		}
		a.centered(c, "登录 bilibili 后查看收藏夹", func() { a.openSettingsAt(settingsAccount) })
		return
	}
	a.loadBiliFolders()
	if l.loaded && !l.loading && l.err == "" && len(l.folders) == 0 {
		if notice, ok := a.emptyLibraryLanding(); ok {
			a.classicLibraryLanding(c, notice)
			return
		}
	}
	a.scrollPage(c, func() {
		a.heading(c, "收藏夹", l.profile.Name)
		if l.err != "" {
			ui.Text(c, l.err).TextColor(a.pal.muted)
			if pillButton(c.Key("bili-retry"), iconRefresh, "重试", a.pal.accent, a.pal.onAccent).Clicked() {
				l.err = ""
				a.loadBiliFolders()
			}
			return
		}
		if l.loading {
			ui.Text(c, "正在读取收藏夹…").TextColor(a.pal.muted)
			return
		}
		fill, edge := a.cardColors()
		ui.Column(c).Radius(14).Background(fill).Border(1, edge).Clip().Children(func() {
			for _, entry := range l.folders {
				folder := entry
				row := ui.ButtonBase(c.Key(folder.ID)).Height(52).Padding(0, 14).Gap(12).AlignItems(ui.Center)
				if row.Hovered() {
					row.Background(a.pal.hover)
				}
				row.Children(func() {
					a.cover(c, folder.Cover, 80, 36, 6)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, folder.Name).FontSize(13).FontWeight(500)
						ui.Textf(c, "%d 个视频", folder.Count).FontSize(11.5).TextColor(a.pal.muted)
					})
				})
				if row.Clicked() {
					a.openBiliFolder(folder)
				}
			}
		})
		if len(l.folders) == 0 {
			a.empty(c, "这个 bilibili 账号还没有收藏夹")
		}
	})
}
