// Package bilibili provides Bilibili QR sign-in, favorites and audio playback.
package bilibili

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/net/publicsuffix"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36"
const Referer = "https://www.bilibili.com/"

var Default = New()

type Client struct {
	HTTP            *http.Client
	API, Passport   string
	mu              sync.Mutex
	wbiMu           sync.Mutex
	wbi             string
	wbiAt           time.Time
	requestOnce     sync.Once
	requestGate     chan struct{}
	pageGate        chan struct{}
	requestInterval time.Duration
	nextRequest     time.Time
	blockedUntil    time.Time
	pageCache       map[string]cachedFolderPage
	cacheGeneration uint64
}

func New() *Client {
	jar, _ := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	return &Client{HTTP: &http.Client{Timeout: 20 * time.Second, Jar: jar}, API: "https://api.bilibili.com", Passport: "https://passport.bilibili.com", requestInterval: 700 * time.Millisecond}
}

type Session struct {
	Cookies []*http.Cookie `json:"cookies"`
	Name    string         `json:"name"`
	UID     int64          `json:"uid"`
	Face    string         `json:"face,omitempty"`
}

func (c *Client) Restore(s Session) {
	c.Logout()
	u, _ := url.Parse(Referer)
	for _, v := range s.Cookies {
		if v == nil {
			continue
		}
		switch v.Name {
		case "SESSDATA", "DedeUserID", "DedeUserID__ckMd5", "bili_jct":
			cookie := *v
			cookie.Domain = ".bilibili.com"
			cookie.Path = "/"
			cookie.Secure = true
			c.HTTP.Jar.SetCookies(u, []*http.Cookie{&cookie})
		}
	}
}
func (c *Client) Session() Session {
	u, _ := url.Parse(Referer)
	s := Session{}
	for _, v := range c.HTTP.Jar.Cookies(u) {
		switch v.Name {
		case "SESSDATA", "DedeUserID", "DedeUserID__ckMd5", "bili_jct":
			s.Cookies = append(s.Cookies, &http.Cookie{Name: v.Name, Value: v.Value, Secure: true, HttpOnly: true})
		}
	}
	return s
}

func (c *Client) Logout() {
	c.invalidateFolderPages()
	u, _ := url.Parse(Referer)
	for _, cookie := range c.HTTP.Jar.Cookies(u) {
		cookie.MaxAge = -1
		cookie.Domain = ".bilibili.com"
		cookie.Path = "/"
		c.HTTP.Jar.SetCookies(u, []*http.Cookie{cookie})
	}
}

type APIError struct{ Code int }

func (e *APIError) Error() string {
	switch e.Code {
	case -101:
		return "bilibili 登录已失效，请重新扫码登录"
	case -111:
		return "bilibili 登录凭据需要刷新，请重新扫码登录"
	case -403:
		return "bilibili 未允许这次操作，请检查账号权限后重试"
	case 11201:
		return "这条稿件已经在收藏夹中"
	case 11203:
		return "bilibili 收藏夹已达到收藏上限"
	case -412, -352:
		return "bilibili 暂时限制了请求，请稍后重试"
	case -404, 62002:
		return "这个 bilibili 视频已失效或不可访问"
	}
	return fmt.Sprintf("bilibili 请求失败（%d）", e.Code)
}
func (c *Client) get(ctx context.Context, base, route string, q url.Values, out any) error {
	u := base + route
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	r, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return errors.New("bilibili 请求地址无效")
	}
	return c.request(r, out)
}

func (c *Client) request(r *http.Request, out any) error {
	if err := c.acquireRequest(r.Context()); err != nil {
		return err
	}
	defer func() { <-c.requestGate }()
	r.Header.Set("User-Agent", UserAgent)
	r.Header.Set("Referer", Referer)
	res, err := c.HTTP.Do(r)
	if err != nil {
		if r.Context().Err() != nil {
			return r.Context().Err()
		}
		return errors.New("无法连接 bilibili")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusPreconditionFailed || res.StatusCode == http.StatusTooManyRequests {
		return c.limitRequests(res.Header.Get("Retry-After"))
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("bilibili 暂时不可用（HTTP %d）", res.StatusCode)
	}
	var envelope struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&envelope) != nil {
		return errors.New("bilibili 响应格式无效")
	}
	// Public search metadata can accompany a signed-out navigation response.
	// Account, favorites and history still require their normal success code.
	_, publicSearch := out.(*searchNavigation)
	if envelope.Code != 0 && !(publicSearch && envelope.Code == -101 && r.URL.Path == "/x/web-interface/nav") {
		if envelope.Code == -412 || envelope.Code == -352 {
			return c.limitRequests(res.Header.Get("Retry-After"))
		}
		return &APIError{envelope.Code}
	}
	if out != nil && json.Unmarshal(envelope.Data, out) != nil {
		return errors.New("bilibili 数据格式无效")
	}
	return nil
}

type Profile struct {
	Name     string `json:"uname"`
	UID      int64  `json:"mid"`
	LoggedIn bool   `json:"isLogin"`
	Face     string `json:"face"`
}

