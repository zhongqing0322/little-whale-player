package bilibili

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// RequestLimitedError keeps manual retries and background work from continuing
// to send requests while the service has asked us to stop.
type RequestLimitedError struct{ RetryAt time.Time }

func (e *RequestLimitedError) Error() string {
	seconds := max(1, int(time.Until(e.RetryAt).Seconds()+0.999))
	return fmt.Sprintf("bilibili 暂时限制了请求，已暂停访问，请在 %d 秒后重试", seconds)
}

func (c *Client) initRequestGates() {
	c.requestOnce.Do(func() {
		c.requestGate = make(chan struct{}, 1)
		c.pageGate = make(chan struct{}, 1)
	})
}

func (c *Client) acquireRequest(ctx context.Context) error {
	c.initRequestGates()
	select {
	case c.requestGate <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	c.mu.Lock()
	blocked, next := c.blockedUntil, c.nextRequest
	c.mu.Unlock()
	if time.Now().Before(blocked) {
		<-c.requestGate
		return &RequestLimitedError{RetryAt: blocked}
	}
	if wait := time.Until(next); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			<-c.requestGate
			return ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		<-c.requestGate
		return err
	}
	c.mu.Lock()
	c.nextRequest = time.Now().Add(c.requestInterval)
	c.mu.Unlock()
	return nil
}

func (c *Client) limitRequests(retryAfter string) error {
	until := time.Now().Add(time.Minute)
	if seconds, err := strconv.ParseInt(strings.TrimSpace(retryAfter), 10, 32); err == nil && seconds > 0 {
		until = maxTime(until, time.Now().Add(time.Duration(seconds)*time.Second))
	} else if date, err := http.ParseTime(retryAfter); err == nil {
		until = maxTime(until, date)
	}
	c.mu.Lock()
	c.blockedUntil = maxTime(c.blockedUntil, until)
	until = c.blockedUntil
	c.mu.Unlock()
	return &RequestLimitedError{RetryAt: until}
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (c *Client) CoolingDown() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.blockedUntil)
}

type cachedFolderPage struct {
	page    FolderPage
	expires time.Time
}

func (c *Client) invalidateFolderPages() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cacheGeneration++
	c.pageCache = nil
}

// InvalidateFolder is used only by an explicit refresh; it never clears the
// service's cooldown or causes an automatic network retry.
func (c *Client) InvalidateFolder(id int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cacheGeneration++
	prefix := fmt.Sprintf("%s:%d:", c.API, id)
	for key := range c.pageCache {
		if strings.HasPrefix(key, prefix) {
			delete(c.pageCache, key)
		}
	}
}
