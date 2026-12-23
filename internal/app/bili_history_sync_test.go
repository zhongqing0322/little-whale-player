package app

import (
	"netease-music-mygo/internal/bilibili"
	"testing"
	"time"
)

func TestHistoryClock(t *testing.T) {
	var h historyClock
	id := bilibili.AudioID{AID: 100, CID: 200}
	tick := func(wall, pos int, seek uint64, active bool, want int64) {
		t.Helper()
		ev := h.tick(id, whaleSample{at: time.Unix(int64(wall), 0), position: time.Duration(pos) * time.Second, seek: seek, active: active}, false)
		if ev.seconds != want {
			t.Fatalf("wall %d got %+v want %d", wall, ev, want)
		}
	}
	for i := 0; i < 3; i++ {
		tick(i, i, 0, true, 0)
	}
	tick(3, 3, 0, true, 3)
	tick(4, 4, 0, false, 4)
	tick(5, 4, 0, false, 0)
	tick(6, 100, 1, false, 0)
	tick(7, 100, 1, true, 0)
	tick(8, 101, 1, true, 0)
	tick(9, 102, 1, true, 0)
	tick(10, 103, 1, true, 103)
	for i := 11; i < 25; i++ {
		tick(i, 93+i, 1, true, 0)
	}
	tick(25, 118, 1, true, 118)
	tick(26, 119, 1, true, 0)
	if ev := h.tick(bilibili.AudioID{}, whaleSample{}, false); ev.seconds != 119 || ev.id != id || !ev.verify {
		t.Fatal(ev)
	}
	if ev := h.tick(bilibili.AudioID{}, whaleSample{}, true); ev.seconds != 0 {
		t.Fatal(ev)
	}
}
