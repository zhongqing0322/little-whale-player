package qqmusic

import (
	"errors"
	"strconv"
)

// SongFanCount is the public number of listeners who favorited one QQ song.
// A display-only value such as 10万+ need not have an exact number.
func SongFanCount(id int64) (count int, display string, err error) {
	if id <= 0 {
		return -1, "", errors.New("QQ 音乐歌曲编号无效")
	}
	var result struct {
		Numbers map[string]*int   `json:"m_numbers"`
		Display map[string]string `json:"m_show"`
	}
	err = rpcWithComm("music.musicasset.SongFavRead", "GetSongFansNumberById",
		map[string]any{"v_songId": []int64{id}}, &result,
		map[string]any{"ct": 24, "cv": 0, "uin": 0}, map[string]string{"Cookie": ""})
	if err != nil {
		return -1, "", err
	}
	key := strconv.FormatInt(id, 10)
	count, display = -1, result.Display[key]
	if value := result.Numbers[key]; value != nil {
		if *value < 0 {
			return -1, "", errors.New("QQ 音乐返回的红心数无效")
		}
		count = *value
	}
	if count < 0 && display == "" {
		return -1, "", errors.New("QQ 音乐未返回红心数")
	}
	return count, display, nil
}
