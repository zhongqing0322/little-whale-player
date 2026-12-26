package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// A small retained surface is used for each actual background. It is
// repainted at a bounded 24 Hz while playing, once while paused/static,
// and held through track/style swaps. No duplicate full-window blur.
type foliaBackdropKey struct {
	mode                    string
	art                     *artwork
	look                    foliaPlaybackLook
	tint                    ui.Color
	w, h                    int
	geometry                bool
	monetHalf, monetStreaks bool
	monetImage              *ui.Bitmap
}
type foliaBackdropState struct {
	key           foliaBackdropKey
	image, before *ui.Canvas
	at, lastPaint time.Time
	phase         float64
	latent        latentState
}

// Cover treatments are independently colored and do not alter the image
// in the library. Monet processes/crops the cover into two diagonal
// treatments. Nomand uses a theme-colored ordered dot/pixel quantizer.
const foliaCoverTreatmentSource = `package main
var Base vec4
var Accent vec4
var Secondary vec4
var Ink vec4
var Mode float
var Aspect float
var Half float
var Streaks float
var Night float

func sampleFit(uv vec2, aspect float) vec3 {
	s := image0Size()
	ratio := s.x / max(s.y,1.0)
	if ratio > aspect {
		uv.x = 0.5 + (uv.x - 0.5)*aspect/ratio
	} else {
		uv.y = 0.5 + (uv.y - 0.5)*ratio/aspect
	}
	return image0Sample(clamp(uv,vec2(0.0),vec2(1.0))*s).rgb
}
func sampleCover(uv vec2) vec3 {
	return sampleFit(uv,Aspect)
}
func lum(c vec3) float { return dot(c,vec3(.2126,.7152,.0722)) }
func dither(p vec2) float {
	q := mod(floor(p),2.0)
	return mod(q.x*2.0+q.y*3.0,4.0)/4.0
}
func Fragment(dst vec4,pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	if Mode < .5 {
		// Native retained treatment: a softly washed recognizable
		// cover spanning the window, or the source's masked left pane.
		imguv := uv
		fitAspect := Aspect
		mask := 1.0
		if Half > .5 {
			imguv.x = uv.x/.68
			fitAspect = Aspect*.68
			mask = 1.0-smoothstep(.32,.68,uv.x)
		}
		d := vec2(.003,.003)
		col := sampleFit(imguv,fitAspect)*.48
		col += sampleFit(imguv+vec2(d.x,0.0),fitAspect)*.13
		col += sampleFit(imguv-vec2(d.x,0.0),fitAspect)*.13
		col += sampleFit(imguv+vec2(0.0,d.y),fitAspect)*.13
		col += sampleFit(imguv-vec2(0.0,d.y),fitAspect)*.13
		g := lum(col)
		col = clamp(mix(vec3(g),col,1.05),vec3(0.0),vec3(1.0))
		wash := mix(Base.rgb,Accent.rgb,(1.0-g)*.30)
		col = mix(col,wash,.34)
		strength := mix(.60,.43,Night)
		tone := mix(Base.rgb,col,strength*mask)
		bloom := 1.0-smoothstep(.0,.49,distance(uv,vec2(.18,.34)))
		tone = mix(tone,Accent.rgb,bloom*.13)
		tone = mix(tone,Base.rgb,smoothstep(.45,1.0,uv.x)*.18)
		if Streaks > .5 {
			// Sparse narrow vertical film streaks, not a fake waveform.
			column := floor(uv.x*18.0)
			segX := mod(uv.x*18.0,1.0)
			segY := mod(column*.173,1.0)*.76
			if segX < 18.0/max(size.x,1.0) && uv.y > segY && uv.y < segY+.28 {
				tone = mix(tone,Ink.rgb,.12)
			}
		}
		return vec4(tone,1.0)
	}
	cell := max(1.0,rectSize().x/150.0)
	g := floor(pos/cell)
	col := sampleCover((g+.5)*cell/size)
	value := lum(col)
	threshold := dither(g)
	bright := step(.50,value*.90+threshold*.36)
	dark := mix(Base.rgb,Secondary.rgb,.13)
	light := mix(Base.rgb,Accent.rgb,.40)
	outColor := mix(dark,light,bright)
	return vec4(outColor,1.0)
}
`

var foliaCoverTreatment = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(foliaCoverTreatmentSource) })

func foliaBackdropTint(look foliaPlaybackLook, tint ui.Color, source string) ui.Color {
	if source == "cover" {
		return tint
	}
	// Independent themes influence both field and grain while preserving
	// the current cover as one of the mesh's real inputs.
	return tint.Mix(look.Accent, .30)
}

