package app

import (
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

type qqAvailability struct {
	status qqmusic.PlayStatus
	at     time.Time
}

func (a *app) noteQQAvailability(id int64, status qqmusic.PlayStatus) {
	l := &a.qql
	if status == qqmusic.PlayUnknown {
		return
	}
	if l.availability == nil {
		l.availability = make(map[int64]qqAvailability)
	}
	now := time.Now()
	if len(l.availability) >= 256 {
		for song, seen := range l.availability {
			if now.Sub(seen.at) >= 2*time.Minute {
				delete(l.availability, song)
			}
		}
	}
	l.availability[id] = qqAvailability{status: status, at: now}
}

func (a *app) qqAvailabilityLabel(track *netease.Track, now time.Time) string {
	catalog := qqmusic.PlayStatus(track.QQAvailability)
	if played, ok := a.qql.availability[track.QQID]; ok && now.Sub(played.at) < 2*time.Minute {
		switch played.status {
		case qqmusic.PlayAvailable:
			if catalog == qqmusic.PlayNoRights || catalog == qqmusic.PlayBlocked {
				return ""
			}
		case qqmusic.PlayBlocked:
			if catalog == qqmusic.PlayVIP || catalog == qqmusic.PlayPaid {
				return string(catalog) + " · 暂不可播"
			}
			if catalog != qqmusic.PlayNoRights {
				return string(played.status)
			}
		case qqmusic.PlayNetwork, qqmusic.PlayNoRights:
			return string(played.status)
		}
	}
	return string(catalog)
}

func qqAvailabilityTip(label string) string {
	switch label {
	case "VIP":
		return "QQ 音乐标记为会员曲目，是否可播取决于当前账号"
	case "付费":
		return "QQ 音乐标记为付费曲目"
	case "无版权":
		return "QQ 音乐明确返回暂无版权"
	case "网络异常":
		return "本次连接失败，可以重试"
	default:
		return "QQ 音乐暂未提供可用音源，可以重试"
	}
}
