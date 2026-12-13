package app

import (
	"context"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

func TestListeningIntervalsIgnoreSeekPauseAndBuffering(t *testing.T) {
	start := whaleSample{at: time.Now(), position: 5 * time.Second, id: 7, active: true}
	for _, tc := range []struct {
		name   string
		change func(*whaleSample, *whaleSample)
		want   time.Duration
	}{
		{"normal", func(_, _ *whaleSample) {}, time.Second},
		{"partial", func(_, end *whaleSample) { end.position -= 200 * time.Millisecond }, 800 * time.Millisecond},
		{"seek", func(_, end *whaleSample) { end.seek++ }, 0},
		{"skip", func(_, end *whaleSample) { end.id++ }, 0},
		{"pause", func(begin, _ *whaleSample) { begin.active = false }, 0},
		{"buffering", func(begin, end *whaleSample) { end.position = begin.position }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			begin, end := start, start
			end.at = end.at.Add(time.Second)
			end.position += time.Second
			tc.change(&begin, &end)
			if got := whaleHeardBetween(begin, end); got != tc.want {
				t.Fatalf("heard %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSyncUsesMeasuredTimeAndConsumesEachPlay(t *testing.T) {
	a := newTestApp()
	a.settings.Scrobble = true
	a.profile = &netease.Profile{UserID: 31}
	t.Cleanup(a.resetCloudListening)

	type upload struct {
		id      int64
		seconds int
		ended   bool
	}
	got := make(chan upload, 3)
	a.cloudListeningSession = func(_ context.Context, play netease.ScrobblePlay, start, end time.Time, seconds int, ended bool) error {
		got <- upload{play.ID, seconds, ended}
		return nil
	}
	song := netease.Track{ID: 7, Duration: 200000}
	start := time.Now()
	a.addCloudListening(&song, start, 1800*time.Millisecond)
	a.addCloudListening(&song, start.Add(time.Minute), 2300*time.Millisecond)
	if !a.finishCloudListening(&song, true, start.Add(2*time.Minute)) {
		t.Fatal("finished play was not queued")
	}
	if a.finishCloudListening(&song, true, start.Add(2*time.Minute)) {
		t.Fatal("finished play was queued twice")
	}
	a.addCloudListening(&song, start.Add(3*time.Minute), 65*time.Second)
	if !a.finishCloudListening(&song, false, start.Add(5*time.Minute)) {
		t.Fatal("repeat was not queued")
	}
	for _, want := range []upload{{7, 4, true}, {7, 65, false}} {
		select {
		case result := <-got:
			if result != want {
				t.Fatalf("sent %+v, want %+v", result, want)
			}
		case <-time.After(time.Second):
			t.Fatal("missing report")
		}
	}
	a.addCloudListening(&song, start, time.Second)
	a.nextLogin()
	if a.finishCloudListening(&song, false, start.Add(time.Minute)) || a.cloudListeningSession != nil {
		t.Fatal("play survived an account change")
	}
}

func TestOnlySignedInNetEaseSongsAreEligible(t *testing.T) {
	a := newTestApp()
	song := netease.Track{ID: 7}
	a.profile = &netease.Profile{UserID: 4}
	if a.syncsNeteaseListening(&song) {
		t.Fatal("default must be off")
	}
	a.settings.Scrobble = true
	for _, track := range []netease.Track{
		{ID: 7, QQID: 70}, {ID: 7, LocalPath: "test.wav"}, {ID: 7, ProgramID: 2},
	} {
		if a.syncsNeteaseListening(&track) {
			t.Fatalf("eligible track %+v", track)
		}
	}
	if !a.syncsNeteaseListening(&song) {
		t.Fatal("NetEase song after opt-in was excluded")
	}
	a.profile = nil
	if a.syncsNeteaseListening(&song) {
		t.Fatal("eligible while signed out")
	}
}
