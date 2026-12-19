package app

import (
	"bytes"
	_ "embed"
	"image"
	"log"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Whale is a Cloudy derivative; complete origin and license notices are
// retained in the source repository and distributed license files.
const (
	appSource = "https://github.com/zhongqing0322/little-whale-player"
	appOrigin = "https://github.com/egoist/mygo-cloudmusic"
)

//go:embed brand/mascot.png
var mascotPNG []byte

//go:embed brand/icon.png
var brandPNG []byte

//go:embed brand/sidebar-light.png
var sidebarLightPNG []byte

//go:embed brand/sidebar-dark.png
var sidebarDarkPNG []byte

var (
	sidebarLightIcon = embeddedBitmap(sidebarLightPNG)
	sidebarDarkIcon  = embeddedBitmap(sidebarDarkPNG)
	mascot           = embeddedBitmap(mascotPNG)
	brandIcon        = embeddedBitmap(brandPNG)
)

func (a *app) sidebarBrand(c *ui.Context) {
	icon := sidebarLightIcon
	if a.pal.dark {
		icon = sidebarDarkIcon
	}
	ui.Row(c).Height(36).Margin(0, 0, 12, 0).Padding(0, 0, 0, 8).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Image(c, icon()).Size(32, 32).Fit(ui.Contain).Shrink(0)
		ui.Column(c).Gap(1).Children(func() {
			ui.Text(c, "Whale").FontSize(16).FontWeight(800).LineHeight(1.15)
			ui.Text(c, "播放器").FontSize(11).TextColor(a.pal.muted)
		})
	})
}

func embeddedBitmap(b []byte) func() *ui.Bitmap {
	return sync.OnceValue(func() *ui.Bitmap {
		img, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			log.Printf("brand: %v", err)
			return nil
		}
		return ui.NewBitmap(img)
	})
}

func mascotView(c *ui.Context, size float32) ui.Element {
	return ui.Image(c, mascot()).Size(size, size).Fit(ui.Cover)
}

func (a *app) aboutCard(k *settingsKit) {
	c, ink := k.c, k.ink
	ui.Row(c).Padding(16, 20).Gap(14).AlignItems(ui.Center).Children(func() {
		ui.Image(c, brandIcon()).Size(52, 52).Fit(ui.Cover).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, "Whale").FontSize(16).FontWeight(700)
			ui.Text(c, "版本 "+mygo.App.Version()).FontSize(13).TextColor(ink.muted)
			ui.Text(c, "本地、网易云音乐、QQ 音乐与 B 站，统一播放与收藏。").FontSize(12).TextColor(ink.muted).LineHeight(1.4)
		})
	})
}

func openLink(url string) {
	go func() {
		if err := mygo.Shell.OpenExternal(url); err != nil {
			log.Printf("open %s: %v", url, err)
		}
	}()
}

const splashTotal = 2200 * time.Millisecond

func (a *app) splash(c *ui.Context) {
	if a.splashed {
		return
	}
	if a.motion != motionFull {
		a.splashed = true
		return
	}
	now := c.Now()
	if a.splashAt.IsZero() {
		a.splashAt = now
	}
	gone := now.Sub(a.splashAt)
	if gone >= splashTotal {
		a.splashed = true
		return
	}
	c.After(splashTotal - gone)
	bg, dark := a.pal.bg, a.pal.dark
	ui.Box(c.Key("splash")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		gone := p.Now().Sub(a.splashAt)
		if gone < splashTotal {
			p.AnimationFrame()
		}
		a.drawSplash(p, r, float32(splashTime(gone).Milliseconds()), bg, dark)
	})
}

func splashTime(gone time.Duration) time.Duration { return min(max(gone, 0), splashTotal) }
func splashCenter(r ui.Rect) (x, y float32)       { return r.X + r.W/2, r.Y + r.H/2 - 22 }

// Original Whale introduction: a sound wave folds into a swimming whale.
type whaleIntroPoint struct{ x, y float32 }
type whaleIntroCurve [4]whaleIntroPoint

var whaleIntroOutline = sync.OnceValue(func() []whaleIntroPoint {
	curves := []whaleIntroCurve{
		{{-91, -37}, {-94, -21}, {-88, -9}, {-71, -1}},
		{{-71, -1}, {-87, 8}, {-95, 17}, {-96, 32}},
		{{-96, 32}, {-74, 38}, {-60, 23}, {-53, 10}},
		{{-53, 10}, {-28, 48}, {12, 53}, {48, 34}},
		{{48, 34}, {68, 26}, {79, 12}, {84, -6}},
		{{84, -6}, {86, -30}, {62, -51}, {28, -52}},
		{{28, -52}, {-8, -54}, {-33, -31}, {-53, -12}},
		{{-53, -12}, {-61, -25}, {-77, -37}, {-91, -37}},
	}
	var points []whaleIntroPoint
	for _, curve := range curves {
		for i := 0; i < 20; i++ {
			points = append(points, whaleIntroBezier(curve, float32(i)/20))
		}
	}
	return append(points, curves[len(curves)-1][3])
})

