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
		ui.Text(c, "Whale").FontSize(16).FontWeight(800).LineHeight(1.15)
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
			ui.Text(c, "本地、网易云音乐、QQ 音乐与 bilibili，统一播放与收藏。").FontSize(12).TextColor(ink.muted).LineHeight(1.4)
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

const splashTotal = 1700 * time.Millisecond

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
func splashCenter(r ui.Rect) (x, y float32)       { return r.X + r.W/2, r.Y + r.H/2 }

// Coordinates and timings of the approved Whale A artwork, before window scaling.
type splashNote struct {
	launch, duration, x, y, size, tilt float32
	pair                               bool
}

var splashNotes = [...]splashNote{
	{850, 377, 503, -66, 1.02, -.13, true},
	{881, 354, 372, 22, .79, -.29, false},
	{914, 372, 612, -4, .89, .23, false},
	{953, 335, 428, -77, .59, -.22, false},
	{990, 308, 560, 51, .71, .12, true},
	{1020, 308, 463, 51, .67, -.15, false},
}

func splashEase(t, from, to float32) float32 {
	v := clamp01((t - from) / (to - from))
	return v * v * (3 - 2*v)
}

func (a *app) drawSplash(p *ui.Painter, r ui.Rect, t float32, bg ui.Color, dark bool) {
	fade := splashEase(t, 1450, 1700)
	alpha := 1 - fade
	if alpha <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	p.Fill(r, bg.Alpha(alpha), 0)
	blue := ui.RGB(67, 102, 251)
	if dark {
		blue = ui.RGB(116, 155, 255)
	}
	ink := blue.Alpha(alpha)
	cx, cy := splashCenter(r)
	scale := min(r.W/1120, r.H/1110, .54) * (1 - .045*fade)
	stage := ui.Translation(-364, -238).Then(ui.Scaling(scale, scale)).Then(ui.Translation(cx, cy))
	ease := func(start, end float32) float32 { return splashEase(t, start, end) }
	lift := 9*ease(0, 705) - 29*ease(705, 865) + 24*ease(865, 1000) - 4*ease(1000, 1190)
	angle := .03*ease(0, 698) - .135*ease(698, 866) + .119*ease(866, 1040) - .014*ease(1040, 1220)
	p.Transform(stage, 0, 0, func() {
		pose := ui.Rotation(angle * 180 / math.Pi).Then(ui.Translation(0, lift))
		p.Transform(pose, 364, 267, func() {
			drawWhaleLines(p, t, ink)
		})
		// The spout follows the head until each note separates.
		sin, cos := math.Sincos(float64(angle))
		ox := 364 + float32(126*cos+119*sin)
		oy := 267 + lift + float32(126*sin-119*cos)
		for _, note := range splashNotes {
			note.draw(p, t, ox, oy, ink)
		}
	})
	if name := ease(1050, 1410); name > 0 {
		span := ui.Span{Text: "Whale", Size: 86 * scale, Weight: 800, Color: a.pal.text.Alpha(alpha * name)}
		w, h := p.MeasureText(0, span)
		p.RichText(cx-w/2, cy+(330-25*name)*scale-h/2, 0, span)
	}
}

func drawWhaleLines(p *ui.Painter, t float32, ink ui.Color) {
	stroke := func(path *ui.Path, start, end, width float32) {
		if t <= start {
			return
		}
		u := clamp01((t - start) / (end - start))
		if u < 1 {
			path.Trim(0, .65*u+.35*splashEase(t, start, end))
		}
		p.StrokePath(path, width, ink)
	}
	var back, belly, fin, smile ui.Path
	back.MoveTo(142, 220).CubeTo(139, 195, 48, 209, 56, 111).
		CubeTo(80, 143, 130, 108, 155, 171).CubeTo(177, 110, 231, 145, 251, 111).
		CubeTo(261, 185, 194, 193, 181, 206).CubeTo(150, 237, 196, 285, 266, 272).
		CubeTo(373, 253, 431, 127, 565, 141).CubeTo(632, 148, 677, 200, 672, 258).
		CubeTo(665, 323, 577, 360, 469, 369)
	stroke(&back, 0, 410, 12)
	stroke(belly.MoveTo(142, 219).CubeTo(154, 312, 241, 384, 382, 374), 350, 489, 12)
	stroke(fin.MoveTo(473, 298).CubeTo(385, 317, 391, 392, 332, 443).QuadTo(447, 478, 497, 297), 444, 591, 11)
	stroke(smile.MoveTo(568, 267).QuadTo(612, 293, 672, 248), 552, 630, 10)
	if radius := 8.8 * splashEase(t, 588, 652); radius > 0 {
		var eye ui.Path
		p.FillPath(eye.Circle(550, 248, radius), ink)
	}
}

func (n splashNote) draw(p *ui.Painter, t, ox, oy float32, ink ui.Color) {
	if t <= n.launch {
		return
	}
	u := clamp01((t - n.launch) / n.duration)
	v := 1 - float32(math.Pow(float64(1-u), 2.35))
	arc := float32(math.Sin(math.Pi * float64(u)))
	x, y := lerp(ox, n.x, v), lerp(oy, n.y, v)-28*arc
	size := n.size * (splashEase(u, 0, 1/2.9) + .11*arc)
	tilt := n.tilt*v + float32(math.Copysign(.24, float64(n.tilt))*math.Sin(2*math.Pi*float64(u)))
	transform := ui.Scaling(size, size).Then(ui.Rotation(tilt * 180 / math.Pi)).Then(ui.Translation(x, y))
	p.Transform(transform, 0, 0, func() {
		head := func(x, y float32) {
			m := ui.Scaling(1.4, 1).Then(ui.Rotation(-24)).Then(ui.Translation(x, y))
			p.Transform(m, 0, 0, func() {
				var dot ui.Path
				p.FillPath(dot.Circle(0, 0, 10), ink)
			})
		}
		var stem ui.Path
		if n.pair {
			head(-26, 27)
			head(13, 17)
			stem.MoveTo(-20, 26).LineTo(-20, -25).LineTo(26, -37).LineTo(26, 16).LineTo(19, 16).LineTo(19, -23).LineTo(-13, -15).LineTo(-13, 26)
		} else {
			head(-9, 24)
			stem.MoveTo(-3, 24).LineTo(-3, -38).CubeTo(2, -26, 35, -24, 19, 2).CubeTo(20, -10, 11, -11, 4, -15).LineTo(4, 24)
		}
		p.FillPath(stem.Close(), ink)
	})
}
