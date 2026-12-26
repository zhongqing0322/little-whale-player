package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/whale"
)

// whaleStatsPage shows what the installed client counted: the time heard,
// by source and by day, and the plays that time makes.
func (a *app) whaleStatsPage(c *ui.Context) {
	if !a.whaleReady(c) {
		return
	}
	p := a.pal
	w := &a.wh
	if w.statsRange == 0 && w.statsSource == "" {
		w.statsRange = 0
		w.statsSource = "all"
	}
	if w.statsView == "" {
		w.statsView = "bars"
	}
	if w.ranksKind == "" {
		w.ranksKind = "tracks"
	}
	now := time.Now()
	r := whale.Range{Days: w.statsRange, Source: w.statsSource}
	// 一帧不需要把三百首歌再加一遍：同样筛选条件下缓存两秒。
	key := fmt.Sprintf("%d|%s", w.statsRange, w.statsSource)
	if w.statsCache == nil || w.statsCache.key != key || time.Since(w.statsCache.at) > 2*time.Second {
		w.statsCache = &whaleStatsCache{
			key: key, at: time.Now(),
			summary: w.stats.Summary(r, now),
			songs:   w.stats.SongRanking(r, now, 0),
			lists:   w.stats.PlaylistRanking(r, now),
		}
	}
	summary := w.statsCache.summary

	top, bottom := a.insets(c)
	ui.Scroll(c.Key("whale-stats")).TrackScroll(&a.pageScroll).Grow(1).
		Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.heading(c, "听歌统计", "")

		// 时间范围 and 音乐来源.
		ui.Row(c).Gap(16).Wrap().AlignItems(ui.Center).Margin(0, 0, 18, 0).Children(func() {
			ranges := []string{"近 7 天", "近 30 天", "近 1 年", "全部时间"}
			days := []int{7, 30, 365, 0}
			picked := 3
			for i, d := range days {
				if d == w.statsRange {
					picked = i
				}
			}
			a.segmentedControl(c.Key("range"), &picked, ranges, true, func(i int) { w.statsRange = days[i]; w.statsCache = nil })
			sources := []string{"全部来源", "本地", "网易云", "QQ 音乐", "bilibili"}
			values := []string{"all", whale.SourceLocal, whale.SourceNetease, whale.SourceQQ, whale.SourceBilibili}
			at := 0
			for i, v := range values {
				if v == w.statsSource {
					at = i
				}
			}
			a.segmentedControl(c.Key("source"), &at, sources, true, func(i int) { w.statsSource = values[i]; w.statsCache = nil })
		})

		a.whaleStatsOverview(c, summary, w.statsSource)
		fill, edge := a.whaleStatsCardColors()
		ui.Column(c.Key("listening-chart")).Padding(18).Gap(14).Radius(14).Background(fill).Border(1, edge).Children(func() {
			ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				title, at := "收听趋势", 0
				if w.statsView == "pie" {
					title, at = "来源占比", 1
				}
				ui.Text(c, title).FontSize(17).FontWeight(700).Grow(1)
				a.segmentedControl(c.Key("view"), &at, []string{"柱状图", "饼图"}, true, func(i int) {
					w.statsView = []string{"bars", "pie"}[i]
				})
			})
			if w.statsView == "pie" {
				a.whalePie(c, summary)
			} else {
				a.whaleTrend(c, summary)
			}
		})

		// 播放次数: the rule, then the ranking of songs or playlists.
		ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Margin(24, 0, 10, 0).Children(func() {
			plays := 0.0
			for _, song := range w.statsCache.songs {
				if song.Count > 0 {
					plays += song.Count
				}
			}
			ui.Row(c).Gap(8).AlignItems(ui.Baseline).Grow(1).Children(func() {
				ui.Text(c, "播放排行").FontSize(17).FontWeight(700)
				ui.Text(c, whale.FormatPlays(plays)+" 次").FontSize(12).TextColor(p.muted).
					Tooltip("当前筛选范围。累计实际收听时长 ÷ 完整单曲时长，不足 1 次显示 0，其余四舍五入。")
			})
			at := 0
			if w.ranksKind == "playlists" {
				at = 1
			}
			a.segmentedControl(c.Key("rank-kind"), &at, []string{"歌曲", "歌单"}, true, func(i int) {
				w.ranksKind, w.ranksLimit = []string{"tracks", "playlists"}[i], 0
			})
			search := ui.Row(c.Key("rank-search")).Width(172).Height(31).PaddingX(10).Gap(6).
				Radius(8).AlignItems(ui.Center).Background(p.hover).Border(1, p.hairline)
			search.Children(func() {
				ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
				field := ui.TextInputBase(c.Key("whale-counts-search"), &w.ranksQuery).Grow(1).MinWidth(0).FontSize(12.5).
					Placeholder("搜索排行").Label("搜索排行")
				if field.Changed() {
					w.ranksLimit = 0
				}
			})
		})
		a.whaleRanking(c)

		if len(w.stats.Warnings) > 0 {
			ui.Column(c).Gap(2).Margin(24, 0, 0, 0).Children(func() {
				for _, warning := range w.stats.Warnings {
					ui.Text(c, warning).FontSize(11.5).TextColor(p.muted)
				}
			})
		}
	})
}

