package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type windowsLaunch struct {
	Args      []string
	Directory string
}

// Kernel objects avoid Windows AF_UNIX failures silently creating multiple
// players. Each secondary launch has its own small message, never a data profile.
func claimWindowsInstance(name, queue string, message windowsLaunch, receive func(windowsLaunch)) (bool, func(), error) {
	key := strings.NewReplacer("\\", "_", "/", "_").Replace(name)
	mutexName, _ := windows.UTF16PtrFromString("Local\\Whale.Instance." + key)
	mutex, err := windows.CreateMutex(nil, false, mutexName)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return false, nil, err
	}
	owner := !errors.Is(err, windows.ERROR_ALREADY_EXISTS)
	eventName, _ := windows.UTF16PtrFromString("Local\\Whale.Activate." + key)
	event, e := windows.CreateEvent(nil, 0, 0, eventName)
	if e != nil && !errors.Is(e, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(mutex)
		return false, nil, e
	}
	if e = os.MkdirAll(queue, 0700); e != nil {
		windows.CloseHandle(mutex)
		windows.CloseHandle(event)
		return false, nil, e
	}
	if !owner {
		defer windows.CloseHandle(mutex)
		defer windows.CloseHandle(event)
		if hasArg(message.Args, "--hidden") {
			return false, nil, nil
		}
		data, e := json.Marshal(message)
		if e != nil {
			return false, nil, e
		}
		path := filepath.Join(queue, fmt.Sprintf("launch-%d-%d.json", os.Getpid(), time.Now().UnixNano()))
		if e = writeFileAtomic(path, data, 0600); e != nil {
			return false, nil, e
		}
		// A user-started launcher passes its temporary right to foreground activation.
		windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow").Call(0xffffffff)
		if e = windows.SetEvent(event); e != nil {
			return false, nil, e
		}
		return false, nil, nil
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_, e := windows.WaitForSingleObject(event, 200)
			if e != nil {
				return
			}
			paths, _ := filepath.Glob(filepath.Join(queue, "launch-*.json"))
			for _, path := range paths {
				info, e := os.Stat(path)
				if e != nil {
					continue
				}
				if info.Size() > 1<<20 || time.Since(info.ModTime()) > time.Minute {
					os.Remove(path)
					continue
				}
				raw, e := os.ReadFile(path)
				if e != nil {
					continue
				}
				var request windowsLaunch
				if json.Unmarshal(raw, &request) == nil {
					receive(request)
				}
				os.Remove(path)
			}
		}
	}()
	var once sync.Once
	release := func() {
		once.Do(func() { close(stop); <-done; windows.CloseHandle(event); windows.CloseHandle(mutex) })
	}
	return true, release, nil
}

func (a *app) claimPlayerInstance() (bool, error) {
	name := mygo.App.Name()
	queue := filepath.Join(os.TempDir(), "whale-launch-messages", name)
	directory, _ := os.Getwd()
	owner, release, err := claimWindowsInstance(name, queue, windowsLaunch{Args: os.Args[1:], Directory: directory}, func(message windowsLaunch) {
		mygo.RunOnMain(func() {
			if a.win == nil {
				a.reopenPending = true
			} else {
				a.showMain()
			}
			if a.opened != nil {
				for _, arg := range message.Args {
					if strings.HasPrefix(arg, "-") {
						continue
					}
					if !filepath.IsAbs(arg) && message.Directory != "" {
						arg = filepath.Join(message.Directory, arg)
					}
					if info, e := os.Stat(arg); e == nil && !info.IsDir() {
						a.noteOpenedFile(arg)
					}
				}
			}
		})
	})
	if owner {
		mygo.App.OnQuit(release)
	}
	return owner, err
}
