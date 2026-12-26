package app

import (
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"netease-music-mygo/internal/whale"
)

func bookTurnFixture(t *testing.T, lite bool) (*app, *ui.Tester) {
	t.Helper()
	oldQQ := qqName
	qqName = ""
	t.Cleanup(func() { qqName = oldQQ })
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.BrowseWall = true
	a.settings.Accent = "#a2b945"
	a.settings.Motion = "full"
	if lite {
		a.settings.Motion = "lite"
	}
	a.wh.loaded, a.lib.loaded, a.qql.loaded, a.bili.loaded = true, true, true, true
	a.lib.tracks = []netease.Track{{ID: 39501, Name: "本地合成元数据", Duration: 180000}}
	a.route = browseLanding(browseQQ)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{})
	tt.Move(1400, 420)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	return a, tt
}

func bookCyanCenter(img *image.RGBA, x, width float32) (px, py float32, n int) {
	// Provider's original cyan Bilibili vector is the only saturated
	// cyan in the physical binding. Its projected center provides an
	// actual native paint proof, not just an angle/state assertion.
	for j := 40; j < 500; j++ {
		for i := max(0, int(x)); i < min(img.Bounds().Dx(), int(x+width)); i++ {
			c := img.RGBAAt(i, j)
			if c.R < 70 && c.G > 112 && c.B > 155 && c.B > c.G {
				px += float32(i)
				py += float32(j)
				n++
			}
		}
	}
	if n > 0 {
		px /= float32(n)
		py /= float32(n)
	}
	return
}

func bookAdvance(tt *ui.Tester, d time.Duration) { tt.Advance(d); tt.Frame(); tt.Frame() }