// The charts and rankings are quiet glass sheets, not separate opaque
// panels. Use just enough wash to distinguish their cards over the one
// cover-derived window color field; preserve native provider identities.
func (a *app) whaleStatsCardColors() (fill, edge ui.Color) {
	if a.pal.dark {
		return white.Alpha(.055), a.pal.hairline
	}
	return white.Alpha(.22), a.pal.hairline
}

// whaleDuration says milliseconds as the client says them: seconds under a
// minute, minutes with seconds under an hour, then hours and minutes.
func whaleDuration(ms float64) string {
	seconds := int(math.Floor(math.Max(0, ms) / 1000))
	switch {
	case seconds < 60:
		return fmt.Sprintf("%d 秒", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%d 分 %d 秒", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", seconds/3600, seconds%3600/60)
}

type listeningSource struct {
	id, label string
	ms        float64
	tone      ui.Color
}

func (a *app) listeningSources(s whale.Summary) [4]listeningSource {
	if a.pal.dark {
		return [4]listeningSource{
			{whale.SourceLocal, "本地", s.LocalMS, ui.Hex("#47D4B3")},
			{whale.SourceNetease, "网易云", s.NetMS, ui.Hex("#FF8A91")},
			{whale.SourceQQ, "QQ 音乐", s.QQMS, ui.Hex("#8DB4FF")},
			{whale.SourceBilibili, "bilibili", s.BilibiliMS, ui.Hex("#FF9BC3")},
		}
	}
	return [4]listeningSource{
		{whale.SourceLocal, "本地", s.LocalMS, ui.Hex("#16876E")},
		{whale.SourceNetease, "网易云", s.NetMS, ui.Hex("#D65266")},
		{whale.SourceQQ, "QQ 音乐", s.QQMS, ui.Hex("#4D73CE")},
		{whale.SourceBilibili, "bilibili", s.BilibiliMS, ui.Hex("#D75B94")},
	}
}

func listeningPercent(part, total float64) string {
	if total <= 0 {
		return "0%"
	}
	return fmt.Sprintf("%.0f%%", 100*part/total)
}

func listeningTime(ms float64) string {
	seconds := int(math.Floor(max(0, ms) / 1000))
	if seconds >= 3600 {
		return fmt.Sprintf("%d小时%02d分", seconds/3600, seconds/60%60)
	}
	return whaleDuration(ms)
}

func (a *app) whaleStatsOverview(c *ui.Context, s whale.Summary, source string) {
	p := a.pal
	fill, edge := a.whaleStatsCardColors()
	stack := a.pageWidth(c)-2*pagePad < 650
	panel := ui.Row(c.Key("listening-overview"))
	if stack {
		panel = ui.Column(c.Key("listening-overview-stack"))
	}
	panel.Label("收听统计概览").Gap(20).Padding(16, 18).Margin(0, 0, 14, 0).Radius(14).Background(fill).Border(1, edge).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, "收听时长").FontSize(12).FontWeight(600).TextColor(p.muted)
			ui.Text(c, listeningTime(s.TotalMS)).FontSize(29).FontWeight(800).FontFeatures("tnum").SingleLine().
				Tooltip(whaleDuration(s.TotalMS))
			ui.Textf(c, "%d 个收听日  ·  %d 首歌曲", s.ListenedDays, s.TrackCount).FontSize(12.5).TextColor(p.muted).SingleLine()
		})
		right := ui.Column(c).Grow(1.3).MinWidth(0).Gap(5)
		right.Children(func() {
			for _, item := range a.listeningSources(s) {
				if source != "all" && source != item.id {
					continue
				}
				ui.Row(c.Key(item.id)).Gap(8).Height(24).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(8, 8).Radius(4).Background(item.tone)
					ui.Text(c, item.label).FontSize(12.5).Width(52).SingleLine()
					meter := ui.Box(c).Grow(1).MinWidth(12).Height(5).Radius(3).Background(p.hairline)
					meter.Draw(func(pa *ui.Painter, r ui.Rect) {
						if s.TotalMS > 0 && item.ms > 0 {
							r.W *= float32(item.ms / s.TotalMS)
							pa.Fill(r, item.tone, min(3, r.W/2))
						}
					})
					ui.Text(c, listeningTime(item.ms)).FontSize(12).FontFeatures("tnum").Width(92).TextAlign(ui.End).SingleLine()
					ui.Text(c, listeningPercent(item.ms, s.TotalMS)).FontSize(11).FontFeatures("tnum").Width(33).TextAlign(ui.End).TextColor(p.muted)
				})
			}
		})
	})
}