func (c *Client) Account(ctx context.Context) (Profile, error) {
	var v Profile
	err := c.get(ctx, c.API, "/x/web-interface/nav", nil, &v)
	v.Face = imageURL(v.Face)
	return v, err
}

var bvidPattern = regexp.MustCompile(`BV[0-9A-Za-z]{10}`)

type QR struct {
	URL string `json:"url"`
	Key string `json:"qrcode_key"`
}

func (c *Client) BeginLogin(ctx context.Context) (QR, error) {
	var v QR
	err := c.get(ctx, c.Passport, "/x/passport-login/web/qrcode/generate", nil, &v)
	return v, err
}
func (c *Client) PollLogin(ctx context.Context, key string) (int, error) {
	var v struct {
		Code int `json:"code"`
	}
	err := c.get(ctx, c.Passport, "/x/passport-login/web/qrcode/poll", url.Values{"qrcode_key": {key}}, &v)
	return v.Code, err
}

func BVID(text string) string { return bvidPattern.FindString(text) }

type Page struct {
	CID      int64  `json:"cid"`
	Number   int    `json:"page"`
	Name     string `json:"part"`
	Duration int64  `json:"duration"`
}
type Video struct {
	ID       int64  `json:"aid"`
	BVID     string `json:"bvid"`
	Title    string `json:"title"`
	Cover    string `json:"pic"`
	Duration int64  `json:"duration"`
	CID      int64  `json:"cid"`
	Owner    struct {
		Name string `json:"name"`
	} `json:"owner"`
	Pages []Page `json:"pages"`
}

func (c *Client) Video(ctx context.Context, bvid string) (Video, error) {
	var v Video
	if BVID(bvid) != bvid {
		return v, errors.New("bilibili 视频编号无效")
	}
	err := c.get(ctx, c.API, "/x/web-interface/view", url.Values{"bvid": {bvid}}, &v)
	return v, err
}

type Media struct {
	ID   AudioID
	URL  string
	Size int64
	Type string
}

func (c *Client) Audio(ctx context.Context, bvid string, cid int64) (Media, error) {
	if BVID(bvid) != bvid {
		return Media{}, errors.New("这首歌没有可用的 bilibili 音源")
	}
	var audioID AudioID
	{
		v, err := c.Video(ctx, bvid)
		if err != nil {
			return Media{}, err
		}
		if cid <= 0 {
			cid = v.CID
		}
		if v.BVID == bvid && v.ID > 0 && cid > 0 {
			if cid == v.CID {
				audioID = AudioID{v.ID, cid}
			}
			for _, page := range v.Pages {
				if cid == page.CID {
					audioID = AudioID{v.ID, cid}
					break
				}
			}
		}
	}
	var got struct {
		Dash struct {
			Audio []struct {
				URL       string `json:"baseUrl"`
				Alternate string `json:"base_url"`
				Bandwidth int64  `json:"bandwidth"`
				Mime      string `json:"mimeType"`
			} `json:"audio"`
		} `json:"dash"`
	}
	q := url.Values{"bvid": {bvid}, "cid": {strconv.FormatInt(cid, 10)}, "fnval": {"16"}, "fnver": {"0"}, "fourk": {"1"}}
	if err := c.get(ctx, c.API, "/x/player/playurl", q, &got); err != nil {
		return Media{}, err
	}
	// AAC audio is supported by the Windows Media Foundation decoder.
	sort.SliceStable(got.Dash.Audio, func(i, j int) bool { return got.Dash.Audio[i].Bandwidth > got.Dash.Audio[j].Bandwidth })
	for _, a := range got.Dash.Audio {
		if a.Mime != "" && !strings.Contains(a.Mime, "mp4") {
			continue
		}
		u := a.URL
		if u == "" {
			u = a.Alternate
		}
		parsed, err := url.Parse(u)
		if err == nil && parsed.Scheme == "https" && parsed.Host != "" {
			return Media{ID: audioID, URL: u, Type: "m4a"}, nil
		}
	}
	return Media{}, errors.New("bilibili 未提供可播放音频，请检查 bilibili 登录和视频权限")
}

var mixinPermutation = []int{46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13, 37, 48, 7, 16, 24, 55, 40, 61, 26, 17, 0, 1, 60, 51, 30, 4, 22, 25, 54, 21, 56, 59, 6, 63, 57, 62, 11, 36, 20, 34, 44, 52}

func sign(q url.Values, key string, now time.Time) url.Values {
	out := url.Values{}
	for k, vs := range q {
		for _, v := range vs {
			out.Add(k, strings.Map(func(r rune) rune {
				if strings.ContainsRune("!'()*", r) {
					return -1
				}
				return r
			}, v))
		}
	}
	out.Set("wts", strconv.FormatInt(now.Unix(), 10))
	encoded := strings.ReplaceAll(out.Encode(), "+", "%20")
	sum := md5.Sum([]byte(encoded + key))
	out.Set("w_rid", hex.EncodeToString(sum[:]))
	return out
}

type searchNavigation struct {
	WBI struct {
		Image string `json:"img_url"`
		Sub   string `json:"sub_url"`
	} `json:"wbi_img"`
}

