package app

import "github.com/egoist/mygo/ui"

// libraryLandingNotice is the first-use or genuinely empty library state,
// not a search, loading indicator, error, or individual playlist's empty
// track list. Both presentations render the same card and invoke the real
// existing account / library actions.
type libraryLandingNotice struct {
	icon               *ui.SVG
	title, description string
	primary, secondary landingAction
	more               func(*ui.Context)
	moreCompact        func(*ui.Context)
}
type landingAction struct {
	label string
	do    func()
}

func (a *app) emptyLibraryLanding() (libraryLandingNotice, bool) {
	if a.route.query != "" || a.batch.on || a.pageCommentsOut() {
		return libraryLandingNotice{}, false
	}
	login := landingAction{"账号登录", func() { a.openSettingsAt(settingsAccount) }}
	notice := libraryLandingNotice{icon: iconNote}
	switch a.route.page {
	case pageQQ:
		if isQQCollection(a.route) {
			return libraryLandingNotice{}, false
		}
		if qqName == "" {
			notice.title, notice.primary = "登录 QQ 音乐后查看歌单", login
			if a.qql.libraryNeedsLogin && a.qql.err != "" {
				notice.description = a.qql.err
			}
		} else {
			notice.title = "还没有 QQ 音乐歌单"
			notice.primary = landingAction{"新建歌单", func() { a.editQQPlaylist(0, "") }}
		}
	case pageBilibili:
		if !a.bili.profile.LoggedIn {
			notice.title, notice.primary = "登录 bilibili 后查看收藏夹", login
		} else {
			notice.title = "还没有 bilibili 收藏夹"
			notice.primary = landingAction{"新建收藏夹", func() { a.newBiliFolder(nil) }}
		}
	case pageHome:
		if a.route.text != wallCollections {
			return libraryLandingNotice{}, false
		}
		if a.profile == nil {
			notice.title, notice.primary = "登录网易云音乐后查看收藏", login
		} else {
			notice.title = "还没有网易云音乐歌单"
			notice.primary = landingAction{"新建歌单", func() { a.newPlaylist(nil) }}
		}
	case pageWhaleLibrary:
		notice.title = "曲库里还没有歌曲"
		notice.description = "导入歌曲，或添加音乐文件夹，开始建立自己的曲库。"
		notice.primary = landingAction{"导入歌曲", a.importWhaleSongs}
		notice.secondary = landingAction{"添加文件夹", a.pickLibraryFolder}
	case pageLocal:
		notice.icon = iconFolder
		notice.title = "还没有添加本地音乐文件夹"
		notice.description = "添加文件夹后，Whale 会读取其中支持的音频并自动更新。"
		if len(a.settings.LocalFolders) > 0 {
			notice.title = "没有找到音乐"
			notice.description = "这些文件夹里没有找到支持的音频文件。"
			notice.secondary = landingAction{"重新扫描", a.scanLibraryLater}
			notice.more = func(c *ui.Context) { a.localFoldersButton(c, true) }
			notice.moreCompact = func(c *ui.Context) { a.localFoldersButton(c, false) }
		}
		notice.primary = landingAction{"添加文件夹", a.pickLibraryFolder}
	default:
		return libraryLandingNotice{}, false
	}
	return notice, true
}

func (a *app) libraryLandingFromData(d libraryWallData, p *libraryWallPageState) (libraryLandingNotice, bool) {
	if d.len() != 0 || d.loading || d.err != "" || d.more != nil || p.asked != "" || p.query != "" {
		return libraryLandingNotice{}, false
	}
	return a.emptyLibraryLanding()
}

// Keep real collections (including empty user-created collections) and
// actual history in the index. Only an untouched library sheds its three
// built-in zero-count placeholders in favor of import guidance.
func (a *app) virginLocalCollection(all int) bool {
	if all != 0 || len(a.recent.played) > 0 {
		return false
	}
	lib := a.wh.Lib()
	return lib == nil || (len(lib.Catalog.Playlists) == 0 && len(lib.Catalog.Recent) == 0 && len(lib.Catalog.Favorites) == 0)
}