func whaleIntroBezier(curve whaleIntroCurve, t float32) whaleIntroPoint {
	a, b := 1-t, t
	return whaleIntroPoint{
		a*a*a*curve[0].x + 3*a*a*b*curve[1].x + 3*a*b*b*curve[2].x + b*b*b*curve[3].x,
		a*a*a*curve[0].y + 3*a*a*b*curve[1].y + 3*a*b*b*curve[2].y + b*b*b*curve[3].y,
	}
}

func (a *app) drawSplash(p *ui.Painter, r ui.Rect, t float32, bg ui.Color, dark bool) {
	span := func(from, to float32) float32 { return clamp01((t - from) / (to - from)) }
	ease := func(v float32) float32 { return v * v * (3 - 2*v) }
	reveal, morph := ease(span(0, 350)), ease(span(300, 1000))
	alpha := 1 - ease(span(1750, 2200))
	if alpha <= 0 {
		return
	}
	p.Fill(r, bg.Alpha(alpha), 0)
	cx, cy := splashCenter(r)
	centerY := cy - 23 - 2*morph*float32(math.Sin(float64(t)*.003))
	scale := min(float32(1.12), r.W/650)
	glow := ui.Rect{X: cx - 68, Y: centerY - 44, W: 136, H: 88}
	p.Shadow(glow, 40, 0, 0, 130, 35, a.pal.accent.Alpha(.09*alpha*morph))
	points := whaleIntroOutline()
	var outline ui.Path
	limit := int(reveal * float32(len(points)-1))
	for i := 0; i <= limit; i++ {
		q := float32(i) / float32(len(points)-1)
		target := points[i]
		tail := clamp01((-target.x - 40) / 55)
		target.y += 6 * tail * float32(math.Sin(float64(max(t-900, 0))*.009))
		waveX := -110 + 220*q
		waveY := 9 * float32(math.Sin(float64(q)*math.Pi)) * float32(math.Sin(float64(q)*math.Pi*5-float64(t)*.006))
		at := whaleIntroPoint{
			cx + scale*lerp(waveX, target.x, morph),
			centerY + scale*lerp(waveY, target.y, morph),
		}
		if i == 0 {
			outline.MoveTo(at.x, at.y)
		} else {
			outline.LineTo(at.x, at.y)
		}
	}
	if morph > .95 {
		p.FillPath(&outline, a.pal.accent.Alpha(.035*alpha))
	}
	p.StrokePath(&outline, 2.4, a.pal.accent.Alpha(alpha))
	detail := ease(span(850, 1150)) * alpha
	if detail > 0 {
		p.Fill(ui.Rect{X: cx + 58*scale - 2.6, Y: centerY - 20*scale - 2.6, W: 5.2, H: 5.2}, a.pal.accent.Alpha(detail), 2.6)
		curves := []whaleIntroCurve{
			{{84, -6}, {60, 11}, {34, 20}, {14, 15}},
			{{15, 21}, {8, 36}, {-2, 43}, {-12, 44}},
			{{-12, 44}, {-10, 30}, {-7, 24}, {-2, 20}},
		}
		for _, curve := range curves {
			var path ui.Path
			path.MoveTo(cx+curve[0].x*scale, centerY+curve[0].y*scale).CubeTo(cx+curve[1].x*scale, centerY+curve[1].y*scale, cx+curve[2].x*scale, centerY+curve[2].y*scale, cx+curve[3].x*scale, centerY+curve[3].y*scale)
			p.StrokePath(&path, 1.7, a.pal.accent.Alpha(detail*.75))
		}
	}
	name := ease(span(900, 1250)) * alpha
	if name > 0 {
		const size = 34
		width, _ := p.MeasureText(0, ui.Span{Text: "Whale", Size: size})
		p.Text(cx-width/2, cy+56+10*(1-ease(span(900, 1250))), "Whale", size, a.pal.text.Alpha(name))
	}
	for i := 0; i < 3; i++ {
		phase := span(1050+float32(i)*85, 1710+float32(i)*75)
		if phase <= 0 || phase >= 1 {
			continue
		}
		dx := -86 - float32(i)*9 - 20*phase
		dy := -28 - 115*phase*(1-phase) + 144*phase*phase
		radius := float32(2.5) - float32(i)*.3
		p.Fill(ui.Rect{X: cx + dx*scale - radius, Y: centerY + dy*scale - radius, W: radius * 2, H: radius * 2}, a.pal.accent.Alpha(alpha*.65), radius)
	}
	ripple := ease(span(1560, 2110))
	if ripple > 0 {
		for layer := 0; layer < 2; layer++ {
			rx := 14 + 85*ripple + float32(layer)*12
			ry := 3 + 6*ripple + float32(layer)*2
			var ring ui.Path
			for step := 0; step <= 48; step++ {
				angle := float64(step) * math.Pi / 24
				x, y := cx-103+rx*float32(math.Cos(angle)), cy+112+ry*float32(math.Sin(angle))
				if step == 0 {
					ring.MoveTo(x, y)
				} else {
					ring.LineTo(x, y)
				}
			}
			p.StrokePath(&ring, 1, a.pal.accent.Alpha(.24*(1-ripple*.7)*alpha))
		}
	}
}