func (c *Client) wbiKey(ctx context.Context) (string, error) {
	c.wbiMu.Lock()
	defer c.wbiMu.Unlock()
	if c.wbi != "" && time.Since(c.wbiAt) < time.Hour {
		return c.wbi, nil
	}
	var v searchNavigation
	if err := c.get(ctx, c.API, "/x/web-interface/nav", nil, &v); err != nil {
		return "", err
	}
	stem := func(u string) string { p := path.Base(u); return strings.TrimSuffix(p, path.Ext(p)) }
	raw := stem(v.WBI.Image) + stem(v.WBI.Sub)
	if len(raw) != 64 {
		return "", errors.New("bilibili 搜索参数无效")
	}
	var mixed strings.Builder
	for _, i := range mixinPermutation {
		mixed.WriteByte(raw[i])
	}
	c.wbi = mixed.String()[:32]
	c.wbiAt = time.Now()
	return c.wbi, nil
}

type SearchVideo struct {
	Views     int64 `json:"play"`
	Published int64 `json:"pubdate"`

	ID       int64  `json:"id"`
	BVID     string `json:"bvid"`
	Title    string `json:"title"`
	Artist   string `json:"author"`
	Cover    string `json:"pic"`
	Duration string `json:"duration"`
}

var tags = regexp.MustCompile(`<[^>]*>`)

func (c *Client) Search(ctx context.Context, keyword string, page int) ([]SearchVideo, int, error) {
	return c.SearchOrdered(ctx, keyword, page, "")
}
func (c *Client) SearchOrdered(ctx context.Context, keyword string, page int, order string) ([]SearchVideo, int, error) {
	key, err := c.wbiKey(ctx)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	var v struct {
		Items []SearchVideo `json:"result"`
		Total int           `json:"numResults"`
	}
	q := url.Values{"search_type": {"video"}, "keyword": {keyword}, "page": {strconv.Itoa(page)}}
	if order == "click" || order == "pubdate" {
		q.Set("order", order)
	}
	q = sign(q, key, time.Now())
	if err := c.get(ctx, c.API, "/x/web-interface/wbi/search/type", q, &v); err != nil {
		return nil, 0, err
	}
	for i := range v.Items {
		v.Items[i].Title = html.UnescapeString(tags.ReplaceAllString(v.Items[i].Title, ""))
		if strings.HasPrefix(v.Items[i].Cover, "//") {
			v.Items[i].Cover = "https:" + v.Items[i].Cover
		}
	}
	return v.Items, v.Total, nil
}

type Folder struct {
	ID    int64  `json:"id"`
	Name  string `json:"title"`
	Count int    `json:"media_count"`
	Cover string `json:"cover"`
}

func (c *Client) Folders(ctx context.Context, uid int64) ([]Folder, error) {
	var v struct {
		List []Folder `json:"list"`
	}
	err := c.get(ctx, c.API, "/x/v3/fav/folder/created/list-all", url.Values{"up_mid": {strconv.FormatInt(uid, 10)}}, &v)
	return v.List, err
}

type FolderPage struct {
	Info    Folder          `json:"info"`
	HasMore bool            `json:"has_more"`
	Items   []FavoriteVideo `json:"medias"`
}
type FavoriteVideo struct {
	ID       int64  `json:"id"`
	BVID     string `json:"bvid"`
	Title    string `json:"title"`
	Cover    string `json:"cover"`
	Duration int64  `json:"duration"`
	Upper    struct {
		Name string `json:"name"`
	} `json:"upper"`
}

func (c *Client) FolderResources(ctx context.Context, id int64, page int) (FolderPage, error) {
	var v FolderPage
	c.initRequestGates()
	select {
	case c.pageGate <- struct{}{}:
	case <-ctx.Done():
		return v, ctx.Err()
	}
	defer func() { <-c.pageGate }()
	if err := ctx.Err(); err != nil {
		return v, err
	}
	key := fmt.Sprintf("%s:%d:%d", c.API, id, page)
	c.mu.Lock()
	cached, ok := c.pageCache[key]
	generation := c.cacheGeneration
	c.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		cached.page.Items = append([]FavoriteVideo(nil), cached.page.Items...)
		return cached.page, nil
	}
	err := c.get(ctx, c.API, "/x/v3/fav/resource/list", url.Values{"media_id": {strconv.FormatInt(id, 10)}, "pn": {strconv.Itoa(page)}, "ps": {"20"}}, &v)
	if err == nil {
		c.mu.Lock()
		if c.cacheGeneration == generation {
			if c.pageCache == nil {
				c.pageCache = make(map[string]cachedFolderPage)
			}
			// Bound memory even when browsing very large collections.
			if len(c.pageCache) >= 100 {
				clear(c.pageCache)
			}
			saved := v
			saved.Items = append([]FavoriteVideo(nil), v.Items...)
			c.pageCache[key] = cachedFolderPage{page: saved, expires: time.Now().Add(2 * time.Minute)}
		}
		c.mu.Unlock()
	}
	return v, err
}
