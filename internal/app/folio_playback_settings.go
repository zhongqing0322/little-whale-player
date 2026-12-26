package app

import (
	"encoding/hex"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

// These are the source-aligned modes whose native renderers are actually
// implemented. The picker never presents unsupported Folia/WebGL entries.
type foliaChoice struct{ id, label string }

var foliaStyleOptions = []foliaChoice{
	{"classic", "流光"}, {"partita", "云阶"}, {"fume", "浮名"}, {"tilt", "倾诉"},
	{"claddagh", "回环"}, {"monet", "莫奈"}, {"pendolo", "擒纵"},
	{"cappella", "群唱"}, {"still", "静止"},
}

var foliaBackgroundOptions = []foliaChoice{
	{"common", "通用"}, {"latent", "隐现"}, {"monet", "莫奈"},
	{"nomand", "漫游"}, {"sora", "空"}, {"url", "自定义图片"},
}

var foliaSceneOptions = []foliaChoice{{"off", "关"}, {"cinema", "影厅"}}
var foliaThemeOptions = []foliaChoice{{"ocean", "深蓝"}, {"mist", "雾灰"}, {"violet", "紫霞"}, {"rose", "暖樱"}, {"night", "墨夜"}}
var foliaAppearanceOptions = []foliaChoice{{"system", "跟随应用"}, {"light", "浅色"}, {"dark", "深色"}}
var foliaSubtitleOptions = []foliaChoice{{"translation", "翻译"}, {"romanization", "音译"}, {"both", "双语"}, {"none", "关闭"}}

// The independent scene, lyric style, backdrop and theme axes are persisted
// together. They never select a browse route or create another audio player.
type foliaPlaybackSettings struct {
	Version            int     `json:"version"`
	Scene              string  `json:"scene"`
	Style              string  `json:"style"`
	Background         string  `json:"background"`
	BackgroundImage    string  `json:"backgroundImage,omitempty"`
	ThemeSource        string  `json:"themeSource"`
	ThemePreset        string  `json:"themePreset"`
	Appearance         string  `json:"appearance"`
	CustomPrimary      string  `json:"customPrimary"`
	CustomSecondary    string  `json:"customSecondary"`
	CustomAccent       string  `json:"customAccent"`
	CustomBackground   string  `json:"customBackground"`
	Transparent        bool    `json:"transparent"`
	Static             bool    `json:"static"`
	DisableVignette    bool    `json:"disableVignette"`
	DisableGeometry    bool    `json:"disableGeometry"`
	ShowLyrics         bool    `json:"showLyrics"`
	Mirror             bool    `json:"mirror"`
	RandomStyle        bool    `json:"randomStyle"`
	AlwaysBack         bool    `json:"alwaysBack"`
	BackgroundOpacity  float64 `json:"backgroundOpacity"`
	VisualizerOpacity  float64 `json:"visualizerOpacity"`
	SubtitleScale      float64 `json:"subtitleScale"`
	SubtitleMode       string  `json:"subtitleMode"`
	Portrait           string  `json:"portrait"`
	Description        string  `json:"description"`
	OrbitAxis          bool    `json:"orbitAxis"`
	OrbitRadius        float64 `json:"orbitRadius"`
	OrbitFocus         float64 `json:"orbitFocus"`
	OrbitTilt          float64 `json:"orbitTilt"`
	ClockworkCover     bool    `json:"clockworkCover"`
	ClockworkGears     string  `json:"clockworkGears"`
	ClockworkGradient  bool    `json:"clockworkGradient"`
	ClockworkRadius    float64 `json:"clockworkRadius"`
	ClockworkArc       float64 `json:"clockworkArc"`
	ClockworkFocus     float64 `json:"clockworkFocus"`
	MonetPortraitStyle string  `json:"monetPortraitStyle"`
	MonetHanger        string  `json:"monetHanger"`
	MonetOffset        float64 `json:"monetOffset"`
	MonetAudio         bool    `json:"monetAudio"`
	MonetFontScale     float64 `json:"monetFontScale"`
	MonetBGLayout      string  `json:"monetBGLayout"`
	MonetBGSource      string  `json:"monetBGSource"`
	MonetStreaks       bool    `json:"monetStreaks"`
	MonetDrift         bool    `json:"monetDrift"`
}

// A complete appearance shared by the stage, the companion panels,
// floating control island and window controls; not the browsing palette.
type foliaPlaybackLook struct {
	Dark                                        bool
	BG, Ink, Secondary, Accent, Panel, OnAccent ui.Color
}

func defaultFoliaPlaybackSettings() foliaPlaybackSettings {
	return foliaPlaybackSettings{
		Version: 2, Scene: "off", Style: "monet", Background: "monet", ThemeSource: "cover",
		ThemePreset: "ocean", Appearance: "system",
		CustomPrimary: "#e9edf4", CustomSecondary: "#a8b3c8", CustomAccent: "#85aeff", CustomBackground: "#18233a",
		ShowLyrics: true, AlwaysBack: false, BackgroundOpacity: .75, VisualizerOpacity: 1, SubtitleScale: 1,
		SubtitleMode: "translation", Portrait: "cover", Description: "auto",
		OrbitAxis: true, OrbitRadius: 1, OrbitFocus: .65, OrbitTilt: 45,
		ClockworkGears: "subtle", ClockworkGradient: true, ClockworkRadius: .42, ClockworkArc: 100, ClockworkFocus: 1.25,
		MonetPortraitStyle: "square", MonetHanger: "auto", MonetAudio: true, MonetFontScale: 1.2,
		MonetBGLayout: "full-overlay", MonetBGSource: "cover", MonetStreaks: true, MonetDrift: true,
	}
}

func foliaHasChoice(list []foliaChoice, id string) bool {
	for _, opt := range list {
		if opt.id == id {
			return true
		}
	}
	return false
}
func foliaChoiceLabel(list []foliaChoice, id string) string {
	for _, opt := range list {
		if opt.id == id {
			return opt.label
		}
	}
	return id
}
func foliaChoiceCycle(list []foliaChoice, id string, delta int) string {
	if len(list) == 0 {
		return id
	}
	for i, opt := range list {
		if opt.id == id {
			return list[((i+delta)%len(list)+len(list))%len(list)].id
		}
	}
	return list[0].id
}
func foliaClamp(v, low, high, def float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return def
	}
	return min(high, max(low, v))
}
func foliaColorHex(value, def string) string {
	value = strings.TrimSpace(value)
	if len(value) != 7 || value[0] != '#' {
		return def
	}
	if _, err := hex.DecodeString(value[1:]); err != nil {
		return def
	}
	return strings.ToLower(value)
}
func foliaSubtitleMode(trans, roman bool) string {
	switch {
	case trans && roman:
		return "both"
	case trans:
		return "translation"
	case roman:
		return "romanization"
	default:
		return "none"
	}
}

