package app

import (
	"github.com/egoist/mygo/ui"
	"math"
)

// The poster field uses printing sheets, not mirrored individual ribbons.
// Each sheet is a full rectangular 12×8 set of twelve independent sleeves;
// the world address chooses one of several partitions. Seams only open at
// the outer sheet boundaries, so wide art is never split by navigation.
const (
	posterSheetW     = 12
	posterSheetH     = 8
	posterSheetSlots = 12
)

// Independent impositions: one or two feature sleeves, medium landscape
// and portrait sleeves, and square accents. The partitions fill the sheet
// exactly; neighbouring sheets change composition, not just orientation.
var posterImpositions = [4][posterSheetSlots]ui.Rect{
	{
		{X: 0, Y: 0, W: 4, H: 4}, {X: 4, Y: 0, W: 4, H: 2}, {X: 4, Y: 2, W: 4, H: 2},
		{X: 8, Y: 0, W: 4, H: 2}, {X: 8, Y: 2, W: 2, H: 2}, {X: 10, Y: 2, W: 2, H: 2},
		{X: 0, Y: 4, W: 3, H: 4}, {X: 3, Y: 4, W: 3, H: 2}, {X: 3, Y: 6, W: 3, H: 2},
		{X: 6, Y: 4, W: 4, H: 4}, {X: 10, Y: 4, W: 2, H: 2}, {X: 10, Y: 6, W: 2, H: 2},
	},
	{
		{X: 0, Y: 0, W: 5, H: 4}, {X: 5, Y: 0, W: 3, H: 2}, {X: 8, Y: 0, W: 4, H: 2},
		{X: 5, Y: 2, W: 3, H: 2}, {X: 8, Y: 2, W: 4, H: 2},
		{X: 0, Y: 4, W: 4, H: 2}, {X: 0, Y: 6, W: 2, H: 2}, {X: 2, Y: 6, W: 2, H: 2},
		{X: 4, Y: 4, W: 4, H: 4}, {X: 8, Y: 4, W: 4, H: 2}, {X: 8, Y: 6, W: 2, H: 2},
		{X: 10, Y: 6, W: 2, H: 2},
	},
	{
		{X: 0, Y: 0, W: 6, H: 4}, {X: 0, Y: 4, W: 3, H: 4}, {X: 3, Y: 4, W: 3, H: 2},
		{X: 3, Y: 6, W: 3, H: 2}, {X: 6, Y: 0, W: 2, H: 2}, {X: 8, Y: 0, W: 4, H: 2},
		{X: 6, Y: 2, W: 4, H: 2}, {X: 10, Y: 2, W: 2, H: 2}, {X: 6, Y: 4, W: 3, H: 2},
		{X: 9, Y: 4, W: 3, H: 2}, {X: 6, Y: 6, W: 3, H: 2}, {X: 9, Y: 6, W: 3, H: 2},
	},
	{
		{X: 0, Y: 0, W: 5, H: 4}, {X: 0, Y: 4, W: 3, H: 4}, {X: 3, Y: 4, W: 2, H: 2},
		{X: 3, Y: 6, W: 2, H: 2}, {X: 5, Y: 0, W: 3, H: 3}, {X: 8, Y: 0, W: 4, H: 3},
		{X: 5, Y: 3, W: 2, H: 3}, {X: 7, Y: 3, W: 2, H: 3}, {X: 9, Y: 3, W: 3, H: 3},
		{X: 5, Y: 6, W: 2, H: 2}, {X: 7, Y: 6, W: 2, H: 2}, {X: 9, Y: 6, W: 3, H: 2},
	},
}

func posterSheetVariant(column, row int) int {
	// A staggered four-way pattern means neither horizontal nor vertical
	// neighbours use the same layout. Reflection further breaks repetition.
	return homeMod(3*column+2*row, 4)
}

func posterSheetGeometry(s homeWorldSlot) ui.Rect {
	shape := posterImpositions[posterSheetVariant(s.col, s.row)]
	r := shape[s.k]
	// Mix signed world coordinates; the origin deliberately keeps the
	// first feature beside the binding. Reflections preserve seat number.
	code := uint32(s.col)*0x7feb352d + uint32(s.row)*0x846ca68b
	code ^= code >> 16
	code *= 0x632be59b
	code ^= code >> 13
	if code&1 != 0 {
		r.X = posterSheetW - r.X - r.W
	}
	if code&2 != 0 {
		r.Y = posterSheetH - r.Y - r.H
	}
	r.X += float32(s.col * posterSheetW)
	r.Y += float32(s.row * posterSheetH)
	return r
}

// Each full repeat is a landscape cell holding every source record, rather
// than a diagonal sequence. This makes large libraries as evenly browseable
// in both directions as small collections.
func posterPeriod(n int) (cols, rows int) {
	blocks := max(1, (n+posterSheetSlots-1)/posterSheetSlots)
	cols = max(1, int(math.Round(math.Sqrt(float64(blocks)*1.43))))
	rows = (blocks + cols - 1) / cols
	return
}

func (l libraryWallLayout) posterLayout(zoom float32) libraryWallLayout {
	// Logical-pixel pitch is deliberately smaller than the legacy 6×4
	// ribbon. Two-cell cards are roughly 200 px across at ordinary sizes,
	// with featured covers spanning up to six cells.
	l.step = max(float32(66), min(float32(106), l.viewportW*.094)) * zoom
	cols, rows := posterPeriod(l.n)
	l.cw = float32(cols*posterSheetW) * l.step
	l.ch = float32(rows*posterSheetH) * l.step
	return l
}
