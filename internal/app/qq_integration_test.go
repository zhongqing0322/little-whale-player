package app

import (
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
)

func TestQQCommentPageUsesProviderID(t *testing.T) {
	old := qqThreadComments
	t.Cleanup(func() { qqThreadComments = old })
	qqThreadComments = func(id string, offset, limit int) (*qqmusic.Comments, error) {
		if id != "56" || offset != 25 || limit != commentPage {
			t.Fatalf("incorrect request: %s offset %d limit %d", id, offset, limit)
		}
		comment := qqmusic.Comment{ID: 8, Content: "评论正文", LikedCount: 4}
		comment.User.Nickname = "听众"
		return &qqmusic.Comments{Latest: []qqmusic.Comment{comment}, More: true, Total: 52}, nil
	}
	track := netease.Track{ID: -9, QQID: 56}
	page, err := commentPageOf(commentThread(&track), 25)
	if err != nil || len(page.Latest) != 1 || page.Latest[0].User.Nickname != "听众" ||
		page.Latest[0].Content != "评论正文" || !page.More || page.Total != 52 {
		t.Fatalf("wrong QQ comments: %+v %v", page, err)
	}
}

func TestQQPlaylistEditTargetsOnlyOrdinaryOwnedLists(t *testing.T) {
	last := qqName
	qqName = "验证账号"
	t.Cleanup(func() { qqName = last })
	a := newTestApp()
	a.qql.made = []qqmusic.Playlist{{ID: 7, Name: "我喜欢"}, {ID: 9, Name: "自己的歌单", Editable: true}, {ID: 11, Name: "另一张歌单", Editable: true}}
	a.qql.saved = []qqmusic.Playlist{{ID: 15, Name: "收藏的外部歌单", Editable: true}}
	a.route = route{page: pageQQPlaylist, id: 9}
	entry := netease.Track{Name: "测试歌曲", QQID: 50}
	actions := a.qqPlaylistSongActions(entry)
	if len(actions) != 1 || len(actions[0]) != 2 {
		t.Fatalf("expected add and remove actions: %+v", actions)
	}
	targets := actions[0][0].sub[0]
	if len(targets) != 1 || targets[0].label != "另一张歌单" {
		t.Fatalf("unexpected edit targets: %+v", targets)
	}
	actions[0][1].do()
	if !a.qql.edit.open || a.qql.edit.id != 9 || a.qql.edit.remove.QQID != 50 {
		t.Fatal("remove should open a confirmation for the current list and song")
	}
}

func TestQQTemporaryFailureExpiresWithoutChangingCatalog(t *testing.T) {
	a := newTestApp()
	now := time.Now()
	tr := netease.Track{QQID: 9, QQAvailability: string(qqmusic.PlayVIP)}
	a.qql.availability = map[int64]qqAvailability{tr.QQID: {status: qqmusic.PlayNetwork, at: now}}
	if label := a.qqAvailabilityLabel(&tr, now); label != "网络异常" {
		t.Fatalf("during failure: %q", label)
	}
	if label := a.qqAvailabilityLabel(&tr, now.Add(3*time.Minute)); label != "VIP" {
		t.Fatalf("after failure expires: %q", label)
	}
}
