package app

import (
	"encoding/json"
	"fmt"
	"netease-music-mygo/internal/whale"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func whaleProfileCensus() (bool, error) {
	for _, arg := range os.Args[1:] {
		if !strings.HasPrefix(arg, "--whale-profile-census=") {
			continue
		}
		config, err := os.UserConfigDir()
		if err != nil {
			return true, err
		}
		root := filepath.Join(config, "DeepSeek", "小鲸鱼播放器")
		pointer, _ := os.ReadFile(filepath.Join(root, "active-profile.txt"))
		entries, err := os.ReadDir(filepath.Join(root, "曲库"))
		if err != nil {
			return true, err
		}
		profiles := []map[string]any{}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			base := filepath.Join(root, "曲库", entry.Name())
			summary, e := whaleDataSummary(base)
			stats := whale.LoadStats(base).Summary(whale.Range{Source: "all"}, time.Now())
			profiles = append(profiles, map[string]any{"name": entry.Name(), "summary": summary, "hours": stats.TotalMS / 3600000, "error": fmt.Sprint(e)})
		}
		data, err := json.MarshalIndent(map[string]any{"root": root, "pointer": string(pointer), "profiles": profiles}, "", "  ")
		if err == nil {
			err = os.WriteFile(strings.TrimPrefix(arg, "--whale-profile-census="), data, 0600)
		}
		return true, err
	}
	return false, nil
}

func resolveWhaleProfile(profiles, pointer string) (string, error) {
	raw, err := os.ReadFile(pointer)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	name := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	var rejected error
	valid := func(n string) bool {
		if !filepath.IsLocal(n) || filepath.Base(n) != n {
			rejected = fmt.Errorf("invalid profile name %q", n)
			return false
		}
		i, e := os.Stat(filepath.Join(profiles, n, "Profile", "Library"))
		if e != nil {
			rejected = e
		}
		return e == nil && i.IsDir()
	}
	if name != "" && valid(name) {
		return name, nil
	}
	entries, e := os.ReadDir(profiles)
	if e != nil && !os.IsNotExist(e) {
		return "", e
	}
	var found []string
	for _, entry := range entries {
		if entry.IsDir() && valid(entry.Name()) {
			found = append(found, entry.Name())
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) > 1 {
		return "", fmt.Errorf("存在多份资料，但资料指向无效。为避免打开错误曲库，已停止启动")
	}
	if name != "" {
		return "", fmt.Errorf("指定的资料 %q 不可读取，已停止启动，未创建空白曲库: %v", name, rejected)
	}
	return "正式资料", nil
}

// This mode reads the release executable's real profile resolver without
// creating a window, opening accounts, or playing any audio.
func whaleProfileDiagnostic() (bool, error) {
	for _, arg := range os.Args[1:] {
		if !strings.HasPrefix(arg, "--whale-data-report=") {
			continue
		}
		path := strings.TrimPrefix(arg, "--whale-data-report=")
		s := whale.LoadStats(candidateProfile).Summary(whale.Range{Source: "all"}, time.Now())
		summary, err := whaleDataSummary(candidateProfile)
		if err != nil {
			return true, err
		}
		data, err := json.MarshalIndent(map[string]any{"profile": candidateProfile, "summary": summary, "listeningHours": s.TotalMS / 3600000, "pid": os.Getpid()}, "", "  ")
		if err == nil {
			err = os.WriteFile(path, data, 0600)
		}
		return true, err
	}
	return false, nil
}
