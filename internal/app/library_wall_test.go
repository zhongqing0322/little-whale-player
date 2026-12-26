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

	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

func testLibraryWallTracks(n int) []netease.Track {
	tracks := make([]netease.Track, n)
	for i := range tracks {
		tracks[i] = netease.Track{ID: int64(i + 10), Name: fmt.Sprintf("海风 %03d", i), Duration: 180000,
			Artists: []netease.Artist{{Name: "Whale Studio"}}}
	}
	return tracks
}

func TestLibraryWallPacking(t *testing.T) {
	for _, n := range []int{1, 3, 7, 9, 31, 500, 10000} {
		cols := libraryWallColumns(n)
		l := makeLibraryWallLayout(n, cols, 1280, 800, 350, 0, 1)
		next := makeLibraryWallLayout(n+100, cols, 1280, 800, 350, 0, 1)
		seen := map[[2]int]bool{}
		for i := range n {
			r := l.slot(i)
			if next.slot(i) != r {
				t.Fatal("pagination repacked a card", i)
			}
			x, y := int(r.X/l.step+.01), int(r.Y/l.step+.01)
			for h := range int(r.H/l.step + .01) {
				for w := range int(r.W/l.step + .01) {
					k := [2]int{x + w, y + h}
					if seen[k] {
						t.Fatal("overlap", i, k)
					}
					seen[k] = true
				}
			}
		}
		for _, i := range []int{0, n / 2, n - 1} {
			at := l.focus(i)
			count := 0
			found := false
			l.visible(at, 1280, 800, func(index int, r ui.Rect) {
				count++
				if index == i {
					found = true
				}
			})
			if !found || count > 80 {
				t.Fatalf("focus/culling failed: n=%d i=%d cards=%d", n, i, count)
			}
		}
	}
}

// Each possible terminal collection page fully tiles the printed sheet,
// from a single real cover to a twelve-sleeve spread. No filler songs.
func TestLibraryWallCoverSheetGeometry(t *testing.T) {
	for n := 1; n <= libraryWallSpread; n++ {
		l := makeLibraryWallLayout(n, 1, 1440, 900, 519, 0, 1, true)
		var seen [libraryWallGroupW][libraryWallGroupH]bool
		for i := range n {
			r := l.slot(i)
			left, top := int(r.X/l.step+.01), int(r.Y/l.step+.01)
			width, height := int(r.W/l.step+.01), int(r.H/l.step+.01)
			if width < 1 || height < 1 {
				t.Fatal("empty tile", n, i)
			}
			for x := left; x < left+width; x++ {
				for y := top; y < top+height; y++ {
					if seen[x][y] {
						t.Fatal("overlap", n, i)
					}
					seen[x][y] = true
				}
			}
		}
		for x := range seen {
			for _, on := range seen[x] {
				if !on {
					t.Fatal("unprinted hole", n)
				}
			}
		}
		at := l.start(1440, 900)
		if at.X > 1 || at.Y > 1 || at.X+l.cw < 1439 || at.Y+l.ch < 899 {
			t.Fatalf("opening exposes an empty edge: n=%d at=%v size=%.2f %.2f", n, at, l.cw, l.ch)
		}
		if n == libraryWallSpread {
			r := l.slot(0)
			if r.X+at.X < 519 || r.W < l.step*1.9 {
				t.Fatal("lead artwork starts under the expanded rail", r)
			}
		}
	}
}

