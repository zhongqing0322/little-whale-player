package bilibili

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestQRLoginCookiesRestoreAndLogout(t *testing.T) {
	c := New()
	transport := fakeTransport(func(r *http.Request) (*http.Response, error) {
		data := `{"code":0,"data":{"url":"https://passport.bilibili.com/test","qrcode_key":"test-key"}}`
		headers := http.Header{}
		switch r.URL.Path {
		case "/x/passport-login/web/qrcode/poll":
			if r.URL.Query().Get("qrcode_key") != "test-key" {
				t.Error("wrong QR key")
			}
			data = `{"code":0,"data":{"code":0}}`
			headers.Add("Set-Cookie", "SESSDATA=test-session; Domain=.bilibili.com; Path=/; Secure; HttpOnly")
		case "/x/web-interface/nav":
			cookie, err := r.Cookie("SESSDATA")
			if err != nil || cookie.Value != "test-session" {
				t.Error("authenticated request lost QR session")
			}
			data = `{"code":0,"data":{"isLogin":true,"mid":1,"uname":"test-user"}}`
		}
		return &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(strings.NewReader(data)), Request: r}, nil
	})
	c.HTTP.Transport = transport
	q, err := c.BeginLogin(context.Background())
	if err != nil || q.Key != "test-key" {
		t.Fatal("QR request failed")
	}
	if state, err := c.PollLogin(context.Background(), q.Key); err != nil || state != 0 {
		t.Fatal("QR authorization failed")
	}
	if p, err := c.Account(context.Background()); err != nil || !p.LoggedIn {
		t.Fatal("QR session unavailable")
	}
	restored := New()
	restored.HTTP.Transport = transport
	restored.Restore(c.Session())
	if p, err := restored.Account(context.Background()); err != nil || !p.LoggedIn {
		t.Fatal("restored session unavailable")
	}
	restored.Logout()
	if len(restored.Session().Cookies) != 0 {
		t.Fatal("logout retained account cookies")
	}
}

func TestFavoriteFoldersAndPagination(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		if strings.HasSuffix(r.URL.Path, "list-all") {
			if r.URL.Query().Get("up_mid") != "7" {
				t.Error("wrong account")
			}
			data = map[string]any{"list": []Folder{{ID: 11, Name: "test folder", Count: 2}}}
		} else {
			if r.URL.Query().Get("media_id") != "11" || r.URL.Query().Get("ps") != "20" {
				t.Error("wrong folder request")
			}
			more := r.URL.Query().Get("pn") == "1"
			data = map[string]any{"info": Folder{ID: 11, Name: "test folder", Cover: "https://i.example/cover.jpg"}, "has_more": more, "medias": []map[string]any{{"id": 123, "bvid": "BV1GJ411x7h7", "duration": 213, "upper": map[string]string{"name": "test artist"}}}}
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data})
	}))
	defer srv.Close()
	c := New()
	c.API = srv.URL
	folders, err := c.Folders(context.Background(), 7)
	if err != nil || len(folders) != 1 || folders[0].ID != 11 {
		t.Fatal("folder metadata failed")
	}
	one, err := c.FolderResources(context.Background(), 11, 1)
	if err != nil || !one.HasMore || len(one.Items) != 1 || one.Info.Cover == "" {
		t.Fatal("first folder page failed")
	}
	two, err := c.FolderResources(context.Background(), 11, 2)
	if err != nil || two.HasMore {
		t.Fatal("last folder page failed")
	}
}