func (p *foliaPlaybackSettings) normalize() {
	d := defaultFoliaPlaybackSettings()
	if *p == (foliaPlaybackSettings{}) {
		*p = d
		return
	}
	// Version one shipped the wrong default (permanent return). Upgrade
	// only that option; every other personalised appearance stays intact.
	// Once migrated, a listener may enable the explicit option again.
	if p.Version < 2 {
		p.AlwaysBack = false
	}
	p.Version = 2
	if !foliaHasChoice(foliaStyleOptions, p.Style) {
		p.Style = d.Style
	}
	if !foliaHasChoice(foliaSceneOptions, p.Scene) {
		p.Scene = d.Scene
	}
	if !foliaHasChoice(foliaBackgroundOptions, p.Background) {
		p.Background = d.Background
	}
	if !foliaHasChoice(foliaThemeOptions, p.ThemePreset) {
		p.ThemePreset = d.ThemePreset
	}
	if !foliaHasChoice(foliaAppearanceOptions, p.Appearance) {
		p.Appearance = d.Appearance
	}
	if !foliaHasChoice(foliaSubtitleOptions, p.SubtitleMode) {
		p.SubtitleMode = d.SubtitleMode
	}
	switch p.ThemeSource {
	case "default", "cover", "custom":
	default:
		p.ThemeSource = d.ThemeSource
	}
	switch p.Portrait {
	case "cover", "none":
	default:
		p.Portrait = d.Portrait
	}
	switch p.Description {
	case "auto", "always", "never":
	default:
		p.Description = d.Description
	}
	p.CustomPrimary = foliaColorHex(p.CustomPrimary, d.CustomPrimary)
	p.CustomSecondary = foliaColorHex(p.CustomSecondary, d.CustomSecondary)
	p.CustomAccent = foliaColorHex(p.CustomAccent, d.CustomAccent)
	p.CustomBackground = foliaColorHex(p.CustomBackground, d.CustomBackground)
	p.BackgroundImage = localFoliaImagePath(p.BackgroundImage)
	p.BackgroundOpacity = foliaClamp(p.BackgroundOpacity, 0, 1, d.BackgroundOpacity)
	p.VisualizerOpacity = foliaClamp(p.VisualizerOpacity, .2, 1, d.VisualizerOpacity)
	p.SubtitleScale = foliaClamp(p.SubtitleScale, .5, 2, d.SubtitleScale)
	p.OrbitRadius = foliaClamp(p.OrbitRadius, .5, 1.6, d.OrbitRadius)
	p.OrbitFocus = foliaClamp(p.OrbitFocus, 0, 1.3, d.OrbitFocus)
	p.OrbitTilt = foliaClamp(p.OrbitTilt, 0, 75, d.OrbitTilt)
	switch p.ClockworkGears {
	case "none", "subtle", "full":
	default:
		p.ClockworkGears = d.ClockworkGears
	}
	p.ClockworkRadius = foliaClamp(p.ClockworkRadius, .25, .72, d.ClockworkRadius)
	p.ClockworkArc = foliaClamp(p.ClockworkArc, 55, 145, d.ClockworkArc)
	p.ClockworkFocus = foliaClamp(p.ClockworkFocus, 1, 2, d.ClockworkFocus)
	if p.MonetPortraitStyle != "square" && p.MonetPortraitStyle != "rectangular" {
		p.MonetPortraitStyle = d.MonetPortraitStyle
	}
	switch p.MonetHanger {
	case "auto", "always", "never":
	default:
		p.MonetHanger = d.MonetHanger
	}
	if p.MonetBGLayout != "full-overlay" && p.MonetBGLayout != "half-pane-gradient" {
		p.MonetBGLayout = d.MonetBGLayout
	}
	if p.MonetBGSource != "cover" && p.MonetBGSource != "custom" {
		p.MonetBGSource = d.MonetBGSource
	}
	if p.BackgroundImage == "" && p.MonetBGSource == "custom" {
		p.MonetBGSource = "cover"
	}
	p.MonetOffset = foliaClamp(p.MonetOffset, -150, 0, d.MonetOffset)
	p.MonetFontScale = foliaClamp(p.MonetFontScale, .7, 1.5, d.MonetFontScale)
}

