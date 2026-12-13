package app

import (
	"log"
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

var readQQLike = qqmusic.SongLiked
var toggleQQSongLike = qqmusic.ToggleSongLike

type qqLikeState struct {
	liked, writing bool
	at             time.Time
}

func (a *app) qqLikeEntry(id int64) *qqLikeState {
	if a.qql.likes == nil {
		a.qql.likes = map[int64]*qqLikeState{}
	}
	if a.qql.likes[id] == nil {
		a.qql.likes[id] = &qqLikeState{}
	}
	return a.qql.likes[id]
}

func (a *app) askQQLike(t *netease.Track) {
	if !a.qqSignedIn() || a.qql.uid == 0 || a.win == nil {
		return
	}
	id, mid, uid := t.QQID, t.QQMID, a.qql.uid
	s := a.qqLikeEntry(id)
	if s.writing || time.Since(s.at) < 2*time.Minute {
		return
	}
	requested := time.Now()
	s.at = requested
	go func() {
		liked, err := readQQLike(uid, id, mid)
		a.post(func() {
			if err == nil && a.qql.likes[id] == s && s.at == requested {
				s.liked = liked
			}
		})
	}()
}

func (a *app) toggleQQLike(t *netease.Track) {
	if !a.qqSignedIn() {
		a.showMain()
		a.openSettingsAt(settingsAccount)
		return
	}
	if a.qql.uid == 0 {
		a.say("qq-like", "QQ 音乐账号资料暂不可用")
		return
	}
	id, mid, uid := t.QQID, t.QQMID, a.qql.uid
	s := a.qqLikeEntry(id)
	if s.writing {
		return
	}
	s.writing, s.at = true, time.Now()
	go func() {
		liked, err := toggleQQSongLike(uid, id, mid)
		a.post(func() { a.qqLikeAnswered(id, s, liked, err) })
	}()
}

func (a *app) qqLikeAnswered(id int64, s *qqLikeState, liked bool, err error) {
	if a.qql.likes[id] != s {
		return
	}
	s.writing = false
	if err != nil {
		log.Printf("QQ Music favorite %d: %v", id, err)
		a.say("qq-like", "QQ 音乐未确认喜欢状态，请稍后重试")
		return
	}
	s.liked = liked
	a.qql.loaded = false
	if list, ok := a.qql.playlistInfo(a.qql.openID); ok && list.SpecialType == 5 && a.route.page == pageQQPlaylist {
		list.Tracks = nil
		a.loadQQPlaylist(list)
	}
	if liked {
		a.say("qq-like", "已添加到 QQ 音乐「我喜欢」")
		return
	}
	a.say("qq-like", "已取消 QQ 音乐的喜欢")
}
