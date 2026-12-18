package whale

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Source names, as the client writes them into both of its files.
const (
	SourceLocal    = "local"
	SourceNetease  = "netease"
	SourceQQ       = "qqmusic"
	SourceBilibili = "bilibili"
)

// TrackUse is how long one song was listened to, on one day.
type TrackUse struct {
	ID     string  `json:"id"`
	Source string  `json:"source"`
	Title  string  `json:"title"`
	Artist string  `json:"artist"`
	MS     float64 `json:"ms"`
}

// PlaylistUse is how long the songs of one playlist were listened to,
// under that playlist, on one day.
type PlaylistUse struct {
	ID     string              `json:"id"`
	Source string              `json:"source"`
	Title  string              `json:"title"`
	Tracks map[string]TrackUse `json:"tracks"`
}

// Day is one day of listening: the songs, and the playlists they were
// played from.
type Day struct {
	Tracks    map[string]TrackUse    `json:"tracks"`
	Playlists map[string]PlaylistUse `json:"playlists"`
}

// Duration of a song, as the play-count file knows it: the length a play is
// measured against.
type Duration struct {
	ID       string  `json:"id"`
	Source   string  `json:"source"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Duration float64 `json:"duration"` // seconds
}

// Stats is both files the client counted listening in, read together.
type Stats struct {
	StartedAt int64 `json:"startedAt"`
	// CountsStartedAt is when the play-count file began counting, which can
	// be later than the listening file: the two are shown apart.
	CountsStartedAt int64              `json:"countsStartedAt"`
	Days            map[string]Day     `json:"days"`
	Durations       map[string]float64 `json:"durations"` // "source:id" to seconds
	// Warnings say what could not be read; the numbers stay what they are.
	Warnings []string
}

// LoadStats reads listening-stats.v1.json and play-counts.v1.json from the
// root of the profile (not from Profile/): the client keeps them beside it.
func LoadStats(root string) *Stats {
	s := &Stats{Days: map[string]Day{}, Durations: map[string]float64{}}
	for _, suffix := range []string{".backup", ".pending", ""} {
		readListening(s, filepath.Join(root, "listening-stats.v1.json"+suffix))
		readPlayCounts(s, filepath.Join(root, "play-counts.v1.json"+suffix))
	}
	return s
}

// readListening reads the per-song listening time, the source of every play
// count: a number of milliseconds per song per day.
func readListening(s *Stats, path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			s.Warnings = append(s.Warnings, "收听统计无法读取："+err.Error())
		}
		return
	}
	var file struct {
		Version   int   `json:"version"`
		StartedAt int64 `json:"startedAt"`
		Days      map[string]struct {
			Tracks map[string]TrackUse `json:"tracks"`
		} `json:"days"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		s.Warnings = append(s.Warnings, "收听统计格式无效，原文件已保留")
		return
	}
	if file.Version != 1 {
		s.Warnings = append(s.Warnings, fmt.Sprintf("收听统计版本 %d 无法识别", file.Version))
		return
	}
	if file.StartedAt > 0 && (s.StartedAt == 0 || file.StartedAt < s.StartedAt) {
		s.StartedAt = file.StartedAt
	}
	for date, day := range file.Days {
		d := s.Days[date]
		if d.Tracks == nil {
			d.Tracks = map[string]TrackUse{}
		}
		if d.Playlists == nil {
			d.Playlists = map[string]PlaylistUse{}
		}
		for key, t := range day.Tracks {
			if t.Source == "" {
				t.Source = SourceLocal
			}
			t.MS = math.Max(0, t.MS)
			if old, ok := d.Tracks[key]; !ok || t.MS >= old.MS {
				d.Tracks[key] = t
			}
		}
		s.Days[date] = d
	}
}

