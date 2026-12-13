package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// A QQ heart with the public count still accepts clicks and shows the confirmed personal state.
func TestQQCountedHeartCanBeToggled(t *testing.T) {
	oldName, oldToggle := qqName, toggleQQSongLike
	qqName = "测试账号"
	t.Cleanup(func() { qqName, toggleQQSongLike = oldName, oldToggle })
	a := newTestApp()
	a.qql.uid = 42
	song := netease.Track{ID: -22, QQID: 70, QQMID: "song-mid"}
	a.redCounts = map[int64]*redCountState{song.ID: {known: true, value: netease.RedCount{Count: 31}}}
	type request struct {
		uid, id int64
		mid     string
	}
	calls := make(chan request, 1)
	toggleQQSongLike = func(uid, id int64, mid string) (bool, error) {
		calls <- request{uid, id, mid}
		return true, nil
	}
	view := ui.NewTester(func(c *ui.Context) { a.likeCountButton(c, &song, 18, ui.Color{}) }, 300, 100)
	view.Frame()
	if err := view.Click("喜欢"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-calls:
		if got != (request{42, 70, "song-mid"}) {
			t.Fatalf("wrong request: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("QQ heart did not send a request")
	}
	state := a.qql.likes[song.QQID]
	if !state.writing || a.isLiked(&song) {
		t.Fatal("unconfirmed favorite changed the displayed state")
	}
	a.qqLikeAnswered(song.QQID, state, true, nil)
	view.Frame()
	if _, found := view.Find("取消喜欢"); !found || !a.isLiked(&song) {
		t.Fatal("confirmed favorite did not fill the heart")
	}
	a.qqLikeAnswered(song.QQID, state, false, errors.New("network test"))
	if !a.isLiked(&song) {
		t.Fatal("failed write cleared the heart")
	}
	a.qql.likes = nil
	a.qqLikeAnswered(song.QQID, state, true, nil)
	if a.isLiked(&song) {
		t.Fatal("an answer from a previous session affected the current state")
	}
}
