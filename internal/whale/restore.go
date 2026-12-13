package whale

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RestoreSnapshot verifies a backup and publishes it as a new profile.
func RestoreSnapshot(backup, destination string) (Snapshot, error) {
	var report Snapshot
	source, err := filepath.EvalSymlinks(backup)
	if err != nil {
		return report, err
	}
	source, err = filepath.Abs(source)
	if err != nil {
		return report, err
	}
	destination, err = filepath.Abs(destination)
	if err != nil {
		return report, err
	}
	if within(source, destination) || within(destination, source) {
		return report, errors.New("备份与恢复目录必须分开")
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		return report, errors.New("恢复目录已存在")
	}
	data, err := readRegular(filepath.Join(source, "snapshot.json"), 16<<20)
	if err != nil {
		return report, err
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return report, err
	}
	if report.Version != 1 || report.Songs < 0 {
		return report, errors.New("备份清单版本或歌曲数量无效")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return report, err
	}
	stage, err := os.MkdirTemp(filepath.Dir(destination), ".whale-restore-")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(stage)
	if err := os.MkdirAll(filepath.Join(stage, "Profile", "Library"), 0700); err != nil {
		return report, err
	}
	seen := make(map[string]bool, len(report.Files))
	for _, record := range report.Files {
		if !canRestore(record.Path) || seen[strings.ToLower(record.Path)] {
			return report, fmt.Errorf("备份包含无效或重复的路径：%s", record.Path)
		}
		seen[strings.ToLower(record.Path)] = true
		from, to := filepath.Join(source, filepath.FromSlash(record.Path)), filepath.Join(stage, filepath.FromSlash(record.Path))
		resolved, err := filepath.EvalSymlinks(from)
		if err != nil || !strings.EqualFold(filepath.Clean(from), filepath.Clean(resolved)) {
			return report, fmt.Errorf("备份文件无法安全读取：%s", record.Path)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0700); err != nil {
			return report, err
		}
		item, err := copyChecked(from, to)
		if err != nil {
			return report, err
		}
		if item.SHA256 != record.SHA256 || item.Size != record.Size {
			return report, fmt.Errorf("备份校验失败：%s", record.Path)
		}
	}
	songs, err := snapshotLibrary(filepath.Join(stage, "Profile"))
	if err != nil {
		return report, err
	}
	if len(songs) != report.Songs {
		return report, errors.New("恢复后的歌曲数量与清单不一致")
	}
	return report, os.Rename(stage, destination)
}

func canRestore(name string) bool {
	if strings.ContainsAny(name, `\:`) || name != filepath.ToSlash(filepath.Clean(filepath.FromSlash(name))) || strings.HasPrefix(name, "/") {
		return false
	}
	for _, base := range []string{"listening-stats.v1.json", "play-counts.v1.json"} {
		if name == base || name == base+".pending" || name == base+".backup" {
			return true
		}
	}
	switch name {
	case "Profile/catalog.json", "Profile/app-settings.json", "Profile/global-hotkeys.v1.json", "Profile/window-state.v1.json", "Native/settings.json", "Native/session.json", "Native/history.json", "Native/own-covers.json":
		return true
	}
	for _, prefix := range []string{"Native/own-lyrics/", "Native/own-covers/", "Profile/Backgrounds/"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	parts := strings.Split(name, "/")
	if len(parts) == 2 && parts[0] == "Native" && strings.HasPrefix(parts[1], "page-background-") {
		return true
	}
	return len(parts) == 4 && parts[0] == "Profile" && parts[1] == "Library" && isUUID(parts[2]) && (parts[3] == "audio.bin" || parts[3] == "audio.lrc" || parts[3] == "cover.bin" || parts[3] == "metadata.json")
}

// MigrateSnapshot migrates a legacy profile or a native profile copy
// through the same manifest and checksum verification used by restore.
func MigrateSnapshot(source, destination string) (Snapshot, error) {
	if info, err := os.Stat(filepath.Join(source, "Profile", "Library")); err != nil || !info.IsDir() {
		return Snapshot{}, errors.New("所选目录中找不到 Profile/Library")
	}
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return Snapshot{}, err
	}
	staging, err := os.MkdirTemp(parent, ".whale-migration-")
	if err != nil {
		return Snapshot{}, err
	}
	defer os.RemoveAll(staging)
	backup := filepath.Join(staging, "backup")
	if _, err := CreateSnapshot(source, backup); err != nil {
		return Snapshot{}, err
	}
	return RestoreSnapshot(backup, destination)
}
