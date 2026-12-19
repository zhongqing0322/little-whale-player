package bilibili

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func reply(r *http.Request, status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

func TestRequestLimitStopsAllRequestsAndCoverFallback(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"http412", 412, "blocked"}, {"http429", 429, "blocked"},
		{"api412", 200, `{"code":-412}`}, {"api352", 200, `{"code":-352}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New()
			c.requestInterval = 0
			calls := 0
			c.HTTP.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				res := reply(r, tc.status, tc.body)
				res.Header.Set("Retry-After", "120")
				return res, nil
			})
			if got := c.FolderCover(context.Background(), 11, 20); got != "" {
				t.Fatal("blocked cover loaded")
			}
			_, err := c.Account(context.Background())
			var limited *RequestLimitedError
			if !errors.As(err, &limited) || time.Until(limited.RetryAt) < 110*time.Second || calls != 1 {
				t.Fatalf("request limit or Retry-After ignored: %v calls=%d", err, calls)
			}
			// The request gate must become usable again after the cooldown.
			c.blockedUntil = time.Now().Add(-time.Second)
			c.HTTP.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
				return reply(r, 200, `{"code":0,"data":{"isLogin":true}}`), nil
			})
			if p, err := c.Account(context.Background()); err != nil || !p.LoggedIn {
				t.Fatal("cooldown never recovered", err)
			}
		})
	}
}

func TestRequestsAreSpacedAndCanceledQueueDoesNotSend(t *testing.T) {
	c := New()
	c.requestInterval = 20 * time.Millisecond
	var starts []time.Time
	var mu sync.Mutex
	var active atomic.Int32
	c.HTTP.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		if active.Add(1) != 1 {
			t.Error("overlapping requests")
		}
		mu.Lock()
		starts = append(starts, time.Now())
		mu.Unlock()
		time.Sleep(time.Millisecond)
		active.Add(-1)
		return reply(r, 200, `{"code":0,"data":{}}`), nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Account(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for i := 1; i < len(starts); i++ {
		if starts[i].Sub(starts[i-1]) < 18*time.Millisecond {
			t.Fatal("request burst not spaced")
		}
	}
	c.requestGate <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	_, err := c.Account(ctx)
	<-c.requestGate
	if !errors.Is(err, context.DeadlineExceeded) || len(starts) != 3 {
		t.Fatal("canceled queued request reached network", err)
	}
}

func TestFolderPagesReusedAndInvalidatedAfterCloudAddition(t *testing.T) {
	c := New()
	c.requestInterval = 0
	c.Restore(Session{Cookies: []*http.Cookie{{Name: "SESSDATA", Value: "test-session"}, {Name: "bili_jct", Value: "test-csrf"}}})
	var reads atomic.Int32
	c.HTTP.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":0,"data":{}}`
		switch r.URL.Path {
		case "/x/v3/fav/resource/list":
			reads.Add(1)
			body = `{"code":0,"data":{"info":{"id":11},"medias":[{"title":"original"}]}}`
		case "/x/web-interface/view":
			body = `{"code":0,"data":{"aid":42}}`
		}
		return reply(r, 200, body), nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			page, err := c.FolderResources(context.Background(), 11, 1)
			if err != nil {
				t.Error(err)
			} else {
				page.Items[0].Title = "mutated"
			}
		}()
	}
	wg.Wait()
	page, err := c.FolderResources(context.Background(), 11, 1)
	if err != nil || reads.Load() != 1 || page.Items[0].Title != "original" {
		t.Fatal("duplicate fetch or shared cached slice", err, reads.Load())
	}
	if err := c.AddFavorite(context.Background(), "BV1GJ411x7h7", 11); err != nil {
		t.Fatal(err)
	}
	c.FolderResources(context.Background(), 11, 1)
	if reads.Load() != 2 {
		t.Fatal("successful cloud addition left stale cache")
	}
	c.Logout()
	c.FolderResources(context.Background(), 11, 1)
	if reads.Load() != 3 {
		t.Fatal("cached account data survived logout")
	}
}

func TestExplicitFolderRefreshKeepsOtherPagesAndCooldown(t *testing.T) {
	c := New()
	c.requestInterval = 0
	calls := 0
	c.HTTP.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return reply(r, 200, `{"code":0,"data":{}}`), nil
	})
	c.FolderResources(context.Background(), 11, 1)
	c.FolderResources(context.Background(), 12, 1)
	c.InvalidateFolder(11)
	c.FolderResources(context.Background(), 12, 1)
	c.FolderResources(context.Background(), 11, 1)
	if calls != 3 {
		t.Fatal("refresh discarded unrelated folder pages", calls)
	}
	c.limitRequests("120")
	c.InvalidateFolder(11)
	if !c.CoolingDown() {
		t.Fatal("manual refresh cleared the service cooldown")
	}
}
