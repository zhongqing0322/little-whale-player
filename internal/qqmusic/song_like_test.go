package qqmusic

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type songLikeTransport func(*http.Request) (*http.Response, error)

func (f songLikeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// Both directions target QQ's personal favorites using the track's numeric ID.
func TestToggleSongLike(t *testing.T) {
	client, session := httpClient, sessionSnapshot()
	t.Cleanup(func() { httpClient = client; setSession(session) })
	setSession(Session{MusicID: "42", MusicKey: "test-only", LoginType: 2})
	var liked bool
	var writes []string
	reject := false
	httpClient = &http.Client{Transport: songLikeTransport(func(req *http.Request) (*http.Response, error) {
		var body struct {
			Req struct {
				Method string
				Param  struct {
					DirID int
					MIDs  []string               `json:"v_songMid"`
					Songs []struct{ SongID int } `json:"v_songInfo"`
				}
			} `json:"req_0"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(req.Header.Get("Cookie"), "qqmusic_uin=42") {
			t.Fatal("missing expected account")
		}
		var data string
		switch body.Req.Method {
		case "IsSongFanByMid":
			if len(body.Req.Param.MIDs) != 1 || body.Req.Param.MIDs[0] != "song-mid" {
				t.Fatal("wrong song MID")
			}
			data = fmt.Sprintf(`{"m_fan":{"song-mid":%t}}`, liked)
		case "AddSonglist", "DelSonglist":
			if body.Req.Param.DirID != 201 || len(body.Req.Param.Songs) != 1 || body.Req.Param.Songs[0].SongID != 70 {
				t.Fatal("wrong favorites playlist or song ID")
			}
			writes = append(writes, body.Req.Method)
			if reject {
				data = `{"retCode":42}`
			} else {
				liked = body.Req.Method == "AddSonglist"
				data = `{"retCode":0,"result":{"dirId":201,"tid":9}}`
			}
		default:
			t.Fatalf("unexpected method %q", body.Req.Method)
		}
		raw := fmt.Sprintf(`{"code":0,"req_0":{"code":0,"data":%s}}`, data)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})}
	for _, want := range []bool{true, false} {
		if got, err := ToggleSongLike(42, 70, "song-mid"); got != want || err != nil {
			t.Fatalf("got %v, %v, want %v", got, err, want)
		}
	}
	if strings.Join(writes, ",") != "AddSonglist,DelSonglist" {
		t.Fatalf("wrong writes: %v", writes)
	}
	if _, err := ToggleSongLike(43, 70, "song-mid"); err == nil || len(writes) != 2 {
		t.Fatal("stale account submitted a write")
	}
	reject = true
	if got, err := ToggleSongLike(42, 70, "song-mid"); got || err == nil {
		t.Fatalf("rejected write changed the heart: %v, %v", got, err)
	}
}