func paintFoliaCommon(p *ui.Painter, r ui.Rect, art *artwork, look foliaPlaybackLook, phase float64, geometry bool) {
	p.Fill(r, look.BG, 0)
	if art != nil && art.backdrop != nil {
		bw, bh := art.backdrop.Size()
		if bw > 0 && bh > 0 {
			p.ImageRegion(art.backdrop, ui.Rect{}, coverRect(r, float32(bw), float32(bh)), ui.ImageOptions{Tint: white.Alpha(.30)})
		}
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 115, Stops: []ui.GradientStop{
		{At: 0, Color: look.Accent.Alpha(.12)}, {At: .52, Color: look.BG.Alpha(.20)}, {At: 1, Color: look.Secondary.Alpha(.18)},
	}}, 0)
	if !geometry {
		return
	}
	for i := 0; i < 6; i++ {
		seed := float64(i) * 12.319
		x := r.W*lineRandom(seed, 3) + float32(math.Sin(phase*.19+seed))*r.W*.035
		y := r.H*lineRandom(seed, 5) + float32(math.Cos(phase*.13+seed))*r.H*.045
		sz := min(r.W, r.H) * (.10 + .15*lineRandom(seed, 9))
		col := look.Accent.Mix(look.Secondary, lineRandom(seed, 7)).Alpha(.08)
		if i%2 == 0 {
			p.Stroke(ui.Rect{X: x - sz/2, Y: y - sz/2, W: sz, H: sz}, col, sz/2, 1.2)
		} else {
			d := ui.Rect{X: x - sz/2, Y: y - sz/2, W: sz, H: sz}
			p.Transform(ui.Rotation(float32(phase*7)+float32(i)*19), x, y, func() { p.Stroke(d, col, 3, 1.2) })
		}
	}
}

func paintFoliaSora(p *ui.Painter, r ui.Rect, look foliaPlaybackLook, phase float64) {
	bg := ui.RGB(255, 255, 255)
	if look.Dark {
		bg = ui.RGB(0, 0, 0)
	}
	p.Fill(r, bg, 0)
	for i := 0; i < 112; i++ {
		seed := float64(i) * 90.13
		u := float64(lineRandom(seed, 3)) + phase*(.001+.003*float64(lineRandom(seed, 5)))
		x := float32(u-math.Floor(u)) * r.W
		y := lineRandom(seed, 7) * r.H
		s := float32(.55) + lineRandom(seed, 9)*1.35
		s *= max(.45, r.W/1100)
		tw := float32(.60 + .40*math.Sin(phase*.7+seed))
		col := look.Accent.Mix(look.Ink, lineRandom(seed, 11)).Alpha(.20 + .36*tw)
		p.Fill(ui.Rect{X: x, Y: y, W: s, H: s}, col, s/2)
	}
}

