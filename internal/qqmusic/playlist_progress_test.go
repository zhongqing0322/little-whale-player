package qqmusic

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestPlaylistPageStreamPublishesOrderedPagesWithoutWaitingForAll(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	release := make(chan struct{})
	first := make(chan int64, 1)
	done := make(chan struct{})
	var active, peak atomic.Int32
	fetch := func(ctx context.Context, offset int) (object, []Track, int, error) {
		n := active.Add(1)
		for old := peak.Load(); n > old; old = peak.Load() {
			if peak.CompareAndSwap(old, n) {
				break
			}
		}
		defer active.Add(-1)
		if offset != 100 {
			select {
			case <-release:
			case <-ctx.Done():
				return nil, nil, 0, ctx.Err()
			}
		}
		return object{}, []Track{{ID: int64(offset)}}, 100, nil
	}
	go func() {
		defer close(done)
		for res := range streamPlaylistPages(ctx, 4, fetch, func(object) bool { return true }) {
			if res.err != nil {
				return
			}
			if res.tracks[0].ID == 100 {
				first <- 100
			}
		}
	}()
	select {
	case <-first:
	case <-ctx.Done():
		t.Fatal("first page waited for the entire playlist")
	}
	select {
	case <-done:
		t.Fatal("stream finished before later pages were released")
	default:
	}
	close(release)
	<-done
	if peak.Load() > 4 {
		t.Fatal("request concurrency exceeded the existing bound")
	}
}

func TestPlaylistPageStreamStopsAfterError(t *testing.T) {
	want := errors.New("page failed")
	updates := 0
	for res := range streamPlaylistPages(context.Background(), 8, func(ctx context.Context, offset int) (object, []Track, int, error) {
		if offset == 200 {
			return nil, nil, 0, want
		}
		return object{}, []Track{{ID: int64(offset)}}, 100, nil
	}, func(object) bool { return true }) {
		updates++
		if updates == 1 && res.tracks[0].ID != 100 {
			t.Fatal("page order changed")
		}
		if updates == 2 && !errors.Is(res.err, want) {
			t.Fatal("page error hidden")
		}
	}
	if updates != 2 {
		t.Fatal("later pages were published after an earlier failure")
	}
}
