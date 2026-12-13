package qqmusic

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// QQ FM uses the account and the same station when it requests a continuation.
func TestQQPersonalRadioBatches(t *testing.T) {
	client, session := httpClient, sessionSnapshot()
	t.Cleanup(func() { httpClient = client; setSession(session) })
	setSession(Session{MusicID: "42", MusicKey: "test-only", LoginType: 2})
	var firstPlay []int
	httpClient = &http.Client{Transport: songLikeTransport(func(req *http.Request) (*http.Response, error) {
		var body struct {
			Comm map[string]any
			Req  struct {
				Module, Method string
				Param          struct {
					ID    int
					First int `json:"firstplay"`
				}
			} `json:"req_0"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Comm["qq"] != "42" || body.Comm["authst"] != "test-only" || body.Req.Param.ID != 99 ||
			body.Req.Module != "music.radioProxy.MbTrackRadioSvr" || body.Req.Method != "get_radio_track" {
			t.Fatal("wrong FM request")
		}
		firstPlay = append(firstPlay, body.Req.Param.First)
		payload := fmt.Sprintf(`{"code":0,"req_0":{"code":0,"data":{"tracks":[{"id":%d,"mid":"song","name":"歌曲","singer":[{"id":87,"mid":"artist","name":"歌手"}]}]}}}`, len(firstPlay))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	for i, first := range []bool{true, false} {
		songs, err := PersonalRadio(first)
		if err != nil || len(songs) != 1 || songs[0].ID != int64(i+1) || len(songs[0].Artists) != 1 || songs[0].Artists[0].MID != "artist" {
			t.Fatalf("batch %d: %+v, %v", i+1, songs, err)
		}
	}
	if len(firstPlay) != 2 || firstPlay[0] != 1 || firstPlay[1] != 0 {
		t.Fatalf("wrong batch order: %v", firstPlay)
	}
}