func (a *app) drawFoliaPlaybackBackdrop(c *ui.Context, art *artwork, tint ui.Color, artOpacity float32) {
	prefs := a.settings.Visualizer
	look := a.foliaAppearance()
	if prefs.Transparent {
		return
	}
	if prefs.Background == "url" {
		// This native mode is an explicitly selected local still image,
		// never a fetched page or embedded remote video.
		opacity := clamp01(float32(prefs.BackgroundOpacity)) * artOpacity
		a.drawFoliaCustomBackdrop(c, look, opacity)
		if !prefs.DisableVignette {
			ui.Box(c.Key("folia-custom-vignette")).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().
				Draw(func(p *ui.Painter, r ui.Rect) { paintFoliaVignette(p, r, look, opacity) })
		}
		return
	}
	var custom *ui.Bitmap
	if prefs.Background == "monet" && prefs.MonetBGSource == "custom" {
		custom = a.foliaCustomBitmap()
	}
	// Stable geometry, one retained layer for every mode. Cover source
	// is the *playing* art, never the poster/playlist hovered beneath it.
	box := ui.Box(c.Key("folia-background")).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough()
	state := ui.Local(box, "folia-visualizer-background", func() foliaBackdropState { return foliaBackdropState{} })
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		now := p.Now()
		maxSide := float32(640)
		if !p.Accelerated() {
			maxSide = 320
		}
		scale := min(1, maxSide/max(r.W, r.H))
		cw, ch := max(1, int(r.W*scale)), max(1, int(r.H*scale))
		key := foliaBackdropKey{mode: prefs.Background, art: art, look: look, tint: tint, w: cw, h: ch, geometry: !prefs.DisableGeometry}
		if prefs.Background == "monet" {
			key.monetHalf = prefs.MonetBGLayout == "half-pane-gradient"
			key.monetStreaks = prefs.MonetStreaks && !prefs.DisableGeometry
			key.monetImage = custom
		}
		changed := state.image == nil || state.key != key
		if changed {
			state.before, state.image, state.at = state.image, ui.NewCanvas(cw, ch), now
			state.key = key
		}
		running := a.pl.Playing() && a.foliaLyricsMotion() && p.Accelerated()
		animated := prefs.Background == "common" && !prefs.DisableGeometry || prefs.Background == "latent" || prefs.Background == "sora"
		due := now.Sub(state.lastPaint) >= time.Second/24
		if changed || running && animated && due {
			dt := now.Sub(state.lastPaint).Seconds()
			if dt < 0 || dt > .12 {
				dt = 1.0 / 24
			}
			if running && animated {
				state.phase += dt
			}
			state.lastPaint = now
			state.image.Draw(p, func(cp *ui.Painter) {
				s := ui.Rect{W: float32(cw), H: float32(ch)}
				switch prefs.Background {
				case "latent":
					tune := a.settings.latentTune()
					levels, live := a.pl.Levels()
					if running {
						state.latent.step(dt, 1, levels, live, false, tune)
					}
					in := &latentInput{state: state.latent, grain: cp.Accelerated(), scale: scale, tune: tune, picture: true}
					if art != nil && !art.failed {
						in.palette = art.palette
					}
					drawLatent(cp, s, foliaBackdropTint(look, tint, prefs.ThemeSource), in)
					// The original mesh is deeply colored. Daylight
					// gets its own pearl paper treatment without
					// replacing that field with an unrelated gray.
					veil := float32(.26)
					if !look.Dark {
						veil = .64
					}
					cp.Fill(s, look.BG.Alpha(veil), 0)
				case "monet", "nomand":
					bmp := bitmap(art)
					if prefs.Background == "monet" && custom != nil {
						bmp = custom
					}
					if bmp == nil {
						paintFoliaCommon(cp, s, art, look, 0, false)
						return
					}
					mode := float32(0)
					if prefs.Background == "nomand" {
						mode = 1
					}
					flag := func(v bool) float32 {
						if v {
							return 1
						}
						return 0
					}
					opts := shader.Options{Uniforms: map[string]any{
						"Base": look.BG, "Accent": look.Accent, "Secondary": look.Secondary, "Ink": look.Ink,
						"Mode": mode, "Aspect": s.W / max(1, s.H), "Half": flag(key.monetHalf), "Streaks": flag(key.monetStreaks), "Night": flag(look.Dark),
					}}
					opts.Images[0] = bmp
					foliaCoverTreatment().Draw(cp, s, opts)
				case "sora":
					paintFoliaSora(cp, s, look, state.phase)
				default:
					paintFoliaCommon(cp, s, art, look, state.phase, key.geometry)
				}
			})
		}
		// Drift repositions the already retained image; never rerun the
		// shader on each animation frame. Idle/reduced-motion stays still.
		monetMotion := prefs.Background == "monet" && prefs.MonetDrift && running
		if monetMotion && due && !changed {
			dt := min(.12, max(0, now.Sub(state.lastPaint).Seconds()))
			state.phase += dt
			state.lastPaint = now
		}
		target := r
		if monetMotion {
			target = foliaMonetDriftRect(r, state.phase)
		}
		opacity := clamp01(float32(prefs.BackgroundOpacity)) * artOpacity
		if state.image != nil {
			p.ImageRegion(state.image.Bitmap(), ui.Rect{}, target, ui.ImageOptions{Tint: white.Alpha(opacity)})
		}
		if state.before != nil {
			k := easeRange(float32(now.Sub(state.at))/float32(backdropFade), 0, 1)
			if a.foliaLyricsMotion() && k < 1 {
				p.ImageRegion(state.before.Bitmap(), ui.Rect{}, target, ui.ImageOptions{Tint: white.Alpha(opacity * (1 - k))})
				p.AnimationFrame()
			} else {
				state.before = nil
			}
		}
		if running && animated || monetMotion {
			p.After(time.Second / 24)
		}
		if !prefs.DisableVignette {
			paintFoliaVignette(p, r, look, opacity)
		}
	})
}

func paintFoliaVignette(p *ui.Painter, r ui.Rect, look foliaPlaybackLook, opacity float32) {
	// The light center/dark edge is Folia's common shell treatment.
	// A single cached 128px mask, no live blur.
	mask := immersiveDarkVeil()
	if !look.Dark {
		mask = immersiveLightVeil()
	}
	p.ImageRegion(mask, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(.24 * opacity)})
}

// A slow bounded pan of a cached image, with enough overscan that no
// edge ever peeks through. This is visual drift, not an audio response.
func foliaMonetDriftRect(r ui.Rect, t float64) ui.Rect {
	dx := r.W * .017 * float32(math.Sin(t*.155))
	dy := r.H * .012 * float32(math.Cos(t*.114)-1)
	return ui.Rect{X: r.X - r.W*.04 + dx, Y: r.Y - r.H*.04 + dy, W: r.W * 1.08, H: r.H * 1.08}
}
