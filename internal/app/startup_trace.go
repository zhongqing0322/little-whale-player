package app

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Startup failures can happen before the profile and its crash log are open.
// Keep a small credential-free record beside the executable for that case.
func startupTrace(stage string, err error) {
	exe, e := os.Executable()
	if e != nil {
		return
	}
	path := filepath.Join(filepath.Dir(exe), "Whale-startup.log")
	if info, e := os.Stat(path); e == nil && info.Size() > 256<<10 {
		os.Remove(path)
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if e != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s pid=%d %s", time.Now().Format(time.RFC3339Nano), os.Getpid(), stage)
	if err != nil {
		fmt.Fprintf(f, " error=%q", err.Error())
	}
	fmt.Fprintln(f)
}