// The same centered, restrained native card originally used on the poster
// wall. The leaf/background outside the card is left untouched, so a
// playing-cover field still runs continuously through the classic window.
func (a *app) drawLibraryLandingCard(c *ui.Context, room float32, n libraryLandingNotice) {
	ink := a.pal
	width, pad := libraryNoticeCardMeasure(room)
	compact := width < 150
	contentW := max(1, width-2*pad)
	iconSize := float32(32)
	if compact {
		iconSize = min(32, max(12, width*.24))
	}
	ui.Column(c.Key("library-empty-card")).Width(width).MinWidth(0).AlignItems(ui.Center).
		Padding(15, pad).Gap(9).Radius(15).Background(ink.bg.Alpha(.97)).
		Shadow(0, 4, 16, 0, ink.cardShade).Label("曲库空态").Children(func() {
		ui.Icon(c, n.icon).Size(iconSize, iconSize).TextColor(ink.faint)
		ui.Text(c, n.title).FontSize(13.5).TextColor(ink.muted).TextAlign(ui.Center).MaxWidth(contentW)
		if n.description != "" {
			ui.Text(c, n.description).FontSize(12).TextColor(ink.muted).TextAlign(ui.Center).MaxWidth(contentW)
		}
		if n.primary.do == nil {
			return
		}
		ui.Row(c.Key("actions")).MaxWidth(contentW).Wrap().Gap(8).Center().Children(func() {
			if libraryNoticePill(c.Key("primary"), nil, n.primary.label, ink.accent, ink.onAccent, contentW).Clicked() {
				n.primary.do()
			}
			if n.secondary.do != nil {
				if libraryNoticePill(c.Key("secondary"), nil, n.secondary.label, ink.hover.Over(ink.bg), ink.text, contentW).Clicked() {
					n.secondary.do()
				}
			}
			if compact && n.moreCompact != nil {
				n.moreCompact(c.Key("extra"))
			} else if n.more != nil {
				n.more(c.Key("extra"))
			}
		})
	})
}

func (a *app) classicLibraryLanding(c *ui.Context, n libraryLandingNotice) {
	w, _ := c.Size()
	room := a.wallDetailRoom
	if room <= 0 {
		room = max(1, w-a.sideWidth(w))
	}
	top, bottom := a.insets(c)
	ui.Column(c.Key("library-empty-region")).Fill().Center().Padding(top, 0, bottom, 0).
		Children(func() { a.drawLibraryLandingCard(c, room, n) })
}

// A status is not a third overlay: it belongs to the larger actual free
// leaf. The fixed physical spine can be anywhere, including partly closed
// at either edge. A right list reserves only space it actually occupies.
func libraryNoticeLeaf(w float32, fold libraryWallSeam, listW float32) ui.Rect {
	end := max(0, w)
	if listW >= 130 {
		end = max(0, w-listW-14)
	}
	if fold.width < 1 {
		return ui.Rect{W: end}
	}
	leftEnd := max(0, min(end, fold.left))
	rightStart := max(0, min(end, fold.left+fold.width))
	if leftEnd > end-rightStart {
		return ui.Rect{W: leftEnd}
	}
	return ui.Rect{X: rightStart, W: end - rightStart}
}

func libraryNoticeCardMeasure(room float32) (width, pad float32) {
	outer := float32(12)
	if room < 150 {
		outer = min(12, max(2, room*.08))
	}
	width = max(1, min(420, room-2*outer))
	pad = min(float32(14), max(1, width*.10))
	return
}

func libraryNoticePill(c *ui.Context, icon *ui.SVG, label string, bg, fg ui.Color, room float32) ui.Element {
	if room >= 112 {
		return pillButton(c, icon, label, bg, fg).Label(label)
	}
	// On a very narrow real leaf a fixed unwrapped capsule would stick
	// out of its card. Keep its action and wrap its label rather than clip.
	b := ui.ButtonBase(c).Width(max(1, room)).MinWidth(0).MinHeight(34).Padding(6, 4).Radius(999).Center().TextColor(fg).Label(label)
	fill := bg
	if b.Hovered() {
		fill = bg.Mix(ui.RGB(255, 255, 255), .12)
	}
	b.Background(b.AnimateColor("bg", fill, motionHover))
	b.Children(func() { ui.Text(c, label).MaxWidth(max(1, room-8)).FontSize(12.5).FontWeight(600).TextAlign(ui.Center) })
	return b
}

// Keep the same centered card when there's room. On a genuinely short
// window the region scrolls rather than putting a login/retry below the
// window or under the fixed transport. No ghost or fake extra leaf.
func (a *app) posterNoticeRegion(c *ui.Context, key string, w, h float32, leaf ui.Rect, draw func(float32)) {
	room := max(0, leaf.W)
	if room < 1 {
		return
	}
	top := max(0, min(h-1, a.wallChromeSafeTop(c)))
	bottom := min(max(float32(100), a.wallDockBottom(w)+90), max(0, h-top-36))
	avail := max(1, h-top-bottom)
	if avail < 240 {
		ui.Scroll(c.Key(key)).Absolute().Left(leaf.X).Width(room).Top(top).Bottom(bottom).Clip().Children(func() {
			ui.Column(c.Key("notice-center")).Width(room).MinHeight(avail).Center().Children(func() { draw(room) })
		})
	} else {
		ui.Box(c.Key(key)).Absolute().Left(leaf.X).Width(room).Top(top).Bottom(bottom).Clip().Center().Children(func() { draw(room) })
	}
}

func (a *app) posterLibraryLanding(c *ui.Context, w, h float32, leaf ui.Rect, n libraryLandingNotice) {
	a.posterNoticeRegion(c, "library-empty-region", w, h, leaf, func(room float32) { a.drawLibraryLandingCard(c, room, n) })
}
