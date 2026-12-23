package bilibili

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHistoryProgress(t *testing.T) {
	c := NewHistorySession(Session{Cookies: []*http.Cookie{{Name: "SESSDATA", Value: "fake"}, {Name: "bili_jct", Value: "test"}}})
	c.requestInterval = 0
	ctx := context.Background()
	calls := 0
	c.HTTP.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		data := `{"code":0}`
		switch r.URL.Path {
		case "/x/web-interface/view":
			data = `{"code":0,"data":{"bvid":"BV1GJ411x7h7","aid":100,"cid":200}}`
		case "/x/player/playurl":
			data = `{"code":0,"data":{"dash":{"audio":[{"baseUrl":"https://example.com/test"}]}}}`
		case "/x/v2/history/report":
			if r.Method != "POST" || r.FormValue("aid") != "100" || r.FormValue("cid") != "200" || r.FormValue("progress") != "37" || r.FormValue("csrf") != "test" {
				t.Error("wrong form")
			}
			if _, e := r.Cookie("SESSDATA"); e != nil {
				t.Error("no session")
			}
		case "/x/web-interface/history/cursor":
			if r.URL.Query().Get("ps") != "1" {
				t.Error("excessive history read")
			}
			data = `{"code":0,"data":{"list":[{"history":{"oid":100,"cid":200},"progress":37}]}}`
		default:
			t.Fatal("unexpected endpoint")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	const bv = "BV1GJ411x7h7"
	media, err := c.Audio(ctx, bv, 0)
	if err != nil {
		t.Fatal(err)
	}
	id := media.ID
	if id != (AudioID{100, 200}) {
		t.Fatal("wrong page")
	}
	if err := c.SaveProgress(ctx, id, 37); err != nil {
		t.Fatal(err)
	}
	if !c.CheckProgress(ctx, id, 37) || c.CheckProgress(ctx, id, 39) || c.CheckProgress(ctx, AudioID{100, 201}, 37) {
		t.Fatal("readback mismatch")
	}
	c.Logout()
	if c.SaveProgress(ctx, id, 37) == nil || calls != 6 {
		t.Fatal("unexpected write")
	}
}
