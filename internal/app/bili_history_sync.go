package app

import (
	"context"
	"fmt"
	"time"

	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

type historyEvent struct {
	id      bilibili.AudioID
	seconds int64
	verify  bool
}

type historyClock struct {
	id         bilibili.AudioID
	prev       whaleSample
	heard      time.Duration
	last, sent int64
}

// Advance only while audio moves normally. A seek alone is never a listen.
func (h *historyClock) tick(id bilibili.AudioID, s whaleSample, quit bool) (out historyEvent) {
	flush := func() {
		if h.last > 0 && h.last != h.sent {
			out = historyEvent{h.id, h.last, true}
			h.sent = h.last
			h.heard = 0
		}
	}
	if h.id != id || h.prev.seek != s.seek || s.position < h.prev.position {
		flush()
		*h = historyClock{id: id, prev: s}
		return
	}
	heard := whaleHeardBetween(h.prev, s)
	h.prev = s
	if id.CID == 0 {
		return
	}
	if heard > 0 {
		h.last = int64(s.position / time.Second)
		h.heard += heard
	}
	if quit || !s.active {
		flush()
		return
	}
	if h.last > 0 && h.last != h.sent && ((h.sent == 0 && h.heard >= 3*time.Second) || h.heard >= 15*time.Second) {
		out = historyEvent{id, h.last, h.sent == 0}
		h.sent = h.last
		h.heard = 0
	}
	return
}

type biliHistorySync struct {
	status string
	clock  historyClock
	cancel context.CancelFunc
	queue  chan historyEvent
	done   chan struct{}
}

func (h *biliHistorySync) stop() {
	if h.cancel != nil {
		h.cancel()
	}
	*h = biliHistorySync{}
}

func (h *biliHistorySync) finish() {
	if h.cancel == nil {
		return
	}
	close(h.queue)
	select {
	case <-h.done:
	case <-time.After(1500 * time.Millisecond):
	}
	h.stop()
}

func (a *app) sampleBiliHistory(t *netease.Track) {
	l := &a.bili
	h := &l.history
	if !l.profile.LoggedIn || l.client == nil {
		h.stop()
		return
	}
	var id bilibili.AudioID
	var s whaleSample
	if t != nil && t.Provider == "bilibili" && t.LocalPath == "" {
		if st := a.pl.Stream(); st != nil && st.BiliBVID == t.BiliBVID && (t.BiliCID == 0 || t.BiliCID == st.BiliCID) {
			id = bilibili.AudioID{AID: st.BiliAID, CID: st.BiliCID}
		}
		s = whaleSample{at: time.Now(), id: t.ID, position: a.pl.Position(), seek: a.pl.SeekRevision, active: a.pl.Playing() && a.pl.Ready() && !a.pl.Loading() && a.volume > 0}
	}
	ev := h.clock.tick(id, s, a.quitting)
	if ev.seconds == 0 {
		return
	}
	if h.cancel == nil {
		ctx, cancel := context.WithCancel(context.Background())
		h.cancel = cancel
		h.queue = make(chan historyEvent, 8)
		h.done = make(chan struct{})
		client := bilibili.NewHistorySession(l.client.Session())
		version := l.accountVersion
		go historyWorker(ctx, client, h.queue, h.done, func(message string, failed bool) {
			a.post(func() {
				if !a.quitting && version == a.bili.accountVersion {
					h.status = message
					if failed {
						a.say("bili-history", message)
					}
				}
			})
		})
	}
	select {
	case h.queue <- ev:
	default:
		a.say("bili-history", "bilibili 进度同步繁忙，已跳过本次记录")
	}
}

func historyWorker(ctx context.Context, c *bilibili.Client, queue <-chan historyEvent, done chan<- struct{}, notify func(string, bool)) {
	defer close(done)
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-queue:
			if !ok || ctx.Err() != nil {
				return
			}
			request, cancel := context.WithTimeout(ctx, 6*time.Second)
			err := c.SaveProgress(request, ev.id, ev.seconds)
			var msg string
			if err != nil {
				msg = "bilibili 历史同步失败：" + err.Error()
			} else if ev.verify {
				msg = fmt.Sprintf("bilibili 已接收 %d 秒进度，尚未核实历史", ev.seconds)
				if c.CheckProgress(request, ev.id, ev.seconds) {
					msg = fmt.Sprintf("bilibili 观看历史已核实 · %d 秒", ev.seconds)
				}
			}
			cancel()
			if msg != "" && ctx.Err() == nil {
				notify(msg, err != nil)
			}
		}
	}
}
