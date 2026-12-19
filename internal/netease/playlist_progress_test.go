package netease

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type progressTransport func(*http.Request) (*http.Response, error)

func (f progressTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPlaylistProgressPublishesBeforeDetailBatchesAndKeepsSnapshots(t *testing.T) {
	oldHTTP, oldBatch := httpClient, playlistDetailBatch
	t.Cleanup(func() { httpClient, playlistDetailBatch = oldHTTP, oldBatch })
	httpClient = &http.Client{Transport: progressTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"code":200,"playlist":{"id":11,"name":"音乐","tracks":[{"id":1,"name":"第一首"},{"id":2,"name":"第二首"}],"trackIds":[{"id":1},{"id":2},{"id":3}],"trackCount":3},"privileges":[{"id":1,"pl":0}]}`))}, nil
	})}
	first := make(chan *Playlist, 1)
	release := make(chan struct{})
	done := make(chan error, 1)
	playlistDetailBatch = func(ctx context.Context, ids []int64) ([]Track, error) {
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return []Track{{ID: 1, Privilege: &Privilege{ID: 1, Pl: 320000}}, {ID: 2}, {ID: 3, Name: "第三首"}}, nil
	}
	var calls int
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_, err := PlaylistDetailProgress(ctx, 11, func(p *Playlist) {
			calls++
			if calls == 1 {
				first <- p
			}
		})
		done <- err
	}()
	initial := <-first
	if len(initial.Tracks) != 2 || initial.Tracks[0].Privilege.Pl != 0 {
		t.Fatal("initial details were withheld")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(initial.Tracks) != 2 || initial.Tracks[0].Privilege.Pl != 0 {
		t.Fatal("published tracks were modified by a later batch")
	}
}

func TestPlaylistDetailBatchesKeepOrderAndPartialResults(t *testing.T) {
	old := playlistDetailBatch
	t.Cleanup(func() { playlistDetailBatch = old })
	ids := make([]int64, 801)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	playlistDetailBatch = func(ctx context.Context, ids []int64) ([]Track, error) {
		if ids[0] == 401 {
			return nil, errors.New("one batch failed")
		}
		out := make([]Track, 0, len(ids))
		for _, id := range ids {
			out = append(out, Track{ID: id})
		}
		return out, nil
	}
	p := &Playlist{ID: 11}
	updates := 0
	_, err := completePlaylistDetails(context.Background(), p, ids, func() { updates++ })
	if err == nil || updates != 2 || len(p.Tracks) != 401 || p.Tracks[0].ID != 1 || p.Tracks[400].ID != 801 {
		t.Fatal("failed batch discarded earlier songs or reordered results")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := completePlaylistDetails(ctx, &Playlist{}, ids, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled detail request continued", err)
	}
}