func TestLibraryWallSeamNeverOverlaysCover(t *testing.T) {
	const w, h = 1440, 900
	for _, n := range []int{1, 2, 7, 12, 13, 25, 49, 83, 10000} {
		for _, zoom := range []float32{.64, 1, 1.7} {
			raw := makeLibraryWallLayout(n, libraryWallColumns(n), w, h, 520, 0, zoom, true)
			for _, col := range []int{0, 2, 6, 8, 24} {
				if col != raw.nearestSeam(float32(col)*raw.step) {
					continue
				}
				l := raw.withSeam(col, 320, w, 365)
				for _, cx := range []float32{-20, 23, 80, 235, 365, 720, 1340, 1420, 1450} {
					pos := ui.Point{X: cx - float32(col)*l.step, Y: 0}
					fold := l.seam(pos)
					if fold.left < 0 || fold.left > w || fold.width < 0 || fold.left+fold.width > w+.01 {
						t.Fatalf("fold out of viewport n=%d zoom=%f col=%d center=%f fold=%+v", n, zoom, col, cx, fold)
					}
					if (cx < 0 || cx > w) && fold.width != 0 {
						t.Fatal("offscreen fold did not close")
					}
					if fold.width == 0 {
						continue
					}
					count := 0
					l.visible(pos, w, h, func(i int, r ui.Rect) {
						count++
						x := r.X + pos.X
						if x < fold.left+fold.width-.02 && x+r.W > fold.left+.02 {
							t.Fatalf("cover crosses navigation: n=%d index=%d slot=%+v fold=%+v", n, i, r, fold)
						}
					})
					if count > 90 {
						t.Fatalf("lost culling: %d", count)
					}
				}
				// Center seam expansion moves the two original leaves by
				// equal and opposite half-widths; slot identity never changes.
				pos := ui.Point{X: 720 - float32(col)*l.step}
				open := l.seam(pos)
				closed := l.withSeam(col, 82, w, 365).seam(pos)
				for i := range n {
					r := l.slot(i)
					if raw.slot(i) != r {
						t.Fatal("fold changed packing")
					}
					delta := open.project(r).X - closed.project(r).X
					target := (open.width - closed.width) / 2
					if r.X < open.world {
						target = -target
					}
					if abs32(delta-target) > .02 {
						t.Fatal("fold did not split both halves symmetrically", delta, target)
					}
				}
			}
		}
	}
}

func TestLibraryWallSnapshot(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageBilibili}
	a.bili.profile = bilibili.Profile{LoggedIn: true}
	a.bili.folders = []bilibili.Folder{{ID: 100, Name: "测试收藏夹", Count: 20}}
	a.pl.Cue([]netease.Track{{ID: 999, Name: "当前曲目"}})
	model := a.libraryWallData(a.libraryWallPage())
	if !model.collections || model.len() != 1 || model.cards[0].target.id != 100 {
		t.Fatal("collection", model)
	}
	a.route = route{page: pageBiliFolder, id: 100}
	a.bili.openID = 100
	a.bili.openName = "测试收藏夹"
	a.bili.tracks = testLibraryWallTracks(20)
	a.bili.folderTotal = 40
	a.bili.tracksLoading = true
	p := a.libraryWallPage()
	model = a.libraryWallData(p)
	p.sync(model)
	if model.collections || model.len() != 20 || model.total != 40 || !model.loading || model.tracks[0].ID == 999 {
		t.Fatal("wall sourced playback queue or erased loading state", model)
	}
	p.selectTrack(model, 7)
	p.query = "007"
	p.sync(model)
	if p.selected != 7 || p.visibleCount(model) != 1 || p.sourceIndex(0) != 7 {
		t.Fatal("filter broke selection")
	}
	a.bili.tracks = append(a.bili.tracks, testLibraryWallTracks(5)...)
	model = a.libraryWallData(p)
	p.sync(model)
	if p.selected != 7 || p.visibleCount(model) != 1 {
		t.Fatal("later page moved selection")
	}
	p.query = ""
	p.sync(model)
	if p.selected != 7 || p.visibleCount(model) != 25 {
		t.Fatal("clearing filter changed actual collection")
	}
	a.route = route{page: pageBilibili}
	a.libraryWallPage()
	a.route = route{page: pageBiliFolder, id: 100}
	if a.libraryWallPage() != p || p.selected != 7 {
		t.Fatal("route camera and focus not restored")
	}
	a.bili.accountVersion++
	if a.libraryWallPage() == p {
		t.Fatal("account switch retained previous selection")
	}
}

