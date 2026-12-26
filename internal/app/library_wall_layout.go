package app

import (
	"hash/fnv"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A family of 6 x 4 impositions, like folded record-shop posters. The
// off-centre lead sleeve sits just beyond the navigation rail: neither the
// label nor the subject of the lead art starts behind the drawer. For
// paginated music, a slot has a fixed address independent of later pages.
const libraryWallGroupW, libraryWallGroupH = 6, 4

const libraryWallSeamColumn = 2

// Left leaflet (2 x 4) and right leaflet (4 x 4) share a permanent
// boundary. No sleeve straddles either the fold or a sheet edge.
var libraryWallMosaic = [...]ui.Rect{
	{X: 3, Y: 1, W: 2, H: 2}, {X: 0, Y: 0, W: 2, H: 2},
	{X: 2, Y: 0, W: 1, H: 1}, {X: 3, Y: 0, W: 2, H: 1},
	{X: 5, Y: 0, W: 1, H: 2}, {X: 2, Y: 1, W: 1, H: 2},
	{X: 0, Y: 2, W: 2, H: 1}, {X: 5, Y: 2, W: 1, H: 1},
	{X: 0, Y: 3, W: 1, H: 1}, {X: 1, Y: 3, W: 1, H: 1},
	{X: 2, Y: 3, W: 2, H: 1}, {X: 4, Y: 3, W: 2, H: 1},
}

const libraryWallSpread = len(libraryWallMosaic)

// Compact only a completed collection snapshot. Divide the largest
// remaining sheet along its long side; no repetitions, empty patches or
// reflow of tracks as a provider loads another page.
var libraryWallTail = func() [libraryWallSpread][]ui.Rect {
	var all [libraryWallSpread][]ui.Rect
	sheet := []ui.Rect{{W: libraryWallGroupW, H: libraryWallGroupH}}
	for n := 1; n < libraryWallSpread; n++ {
		all[n] = append([]ui.Rect(nil), sheet...)
		at := 0
		for j := 1; j < len(sheet); j++ {
			if sheet[j].W*sheet[j].H > sheet[at].W*sheet[at].H {
				at = j
			}
		}
		r := sheet[at]
		s := r
		if len(sheet) == 1 {
			// Honor the permanent fold even in small completed collections.
			r.W = libraryWallSeamColumn
			s.X += r.W
			s.W -= r.W
		} else if r.W >= r.H {
			r.W = float32(math.Ceil(float64(r.W / 2)))
			s.X += r.W
			s.W -= r.W
		} else {
			r.H = float32(math.Ceil(float64(r.H / 2)))
			s.Y += r.H
			s.H -= r.H
		}
		sheet[at] = r
		sheet = append(sheet, s)
	}
	return all
}()

type libraryWallLayout struct {
	home                homeWallMode
	homePlan            *homeFinitePlan
	homeOffset          int
	homeFiniteFirstRank int
	reflow              map[posterBlockAddress]posterSeatRects
	viewportH           float32
	cols, rows, n       int
	compactTail         bool
	step, cw, ch        float32
	center              ui.Point
	bounds              ui.Rect
	seamCol             int
	seamW, viewportW    float32
	preferredSeamX      float32
	edgeMargin          float32
	edgeMarginKnown     bool
}

func libraryWallColumns(n int) int {
	groups := max(1, (n+libraryWallSpread-1)/libraryWallSpread)
	return min(8, max(1, int(math.Ceil(math.Sqrt(float64(groups)*1.4)))))
}

func makeLibraryWallLayout(n, cols int, w, h, left, right, zoom float32, completeCollections ...bool) libraryWallLayout {
	cols = max(1, cols)
	groups := max(1, (n+libraryWallSpread-1)/libraryWallSpread)
	rows := (groups + cols - 1) / cols
	// Use actual art, not just the unused slots of a partial first spread.
	l := libraryWallLayout{
		cols: cols, rows: rows, n: n,
		step:   max(112, min(232, w/7.1, h/4.35)) * zoom,
		center: ui.Point{X: (min(left, w*.70) + max(w-right, w*.74)) / 2, Y: (h + 58 - 98) / 2},
	}
	l.compactTail = len(completeCollections) > 0 && completeCollections[0]
	if l.compactTail && rows == 1 {
		l.step = max(l.step, (h+3)/libraryWallGroupH*zoom)
		if groups == 1 {
			l.step = max(l.step, (w+3)/libraryWallGroupW*zoom)
		}
	}
	l.cw, l.ch = float32(min(cols, groups)*libraryWallGroupW)*l.step, float32(rows*libraryWallGroupH)*l.step
	if groups == 1 && n > 0 {
		l.cw, l.ch = 0, 0
		for i := range n {
			r := l.slot(i)
			l.cw, l.ch = max(l.cw, r.X+r.W), max(l.ch, r.Y+r.H)
		}
	}
	// Permit bringing an edge card into the remaining clear area beside
	// navigation, rather than trapping it underneath the floating panel.
	x0, x1 := l.center.X-l.cw+l.step/2, l.center.X-l.step/2
	y0, y1 := l.center.Y-l.ch+l.step/2, l.center.Y-l.step/2
	l.bounds = ui.Rect{X: x0, Y: y0, W: max(0, x1-x0), H: max(0, y1-y0)}
	return l
}

// slot returns world-pixel coordinates, without camera or hover.
func (l libraryWallLayout) slot(i int) ui.Rect {
	g, k := i/libraryWallSpread, i%libraryWallSpread
	r := libraryWallMosaic[k]
	if remain := l.n - g*libraryWallSpread; l.compactTail && remain > 0 && remain < libraryWallSpread {
		r = libraryWallTail[remain][k]
		// A terminal singleton beyond the first sheet cannot span an
		// already-open fold in another row. Print it on one leaflet.
		if remain == 1 && g > 0 {
			r = ui.Rect{X: libraryWallSeamColumn, W: libraryWallGroupW - libraryWallSeamColumn, H: libraryWallGroupH}
		}
	}
	if g%2 != 0 && !(l.compactTail && l.n-g*libraryWallSpread == 1) {
		// Reverse each leaflet independently to vary the adjacent spreads
		// without breaking any of the fold boundaries.
		if r.X < libraryWallSeamColumn {
			r.X = libraryWallSeamColumn - r.X - r.W
		} else {
			r.X = libraryWallGroupW + libraryWallSeamColumn - r.X - r.W
		}
	}
	if g%4 >= 2 {
		r.Y = libraryWallGroupH - r.Y - r.H
	}
	r.X += float32(g % l.cols * libraryWallGroupW)
	r.Y += float32(g / l.cols * libraryWallGroupH)
	return ui.Rect{X: r.X * l.step, Y: r.Y * l.step, W: r.W * l.step, H: r.H * l.step}
}

func (l libraryWallLayout) clamp(p ui.Point) ui.Point {
	if l.home == homeWallLoop {
		return p
	}
	return (wallLayout{bounds: l.bounds}).clamp(p)
}

// The gap is created by moving real sleeve coordinates on either side
// of a world-space boundary, never by covering the middle with a panel.
// The pixel gap is allowed to close at a viewport edge as the wall moves.
type libraryWallSeam struct{ left, width, shift, world float32 }

func (l libraryWallLayout) nearestSeam(world float32) int {
	if l.home != homeNotProjected {
		return homeNearestSeam(world, l.step)
	}
	// A complete one-card first spread can only open at a sheet edge.
	groups := (l.n + libraryWallSpread - 1) / libraryWallSpread
	whole := l.compactTail && l.n == 1
	best := 0
	bestD := float32(math.MaxFloat32)
	for group := 0; group < min(l.cols, max(1, groups)); group++ {
		for _, x := range []int{0, libraryWallSeamColumn, libraryWallGroupW} {
			k := group*libraryWallGroupW + x
			if x == libraryWallSeamColumn && whole {
				continue
			}
			d := abs32(float32(k)*l.step - world)
			if d < bestD {
				best, bestD = k, d
			}
		}
	}
	return best
}

func (l libraryWallLayout) seam(at ui.Point) libraryWallSeam {
	s := libraryWallSeam{world: float32(l.seamCol) * l.step}
	if l.seamW <= 0 {
		return s
	}
	c := s.world + at.X
	// Closing follows camera position continuously: left and right
	// sleeves yield equally, so they never change dimensions or collide.
	room := min(c, l.viewportW-c)
	// A new poster wall coming from a classic list opens completely
	// flush to the left. Other walls retain their normal edge gutter.
	// Allow the opening to slide smoothly from precisely x=0 through
	// the ordinary 14-DIP edge gutter, without a visible jump.
	margin := l.bindingMargin()
	if room <= margin {
		if c > l.viewportW/2 {
			s.left = l.viewportW
		}
		return s
	}
	s.width = min(l.seamW, max(float32(0), (room-margin)*2))
	s.shift = s.width / 2
	s.left = c - s.shift
	return s
}
func (s libraryWallSeam) project(r ui.Rect) ui.Rect {
	if r.X >= s.world {
		r.X += s.shift
	} else {
		r.X -= s.shift
	}
	return r
}
func (s libraryWallSeam) worldX(screen, cam float32) float32 {
	x := screen - cam
	if x >= s.world+s.shift {
		return x - s.shift
	}
	if x < s.world-s.shift {
		return x + s.shift
	}
	return s.world
}
func (l libraryWallLayout) withSeam(col int, width, viewportW, preferredX float32) libraryWallLayout {
	if l.home != homeNotProjected {
		col = homeNearestSeam(float32(col)*l.step, l.step)
	}
	l.seamCol, l.seamW, l.viewportW, l.preferredSeamX = col, width, viewportW, preferredX
	if l.home == homeWallSingle {
		l.bounds = l.homeBounds()
		return l
	}
	if width > 0 {
		// Every edge card can still reach the view centre after collapse.
		l.bounds.X -= width / 2
		l.bounds.W += width
		if preferredX-width/2 <= 14 {
			// Include the intended edge-docked world position, even for
			// a first sheet with few real cards.
			home := preferredX - float32(col)*l.step
			x0, x1 := min(l.bounds.X, home), max(l.bounds.X+l.bounds.W, home)
			l.bounds.X, l.bounds.W = x0, x1-x0
		}
	}
	return l
}
func (l libraryWallLayout) focus(i int) ui.Point {
	return l.focusRect(l.slot(i))
}

func (l libraryWallLayout) focusRect(r ui.Rect) ui.Point {
	p := ui.Point{X: l.center.X - r.X - r.W/2, Y: l.center.Y - r.Y - r.H/2}
	// Solve the visual centre including the (possibly narrowing) fold.
	if l.seamW > 0 {
		for j := 0; j < 3; j++ {
			visual := l.seam(p).project(r)
			p.X = l.center.X - visual.X - visual.W/2
		}
	}
	return l.clamp(p)
}

func (l libraryWallLayout) start(w, h float32) ui.Point {
	if l.home != homeNotProjected {
		return l.clamp(ui.Point{X: l.preferredSeamX - float32(l.seamCol)*l.step, Y: h/2 - (posterSheetH/2)*l.step})
	}
	p := ui.Point{X: -l.step * .18, Y: -l.step * .30}
	// A collection opens like a printed spread, not half-way through
	// its metadata slips. A long track wall may open on a cropped row.
	if l.compactTail {
		p.Y = 0
	}
	if l.cw < w {
		p.X = l.center.X - l.cw/2
	}
	if l.ch < h {
		p.Y = l.center.Y - l.ch/2
	}
	if l.cw >= w {
		p.X = max(w-l.cw, min(float32(0), p.X))
	}
	if l.ch >= h {
		p.Y = max(h-l.ch, min(float32(0), p.Y))
	}
	if l.seamW > 0 {
		p.X = l.preferredSeamX - float32(l.seamCol)*l.step
	}
	return l.clamp(p)
}

// visible enumerates only spreads intersecting the viewport, irrespective
// of the total library size. Artwork requests are made only by those cards.
func (l libraryWallLayout) visible(at ui.Point, w, h float32, inside func(int, ui.Rect)) {
	if l.home != homeNotProjected {
		l.visibleHome(at, w, h, inside)
		return
	}
	margin := float32(24)
	fold := l.seam(at)
	x0, x1 := -at.X-margin-fold.shift, w-at.X+margin+fold.shift
	y0, y1 := -at.Y-margin, h-at.Y+margin
	firstCol := max(0, int(math.Floor(float64(x0/(libraryWallGroupW*l.step)))))
	lastCol := min(l.cols-1, int(math.Floor(float64(x1/(libraryWallGroupW*l.step)))))
	firstRow := max(0, int(math.Floor(float64(y0/(libraryWallGroupH*l.step)))))
	lastRow := min(l.rows-1, int(math.Floor(float64(y1/(libraryWallGroupH*l.step)))))
	for row := firstRow; row <= lastRow; row++ {
		for col := firstCol; col <= lastCol; col++ {
			g := row*l.cols + col
			for i := g * libraryWallSpread; i < min(l.n, (g+1)*libraryWallSpread); i++ {
				r := fold.project(l.slot(i))
				if r.X+r.W >= -at.X-margin && r.X <= w-at.X+margin && r.Y+r.H >= y0 && r.Y <= y1 {
					inside(i, r)
				}
			}
		}
	}
}

type libraryWallState struct {
	pages  map[route]*libraryWallPageState
	visits uint64
}

type libraryWallHit struct {
	index int
	rect  ui.Rect
}

type libraryWallVisibleSeat struct {
	index int
	slot  homeWorldSlot
	rect  ui.Rect
}

type libraryWallPageState struct {
	artPolicy           wallArtPolicy
	visibleSeats        []libraryWallVisibleSeat
	lastFlipSeats       []wallFlipFace
	finiteFlip          *wallFlipState
	homeOffset          int
	homeFiniteFirstRank int
	routeEnter          *wallRouteEnterAnchor
	routeSourceSeam     *wallSourceSeamAnchor
	sourceCameraEpoch   uint64
	edgeMargin          float32
	edgeMarginKnown     bool
	homePlan            *homeFinitePlan
	homeSelection       homeWorldSlot
	homeSelectionKnown  bool
	posterFocus         posterFocusState
	focusCameraGoal     ui.Point
	focusCameraKnown    bool
	focusManual         bool // camera gesture since the last deliberate selection
	focusSafeBottom     float32
	visit, account      uint64
	zoom                float32
	cols                int
	off, pan, shown     ui.Point
	layout              libraryWallLayout
	initialized         bool
	seamCol             int
	reopenSeam          bool
	modeSeamHold        bool
	// A wall first entered from the classic book keeps that book’s seam.
	bookSeamLeft  float32
	bookSeamKnown bool
	hits          []libraryWallHit

	filterOpen, filterFocus, listOpen bool
	filterBox                         ui.Handle
	query, asked                      string
	matches                           []int
	first                             *netease.Track
	count                             int
	cardsHash                         uint64

	selected                  int // index in provider's unfiltered snapshot
	selectedKey               trackKey
	selectedNth               int // occurrence of duplicate IDs
	focusPending, resetCamera bool
	listScroll                ui.ListState
	localReady                bool
	localRev, localRecentN    int
	localRecentAt             int64
	localTracks               []netease.Track
}

func (a *app) libraryWallAccount(r route) uint64 {
	switch r.page {
	case pageBilibili, pageBiliFolder:
		return a.bili.accountVersion
	case pageQQ, pageQQPlaylist:
		return a.qql.accountVersion
	case pageHome, pageCharts, pagePlaylist, pageSearch:
		return uint64(a.accountGen)
	default:
		return 0
	}
}

func (a *app) libraryWallPage() *libraryWallPageState {
	s := &a.libraryWall
	if s.pages == nil {
		s.pages = make(map[route]*libraryWallPageState)
	}
	r, account := a.route, a.libraryWallAccount(a.route)
	p := s.pages[r]
	if p == nil || p.account != account {
		p = &libraryWallPageState{account: account, zoom: 1, selected: -1}
		s.pages[r] = p
	}
	s.visits++
	p.visit = s.visits
	if len(s.pages) > 10 {
		var oldest route
		var minV uint64 = s.visits
		for k, v := range s.pages {
			if k != r && v.visit < minV {
				oldest, minV = k, v.visit
			}
		}
		delete(s.pages, oldest)
	}
	return p
}

func (a *app) libraryWallReopenSeam() {
	if !a.libraryWallAvailable() {
		return
	}
	p := a.libraryWallPage()
	p.reopenSeam = true
	a.redraw()
}

func (a *app) libraryWallSearch(c *ui.Context) {
	if !a.libraryWallAvailable() {
		return
	}
	p := a.libraryWallPage()
	p.filterOpen, p.filterFocus = true, true
	c.Invalidate()
}

func (a *app) libraryWallEditFocused(c *ui.Context) bool {
	p := a.libraryWall.pages[a.route]
	return p != nil && p.filterOpen && c.Focused(p.filterBox) && c.Resolve(p.filterBox).Valid()
}

func (a *app) libraryWallToggleList() {
	if a.libraryWallAvailable() {
		p := a.libraryWallPage()
		p.listOpen = !p.listOpen
		p.focusPending = p.selected >= 0
		a.redraw()
	}
}

func (a *app) closeLibraryWallSelection() bool {
	p := a.libraryWall.pages[a.route]
	if p == nil {
		return false
	}
	switch {
	case p.filterOpen:
		p.filterOpen, p.filterFocus, p.query = false, false, ""
	case p.selected >= 0:
		p.clearSelection()
	case p.listOpen:
		p.listOpen = false
	default:
		return false
	}
	a.redraw()
	return true
}

func (p *libraryWallPageState) clearSelection() {
	p.selected, p.selectedNth, p.selectedKey = -1, 0, trackKey{}
	p.focusPending, p.homeSelectionKnown = false, false
	p.focusManual = false
}

// Moving the camera is not a selection operation. Cancel only the automatic
// reveal request; the exact occurrence and its in-plane reflow remain.
func (p *libraryWallPageState) moveCameraManually() {
	if p.selected >= 0 {
		p.focusManual = true
	}
	p.focusPending = false
}

func (p *libraryWallPageState) selectTrack(d libraryWallData, i int) {
	if d.collections || i < 0 || i >= len(d.tracks) {
		return
	}
	p.selected, p.selectedKey, p.selectedNth = i, keyOfTrack(&d.tracks[i]), 0
	for j := 0; j < i; j++ {
		if keyOfTrack(&d.tracks[j]) == p.selectedKey {
			p.selectedNth++
		}
	}
	p.focusPending, p.homeSelectionKnown = true, false
	p.focusManual = false
	p.focusCameraKnown = false
}

func (p *libraryWallPageState) sync(d libraryWallData) {
	q := strings.ToLower(strings.TrimSpace(p.query))
	var first *netease.Track
	if len(d.tracks) > 0 {
		first = &d.tracks[0]
	}
	var cardsHash uint64
	if d.collections {
		h := fnv.New64a()
		for i := range d.cards {
			card := &d.cards[i]
			h.Write([]byte(card.title))
			h.Write([]byte{0})
			h.Write([]byte(card.sub))
			h.Write([]byte{0})
		}
		cardsHash = h.Sum64()
	}
	countChanged := p.count != d.len()
	changed := p.first != first || countChanged || p.cardsHash != cardsHash
	newQuery := q != p.asked
	if !changed && !newQuery {
		return
	}
	p.first, p.count, p.cardsHash, p.asked = first, d.len(), cardsHash, q
	if p.selected >= 0 && !d.collections && (len(d.tracks) > 0 || !d.loading) {
		// Re-find a picked occurrence in a refreshed list. A partial empty
		// loading frame does not erase a choice made while visiting earlier.
		at, nth := -1, p.selectedNth
		if p.selected < len(d.tracks) && keyOfTrack(&d.tracks[p.selected]) == p.selectedKey {
			at = p.selected
		} else {
			for i := range d.tracks {
				if keyOfTrack(&d.tracks[i]) == p.selectedKey {
					if nth == 0 {
						at = i
						break
					}
					nth--
				}
			}
		}
		if at < 0 {
			p.clearSelection()
		} else {
			if !p.focusManual && (p.selected != at || countChanged) {
				p.focusPending = true
			}
			p.selected = at
		}
	}
	p.matches = p.matches[:0]
	if q != "" {
		if d.collections {
			for i, card := range d.cards {
				if strings.Contains(strings.ToLower(card.title+"\n"+card.sub), q) {
					p.matches = append(p.matches, i)
				}
			}
		} else {
			for i := range d.tracks {
				if strings.Contains(trackWords(&d.tracks[i]), q) {
					p.matches = append(p.matches, i)
				}
			}
		}
		if p.selected >= 0 && p.viewIndex(p.selected) < 0 {
			p.clearSelection()
		}
	}
	if newQuery {
		p.cols, p.resetCamera, p.homeSelectionKnown = 0, true, false
		p.focusManual = false
		p.listScroll = ui.ListState{}
		if p.selected >= 0 {
			p.focusPending = true
		}
	}
}

func (p *libraryWallPageState) visibleCount(d libraryWallData) int {
	if p.asked == "" {
		return d.len()
	}
	return len(p.matches)
}

func (p *libraryWallPageState) sourceIndex(view int) int {
	if p.asked == "" {
		return view
	}
	if view < 0 || view >= len(p.matches) {
		return -1
	}
	return p.matches[view]
}

func (p *libraryWallPageState) viewIndex(source int) int {
	if source < 0 {
		return -1
	}
	if p.asked == "" {
		return source
	}
	// Matching indices are strictly increasing; binary search would be
	// useful for long filtered libraries, but only triggered on focus.
	for i, n := range p.matches {
		if n == source {
			return i
		}
		if n > source {
			break
		}
	}
	return -1
}
