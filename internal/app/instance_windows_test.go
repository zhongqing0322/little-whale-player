package app

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestWindowsInstanceReopensOwnerAndHiddenLaunchExits(t *testing.T) {
	name := fmt.Sprintf("test-%d", time.Now().UnixNano())
	queue := t.TempDir()
	received := make(chan windowsLaunch, 4)
	owner, release, err := claimWindowsInstance(name, queue, windowsLaunch{}, func(r windowsLaunch) { received <- r })
	if err != nil || !owner {
		t.Fatal(owner, err)
	}
	defer release()
	for i := 0; i < 3; i++ {
		second, _, err := claimWindowsInstance(name, queue, windowsLaunch{Args: []string{"--show"}}, func(windowsLaunch) { t.Error("secondary became owner") })
		if err != nil || second {
			t.Fatal(second, err)
		}
	}
	for i := 0; i < 3; i++ {
		select {
		case r := <-received:
			if !hasArg(r.Args, "--show") {
				t.Fatal("show intent lost")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("repeat launch failed to wake owner")
		}
	}
	second, _, err := claimWindowsInstance(name, queue, windowsLaunch{Args: []string{"--hidden"}}, func(windowsLaunch) {})
	if err != nil || second {
		t.Fatal(second, err)
	}
	release()
	owner, next, err := claimWindowsInstance(name, queue, windowsLaunch{}, func(windowsLaunch) {})
	if err != nil || !owner {
		t.Fatal("lock did not release", err)
	}
	next()
}

func TestExplicitShowAndHiddenStartupIntents(t *testing.T) {
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	a := newTestApp()
	a.settings.StartHidden = true
	os.Args = []string{"Whale", "--show"}
	if a.startsHidden() {
		t.Fatal("desktop launch hid the window")
	}
	os.Args = []string{"Whale", "--show", "--hidden"}
	if !a.startsHidden() {
		t.Fatal("background diagnostic displayed a window")
	}
}