func TestSessionRestrictedToBilibili(t *testing.T) {
	c := New()
	c.Restore(Session{Cookies: []*http.Cookie{{Name: "SESSDATA", Value: "test-secret"}, {Name: "unexpected", Value: "no"}}})
	for _, host := range []string{"https://api.bilibili.com/", "https://passport.bilibili.com/"} {
		u, _ := url.Parse(host)
		got := c.HTTP.Jar.Cookies(u)
		if len(got) != 1 || got[0].Name != "SESSDATA" {
			t.Fatal("session unavailable on Bilibili subdomain")
		}
	}
	u, _ := url.Parse("https://example.com/")
	if len(c.HTTP.Jar.Cookies(u)) != 0 {
		t.Fatal("session leaked across domains")
	}
	c.Logout()
	if len(c.Session().Cookies) != 0 {
		t.Fatal("logout retained session")
	}
}
func TestAudioSelectsHighestAvailableAAC(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != Referer || r.Header.Get("User-Agent") != UserAgent {
			t.Error("missing Bilibili headers")
		}
		var data any
		if strings.HasSuffix(r.URL.Path, "/view") {
			data = map[string]any{"cid": 42}
		} else {
			if r.URL.Query().Get("cid") != "42" || r.URL.Query().Get("fnval") != "16" {
				t.Error("wrong media request")
			}
			data = map[string]any{"dash": map[string]any{"audio": []any{map[string]any{"baseUrl": "https://cdn.example/low.m4a", "bandwidth": 64, "mimeType": "audio/mp4"}, map[string]any{"baseUrl": "https://cdn.example/high.m4a", "bandwidth": 192, "mimeType": "audio/mp4"}, map[string]any{"baseUrl": "https://cdn.example/other", "bandwidth": 300, "mimeType": "audio/flac"}}}}
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data})
	}))
	defer srv.Close()
	c := New()
	c.API = srv.URL
	v, err := c.Audio(context.Background(), "BV1GJ411x7h7", 0)
	if err != nil || v.URL != "https://cdn.example/high.m4a" || v.Type != "m4a" {
		t.Fatalf("media: %v %v", v, err)
	}
	if _, err = c.Audio(context.Background(), "invalid", 42); err == nil {
		t.Fatal("invalid ID accepted")
	}
}
func TestWBISigningAndHTMLTitles(t *testing.T) {
	q := url.Values{"keyword": {"a b!'()*"}}
	out := sign(q, "test-key", time.Unix(1700000000, 0))
	if out.Get("keyword") != "a b" || q.Get("keyword") != "a b!'()*" || len(out.Get("w_rid")) != 32 || out.Get("wts") != "1700000000" {
		t.Fatal("bad signature normalization")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		code := 0
		if strings.HasSuffix(r.URL.Path, "/nav") {
			code = -101
			data = map[string]any{"wbi_img": map[string]string{"img_url": "https://i.example/abcdefghijklmnopqrstuvwxyz012345.png", "sub_url": "https://i.example/abcdefghijklmnopqrstuvwxyz012345.png"}}
		} else {
			if r.URL.Query().Get("w_rid") == "" {
				t.Error("unsigned search")
			}
			if r.URL.Query().Get("page") == "2" && r.URL.Query().Get("order") != "pubdate" {
				t.Error("missing video order")
			}
			data = map[string]any{"numResults": 1, "result": []any{map[string]any{"play": 12345, "pubdate": 1700000000, "bvid": "BV1GJ411x7h7", "title": "<em>hello</em> &amp; world", "pic": "//i.example/cover.jpg"}}}
		}
		json.NewEncoder(w).Encode(map[string]any{"code": code, "data": data})
	}))
	defer srv.Close()
	c := New()
	c.API = srv.URL
	c.requestInterval = 0
	if _, err := c.Account(context.Background()); err == nil {
		t.Fatal("signed out response accepted as login")
	}
	got, total, err := c.Search(context.Background(), "hello", 1)
	ordered, _, orderErr := c.SearchOrdered(context.Background(), "hello", 2, "pubdate")
	if orderErr != nil || len(ordered) != 1 || ordered[0].Views != 12345 || ordered[0].Published != 1700000000 {
		t.Fatalf("video fields: %v %v", ordered, orderErr)
	}
	if err != nil || total != 1 || got[0].Title != "hello & world" || !strings.HasPrefix(got[0].Cover, "https://") {
		t.Fatalf("search: %v %v", got, err)
	}
}
