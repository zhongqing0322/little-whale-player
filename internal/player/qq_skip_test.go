package player

import (
	"context"
	"fmt"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"testing"
)

func TestQQSkipUnavailable(t *testing.T) {
	for _, cause := range []error{qqmusic.ErrUnavailable, qqmusic.ErrNoCopyright} {
		err := fmt.Errorf("stream: %w", cause)
		if !unplayable(err) {
			t.Fatal(err)
		}
		if _, again := retryWait(err, 0); again {
			t.Fatal("retried", err)
		}
	}
	if unplayable(context.DeadlineExceeded) {
		t.Fatal("network error skipped")
	}
	for _, mode := range []string{"next", "previous", "shuffle", "auto", "loop", "denied", "end", "all"} {
		t.Run(mode, func(t *testing.T) {
			quietNavigation(t)
			p, ch := navigationPlayer(t, []netease.Track{{ID: 10}, {ID: -1, QQID: 1}, {ID: -2, QQID: 2}, {ID: 20}})
			p.QQBlocked = func(tr *netease.Track) bool { return tr.QQID != 0 }
			messages := 0
			p.NoPlayable = func() { messages++ }
			p.playing = true
			want := int64(20)
			// The next eligible song is intercepted before any audio opens.
			songURL = func(ctx context.Context, id int64, level string) (*netease.Stream, error) {
				return nil, context.Canceled
			}
			switch mode {
			case "next":
				p.Next()
			case "previous":
				p.at = 3
				p.track = &p.queue[3]
				p.Prev()
				want = 10
			case "shuffle":
				p.order = []int{0, 2, 1, 3}
				p.shuffle = true
				p.Next()
			case "auto":
				p.ended()
			case "loop":
				p.order = []int{3, 0, 1, 2}
				p.at = 1
				p.repeat = RepeatAll
				p.ended()
			case "denied":
				p.at = 1
				p.track = &p.queue[1]
				p.opened(p.gen, *p.track, nil, nil, qqmusic.ErrUnavailable, 0, 1, 0)
			case "end":
				p.order = p.order[:3]
				p.ended()
			case "all":
				p.Cue(p.queue[1:3])
				p.repeat = RepeatAll
				p.Next()
			}
			if mode == "all" || mode == "end" {
				if p.playing || p.loading || messages != 1 || p.Err() == "" {
					t.Fatalf("did not stop once: %v %v %d", p.playing, p.loading, messages)
				}
				return
			}
			if p.Current().ID != want || messages != 0 {
				t.Fatalf("selected %d want %d", p.Current().ID, want)
			}
			finishNavigation(t, p, ch)
		})
	}
}
