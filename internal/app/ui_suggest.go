package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"strings"
)

// The popup holds plain queries. Typing never sends partial text to a provider.
type suggestState struct {
	query string
	items []string
}

func (a *app) dismissSuggestions() { a.suggestions = suggestState{} }
func (a *app) recentKeywords(q string) []string {
	var out []string
	for _, h := range a.settings.SearchHistory {
		if !strings.EqualFold(q, h) {
			out = append(out, h)
		}
		if len(out) == 3 {
			break
		}
	}
	return out
}
func (a *app) suggest(q string) {
	if a.suggestions.query == q {
		return
	}
	state := suggestState{query: q}
	seen := map[string]bool{strings.ToLower(q): true}
	for _, h := range a.recentKeywords(q) {
		seen[strings.ToLower(h)] = true
	}
	add := func(word string) {
		word = strings.Join(strings.Fields(word), " ")
		key := strings.ToLower(word)
		if len(state.items) < 5 && !seen[key] && strings.Contains(key, strings.ToLower(q)) {
			seen[key] = true
			state.items = append(state.items, word)
		}
	}
	for _, h := range a.settings.SearchHistory {
		add(h)
	}
	var songs []netease.Track
	if d := a.searches[route{page: pageSearch, query: a.searched.query, kind: netease.SearchSongs}]; d != nil {
		songs = d.res.Songs
	}
	// Interleave available matches instead of rendering provider-specific assets.
	pools := [][]netease.Track{a.lib.tracks, songs, a.qql.result, a.bili.search}
	for i := 0; i < 100 && len(state.items) < 5; i++ {
		for _, list := range pools {
			if i >= len(list) {
				continue
			}
			t := list[i]
			artist := t.ArtistNames()
			if strings.EqualFold(t.Name, q) {
				add(t.Name + " " + artist)
			} else {
				add(t.Name)
			}
			add(artist)
		}
	}
	if !strings.Contains(q, "://") && !strings.HasPrefix(q, "BV") {
		for _, suffix := range []string{"伴奏", "翻唱", "现场版", "纯音乐", "原唱"} {
			if !strings.Contains(q, suffix) {
				add(q + " " + suffix)
			}
		}
	}
	a.suggestions = state
}

// searchButton is the magnifier of the search field, which searches as Enter
// does. Tab passes it by, for Enter is there in the field already; and with
// nothing to search for it is the plain icon of the field.
func searchButton(c *ui.Context, color ui.Color, on bool) ui.Element {
	b := ui.Row(c).Size(24, 28).Shrink(0).Margin(0, -5, 0, 0).Center().Radius(999).
		Role(ui.RoleButton).Label("提交搜索").TextColor(color).KeepFocus()
	bg, pose := ui.Transparent, ui.Pose{}
	if on && b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	if on && b.Pressed() {
		pose.Scale = 0.88
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconSearch).Size(14, 14) })
	return b
}

