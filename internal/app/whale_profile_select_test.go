package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSoleProfileNeverFallsBackToEmptyCopy(t *testing.T) {
	root := t.TempDir()
	profiles := filepath.Join(root, "曲库")
	os.MkdirAll(filepath.Join(profiles, "正式资料", "Profile", "Library"), 0700)
	pointer := filepath.Join(root, "active-profile.txt")
	for _, value := range []string{"迁移副本", "\ufeff正式资料", "正式资料", "../missing"} {
		os.WriteFile(pointer, []byte(value), 0600)
		got, err := resolveWhaleProfile(profiles, pointer)
		if err != nil || got != "正式资料" {
			t.Fatal(value, got, err)
		}
	}
	os.MkdirAll(filepath.Join(profiles, "另一份", "Profile", "Library"), 0700)
	os.WriteFile(pointer, []byte("missing"), 0600)
	if _, err := resolveWhaleProfile(profiles, pointer); err == nil {
		t.Fatal("ambiguous data silently opened an old copy")
	}
}