func TestLibraryWallAddOnly(t *testing.T) {
	a := newTestApp()
	tracks := testLibraryWallTracks(3)
	if a.pl.AddForLater(tracks[:1]) != 1 || a.pl.Playing() || a.pl.Current() == nil || a.pl.Current().ID != tracks[0].ID {
		t.Fatal("empty queue addition must remain paused")
	}
	if len(a.pl.Queue()) != 1 || a.pl.AddForLater(tracks[:1]) != 0 {
		t.Fatal("duplicate queued")
	}
	if a.pl.AddForLater(tracks[1:]) != 2 || a.pl.Playing() || a.pl.Current().ID != tracks[0].ID {
		t.Fatal("add changed playback")
	}
	if _, ok := a.pl.Session(); !ok {
		t.Fatal("paused metadata-only queue cannot be persisted")
	}
}

func TestLibraryWallUI(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	a.browseShell.folded = true // stand-alone canvas has no shared tool rail
	a.route = route{page: pageBiliFolder, id: 100}
	a.pl.Cue([]netease.Track{{ID: 999, Name: "未更改的正在播放"}})
	p := &libraryWallPageState{zoom: 1, selected: -1}
	d := libraryWallData{title: "Whale · 测试收藏夹", sub: "bilibili", tracks: testLibraryWallTracks(70), total: 70}
	played := -1
	d.play = func(i int) { played = i }
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionFull
		p.sync(d)
		a.drawLibraryWallData(c, p, d, 1200, 800, 280)
	}, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	clicked := -1
	at := addPoint(p.shown, p.pan)
	for _, hit := range p.hits {
		r := hit.rect
		x, y := r.X+at.X+r.W/2, r.Y+at.Y+r.H/2
		if x > 300 && x < 1000 && y > 180 && y < 610 {
			tt.ClickAt(x, y)
			clicked = hit.index
			break
		}
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if clicked < 0 || p.selected != clicked || played != -1 || a.pl.Current().ID != 999 {
		t.Fatalf("single click didn't focus without playback: clicked=%d selected=%d played=%d", clicked, p.selected, played)
	}
	if err := tt.Click("加入队列"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.pl.Queue()) != 2 || a.pl.Current().ID != 999 || played != -1 {
		t.Fatal("queue add changed playback")
	}
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if played != clicked || a.nowPlaying {
		t.Fatal("explicit play should remain on wall")
	}
	if err := tt.Click("进入播放页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.nowPlaying || p.selected != clicked {
		t.Fatal("stage entry lost wall selection")
	}
	a.nowPlaying = false
	if err := tt.Click("收起所选歌曲"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	at = addPoint(p.shown, p.pan)
	tt.Wheel(700, 430, 0, 120)
	tt.Frame()
	if off := addPoint(p.shown, p.pan); off.Y >= at.Y-40 {
		t.Fatal("ordinary wheel does not pan", at, off)
	}
	zoom := p.zoom
	tt.Pinch(700, 420, 1.20)
	tt.Frame()
	if p.zoom <= zoom {
		t.Fatal("pinch did not zoom")
	}
	if err := tt.Click("展开曲库列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !p.listOpen {
		t.Fatal("list not expanded")
	}
	if err := tt.Click("定位 海风 000"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if p.selected != 0 {
		t.Fatal("list selection not centred")
	}
}

// fixtureWallArt paints original geometric album mockups only for the
// offscreen screenshot fixture. No remote imagery or audio is needed.
func fixtureWallArt(i int) *ui.Bitmap {
	const side = 512
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	pal := libraryWallTones[i%len(libraryWallTones)]
	deep := ui.RGB(22, 31, 58).Mix(pal, .24)
	light := ui.RGB(255, 245, 226).Mix(pal, .32)
	mode := i % 4
	for y := range side {
		for x := range side {
			u, v := float64(x)/side, float64(y)/side
			col := pal
			switch mode {
			case 0:
				col = deep.Mix(pal, float32(.35+v*.58))
				cx, cy := (u - .65), (v - .31)
				if cx*cx+cy*cy < .065*.065 {
					col = light
				}
				mount := .60 + math.Sin(u*9+float64(i))*.09 + math.Sin(u*19)*.035
				if v > mount {
					col = deep.Mix(pal, .35)
				}
				if v > .75+math.Sin(u*13)*.035 {
					col = deep.Mix(pal, .14)
				}
			case 1:
				col = light.Mix(pal, float32(v*.5+u*.25))
				dist := math.Hypot(u-.52, v-.46)
				if dist < .37 {
					col = pal.Mix(deep, float32(.35+.18*math.Sin(dist*54+float64(i))))
				}
				if dist < .19 {
					col = light.Mix(pal, float32((u+v)*.5))
				}
				if math.Abs((v-.20)-u*.60) < .014 {
					col = deep
				}
			case 2:
				col = deep.Mix(pal, float32(v*.60))
				if ((x*97+y*53+i*21)%1237) < 5 && v < .62 {
					col = light
				}
				cx, cy := u-.31, v-.25
				if cx*cx+cy*cy < .095*.095 {
					col = light
				}
				if math.Hypot(u-.35, v-.22) < .078 {
					col = deep.Mix(pal, .23)
				}
				if v > .58 {
					col = deep.Mix(pal, float32(.40+.16*math.Sin(v*110+u*12)))
				}
			default:
				col = pal.Mix(light, float32(.26+.28*math.Cos((u+v)*5)))
				if u+v > 1.02 && u+v < 1.25 {
					col = deep.Mix(pal, .22)
				}
				if math.Hypot(u-.24, v-.41) < .18 {
					col = light
				}
				if math.Hypot(u-.70, v-.58) < .24 {
					col = deep.Mix(pal, .36)
				}
				if math.Mod(u*11+v*4, 1) < .022 {
					col = light
				}
			}
			at := img.PixOffset(x, y)
			img.Pix[at], img.Pix[at+1], img.Pix[at+2], img.Pix[at+3] = col.R, col.G, col.B, 255
		}
	}
	return ui.NewBitmap(img)
}

func TestLibraryWallFrames(t *testing.T) {
	dir := os.Getenv("WHALE_LIBRARY_WALL_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BrowseWall = true
	a.route = route{page: pageBilibili}
	a.wh.loaded = true
	a.bili.loaded = true
	a.bili.profile = bilibili.Profile{LoggedIn: true}
	a.bili.openID = 100
	a.bili.openName = "Whale · 测试收藏夹"
	a.bili.tracks = testLibraryWallTracks(10000)
	a.bili.folderTotal = len(a.bili.tracks)
	a.pl.Cue([]netease.Track{{ID: 999, Name: "正在播放 · Whale"}})
	titles := []string{"蓝色时光", "夜晚散步", "星光来信", "夏日海岸", "云端旅行", "轻音收藏", "晨曦日记", "微光·纯音乐", "薄荷汽水", "晚风与海", "深蓝色旅途", "和你一起"}
	// The visual fixture uses original, locally illustrated sleeves. No
	// provider calls, accounts or audio; retain the old geometric set for A/B.
	compare := os.Getenv("WHALE_WALL_COMPARE_GEOMETRY") == "1"
	nArt := len(titles)
	if compare {
		nArt = len(libraryWallTones)
	}
	for i, s := range titles {
		url := fmt.Sprintf("fixture-library-%d", i%nArt)
		a.bili.folders = append(a.bili.folders, bilibili.Folder{ID: int64(100 + i), Name: s, Cover: url, Count: 15 + i*3})
	}
	for i := 0; i < nArt; i++ {
		col := libraryWallTones[i%len(libraryWallTones)]
		var bmp *ui.Bitmap
		if compare {
			bmp = fixtureWallArt(i)
		} else {
			f, err := os.Open(filepath.Join("testdata", "library-sleeves", fmt.Sprintf("%02d.jpg", i)))
			if err != nil {
				t.Fatal(err)
			}
			im, err := jpeg.Decode(f)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			bmp = ui.NewBitmap(im)
			// Average the middle/lower sleeve where the native decoder's
			// tint normally comes from. Keep light/dark caption tests real.
			var red, green, blue, samples uint64
			for y := 0; y < im.Bounds().Dy(); y += 24 {
				for x := 0; x < im.Bounds().Dx(); x += 24 {
					r, g, b, _ := im.At(x, y).RGBA()
					red += uint64(r >> 8)
					green += uint64(g >> 8)
					blue += uint64(b >> 8)
					samples++
				}
			}
			col = ui.RGB(uint8(red/samples), uint8(green/samples), uint8(blue/samples))
		}
		url := fmt.Sprintf("fixture-library-%d", i)
		for _, px := range []int{80, 96, 240, 320, 600} {
			a.art.art[netease.Sized(url, px)] = &artwork{bmp: bmp, tint: col}
		}
	}
	for i := range a.bili.tracks {
		art := (i*5 + i/13) % nArt
		a.bili.tracks[i].Album.PicURL = fmt.Sprintf("fixture-library-%d", art)
		if !compare {
			a.bili.tracks[i].Name = titles[art]
			a.bili.tracks[i].Album.Name = "Field Recordings"
		}
	}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	write := func(name string) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	write("library-wall-collections.png")
	if os.Getenv("WHALE_BOOK_SEARCH_PREVIEW")=="1"{
		a.settings.SearchHistory=[]string{"星光来信","夏日海岸","夜晚散步"}
		if err:=tt.Click("搜索歌曲");err!=nil{t.Fatal(err)}
		tt.Frame();tt.Advance(time.Second);tt.Frame()
		if !a.browseShell.searchOpen||a.route.page!=pageBilibili{t.Fatal("search did not preserve collection wall")}
		write("book-search-in-seam.png")
		if err:=tt.Click("关闭搜索");err!=nil{t.Fatal(err)}
		tt.Frame();tt.Advance(time.Second);tt.Frame()
	}

	if os.Getenv("WHALE_SHARED_SPINE_PREVIEW") == "1" {
		if err := tt.Click("切换到常规模式"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		write("shared-spine-classic.png")
		if err := tt.Click("切换到封面墙模式"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		write("shared-spine-return.png")
	}
	a.route = route{page: pageBiliFolder, id: 100}
	tt.Frame()
	tt.Frame()
	write("library-wall-expanded.png")
	p := a.libraryWallPage()
	p.selectTrack(a.libraryWallData(p), 111)
	tt.Frame()
	tt.Frame()
	write("library-wall-selected.png")
	a.browseShell.folded = true
	p.clearSelection()
	tt.Frame()
	write("library-wall-folded.png")
	peak := 0
	start := time.Now()
	for j := range 20 {
		p.selectTrack(a.libraryWallData(p), (j*7919)%len(a.bili.tracks))
		tt.Frame()
		tt.Frame()
		peak = max(peak, len(p.hits))
	}
	if peak > 80 {
		t.Fatal("visible culling", peak)
	}
	t.Logf("10k synthetic tracks: 20 focus jumps in %v; peak %d visible posters", time.Since(start), peak)
	if os.Getenv("WHALE_SHARED_SPINE_PREVIEW") == "1" {
		a.settings.BrowseWall = false
		a.browseShell.folded = false
		a.route = route{page: pageBilibili}
		tt = ui.NewTester(a.view, 880, 600)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		write("shared-spine-classic-narrow.png")
	}
}