func TestBookNativePerspectiveTurn(t *testing.T) {
	oldQQ := qqName
	qqName = ""
	t.Cleanup(func() { qqName = oldQQ })
	a, tt := bookTurnFixture(t, false)
	m := &a.browseShell.turn
	if m.phase != 0 || m.rendered.source != browseQQ {
		t.Fatal("initial face not settled", m)
	}
	dir := os.Getenv("WHALE_BOOK_TURN_FRAMES")
	capture := func(label string) {
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, label+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
	x0, w0 := a.browseShell.seamX, a.browseShell.seamW
	bx, by, n := bookCyanCenter(tt.Image(), x0, w0)
	if n < 30 {
		t.Fatalf("missing real icon pixels on settled face: %v", n)
	}
	capture("00-qq")
	if err := tt.Click("曲库来源：本地曲库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != browseLanding(browseLocal) || m.phase != 1 || m.rendered.source != browseQQ || m.pending.source != browseLocal {
		t.Fatalf("old printed face was not retained: %+v route=%+v", m, a.route)
	}
	if _, ok := tt.Find("登录 QQ 音乐"); ok {
		t.Fatal("outgoing controls are not inert")
	}
	if _, ok := tt.Find("本地文件夹"); ok {
		t.Fatal("new face mounted before midpoint")
	}
	if err := tt.Click("登录 QQ 音乐"); err == nil {
		t.Fatal("outgoing account action intercepted a click")
	}

	stage0 := m.elapsed
	var oldSeen bool
	for step := 1; step <= 13; step++ {
		bookAdvance(tt, 32*time.Millisecond)
		capture(fmt.Sprintf("%02d-to-local-%03d", step, step*32))
		if m.phase == 1 && abs32(m.angle) > 35 && abs32(m.angle) < 80 {
			oldSeen = true
			x, y, nn := bookCyanCenter(tt.Image(), a.browseShell.seamX, a.browseShell.seamW)
			if nn < 10 {
				t.Fatalf("retained old vector absent at real perspective angle %.1f", m.angle)
			}
			theta := float64(m.angle) * math.Pi / 180
			dx, dy := float64(bx-x0-w0/2), float64(by-450)
			denom := 1 + math.Sin(theta)*dx/float64(bookTurnPerspective)
			wantX := float64(a.browseShell.seamX+a.browseShell.seamW/2) + math.Cos(theta)*dx/denom
			wantY := 450 + dy/denom
			if math.Abs(float64(x)-wantX) > 7 || math.Abs(float64(y)-wantY) > 8 || math.Abs(float64(y)-float64(by)) < 4 {
				t.Fatalf("old cyan vector did not follow projective turn: angle %.1f got (%.1f,%.1f) want (%.1f,%.1f) flat y %.1f", m.angle, x, y, wantX, wantY, by)
			}
		}
		if a.pl.Playing() {
			t.Fatal("book transition started audio")
		}
	}
	if !oldSeen {
		t.Fatalf("missing visible outgoing half from elapsed %v", stage0)
	}
	bookAdvance(tt, 350*time.Millisecond)
	if m.phase != 0 || m.rendered.source != browseLocal || m.angle != 0 {
		t.Fatalf("did not settle newest native face: %+v", m)
	}
	if _, ok := tt.Find("本地文件夹"); !ok {
		t.Fatal("incoming real navigation did not become interactive")
	}
	capture("15-local-settled")
	if err := tt.Click("曲库来源：QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if m.phase != 1 || m.sign <= 0 {
		t.Fatalf("reverse route did not turn opposite way %+v", m)
	}
	for step := 1; step <= 13; step++ {
		bookAdvance(tt, 32*time.Millisecond)
		capture(fmt.Sprintf("%02d-back-qq-%03d", step+15, step*32))
	}
	bookAdvance(tt, 400*time.Millisecond)
	if m.phase != 0 || m.rendered.source != browseQQ {
		t.Fatal("reverse turn did not settle")
	}
	capture("30-qq-settled")
}

func TestBookTurnSearchFoldAndLatestTarget(t *testing.T) {
	a, tt := bookTurnFixture(t, false)
	m := &a.browseShell.turn
	original := a.route
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("搜索歌曲")
	if !a.browseShell.searchOpen || m.phase != 1 || a.route != original {
		t.Fatal("opening search did not start seam face turn")
	}
	bookAdvance(tt, 64*time.Millisecond)
	// During the outgoing half an Escape simply replaces the target.
	// Old inputs never remount. The eventual normal face must be newest.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	bookAdvance(tt, 600*time.Millisecond)
	if a.browseShell.searchOpen || m.phase != 0 || m.rendered.search || a.route != original {
		t.Fatal("rapid cancellation lost original route or face")
	}
	click("搜索歌曲")
	bookAdvance(tt, 450*time.Millisecond)
	if _, ok := tt.Find("搜索在线平台"); !ok {
		t.Fatal("new search input missing")
	}
	tt.Type("离线测试")
	tt.Frame()
	if a.browseShell.searchQuery != "离线测试" {
		t.Fatal("native input lost focus after perspective swap")
	}
	click("关闭搜索")
	bookAdvance(tt, 500*time.Millisecond)
	if a.browseShell.searchOpen || a.route != original {
		t.Fatal("close search changed route")
	}
	click("收起导航")
	bookAdvance(tt, 500*time.Millisecond)
	if !a.browseShell.folded || m.phase != 0 || a.browseShell.seamW > browseNavGeometry(1440, 900).rail+2 {
		t.Fatal("compact navigation width incorrect after turn")
	}
	click("展开导航")
	bookAdvance(tt, 500*time.Millisecond)
	if a.browseShell.folded || m.phase != 0 {
		t.Fatal("expanded navigation unavailable")
	}
	if _, ok := tt.Find("登录 QQ 音乐"); !ok {
		t.Fatal("expanded true QQ account action missing")
	}
	// Global mode change deliberately uses the old left-dock animation;
	// it must not superimpose the new poster-only turn.
	click("切换到常规模式")
	bookAdvance(tt, 650*time.Millisecond)
	if a.settings.BrowseWall || m.phase != 0 || m.angle != 0 || a.browseShell.seamX > 1 {
		t.Fatal("classic got a poster-only turn")
	}
	if _, ok := tt.Find("搜索"); !ok {
		t.Fatal("classic original top search lost")
	}
}

func TestBookTurnReducedMotion(t *testing.T) {
	a, tt := bookTurnFixture(t, true)
	m := &a.browseShell.turn
	if err := tt.Click("曲库来源：本地曲库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	bookAdvance(tt, 35*time.Millisecond)
	if m.phase != 1 || m.angle != 0 || m.opacity >= 1 || m.opacity <= 0 {
		t.Fatalf("lite should use only opacity: %+v", m)
	}
	bookAdvance(tt, 400*time.Millisecond)
	if m.phase != 0 || m.opacity != 1 {
		t.Fatal("lite did not settle")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("曲库来源：QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if m.phase != 0 || m.angle != 0 || m.rendered.source != browseQQ {
		t.Fatal("system reduced motion did not skip perspective")
	}
}

// Optional rich native frame sequence for review. All labels and sleeves
// belong to the repository's synthetic fixture; no service or playback.
func TestBookTurnReferenceFrameSequence(t *testing.T) {
	dir := os.Getenv("WHALE_BOOK_TURN_RICH_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a, tt := bookTurnFixture(t, false)
	qqName = "合成账号"
	lib := &whale.Library{ByID: map[string]whale.Song{}}
	titles := []string{"蓝色时光", "夜晚散步", "星光来信", "夏日海岸", "云端旅行", "轻音收藏", "晨曦日记", "微光笔记", "薄荷汽水", "晚风与海", "深蓝旅途", "和你一起"}
	for i, title := range titles {
		url, e := filepath.Abs(filepath.Join("testdata", "library-sleeves", fmt.Sprintf("%02d.jpg", i)))
		if e != nil {
			t.Fatal(e)
		}
		f, e := os.Open(url)
		if e != nil {
			t.Fatal(e)
		}
		im, e := jpeg.Decode(f)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		bmp := ui.NewBitmap(im)
		art := &artwork{bmp: bmp, tint: libraryWallTones[i%len(libraryWallTones)], light: .6, size: 1, used: time.Now()}
		for _, px := range []int{80, 96, 120, 240, 320, 400, 600, 800} {
			a.art.add(netease.Sized(url, px), art)
			a.art.add(netease.Sized(qqmusic.Sized(url, 200), px), art)
		}
		a.art.add(url, art)
		a.art.add(qqmusic.Sized(url, 200), art)
		id := fmt.Sprintf("sample-%d", i)
		song := whale.Song{ID: id, Title: title, Artist: "合成插画", Album: "合成曲库", Duration: 160, Cover: url}
		lib.Songs = append(lib.Songs, song)
		lib.ByID[id] = song
		lib.Catalog.Playlists = append(lib.Catalog.Playlists, whale.Playlist{ID: "pl-" + id, Name: title, Created: int64(i), TrackIDs: []string{id}})
		a.qql.made = append(a.qql.made, qqmusic.Playlist{ID: int64(500 + i), Name: title, CoverURL: url, TrackCount: 1 + i})
	}
	a.wh.lib = lib
	a.wh.rev++
	a.wh.tracks, a.wh.tracksWithFolders = nil, nil
	a.lib.tracks = nil
	a.route = browseLanding(browseQQ)
	tt.Frame()
	bookAdvance(tt, 700*time.Millisecond)
	number := 0
	capture := func() {
		f, e := os.Create(filepath.Join(dir, fmt.Sprintf("%03d.png", number)))
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, tt.Image()); e != nil {
			f.Close()
			t.Fatal(e)
		}
		f.Close()
		number++
	}
	capture()
	move := func() {
		tt.Frame()
		for range 19 {
			capture()
			bookAdvance(tt, 32*time.Millisecond)
		}
		bookAdvance(tt, 300*time.Millisecond)
		capture()
	}
	if err := tt.Click("曲库来源：本地曲库"); err != nil {
		t.Fatal(err)
	}
	move()
	if a.route != browseLanding(browseLocal) {
		t.Fatal("local wall was not opened")
	}
	p := a.libraryWallPage()
	d := a.libraryWallData(p)
	at := addPoint(p.shown, p.pan)
	clicked := false
	for _, hit := range p.hits {
		if hit.index >= len(d.cards) {
			continue
		}
		target := d.cards[hit.index].target
		if target.page != pageWhalePlaylist && target.page != pageWhaleLibrary {
			continue
		}
		x, y := hit.rect.X+at.X+hit.rect.W/2, hit.rect.Y+at.Y+hit.rect.H/2
		if x < 560 || x > 1250 || y < 150 || y > 650 {
			continue
		}
		tt.ClickAt(x, y)
		tt.Frame()
		if a.route != target {
			t.Fatalf("collection click selected wrong route %+v / %+v", a.route, target)
		}
		move()
		clicked = true
		break
	}
	if !clicked {
		t.Fatal("no local collection card in native viewport")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	move()
	if a.route != browseLanding(browseLocal) {
		t.Fatal("back did not restore local library")
	}
	if a.browseShell.turn.phase != 0 {
		t.Fatal("back face not settled")
	}
	if err := tt.Click("曲库来源：QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	move()
	if a.route != browseLanding(browseQQ) || a.pl.Playing() {
		t.Fatal("preview changed playback or route")
	}
}
