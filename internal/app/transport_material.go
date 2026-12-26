package app

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// A transport is a physical surface, independent of the contents laid out
// on it. All presentations, including the one interpolated mode-change
// shell, read the same settings. No second material/backdrop underneath.
type transportSurfaceKind uint8

const (
	transportSolid transportSurfaceKind = iota
	transportFrosted
	transportLiquid
)

type transportSurfaceLook struct {
	kind                transportSurfaceKind
	tint, edge, shadow  ui.Color
	dark                bool
	clear, bend, reveal float32
	translucent         bool
}

func (a *app) transportLook(dark bool, theme ui.Color, reveal float32) transportSurfaceLook {
	s := &a.settings
	base := ui.Hex("#f6f6f8")
	edge := ui.RGBA(35, 41, 54, .13)
	shadow := ui.RGBA(25, 32, 46, .19)
	if dark {
		base = ui.Hex("#232327")
		edge = white.Alpha(.13)
		shadow = ui.RGBA(0, 0, 0, .42)
	}
	// Same neutral material recipe; playback may intentionally have a
	// different theme from the library. Keep the palette legible even
	// when a custom background is saturated.
	if theme.A != 0 {
		base = base.Mix(solid(theme), .32)
	}
	p := transportSurfaceLook{kind: transportSolid, dark: dark,
		tint: solid(base), edge: edge, shadow: shadow, reveal: clamp01(reveal),
		clear: clamp01(s.glassClear(dark)), bend: clamp01(float32(s.GlassBend)),
		translucent: s.GlobalGlass || s.mainGlass(),
	}
	if !s.playerGlass() || (a.sysOpaque && !s.IgnoreSystemTransparency) {
		return p
	}
	cover := !s.GlobalGlass && (s.MainGlass || s.SidebarGlass)
	// The Cover preset draws the playing cover's real sampled hue. Do
	// not pick one of the unrelated posters visible under the capsule.
	// The independent existing BarFrost override remains respected.
	if cover || s.frosted(sceneBar) {
		p.kind = transportFrosted
		if cover {
			if art := a.npArt; art != nil && !art.failed && art.tint.A != 0 {
				base = base.Mix(solid(art.tint), .18)
			}
		}
		p.tint = base.Alpha(lerp(.72, .81, p.reveal))
		return p
	}
	p.kind = transportLiquid
	p.tint = base
	return p
}

// Material paints in place of Background in MyGo; chaining Background on
// the same node does NOT composite a tint after it. Keep the actual blur
// and its real color veil together, in this one material's paint pass.
type transportFrostMaterial struct{ tint ui.Color }

func (m transportFrostMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	(glass.Blur{Radius: 17}).PaintMaterial(p, box, radii)
	p.Fill(box, m.tint, radii[0])
}

// Use the app's established liquid lens, not a semitransparent screenshot
// masquerading as refraction. The GPU shader samples the actual scene;
// software uses the glass plugin's native (not interpreted) effect.
type transportLiquidMaterial struct{ look transportSurfaceLook }

func (m transportLiquidMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	l := m.look
	if p.Accelerated() {
		lens := barGlass{dark: l.dark, clear: l.clear, bend: l.bend,
			surface: true, translucent: l.translucent, veil: [2]float32{.30, .62},
			frost: lerp(8, 3.5, l.clear)}
		lens.PaintMaterial(p, box, radii)
		// A restrained theme-colored optical film over the lens preserves
		// native refraction and the lit rim, instead of hiding it.
		p.Fill(box, l.tint.Alpha(lerp(.10, .18, l.reveal)), radii[0])
		return
	}
	// CPU fallback uses the precompiled glass plugin's actual backdrop
	// sampling and bounded lens geometry. Vary density with clarity;
	// use the native pane's basis to narrow/widen the refraction.
	opacity := lerp(.86, .62, l.clear)
	basis := min(box.W, box.H) * lerp(.45, 1, l.bend)
	(glass.Glass{Style: glass.Regular, Tint: l.tint.Alpha(opacity + .04*l.reveal),
		Clarity: l.clear, Basis: basis}).PaintMaterial(p, box, radii)
}

func (a *app) paintTransportSurface(e ui.Element, dark bool, theme ui.Color, radius, reveal float32, floating bool) {
	p := a.transportLook(dark, theme, reveal)
	e.Radius(radius).Border(.75, p.edge)
	switch p.kind {
	case transportSolid:
		e.Background(p.tint)
	case transportFrosted:
		e.Material(transportFrostMaterial{p.tint})
	case transportLiquid:
		e.Material(transportLiquidMaterial{p})
	}
	if floating {
		e.Shadow(0, 9, 24, -3, p.shadow)
	}
}