// readPlayCounts reads the per-playlist listening time and the song lengths
// the counts are measured against.
func readPlayCounts(s *Stats, path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			s.Warnings = append(s.Warnings, "播放次数无法读取："+err.Error())
		}
		return
	}
	var file struct {
		Version   int                 `json:"version"`
		StartedAt int64               `json:"startedAt"`
		Durations map[string]Duration `json:"durations"`
		Days      map[string]struct {
			Playlists map[string]PlaylistUse `json:"playlists"`
		} `json:"days"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		s.Warnings = append(s.Warnings, "播放次数格式无效，原文件已保留")
		return
	}
	if file.Version != 1 {
		s.Warnings = append(s.Warnings, fmt.Sprintf("播放次数版本 %d 无法识别", file.Version))
		return
	}
	if file.StartedAt > 0 {
		if s.CountsStartedAt == 0 || file.StartedAt < s.CountsStartedAt {
			s.CountsStartedAt = file.StartedAt
		}
		if s.StartedAt == 0 {
			s.StartedAt = file.StartedAt
		}
	}
	for key, d := range file.Durations {
		if d.Duration > 0 && d.Duration <= 86400 {
			s.Durations[key] = d.Duration
		}
	}
	for date, day := range file.Days {
		d := s.Days[date]
		if d.Tracks == nil {
			d.Tracks = map[string]TrackUse{}
		}
		if d.Playlists == nil {
			d.Playlists = map[string]PlaylistUse{}
		}
		for key, p := range day.Playlists {
			if p.Source == "" {
				p.Source = SourceLocal
			}
			if p.Tracks == nil {
				p.Tracks = map[string]TrackUse{}
			}
			for k, t := range p.Tracks {
				t.MS = math.Max(0, t.MS)
				p.Tracks[k] = t
			}
			for k, old := range d.Playlists[key].Tracks {
				if old.MS > p.Tracks[k].MS {
					p.Tracks[k] = old
				}
			}
			d.Playlists[key] = p
		}
		s.Days[date] = d
	}
}

// Duration returns the length a play of the song counts against, in
// seconds; zero when unknown.
func (s *Stats) DurationOf(source, id string) float64 {
	if d, ok := s.Durations[source+":"+id]; ok {
		return d
	}
	return 0
}

// SetDuration records a length the library knows and the count file does
// not, so that songs imported before the count file existed still count.
func (s *Stats) SetDuration(source, id string, seconds float64) {
	key := source + ":" + id
	if _, ok := s.Durations[key]; ok || seconds <= 0 || seconds > 86400 {
		return
	}
	s.Durations[key] = seconds
}

// ListenedMS is how long the song was listened to, over every day.
func (s *Stats) ListenedMS(source, id string) float64 {
	key := source + ":" + id
	var total float64
	for _, day := range s.Days {
		if t, ok := day.Tracks[key]; ok {
			total += t.MS
		}
	}
	return total
}

// Plays is how many plays the song's listening time makes: the rule the
// client shows, kept here to the millisecond.
func (s *Stats) Plays(source, id string) float64 {
	return EquivalentPlays(s.ListenedMS(source, id), s.DurationOf(source, id))
}

// PlaylistListenedMS is how long the playlist's songs were listened to
// while played from that playlist.
func (s *Stats) PlaylistListenedMS(source, id string) float64 {
	key := source + ":" + id
	var total float64
	for _, day := range s.Days {
		if p, ok := day.Playlists[key]; ok {
			for _, t := range p.Tracks {
				total += t.MS
			}
		}
	}
	return total
}

// PlaylistPlays is how many plays the playlist's listening time makes, and
// whether every song's length was known: with one unknown, the client shows
// no count at all rather than a wrong one.
func (s *Stats) PlaylistPlays(source, id string) (float64, bool) {
	key := source + ":" + id
	total, unknown := 0.0, false
	for _, day := range s.Days {
		p, ok := day.Playlists[key]
		if !ok {
			continue
		}
		for trackKey, t := range p.Tracks {
			duration := s.DurationOf(t.Source, t.ID)
			if duration <= 0 {
				duration = s.Durations[trackKey]
			}
			if duration <= 0 {
				unknown = true
				continue
			}
			total += t.MS / (duration * 1000)
		}
	}
	if unknown {
		return total, false
	}
	return total, true
}

// EquivalentPlays is the client's rule: listened time over the song's whole
// length. Unknown or invalid lengths have no count.
func EquivalentPlays(ms, durationSeconds float64) float64 {
	if !(durationSeconds > 0) || math.IsInf(durationSeconds, 0) || math.IsNaN(durationSeconds) {
		return -1
	}
	return math.Max(0, ms) / (durationSeconds * 1000)
}

// FormatPlays shows a count as the client does: under one play is 0, the
// rest rounded to a whole, thousands separated, unknown as a dash.
func FormatPlays(value float64) string {
	if value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return "—"
	}
	n := int64(0)
	if value >= 1 {
		n = int64(math.Round(value))
	}
	return groupThousands(n)
}

func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// Point is one column of the trend chart.
type Point struct {
	BilibiliMS float64 `json:"bilibiliMs"`
	Date       string  `json:"date"`
	LocalMS    float64 `json:"localMs"`
	NetMS      float64 `json:"neteaseMs"`
	QQMS       float64 `json:"qqmusicMs"`
}

// Row is one song of the ranking.
type Row struct {
	ID       string  `json:"id"`
	Source   string  `json:"source"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	MS       float64 `json:"ms"`
	Count    float64 `json:"count"` // plays; -1 when the length is unknown
	Duration float64 `json:"duration"`
}

