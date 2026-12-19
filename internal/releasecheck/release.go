// Package releasecheck reads Whale's public GitHub release metadata.
package releasecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const Repository = "https://github.com/zhongqing0322/little-whale-player"
const LatestURL = Repository + "/releases/latest"
const Endpoint = "https://api.github.com/repos/zhongqing0322/little-whale-player/releases/latest"

type Release struct {
	Tag        string `json:"tag_name"`
	Notes      string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

func (r Release) URL() string { return Repository + "/releases/tag/" + r.Tag }

var versionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:\.(0|[1-9][0-9]*))?(-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

func parse(version string) ([3]int64, bool, error) {
	var parts [3]int64
	m := versionPattern.FindStringSubmatch(strings.TrimSpace(version))
	if m == nil {
		return parts, false, errors.New("版本号格式无效")
	}
	for i := range parts {
		if m[i+1] == "" {
			continue
		}
		n, err := strconv.ParseInt(m[i+1], 10, 32)
		if err != nil {
			return parts, false, errors.New("版本号格式无效")
		}
		parts[i] = n
	}
	return parts, m[4] != "", nil
}

func Newer(release, current string) bool {
	r, preview, err := parse(release)
	if err != nil || preview {
		return false
	}
	c, currentPreview, err := parse(current)
	if err != nil {
		return false
	}
	for i := range r {
		if r[i] != c[i] {
			return r[i] > c[i]
		}
	}
	return currentPreview
}

func Check(ctx context.Context, client *http.Client, endpoint, current string) (Release, bool, error) {
	var release Release
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return release, false, errors.New("更新服务地址无效")
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "Whale/"+current)
	response, err := client.Do(request)
	if err != nil {
		return release, false, errors.New("无法连接 GitHub，请检查网络后重试")
	}
	defer response.Body.Close()
	if response.StatusCode == 403 || response.StatusCode == 429 {
		return release, false, errors.New("GitHub 暂时限制了检查频率，请稍后重试")
	}
	if response.StatusCode != http.StatusOK {
		return release, false, fmt.Errorf("更新服务暂时不可用（HTTP %d）", response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&release); err != nil {
		return release, false, errors.New("更新信息读取失败，请稍后重试")
	}
	if _, preview, err := parse(release.Tag); err != nil || preview || release.Draft || release.Prerelease {
		return Release{}, false, errors.New("未找到有效的正式版本信息")
	}
	if _, _, err := parse(current); err != nil {
		return Release{}, false, errors.New("当前版本号无法识别，请从 GitHub 查看发布记录")
	}
	return release, Newer(release.Tag, current), nil
}
