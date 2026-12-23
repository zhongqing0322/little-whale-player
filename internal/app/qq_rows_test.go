package app

import (
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/qqmusic"
	"testing"
	"time"
)

func TestBiliViewUnits(t *testing.T) {
	for n, want := range map[int64]string{5614: "5614", 9999: "9999", 10000: "1.0万", 201000: "20.1万", 108731: "10.9万", 5139278: "513.9万", 1744443: "174.4万", 664100: "66.4万", 10500: "1.1万"} {
		if got := videoViews(n); got != want {
			t.Errorf("%d = %s want %s", n, got, want)
		}
	}
}
func TestQQRowAvailability(t *testing.T) {
	old := qqName
	defer func() { qqName = old }()
	a := newTestApp()
	qqName = "test"
	tr := netease.Track{ID: -9, QQID: 9, QQAvailability: "VIP"}
	a.qql.membership = qqmusic.MembershipFree
	if a.rowPlayable(&tr) {
		t.Fatal("free VIP")
	}
	a.qql.membership = qqmusic.MembershipGreen
	if !a.rowPlayable(&tr) {
		t.Fatal("green VIP")
	}
	tr.QQAvailability = "付费"
	if label := a.qqAvailabilityLabel(&tr, time.Now()); label != "VIP" || tr.QQAvailability != "付费" {
		t.Fatal(label)
	}
	if !a.rowPlayable(&tr) {
		t.Fatal("unknown purchase")
	}
	a.noteQQAvailability(9, qqmusic.PlayBlocked)
	if label := a.qqAvailabilityLabel(&tr, time.Now()); label != "VIP · 暂不可播" {
		t.Fatal(label)
	}
	if a.rowPlayable(&tr) {
		t.Fatal("blocked")
	}
	a.noteQQAvailability(9, qqmusic.PlayAvailable)
	if !a.rowPlayable(&tr) {
		t.Fatal("playable")
	}
	a.noteQQAvailability(9, qqmusic.PlayNetwork)
	if !a.rowPlayable(&tr) {
		t.Fatal("network")
	}
}
