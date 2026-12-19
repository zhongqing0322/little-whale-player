package app

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"netease-music-mygo/internal/whale"
)

type whaleSample struct {
	at          time.Time
	position    time.Duration
	id          int64
	seek        uint64
	active      bool
	netEaseSync bool
}

func (a *app) watchWhaleListening() {
	ticker := time.NewTicker(time.Second)
	go func() {
		defer ticker.Stop()
		for range ticker.C {
			stop := false
			mygo.RunOnMain(func() {
				stop = a.quitting
				if stop {
					return
				}
				a.sampleWhaleListening()
				if time.Since(a.wh.savedAt) >= 10*time.Second {
					a.saveWhaleListening()
				}
			})
			if stop {
				return
			}
		}
	}()
}

func (a *app) sampleWhaleListening() {
	w := &a.wh
	if a.pl == nil {
		return
	}
	t := a.pl.Current()
	if t == nil || w.stats == nil {
		w.sample = whaleSample{}
		w.lastRecent = ""
		return
	}
	now := time.Now()
	current := whaleSample{at: now, position: a.pl.Position(), id: t.ID, seek: a.pl.SeekRevision, active: a.pl.Playing() && a.pl.Ready() && !a.pl.Loading() && a.volume > 0, netEaseSync: a.syncsNeteaseListening(t)}
	previous := w.sample
	w.sample = current
	heard := whaleHeardBetween(previous, current)
	if heard == 0 {
		return
	}
	source, id := whale.SourceNetease, "netease:"+strconv.FormatInt(t.ID, 10)
	if t.Provider == "bilibili" {
		source, id = whale.SourceBilibili, t.BiliBVID+":"+strconv.FormatInt(t.BiliCID, 10)
	} else if t.Provider == "bilibili" {
		source, id = whale.SourceBilibili, t.BiliBVID+":"+strconv.FormatInt(t.BiliCID, 10)
	}
	if t.QQID != 0 {
		source, id = whale.SourceQQ, "qqmusic:"+strconv.FormatInt(t.QQID, 10)
	}
	if t.LocalPath != "" {
		source, id = whale.SourceLocal, w.uuidByID[t.ID]
		if id == "" {
			return
		}
		a.rememberWhaleLocal(id, now)
	} else {
		w.lastRecent = ""
	}
	w.stats.SetDuration(source, id, t.Length().Seconds())
	start := now.Add(-heard)
	if previous.netEaseSync && current.netEaseSync {
		a.addCloudListening(t, start, heard)
	}
	for start.Before(now) {
		y, m, d := start.Date()
		end := minTime(now, time.Date(y, m, d+1, 0, 0, 0, 0, start.Location()))
		date := start.Format("2006-01-02")
		day := w.stats.Days[date]
		if day.Tracks == nil {
			day.Tracks = map[string]whale.TrackUse{}
		}
		key := source + ":" + id
		amount := end.Sub(start).Seconds() * 1000
		track := whale.TrackUse{ID: id, Source: source, Title: t.Name, Artist: t.ArtistNames(), MS: day.Tracks[key].MS + amount}
		day.Tracks[key] = track
		if w.playlistSource == source && w.playlistID != "" {
			if day.Playlists == nil {
				day.Playlists = map[string]whale.PlaylistUse{}
			}
			listKey := source + ":" + w.playlistID
			list := day.Playlists[listKey]
			if list.Tracks == nil {
				list = whale.PlaylistUse{ID: w.playlistID, Source: source, Title: w.playlistName, Tracks: map[string]whale.TrackUse{}}
			}
			track.MS = list.Tracks[key].MS + amount
			list.Tracks[key] = track
			day.Playlists[listKey] = list
		}
		w.stats.Days[date] = day
		start = end
	}
	w.statsDirty = true
	w.statsCache = nil
	w.playlistCounts = nil
}

func whaleHeardBetween(previous, current whaleSample) time.Duration {
	if !previous.active || previous.id != current.id || previous.seek != current.seek {
		return 0
	}
	wall, progress := current.at.Sub(previous.at), current.position-previous.position
	if wall <= 0 || wall > 3*time.Second || progress <= 0 || progress > wall+400*time.Millisecond {
		return 0
	}
	return min(wall, progress)
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (a *app) saveWhaleListening() {
	w := &a.wh
	if !w.statsDirty || w.stats == nil {
		return
	}
	w.savedAt = time.Now()
	type record struct {
		Version   int                       `json:"version"`
		StartedAt int64                     `json:"startedAt"`
		Days      map[string]whale.Day      `json:"days"`
		Durations map[string]whale.Duration `json:"durations,omitempty"`
	}
	durations := map[string]whale.Duration{}
	for key, duration := range w.stats.Durations {
		source, id, ok := strings.Cut(key, ":")
		if ok && duration > 0 {
			durations[key] = whale.Duration{ID: id, Source: source, Duration: duration}
		}
	}
	for _, day := range w.stats.Days {
		for key, track := range day.Tracks {
			if duration := w.stats.Durations[key]; duration > 0 {
				durations[key] = whale.Duration{ID: track.ID, Source: track.Source, Title: track.Title, Artist: track.Artist, Duration: duration}
			}
		}
	}
	started := w.stats.StartedAt
	if started == 0 {
		started = w.savedAt.UnixMilli()
	}
	files := []struct {
		name  string
		value record
	}{{"listening-stats.v1.json", record{1, started, w.stats.Days, nil}}, {"play-counts.v1.json", record{1, started, w.stats.Days, durations}}}
	for _, file := range files {
		data, err := json.Marshal(file.value)
		if err == nil {
			for _, suffix := range []string{".pending", "", ".backup"} {
				if err = writeFileAtomic(filepath.Join(candidateProfile, file.name+suffix), data, 0600); err != nil {
					break
				}
			}
		}
		if err != nil {
			a.say("whale-stats", err.Error())
			return
		}
	}
	w.statsDirty = false
}

func (a *app) setWhaleQueueSource() {
	a.sampleWhaleListening()
	w := &a.wh
	w.playlistSource, w.playlistID, w.playlistName = "", "", ""
	switch a.route.page {
	case pageBiliFolder:
		w.playlistSource, w.playlistID, w.playlistName = whale.SourceBilibili, strconv.FormatInt(a.route.id, 10), a.bili.openName
	case pageWhalePlaylist:
		if w.lib != nil {
			if list, ok := w.lib.Playlist(a.route.text); ok {
				w.playlistSource, w.playlistID, w.playlistName = whale.SourceLocal, list.ID, list.Name
			}
		}
	case pageQQPlaylist:
		w.playlistSource, w.playlistID, w.playlistName = whale.SourceQQ, strconv.FormatInt(a.qql.openID, 10), a.qql.openName
	case pagePlaylist:
		if list := a.playlists[a.route.id]; list != nil {
			w.playlistSource, w.playlistID, w.playlistName = whale.SourceNetease, strconv.FormatInt(list.ID, 10), list.Name
		}
	}
}