// searchField is the search field in the main toolbar, which suggests what
// its query may be after as it is typed, and, empty, lists the searches
// before.
func (a *app) searchField(c *ui.Context, width float32, heights ...float32) {
	p := a.pal
	height := float32(34)
	if len(heights) > 0 {
		height = max(24, heights[0])
	}
	field := ui.Row(c).Width(width).Height(height).Shrink(0).Padding(0, 12, 0, 7).Gap(7).Radius(height / 2).AlignItems(ui.Center)
	if c.Focused(a.searchBox) {
		field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent.Alpha(0.6))
	} else {
		field.Background(p.hover).Border(1, p.hairline)
	}
	field.Children(func() {
		submit := searchButton(c.Key("submit"), p.muted, strings.TrimSpace(a.query) != "")
		cb := ui.ComboboxBase(c.Key("search"), &a.query)
		in := cb.Input.Bind(&a.searchBox).Grow(1).MinWidth(0).
			Placeholder("搜索歌曲、歌手、视频").FontSize(13).Label("搜索")
		q := strings.TrimSpace(a.query)
		a.songRecognitionButton(c, field)
		s := &a.suggestions
		if in.Focused() && cb.Open() && q != "" {
			a.suggest(q)
		}
		// Empty, it lists the searches before, if any.
		if q == "" && len(a.settings.SearchHistory) == 0 {
			cb.SetOpen(false)
		}
		// It grows down out of the field's foot, as Spotlight's, from a
		// sliver under it as wide as it: over the field, it hid what is
		// typed. It goes back into it as rows built where it was, as it
		// last showed (growGhost): the combobox builds it no more.
		open := cb.Open()
		// The wall search field can be rebuilt on a different route or inside
		// a minimized native window while focused. Keep the same settled glass
		// treatment, but don't leave a clickable history pane at zero alpha
		// waiting for an entrance animation frame.
		wallPopup := a.wallSearchRouteActive()
		grown := float32(0)
		if !wallPopup {
			grown = a.growK(c, "suggest", open, growOpen)
		}
		from := field.Bounds()
		from.Y, from.H = from.Y+from.H+8, 10
		cb.Popup(func(panel ui.Element) {
			panel.AttachTo(field, ui.AnchorBottomStart, ui.AnchorTopStart).Width(360).Margin(8, 0, 0, 0)
			shown := suggestShown{q: q}
			if q == "" {
				panel.Label("搜索历史")
				shown.history = a.settings.SearchHistory
			} else {
				panel.Label("搜索建议")
				shown.history = a.recentKeywords(q)
				if s.query == q {
					shown.items = s.items
				}
			}
			a.suggestShown = shown
			fill := a.suggestList(c, shown, func(key, label string) ui.Element {
				row := cb.Item(key).Label(label)
				if row.Highlighted() {
					row.Background(p.hover)
				}
				return row
			}, func() {
				iconButton(c.Key("clear"), iconTrash, 14, p.muted, "清空搜索历史").KeepFocus().OnClick(a.clearSearchHistory)
			})
			if wallPopup {
				shape := ui.Column(c.Key("wall-suggest-glass")).Width(360).AlignItems(ui.Stretch)
				a.pane(shape, 20, false)
				fill(shape)
			} else {
				a.growInside(c, panel, "suggest", grown, true, from, 8, 20, 360, 0, fill)
			}
		})
		if !open && !wallPopup {
			a.growGhost(c, "suggest", grown, from, 8, 20, 360, 0, a.suggestList(c, a.suggestShown, func(key, _ string) ui.Element {
				return ui.Row(c.Key(key))
			}, func() {
				ui.Box(c).Size(30, 30)
			}))
		}
		// Enter on an option closes the combobox before Chosen reports it.
		// Keep the suggestions until the choice has been resolved.
		if key, ok := cb.Chosen(); ok {
			a.choose(key, q)
		} else if q != "" && (in.Submitted() || submit.Clicked()) {
			cb.SetOpen(false)
			a.search(q)
		}
		if s.query != "" && (!in.Focused() || !cb.Open() || q == "") {
			a.dismissSuggestions()
		}
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	if word, ok := strings.CutPrefix(key, "keyword:"); ok {
		a.query = word
		a.search(word)
	}
}

// suggestShown is what the search field's popup showed: the searches
// before, with no query, or the suggestions for q.
type suggestShown struct {
	q       string
	history []string
	items   []string
}

// suggestList fills the search field's popup with what shown holds, each
// option a row option makes, which the popup's items are, and clear the
// button clearing the searches before.
func (a *app) suggestList(c *ui.Context, shown suggestShown, option func(key, label string) ui.Element, clear func()) func(body ui.Element) {
	p := a.pal
	return func(body ui.Element) {
		body.Padding(6)
		body.Children(func() {
			row := func(key, label string) ui.Element {
				return option(key, label).MinHeight(36).Padding(6, 10).Gap(10).Radius(14).AlignItems(ui.Center)
			}
			if shown.q == "" {
				ui.Row(c).Padding(2, 4, 2, 10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "搜索历史").FontSize(12).TextColor(p.muted).Grow(1)
					clear()
				})
				for _, h := range shown.history {
					row("history:"+h, h).Children(func() {
						ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
						ui.Text(c, h).FontSize(13).SingleLine().Shrink(1).MinWidth(0)
					})
				}
				return
			}
			// The query first, which Enter searches as typed.
			q := shown.q
			row("query", "搜索“"+q+"”").Children(func() {
				ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
				ui.Text(c, "搜索“"+q+"”").FontSize(13).FontWeight(500).SingleLine().Shrink(1).MinWidth(0)
			})
			section := func(title string) { ui.Text(c, title).FontSize(12).TextColor(p.muted).Padding(8, 10, 3, 10) }
			if len(shown.history) > 0 {
				section("最近搜索")
			}
			for _, h := range shown.history {
				row("history:"+h, h).Children(func() {
					ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
					ui.Text(c, h).FontSize(13).SingleLine().Shrink(1).MinWidth(0)
				})
			}
			if len(shown.items) > 0 {
				section("搜索建议")
			}
			for _, word := range shown.items {
				row("keyword:"+word, "搜索建议："+word).Children(func() {
					ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
					ui.Text(c, word).FontSize(13).SingleLine().Shrink(1).MinWidth(0)
				})
			}
		})
	}
}
