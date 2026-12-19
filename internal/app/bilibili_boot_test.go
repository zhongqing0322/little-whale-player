package app

import (
	"netease-music-mygo/internal/bilibili"
	"testing"
)

func TestBiliFirstFrameDoesNotLoseFolderCompletion(t *testing.T) {
	a := newTestApp()
	a.bili.profile = bilibili.Profile{LoggedIn: true, UID: 7}
	a.loadBiliFolders()
	if a.bili.loading || a.bili.folderRequest != 0 {
		t.Fatal("started a request before the window could deliver its completion")
	}
}
