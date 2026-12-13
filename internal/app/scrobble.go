package app

import (
	"context"
	"log"
	"time"

	"netease-music-mygo/internal/netease"
)

type listeningReport func(context.Context, netease.ScrobblePlay, time.Time, time.Time, int, bool) error

type cloudListening struct {
	play   netease.ScrobblePlay
	start  time.Time
	heard  time.Duration
	report listeningReport
}

func (a *app) syncsNeteaseListening(t *netease.Track) bool {
	return a.settings.Scrobble && a.profile != nil && t != nil &&
		t.ID > 0 && t.ProgramID == 0 && t.QQID == 0 && t.LocalPath == ""
}

func (a *app) addCloudListening(t *netease.Track, start time.Time, heard time.Duration) {
	listen := &a.cloudListening
	if listen.play.ID != t.ID {
		*listen = cloudListening{}
		report := a.cloudListeningSession
		if report == nil {
			a.cloudListeningStatus = "请重新登录网易云音乐"
			return
		}
		level := ""
		if a.pl != nil {
			if stream := a.pl.Stream(); stream != nil {
				level = stream.Level
			}
		}
		*listen = cloudListening{
			play:  netease.ScrobblePlay{ID: t.ID, Duration: t.Length(), Level: level, Fee: t.Fee},
			start: start, report: report,
		}
	}
	listen.heard += heard
}

func (a *app) resetCloudListening() {
	a.cloudListening = cloudListening{}
	a.wh.sample.netEaseSync = false
	a.cloudListeningStatus = ""
	if a.cancelCloudListening != nil {
		a.cancelCloudListening()
		a.cancelCloudListening = nil
		a.cloudListeningQueue = nil
		a.cloudListeningDone = nil
	}
}

// finishCloudListening consumes the measured intervals once. Natural
// completion never substitutes the track length for the time heard.
func (a *app) finishCloudListening(t *netease.Track, ended bool, now time.Time) bool {
	listen := a.cloudListening
	a.cloudListening = cloudListening{}
	a.wh.sample.netEaseSync = false
	seconds := int(listen.heard / time.Second)
	if !a.syncsNeteaseListening(t) || listen.play.ID != t.ID || seconds == 0 {
		return false
	}

	if a.cloudListeningQueue == nil {
		ctx, cancel := context.WithCancel(context.Background())
		a.cancelCloudListening = cancel
		queue := make(chan func(context.Context), 64)
		a.cloudListeningQueue = queue
		go func() {
			for ctx.Err() == nil {
				select {
				case report := <-queue:
					if ctx.Err() == nil {
						report(ctx)
					}
				case <-ctx.Done():
				}
			}
		}()
	}

	queue := a.cloudListeningQueue
	done := make(chan struct{})
	select {
	case queue <- func(ctx context.Context) {
		err := listen.report(ctx, listen.play, listen.start, now, seconds, ended)
		close(done)
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			if a.cloudListeningQueue != queue {
				return
			}
			if err != nil {
				log.Printf("NetEase listening report %d: %v", listen.play.ID, err)
				a.cloudListeningStatus = "最近一次上报失败"
				a.untold(listen.play.ID)
			} else {
				a.cloudListeningStatus = "网易云已接收最近一次上报"
			}
		})
	}:
		a.cloudListeningDone = done
		return true
	default:
		a.cloudListeningStatus = "上报队列已满"
		return false
	}
}

func (a *app) flushCloudListening() {
	if a.pl != nil {
		a.finishCloudListening(a.pl.Current(), false, time.Now())
	}
	if a.cloudListeningQueue == nil {
		return
	}
	select {
	case <-a.cloudListeningDone:
	case <-time.After(3 * time.Second):
	}
}