const listeningPlotHeight = 142

func listeningTick(trend []whale.Point) float64 {
	var peak float64
	for _, point := range trend {
		peak = max(peak, point.LocalMS+point.NetMS+point.QQMS+point.BilibiliMS)
	}
	target := peak / 3
	for _, seconds := range []float64{1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 5400, 7200, 10800, 14400, 21600, 28800, 43200} {
		if seconds*1000 >= target {
			return seconds * 1000
		}
	}
	return math.Ceil(target/86400000) * 86400000
}

// whaleTrend uses proportional stacked segments and a shared axis for all sources.
func (a *app) whaleTrend(c *ui.Context, s whale.Summary) {
	p := a.pal
	if len(s.Trend) == 0 || s.TotalMS <= 0 {
		a.empty(c, "这段时间还没有收听记录")
		return
	}
	tick := listeningTick(s.Trend)
	scale := 3 * tick
	colors := a.listeningSources(s)
	width := a.pageWidth(c) - 2*pagePad - 88
	labelEvery := max(1, int(math.Ceil(float64(len(s.Trend))/float64(max(2, int(width/52))))))
	ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
		ui.Box(c).Width(58).Height(listeningPlotHeight).Shrink(0).Children(func() {
			for i := 0; i <= 3; i++ {
				ui.Text(c, listeningTime(float64(3-i)*tick)).FontSize(10).TextColor(p.muted).SingleLine().
					Absolute().Right(0).Top(float32(i)*listeningPlotHeight/3 - 6)
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(7).Children(func() {
			plot := ui.Box(c).Height(listeningPlotHeight)
			plot.Draw(func(pa *ui.Painter, r ui.Rect) {
				for i := 0; i <= 3; i++ {
					pa.Fill(ui.Rect{X: r.X, Y: r.Y + float32(i)*r.H/3, W: r.W, H: 1}, p.hairline, 0)
				}
				slot := r.W / float32(len(s.Trend))
				bar := min(26, slot*0.60)
				for i, point := range s.Trend {
					x, y := r.X+float32(i)*slot+(slot-bar)/2, r.Y+r.H
					for n, ms := range [4]float64{point.LocalMS, point.NetMS, point.QQMS, point.BilibiliMS} {
						if ms <= 0 {
							continue
						}
						height := r.H * float32(ms/scale)
						y -= height
						pa.Fill(ui.Rect{X: x, Y: y, W: bar, H: height}, colors[n].tone, 0)
					}
				}
			})
			plot.Children(func() {
				ui.Row(c).Height(listeningPlotHeight).Children(func() {
					for _, point := range s.Trend {
						ui.Box(c.Key(point.Date)).Grow(1).MinWidth(0).Height(listeningPlotHeight).
							Tooltip(fmt.Sprintf("%s · %s\n本地 %s\n网易云 %s\nQQ 音乐 %s\nbilibili %s", point.Date,
								whaleDuration(point.LocalMS+point.NetMS+point.QQMS+point.BilibiliMS), whaleDuration(point.LocalMS),
								whaleDuration(point.NetMS), whaleDuration(point.QQMS), whaleDuration(point.BilibiliMS)))
					}
				})
			})
			ui.Row(c).Height(15).Children(func() {
				for i, point := range s.Trend {
					label := ""
					if i%labelEvery == 0 && i+labelEvery <= len(s.Trend)-1 || i == len(s.Trend)-1 {
						start := 5
						if s.Monthly {
							end := min(7, len(point.Date))
							label = strings.TrimLeft(point.Date[min(start, end):end], "0") + " 月"
						} else if len(point.Date) >= 10 {
							label = strings.TrimPrefix(strings.ReplaceAll(point.Date[start:], "-", "/"), "0")
						}
					}
					ui.Box(c).Grow(1).MinWidth(0).Height(15).Children(func() {
						ui.Text(c, label).FontSize(10).TextColor(p.muted).SingleLine().
							Absolute().Left(-13).Right(-13).TextAlign(ui.Center)
					})
				}
			})
		})
	})
}

func (a *app) whalePie(c *ui.Context, s whale.Summary) {
	p := a.pal
	if s.TotalMS <= 0 {
		a.empty(c, "这段时间还没有收听记录")
		return
	}
	sources := a.listeningSources(s)
	ui.Row(c).Gap(24).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Box(c.Key("source-ring")).Label("统计来源环图").Size(142, 142).Shrink(0).Center().Draw(func(pa *ui.Painter, r ui.Rect) {
			// Draw only annular wedges: the center truly reveals the
			// underlying translucent card rather than faking a hole
			// with an opaque theme-colored disk.
			radius := min(r.W, r.H) / 2
			inner := max(0, radius-13)
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			at := float64(0)
			for _, part := range sources {
				if part.ms <= 0 {
					continue
				}
				next := min(1, at+part.ms/s.TotalMS)
				drawWhaleStatsArc(pa, cx, cy, radius, inner, at, next, part.tone)
				at = next
			}
		}).Children(func() {
			ui.Text(c, listeningTime(s.TotalMS)).FontSize(13).FontWeight(700).SingleLine()
		})
		ui.Column(c).Grow(1).MinWidth(172).Gap(8).Children(func() {
			for _, part := range sources {
				if part.ms <= 0 {
					continue
				}
				ui.Row(c.Key(part.id)).Gap(9).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(8, 8).Radius(4).Background(part.tone)
					ui.Text(c, part.label).FontSize(13).Grow(1)
					ui.Text(c, listeningTime(part.ms)).FontSize(12.5).TextColor(p.muted).SingleLine()
					ui.Text(c, listeningPercent(part.ms, s.TotalMS)).FontSize(12.5).FontWeight(700).Width(38).TextAlign(ui.End)
				})
			}
		})
	})
}

