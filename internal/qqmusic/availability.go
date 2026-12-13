package qqmusic

import (
	"errors"
	"net"
	"strings"
)

// PlayStatus is what QQ's catalog or a playback attempt can establish.
type PlayStatus string

const (
	PlayUnknown   PlayStatus = ""
	PlayVIP       PlayStatus = "VIP"
	PlayPaid      PlayStatus = "付费"
	PlayBlocked   PlayStatus = "暂不可播"
	PlayNoRights  PlayStatus = "无版权"
	PlayNetwork   PlayStatus = "网络异常"
	PlayAvailable PlayStatus = "可播放"
)

var ErrNoCopyright = errors.New("QQ 音乐明确反馈这首歌暂无版权")

func noCopyrightReason(reason string) bool {
	switch strings.TrimSpace(reason) {
	case "无版权", "暂无版权", "该歌曲暂无版权", "此歌曲暂无版权":
		return true
	default:
		return false
	}
}

func catalogPlayStatus(track object) PlayStatus {
	action, pay := obj(track["action"]), obj(track["pay"])
	for _, source := range []object{action, track} {
		if noCopyrightReason(text(source, "reason", "reasonText", "copyrightReason")) {
			return PlayNoRights
		}
	}
	flags := number(action, "switch")
	if flags > 0 && flags&(1<<27) != 0 {
		return PlayBlocked
	}
	if number(pay, "pay_play") <= 0 {
		return PlayUnknown
	}
	message, alert := number(action, "msgid"), number(action, "alert")
	if message == 13 && (flags == 16897793 && (alert == 21 || alert == 41) || flags == 16881409 && alert == 41) {
		return PlayVIP
	}
	return PlayPaid
}

// PlaybackFailure only classifies confirmed missing streams or transport
// failures. A missing stream alone does not prove a copyright restriction.
func PlaybackFailure(err error) PlayStatus {
	if errors.Is(err, ErrNoCopyright) {
		return PlayNoRights
	}
	if errors.Is(err, ErrUnavailable) {
		return PlayBlocked
	}
	var network net.Error
	if errors.As(err, &network) {
		return PlayNetwork
	}
	return PlayUnknown
}
