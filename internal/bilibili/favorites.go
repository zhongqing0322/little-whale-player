package bilibili

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

func imageURL(raw string) string {
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	u.Scheme = "https"
	return u.String()
}

// FolderInfo supplies the cover omitted by the list-all endpoint.
func (c *Client) FolderInfo(ctx context.Context, id int64) (Folder, error) {
	var folder Folder
	if id <= 0 {
		return folder, errors.New("bilibili 收藏夹编号无效")
	}
	err := c.get(ctx, c.API, "/x/v3/fav/folder/info", url.Values{"media_id": {strconv.FormatInt(id, 10)}}, &folder)
	folder.Cover = imageURL(folder.Cover)
	return folder, err
}

func (c *Client) FolderCover(ctx context.Context, id int64, count int) string {
	folder, err := c.FolderInfo(ctx, id)
	if err != nil {
		return ""
	}
	if folder.Cover != "" {
		return folder.Cover
	}
	if ctx.Err() != nil || count == 0 {
		return ""
	}
	page, err := c.FolderResources(ctx, id, 1)
	if err == nil {
		if cover := imageURL(page.Info.Cover); cover != "" {
			return cover
		}
		for _, item := range page.Items {
			if cover := imageURL(item.Cover); cover != "" {
				return cover
			}
		}
	}
	return ""
}

// These are the only cloud writes offered: create a folder, or add a video.
// No deletion, removal, move or replacement operation is exposed.
func (c *Client) postFavorite(ctx context.Context, route string, values url.Values, out any) error {
	if route != "/x/v3/fav/folder/add" && route != "/x/v3/fav/resource/deal" {
		return errors.New("不支持此收藏操作")
	}
	if values.Has("del_media_ids") {
		return errors.New("客户端不支持取消 bilibili 收藏")
	}
	var session, csrf string
	for _, cookie := range c.Session().Cookies {
		if cookie.Name == "SESSDATA" {
			session = cookie.Value
		}
		if cookie.Name == "bili_jct" {
			csrf = cookie.Value
		}
	}
	if session == "" || csrf == "" {
		return errors.New("请重新扫码登录 bilibili 后再添加收藏")
	}
	values.Set("csrf", csrf)
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.API+route, strings.NewReader(values.Encode()))
	if err != nil {
		return errors.New("bilibili 请求地址无效")
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://www.bilibili.com")
	err = c.request(r, out)
	if err == nil {
		c.invalidateFolderPages()
	}
	return err
}

func (c *Client) CreateFolder(ctx context.Context, title string, private bool) (Folder, error) {
	var folder Folder
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 20 {
		return folder, errors.New("收藏夹名称请填写 1 至 20 个字")
	}
	privacy := "0"
	if private {
		privacy = "1"
	}
	err := c.postFavorite(ctx, "/x/v3/fav/folder/add", url.Values{"title": {title}, "privacy": {privacy}}, &folder)
	if err == nil && folder.ID <= 0 {
		return folder, errors.New("bilibili 未返回新收藏夹，请刷新列表核实后再试")
	}
	folder.Cover = imageURL(folder.Cover)
	return folder, err
}

func (c *Client) AddFavorite(ctx context.Context, bvid string, folderID int64) error {
	if BVID(bvid) != bvid || folderID <= 0 {
		return errors.New("请选择有效的 bilibili 稿件和收藏夹")
	}
	video, err := c.Video(ctx, bvid)
	if err != nil {
		return err
	}
	if video.ID <= 0 {
		return errors.New("bilibili 未返回可收藏的稿件编号")
	}
	return c.postFavorite(ctx, "/x/v3/fav/resource/deal", url.Values{"rid": {strconv.FormatInt(video.ID, 10)}, "type": {"2"}, "add_media_ids": {strconv.FormatInt(folderID, 10)}, "platform": {"web"}}, nil)
}
