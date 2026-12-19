// Package whale preserves the Electron player's durable data in an isolated
// native profile. It never opens the source for writing or imports credentials.
package whale

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var uuid = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Metadata struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Artist    string  `json:"artist"`
	TagArtist string  `json:"tagArtist"`
	Vocalist  string  `json:"vocalist"`
	Album     string  `json:"album"`
	Filename  string  `json:"filename"`
	MIME      string  `json:"mime"`
	Duration  float64 `json:"duration"`
	Created   float64 `json:"created"`
}

type snapshotSong struct {
	Metadata
	Audio string
	Cover string
}

type FileRecord struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type Snapshot struct {
	Version int          `json:"version"`
	Songs   int          `json:"songs"`
	Files   []FileRecord `json:"files"`
}

// Library reads the stored audio.bin format directly, retaining UUIDs.
// A damaged song is reported instead of silently turning the library empty.
func snapshotLibrary(profile string) ([]snapshotSong, error) {
	root := filepath.Join(profile, "Library")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var songs []snapshotSong
	for _, entry := range entries {
		if !uuid.MatchString(entry.Name()) {
			continue
		}
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("unsafe song directory: %s", entry.Name())
		}
		dir := filepath.Join(root, entry.Name())
		b, err := readRegular(filepath.Join(dir, "metadata.json"), 16<<20)
		if err != nil {
			return nil, err
		}
		var m Metadata
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("metadata %s: %w", entry.Name(), err)
		}
		if !strings.EqualFold(m.ID, entry.Name()) {
			return nil, fmt.Errorf("song UUID mismatch: %s", entry.Name())
		}
		audio := filepath.Join(dir, "audio.bin")
		info, err := os.Lstat(audio)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("invalid audio: %s", m.ID)
		}
		cover := filepath.Join(dir, "cover.bin")
		if _, err := os.Lstat(cover); os.IsNotExist(err) {
			cover = ""
		} else if err != nil {
			return nil, err
		}
		songs = append(songs, snapshotSong{Metadata: m, Audio: audio, Cover: cover})
	}
	return songs, nil
}

func readRegular(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("invalid data file: %s", filepath.Base(path))
	}
	return os.ReadFile(path)
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// CreateSnapshot copies data into a previously nonexistent directory and
// publishes only after checksums match. Account files and browser caches are
// excluded. All three statistics copies are preserved without stale overwrite.
func CreateSnapshot(sourceRoot, destination string) (Snapshot, error) {
	var report Snapshot
	source, err := filepath.Abs(sourceRoot)
	if err != nil {
		return report, err
	}
	dest, err := filepath.Abs(destination)
	if err != nil {
		return report, err
	}
	if within(source, dest) || within(dest, source) {
		return report, errors.New("snapshot must be separate from the source")
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return report, errors.New("snapshot destination already exists or is inaccessible")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return report, err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dest), ".whale-snapshot-")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(stage)
	songs, err := snapshotLibrary(filepath.Join(source, "Profile"))
	if err != nil {
		return report, err
	}
	report.Version, report.Songs = 1, len(songs)
	if err := os.MkdirAll(filepath.Join(stage, "Profile", "Library"), 0700); err != nil {
		return report, err
	}
	paths := []string{"Profile/catalog.json", "Profile/app-settings.json", "Profile/global-hotkeys.v1.json", "Profile/window-state.v1.json", "Native/settings.json", "Native/local-music.json", "Native/session.json", "Native/history.json", "Native/own-covers.json", "Native/own-covers", "Native/own-lyrics", "Profile/Backgrounds"}
	backgrounds, err := filepath.Glob(filepath.Join(source, "Native", "page-background-*"))
	if err != nil {
		return report, err
	}
	for _, path := range backgrounds {
		paths = append(paths, filepath.Join("Native", filepath.Base(path)))
	}
	for _, song := range songs {
		paths = append(paths, filepath.Join("Profile", "Library", song.ID))
	}
	for _, base := range []string{"listening-stats.v1.json", "play-counts.v1.json"} {
		for _, suffix := range []string{"", ".pending", ".backup"} {
			paths = append(paths, base+suffix)
		}
	}
	for _, rel := range paths {
		from := filepath.Join(source, filepath.FromSlash(rel))
		if _, err := os.Lstat(from); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return report, err
		}
		err := filepath.WalkDir(from, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("refusing symbolic link: %s", path)
			}
			if entry.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(source, path)
			if err != nil {
				return err
			}
			if !canRestore(filepath.ToSlash(rel)) {
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(filepath.Join(stage, rel)), 0700); err != nil {
				return err
			}
			record, err := copyChecked(path, filepath.Join(stage, rel))
			if err != nil {
				return err
			}
			record.Path = filepath.ToSlash(rel)
			report.Files = append(report.Files, record)
			return nil
		})
		if err != nil {
			return report, err
		}
	}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return report, err
	}
	if err := os.WriteFile(filepath.Join(stage, "snapshot.json"), b, 0600); err != nil {
		return report, err
	}
	if err := os.Rename(stage, dest); err != nil {
		return report, err
	}
	return report, nil
}

func copyChecked(source, destination string) (FileRecord, error) {
	var record FileRecord
	before, err := os.Lstat(source)
	if err != nil {
		return record, err
	}
	if !before.Mode().IsRegular() {
		return record, fmt.Errorf("not a regular file: %s", source)
	}
	in, err := os.Open(source)
	if err != nil {
		return record, err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return record, err
	}
	hash := sha256.New()
	record.Size, err = io.Copy(io.MultiWriter(out, hash), in)
	if err == nil {
		err = out.Sync()
	}
	closeErr := out.Close()
	if err != nil {
		return record, err
	}
	if closeErr != nil {
		return record, closeErr
	}
	after, err := os.Stat(source)
	if err != nil {
		return record, err
	}
	if record.Size != before.Size() || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return record, errors.New("source changed during snapshot; retry when stable")
	}
	check, err := os.Open(destination)
	if err != nil {
		return record, err
	}
	verify := sha256.New()
	_, err = io.Copy(verify, check)
	check.Close()
	if err != nil {
		return record, err
	}
	record.SHA256 = hex.EncodeToString(hash.Sum(nil))
	if hex.EncodeToString(verify.Sum(nil)) != record.SHA256 {
		return record, errors.New("snapshot checksum mismatch")
	}
	return record, nil
}