// One proportional annular wedge, with bounded native path geometry.
// Its interior is not painted at all, so even custom image backgrounds
// and cover transitions stay coherent through the chart's center.
func drawWhaleStatsArc(p *ui.Painter, cx, cy, outer, inner float32, from, to float64, tone ui.Color) {
	if to <= from || outer <= 0 {
		return
	}
	a, b := from*2*math.Pi-math.Pi/2, to*2*math.Pi-math.Pi/2
	steps := max(2, int(math.Ceil((b-a)/(math.Pi/64))))
	var path ui.Path
	for i := 0; i <= steps; i++ {
		th := a + (b-a)*float64(i)/float64(steps)
		x, y := cx+outer*float32(math.Cos(th)), cy+outer*float32(math.Sin(th))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	for i := steps; i >= 0; i-- {
		th := a + (b-a)*float64(i)/float64(steps)
		path.LineTo(cx+inner*float32(math.Cos(th)), cy+inner*float32(math.Sin(th)))
	}
	p.FillPath(path.Close(), tone)
}

// whaleRanking lists the songs or the playlists by their plays.
func (a *app) whaleRanking(c *ui.Context) {
	p := a.pal
	w := &a.wh
	rows := 50
	if w.ranksLimit > 0 {
		rows = w.ranksLimit
	}
	query := strings.ToLower(strings.TrimSpace(w.ranksQuery))
	shows := func(title, artist string) bool {
		if query == "" {
			return true
		}
		return strings.Contains(strings.ToLower(title+" "+artist), query)
	}
	fill, edge := a.whaleStatsCardColors()
	if w.ranksKind == "playlists" {
		list := []whale.PlaylistRow{}
		if w.statsCache != nil {
			list = w.statsCache.lists
		}
		count := 0
		ui.Column(c).Gap(0).Radius(14).Background(fill).Border(1, edge).Clip().Children(func() {
			for _, row := range list {
				if !shows(row.Title, "") {
					continue
				}
				if count >= rows {
					break
				}
				count++
				a.whaleRankRow(c, count, row.Title, "歌单", whale.FormatPlays(row.Count))
			}
			if count == 0 {
				a.empty(c, "暂无播放次数")
			}
		})
		if count >= rows && len(list) > rows {
			if pillButton(c.Key("more"), iconDown, "显示更多", p.hover.Over(p.bg), p.text).Clicked() {
				w.ranksLimit = rows + 50
			}
		}
		return
	}
	var list []whale.Row
	if w.statsCache != nil {
		list = w.statsCache.songs
	}
	count := 0
	ui.Column(c).Gap(0).Radius(14).Background(fill).Border(1, edge).Clip().Children(func() {
		for _, row := range list {
			if !shows(row.Title, row.Artist) {
				continue
			}
			if count >= rows {
				break
			}
			count++
			a.whaleRankRow(c, count, row.Title, row.Artist, whale.FormatPlays(row.Count))
		}
		if count == 0 {
			a.empty(c, "暂无播放次数")
		}
	})
	if count >= rows {
		if pillButton(c.Key("more"), iconDown, "显示更多", p.hover.Over(p.bg), p.text).Clicked() {
			w.ranksLimit = rows + 50
		}
	}
}

// whaleRankRow is one line of the ranking: where it stands, what it is, and
// its plays.
func (a *app) whaleRankRow(c *ui.Context, rank int, title, sub, count string) {
	p := a.pal
	ui.Row(c).Height(46).Padding(0, 14).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("%02d", rank)).FontSize(12).TextColor(p.faint).Width(26)
		ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(500).SingleLine().MinWidth(0)
			if sub != "" {
				ui.Text(c, sub).FontSize(11.5).TextColor(p.muted).SingleLine().MinWidth(0)
			}
		})
		ui.Text(c, count+" 次").FontSize(12.5).FontWeight(600)
	})
}
