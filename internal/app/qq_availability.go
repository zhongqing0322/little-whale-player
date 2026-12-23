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
	// Share the badge only. Playback still distinguishes purchased tracks.
	if catalog == qqmusic.PlayPaid {
		catalog = qqmusic.PlayVIP
	}
	if played, ok := a.qql.availability[track.QQID]; ok && now.Sub(played.at) < 2*time.Minute {
		switch played.status {
		case qqmusic.PlayAvailable:
			if catalog == qqmusic.PlayNoRights || catalog == qqmusic.PlayBlocked {
				return ""
			}
		case qqmusic.PlayBlocked:
			if catalog == qqmusic.PlayVIP {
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
		return "播放权限取决于当前账号的会员或购买状态"
	case "无版权":
		return "QQ 音乐明确返回暂无版权"
	case "网络异常":
		return "本次连接失败，可以重试"
	default:
		return "QQ 音乐暂未提供可用音源，可以重试"
	}
}

// A purchase or a successful stream takes precedence over catalog badges.
// Unknown membership and network errors are not denials.
func (a *app) qqBlocked(t *netease.Track) bool {
	if t.QQID == 0 || t.LocalPath != "" {
		return false
	}
	blocked := false
	switch qqmusic.PlayStatus(t.QQAvailability) {
	case qqmusic.PlayNoRights, qqmusic.PlayBlocked:
		blocked = true
	case qqmusic.PlayVIP:
		blocked = !a.qqSignedIn() || a.qql.membership == qqmusic.MembershipFree
	case qqmusic.PlayPaid:
		blocked = !a.qqSignedIn()
	}
	if seen, ok := a.qql.availability[t.QQID]; ok && time.Since(seen.at) < 2*time.Minute {
		switch seen.status {
		case qqmusic.PlayAvailable:
			return false
		case qqmusic.PlayBlocked, qqmusic.PlayNoRights:
			blocked = true
		case qqmusic.PlayNetwork:
			return false
		}
	}
	return blocked && a.localFileFor(*t) == ""
}
func (a *app) rowPlayable(t *netease.Track) bool { return t.Playable() && !a.qqBlocked(t) }