// Summary is what the statistics page shows for a range and a source.
type Summary struct {
	BilibiliMS   float64 `json:"bilibiliMs"`
	TotalMS      float64 `json:"totalMs"`
	LocalMS      float64 `json:"localMs"`
	NetMS        float64 `json:"neteaseMs"`
	QQMS         float64 `json:"qqmusicMs"`
	ListenedDays int     `json:"listenedDays"`
	TrackCount   int     `json:"trackCount"`
	Trend        []Point `json:"trend"`
	Monthly      bool    `json:"monthly"`
	Top          []Row   `json:"top"`
	StartedAt    int64   `json:"startedAt"`
}

// Range is a statistics filter: the days counted back from today (0 for
// every day), and the source ("" or "all" for every source).
type Range struct {
	Days   int
	Source string
}

// Summary counts the range, as the client does: days with nothing listened
// are in the trend but not in the days listened.
func (s *Stats) Summary(r Range, now time.Time) Summary {
	source := r.Source
	if source == "all" {
		source = ""
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	first := time.UnixMilli(s.StartedAt).In(now.Location())
	first = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, now.Location())
	if r.Days > 0 {
		first = today.AddDate(0, 0, -(r.Days - 1))
	}
	if first.After(today) {
		first = today
	}
	firstDay, lastDay := dayKey(first), dayKey(today)
	monthly := today.Sub(first) > 60*24*time.Hour

	songs := map[string]*Row{}
	daily := map[string]*Point{}
	var local, net, qq, bili float64
	days := 0
	for date, day := range s.Days {
		if date < firstDay || date > lastDay {
			continue
		}
		point := &Point{Date: date}
		for _, t := range day.Tracks {
			if source != "" && t.Source != source {
				continue
			}
			switch t.Source {
			case SourceBilibili:
				point.BilibiliMS += t.MS
			case SourceNetease:
				point.NetMS += t.MS
			case SourceQQ:
				point.QQMS += t.MS
			default:
				point.LocalMS += t.MS
			}
			key := t.Source + ":" + t.ID
			row := songs[key]
			if row == nil {
				row = &Row{ID: t.ID, Source: t.Source, Title: t.Title, Artist: t.Artist}
				songs[key] = row
			}
			row.MS += t.MS
		}
		local += point.LocalMS
		net += point.NetMS
		qq += point.QQMS
		bili += point.BilibiliMS
		if point.LocalMS+point.NetMS+point.QQMS+point.BilibiliMS > 0 {
			days++
		}
		daily[date] = point
	}
	for _, row := range songs {
		row.Duration = s.DurationOf(row.Source, row.ID)
		row.Count = EquivalentPlays(row.MS, row.Duration)
	}
	top := make([]Row, 0, len(songs))
	for _, row := range songs {
		top = append(top, *row)
	}
	sort.SliceStable(top, func(i, j int) bool { return top[i].MS > top[j].MS })
	if len(top) > 10 {
		top = top[:10]
	}
	// Every column of the range, so that gaps show as gaps.
	order := make([]string, 0, 400)
	totals := map[string]*Point{}
	for d := first; !d.After(today); d = d.AddDate(0, 0, 1) {
		key := dayKey(d)
		if monthly {
			key = key[:7]
		}
		if _, ok := totals[key]; !ok {
			totals[key] = &Point{Date: key}
			order = append(order, key)
		}
		if v, ok := daily[dayKey(d)]; ok {
			totals[key].LocalMS += v.LocalMS
			totals[key].NetMS += v.NetMS
			totals[key].QQMS += v.QQMS
			totals[key].BilibiliMS += v.BilibiliMS
		}
	}
	trend := make([]Point, 0, len(order))
	for _, key := range order {
		trend = append(trend, *totals[key])
	}
	return Summary{
		TotalMS: local + net + qq + bili, LocalMS: local, NetMS: net, QQMS: qq, BilibiliMS: bili,
		ListenedDays: days, TrackCount: len(songs), Trend: trend, Monthly: monthly,
		Top: top, StartedAt: s.StartedAt,
	}
}

