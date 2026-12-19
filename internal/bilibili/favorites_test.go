package bilibili

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestFavoriteWritesOnlyAddWithCSRF(t *testing.T) {
	c := New()
	c.Restore(Session{Cookies: []*http.Cookie{{Name: "SESSDATA", Value: "test-session"}, {Name: "bili_jct", Value: "test-csrf"}}})
	writes := 0
	c.HTTP.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":0,"data":{"aid":42,"bvid":"BV1GJ411x7h7"}}`
		if r.Method == http.MethodPost {
			writes++
			if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.Header.Get("Referer") != Referer {
				t.Fatal("missing authenticated form headers")
			}
			cookie, err := r.Cookie("SESSDATA")
			if err != nil || cookie.Value != "test-session" {
				t.Fatal("missing account cookie")
			}
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("csrf") != "test-csrf" || r.Form.Has("del_media_ids") {
				t.Fatal("missing CSRF or destructive operation offered")
			}
			switch r.URL.Path {
			case "/x/v3/fav/folder/add":
				if r.Form.Get("title") != "新收藏夹" || r.Form.Get("privacy") != "1" {
					t.Fatal("lost folder name or privacy")
				}
				body = `{"code":0,"data":{"id":11,"title":"新收藏夹"}}`
			case "/x/v3/fav/resource/deal":
				if r.Form.Get("rid") != "42" || r.Form.Get("add_media_ids") != "11" || r.Form.Get("type") != "2" {
					t.Fatal("wrong add operation")
				}
				body = `{"code":0,"data":null}`
			default:
				t.Fatal("unexpected cloud write")
			}
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	folder, err := c.CreateFolder(context.Background(), " 新收藏夹 ", true)
	if err != nil || folder.ID != 11 {
		t.Fatalf("create: %v", err)
	}
	if err := c.AddFavorite(context.Background(), "BV1GJ411x7h7", folder.ID); err != nil {
		t.Fatal(err)
	}
	if writes != 2 {
		t.Fatalf("got %d writes", writes)
	}
}

func TestFavoriteWritesRequireAuthenticationAndValidTargets(t *testing.T) {
	c := New()
	calls := 0
	c.HTTP.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		t.Fatal("invalid write reached network")
		return nil, nil
	})
	for _, name := range []string{"", " ", strings.Repeat("字", 21)} {
		if _, err := c.CreateFolder(context.Background(), name, true); err == nil {
			t.Fatal("invalid title accepted")
		}
	}
	if _, err := c.CreateFolder(context.Background(), "有效名称", true); err == nil {
		t.Fatal("signed-out creation allowed")
	}
	if err := c.AddFavorite(context.Background(), "bad", 11); err == nil {
		t.Fatal("invalid video accepted")
	}
	if err := c.AddFavorite(context.Background(), "BV1GJ411x7h7", 0); err == nil {
		t.Fatal("invalid folder accepted")
	}
	if calls != 0 {
		t.Fatal("invalid input used network")
	}
}

func TestFolderCoversAndAccountAvatarAreNormalized(t *testing.T) {
	c := New()
	c.HTTP.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":0,"data":{"isLogin":true,"mid":7,"uname":"test","face":"//i.example/avatar.jpg"}}`
		switch r.URL.Path {
		case "/x/v3/fav/folder/info":
			body = `{"code":0,"data":{"id":11,"cover":""}}`
		case "/x/v3/fav/resource/list":
			body = `{"code":0,"data":{"info":{"id":11},"medias":[{"cover":"http://i.example/video.jpg"}]}}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	p, err := c.Account(context.Background())
	if err != nil || p.Face != "https://i.example/avatar.jpg" {
		t.Fatalf("avatar: %+v %v", p, err)
	}
	if cover := c.FolderCover(context.Background(), 11, 1); cover != "https://i.example/video.jpg" {
		t.Fatalf("fallback cover: %s", cover)
	}
}
