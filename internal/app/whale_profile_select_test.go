package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMissingSelectedProfileStopsWithUsefulError(t *testing.T) {
	root := t.TempDir()
	pointer := filepath.Join(root, "active-profile.txt")
	if err := os.WriteFile(pointer, []byte("迁移副本"), 0600); err != nil {
		t.Fatal(err)
	}
	profiles := filepath.Join(root, "曲库")
	_, err := resolveWhaleProfile(profiles, pointer)
	if err == nil || !strings.Contains(err.Error(), "迁移副本") || !strings.Contains(err.Error(), "未创建空白曲库") {
		t.Fatalf("missing useful startup failure: %v", err)
	}
	if _, err := os.Stat(profiles); !os.IsNotExist(err) {
		t.Fatalf("missing profile unexpectedly created: %v", err)
	}
}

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