// PlaylistRow is one playlist of the count ranking.
type PlaylistRow struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	MS    float64 `json:"ms"`
	Count float64 `json:"count"` // -1 when a song's length is unknown
}

// PlaylistRanking lists the playlists by the time played from them.
func (s *Stats) PlaylistRanking(r Range, now time.Time) []PlaylistRow {
	source := r.Source
	if source == "all" {
		source = ""
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	firstDay := "0000-00-00"
	if r.Days > 0 {
		firstDay = dayKey(today.AddDate(0, 0, -(r.Days - 1)))
	}
	lastDay := dayKey(today)
	type aggregate struct {
		row     PlaylistRow
		unknown bool
	}
	byKey := map[string]*aggregate{}
	for date, day := range s.Days {
		if date < firstDay || date > lastDay {
			continue
		}
		for key, p := range day.Playlists {
			if source != "" && p.Source != source {
				continue
			}
			a := byKey[key]
			if a == nil {
				a = &aggregate{row: PlaylistRow{ID: p.ID, Title: p.Title, Count: 0}}
				byKey[key] = a
			}
			for trackKey, t := range p.Tracks {
				a.row.MS += t.MS
				duration := s.DurationOf(t.Source, t.ID)
				if duration <= 0 {
					duration = s.DurationOf(t.Source, trackKey)
				}
				if duration <= 0 {
					a.unknown = true
					continue
				}
				a.row.Count += t.MS / (duration * 1000)
			}
		}
	}
	out := make([]PlaylistRow, 0, len(byKey))
	for _, a := range byKey {
		if a.unknown {
			a.row.Count = -1
		}
		out = append(out, a.row)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].MS > out[j].MS })
	return out
}

// TotalPlays is what the page's 播放次数 heading shows: every counted play.
func (s *Stats) TotalPlays() float64 {
	var total float64
	for _, row := range s.songRows() {
		if row.Count > 0 {
			total += row.Count
		}
	}
	return total
}

// SongRanking lists every song listened to, most listened first, limited to
// limit rows when limit is positive.
func (s *Stats) SongRanking(r Range, now time.Time, limit int) []Row {
	source := r.Source
	if source == "all" {
		source = ""
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	firstDay := "0000-00-00"
	if r.Days > 0 {
		firstDay = dayKey(today.AddDate(0, 0, -(r.Days - 1)))
	}
	lastDay := dayKey(today)
	byKey := map[string]*Row{}
	for date, day := range s.Days {
		if date < firstDay || date > lastDay {
			continue
		}
		for key, t := range day.Tracks {
			if source != "" && t.Source != source {
				continue
			}
			row := byKey[key]
			if row == nil {
				row = &Row{ID: t.ID, Source: t.Source, Title: t.Title, Artist: t.Artist}
				byKey[key] = row
			}
			row.MS += t.MS
		}
	}
	out := make([]Row, 0, len(byKey))
	for _, row := range byKey {
		row.Duration = s.DurationOf(row.Source, row.ID)
		row.Count = EquivalentPlays(row.MS, row.Duration)
		out = append(out, *row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].MS > out[j].MS
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// songRows is every song listened to, with its count.
func (s *Stats) songRows() map[string]Row {
	byKey := map[string]*Row{}
	for _, day := range s.Days {
		for key, t := range day.Tracks {
			row := byKey[key]
			if row == nil {
				row = &Row{ID: t.ID, Source: t.Source, Title: t.Title, Artist: t.Artist}
				byKey[key] = row
			}
			row.MS += t.MS
		}
	}
	out := make(map[string]Row, len(byKey))
	for key, row := range byKey {
		row.Duration = s.DurationOf(row.Source, row.ID)
		row.Count = EquivalentPlays(row.MS, row.Duration)
		out[key] = *row
	}
	return out
}

func dayKey(t time.Time) string {
	return t.Format("2006-01-02")
}
