package bilibili

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Keep the actual page chosen during stream resolution. A BV alone can
// contain many pages. Never guess a CID from the title or queue index.
type AudioID struct{ AID, CID int64 }

// Keep a separate snapshot of the signed-in session. Never carry a queued
// write over to another account or follow a redirect containing form data.
func NewHistorySession(s Session) *Client {
	c := New()
	c.Restore(s)
	c.HTTP.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

func (c *Client) SaveProgress(ctx context.Context, id AudioID, seconds int64) error {
	if id.AID <= 0 || id.CID <= 0 || seconds <= 0 {
		return errors.New("无有效的播放位置")
	}
	var csrf, session string
	for _, cookie := range c.Session().Cookies {
		switch cookie.Name {
		case "bili_jct":
			csrf = cookie.Value
		case "SESSDATA":
			session = cookie.Value
		}
	}
	if csrf == "" || session == "" {
		return errors.New("请重新扫码登录 bilibili")
	}
	form := url.Values{"aid": {strconv.FormatInt(id.AID, 10)}, "cid": {strconv.FormatInt(id.CID, 10)}, "progress": {strconv.FormatInt(seconds, 10)}, "csrf": {csrf}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.API+"/x/v2/history/report", strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("进度请求地址无效")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://www.bilibili.com")
	return c.request(req, nil)
}

// Only compare the newest record, without persisting any history response.
func (c *Client) CheckProgress(ctx context.Context, id AudioID, seconds int64) bool {
	var result struct {
		List []struct {
			History  struct{ OID, CID int64 }
			Progress int64
		}
	}
	err := c.get(ctx, c.API, "/x/web-interface/history/cursor", url.Values{"ps": {"1"}}, &result)
	if err != nil || len(result.List) == 0 {
		return false
	}
	row := result.List[0]
	return row.History.OID == id.AID && row.History.CID == id.CID && row.Progress == seconds
}