// Both the new appearance panel and the original lyric settings use the
// same translation flags; no independent contradictory display setting.
func (s *settings) syncFoliaSubtitle() {
	s.Visualizer.SubtitleMode = foliaSubtitleMode(s.LyricTrans, s.LyricRoman)
}
func (s *settings) applyFoliaSubtitle() {
	s.LyricTrans = s.Visualizer.SubtitleMode == "translation" || s.Visualizer.SubtitleMode == "both"
	s.LyricRoman = s.Visualizer.SubtitleMode == "romanization" || s.Visualizer.SubtitleMode == "both"
}
func (a *app) setFoliaVisualizer(edit func(*foliaPlaybackSettings)) {
	p := a.settings.Visualizer
	p.normalize()
	old := p
	edit(&p)
	p.normalize()
	if p.Style != old.Style {
		p.RandomStyle = false
	}
	if old == p {
		return
	}
	a.settings.Visualizer = p
	a.settings.applyFoliaSubtitle()
	if !a.more.npImmersive.appearanceDirty {
		a.settings.save()
	}
	a.redraw()
}
func (a *app) setFoliaStyle(id string) {
	a.setFoliaVisualizer(func(p *foliaPlaybackSettings) { p.Style = id; p.RandomStyle = false })
}
func (a *app) setFoliaLyricScale(value float64) {
	value = foliaClamp(value, .6, 2, 1)
	if a.settings.LyricScale == value {
		return
	}
	a.settings.LyricScale = value
	if !a.more.npImmersive.appearanceDirty {
		a.settings.save()
	}
	a.redraw()
}
func (a *app) resetFoliaVisualizer() {
	a.setFoliaVisualizer(func(p *foliaPlaybackSettings) { *p = defaultFoliaPlaybackSettings() })
}

// Stable per-track selection. It is resolved from the active real song,
// not a new random number every frame, and never changes the audio queue.
func (a *app) foliaStyle() string {
	p := a.settings.Visualizer
	if !foliaHasChoice(foliaStyleOptions, p.Style) {
		p.Style = defaultFoliaPlaybackSettings().Style
	}
	if !p.RandomStyle || len(foliaStyleOptions) == 0 || a.pl == nil || a.pl.Current() == nil {
		return p.Style
	}
	tr := a.pl.Current()
	key := uint64(tr.ID)
	for _, ch := range tr.Name {
		key = (key ^ uint64(ch)) * 1099511628211
	}
	key ^= key >> 33
	key *= 0xff51afd7ed558ccd
	key ^= key >> 33
	return foliaStyleOptions[key%uint64(len(foliaStyleOptions))].id
}
