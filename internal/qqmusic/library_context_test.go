package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestQQAccountContextDeadline(t *testing.T) {
	client, session := httpClient, sessionSnapshot()
	t.Cleanup(func() { httpClient = client; setSession(session) })
	setSession(Session{MusicID: "42", MusicKey: "fixture-only", LoginType: 2})
	var calls atomic.Int32
	httpClient = &http.Client{Transport: songLikeTransport(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		<-req.Context().Done()
		return nil, req.Context().Err()
	})}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Millisecond)
	defer cancel()
	if p, err := AccountContext(ctx); p != nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("account RPC ignored shared deadline")
	}
	if calls.Load() != 1 {
		t.Fatal("unexpected retry or skipped real verification request")
	}
}

func TestQQUserPlaylistsContextDeadlineAcrossPages(t *testing.T) {
	client, session := httpClient, sessionSnapshot()
	t.Cleanup(func() { httpClient = client; setSession(session) })
	setSession(Session{MusicID: "42", MusicKey: "fixture-only", LoginType: 2, EncryptUin: "fixture-id"})
	var favCalls atomic.Int32
	var stall atomic.Bool
	stall.Store(true)
	httpClient = &http.Client{Transport: songLikeTransport(func(req *http.Request) (*http.Response, error) {
		var x struct {
			Req struct {
				Method string
				Param  struct{ Offset int }
			} `json:"req_0"`
		}
		if err := json.NewDecoder(req.Body).Decode(&x); err != nil {
			return nil, err
		}
		var data string
		switch x.Req.Method {
		case "GetPlaylistByUin":
			data = `{"v_playlist":[{"tid":1,"dirName":"合成自建","dirId":10,"songNum":1}]}`
		case "CgiGetPlaylistFavInfo":
			favCalls.Add(1)
			if x.Req.Param.Offset == 0 {
				data = `{"v_list":[{"tid":2,"dirName":"合成收藏A"}],"hasmore":1}`
			} else if stall.Load() {
				<-req.Context().Done()
				return nil, req.Context().Err()
			} else {
				data = `{"v_list":[{"tid":3,"dirName":"合成收藏B"}],"hasmore":0}`
			}
		default:
			return nil, errors.New("unexpected test-only endpoint")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"code":0,"req_0":{"code":0,"data":%s}}`, data)))}, nil
	})}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Millisecond)
	made, saved, err := UserPlaylistsContext(ctx, 42)
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) || len(made)+len(saved) != 0 || favCalls.Load() != 2 {
		t.Fatal("paginated read did not honor one deadline")
	}
	stall.Store(false)
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	made, saved, err = UserPlaylistsContext(ctx, 42)
	if err != nil || len(made) != 1 || len(saved) != 2 {
		t.Fatal("actual collection API retry did not recover")
	}
}
