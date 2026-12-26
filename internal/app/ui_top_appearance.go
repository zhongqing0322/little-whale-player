package app

import "github.com/egoist/mygo/ui"

var bookAppearances = [...]struct {
	id, label string
	icon      *ui.SVG
}{
	{"light", "浅色", iconSun},
	{"dark", "深色", iconMoon},
	{"system", "跟随系统", iconMonitor},
}

// Both library shells show the same glyph for the chosen appearance source.
func appearanceIcon(appearance string) *ui.SVG {
	for _, mode := range bookAppearances {
		if appearance == mode.id {
			return mode.icon
		}
	}
	return iconMonitor
}

func (a *app) topAppearance(c *ui.Context) {
	button := iconButton(c, appearanceIcon(a.settings.Appearance), 17, a.pal.muted, "外观与主题色")
	if !button.Clicked() {
		return
	}
	a.showAppearanceMenu(c, button)
}

// Same appearance picker in both library shells, always anchored to the
// control which opened it. A theme change never changes navigation or format.
func (a *app) showAppearanceMenu(c *ui.Context, button ui.Element) {
	s := &a.settings
	at := button.Bounds()
	appearances := make([]menuAction, 0, len(bookAppearances))
	for _, mode := range bookAppearances {
		appearances = append(appearances, menuAction{label: mode.label, icon: mode.icon, checked: s.Appearance == mode.id, do: func() {
			if s.Appearance != mode.id {
				s.Appearance = mode.id
				a.revealTheme(at, a.changed)
			}
		}})
	}
	setAccent := func(hex string) {
		s.Accent, s.AccentCover = hex, false
		a.changed()
	}
	colors := make([]menuAction, 0, len(accentColors)+2)
	for _, choice := range accentColors {
		label := choice.label
		if choice.hex == "" {
			label = "默认主题色"
		}
		colors = append(colors, menuAction{label: label, checked: !s.AccentCover && s.Accent == choice.hex, do: func() {
			setAccent(choice.hex)
		}})
	}
	if a.sysAccent != "" || s.Accent == accentSystem {
		colors = append(colors, menuAction{label: "跟随系统主题色", checked: !s.AccentCover && s.Accent == accentSystem, do: func() {
			setAccent(accentSystem)
		}})
	}
	base := paletteFor(c.Theme())
	a.menuBelow(button, false, [][]menuAction{appearances, {
		{label: "跟随歌曲封面", icon: iconDisc, checked: s.AccentCover, do: func() {
			s.AccentCover = !s.AccentCover
			a.changed()
		}},
		{label: "主题色", sub: [][]menuAction{colors}},
		{label: "自定义主题色…", do: func() {
			a.openAccentPicker(at, base.accent)
		}},
	}}, nil)
}
