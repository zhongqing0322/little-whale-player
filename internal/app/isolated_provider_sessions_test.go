package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestUserIsolationProviderSessionManifest(t *testing.T) {
	// These empty synthetic files and directories contain no real login
	// information and are never passed to either provider or the player.
	bundle := t.TempDir()
	exe := filepath.Join(bundle, "Whale.core.bin")
	profile := filepath.Join(bundle, "独立资料")
	if err := os.MkdirAll(filepath.Join(profile, "app"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, nil, 0600); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(bundle, "Whale.exe.isolation.json")
	base := userIsolationManifest{
		Program: "Whale.core.bin", Profile: "独立资料",
		Version: "3.1-folia25", RestoreProviderSessions: true,
	}
	write := func(m userIsolationManifest) {
		t.Helper()
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		// Packaging PowerShell writes a BOM in the existing manifest.
		if err := os.WriteFile(manifestPath, append([]byte{0xef, 0xbb, 0xbf}, data...), 0600); err != nil {
			t.Fatal(err)
		}
	}
	allowed := func() bool {
		return userIsolationSessionRestore(exe, profile, base.Version, true, nil, "")
	}
	if allowed() {
		t.Fatal("ordinary unmarked MCP/QA bundle must stay signed out")
	}
	write(base)
	if !allowed() {
		t.Fatal("explicitly marked visible user bundle must restore both file-backed providers")
	}
	if !userIsolationSessionRestore(exe, profile, base.Version, true, []string{"--show"}, "1") {
		t.Fatal("explicit ordinary show must retain the manual user's eligibility")
	}
	for _, args := range [][]string{{"--hidden"}, {"--whale-data-report=synthetic.json"}, {"--automation"}, {"--show", "--hidden"}} {
		if userIsolationSessionRestore(exe, profile, base.Version, true, args, "") {
			t.Fatalf("tool or diagnostic startup got login eligibility: %v", args)
		}
	}
	for _, veto := range []string{"0", "false", "unexpected"} {
		if userIsolationSessionRestore(exe, profile, base.Version, true, nil, veto) {
			t.Fatalf("QA veto %q was ignored", veto)
		}
	}
	if userIsolationSessionRestore(exe, profile, base.Version, false, nil, "") {
		t.Fatal("production keychain access is forbidden for an isolated user bundle")
	}
	if userIsolationSessionRestore(exe, profile, "3.1-folia24", true, nil, "") {
		t.Fatal("a manifest from another core build must not authorize restore")
	}
	if userIsolationSessionRestore(exe, "独立资料", base.Version, true, nil, "") {
		t.Fatal("relative profile unexpectedly authorized")
	}
	other := filepath.Join(t.TempDir(), "独立资料")
	if err := os.MkdirAll(filepath.Join(other, "app"), 0700); err != nil {
		t.Fatal(err)
	}
	if userIsolationSessionRestore(exe, other, base.Version, true, nil, "") {
		t.Fatal("matching directory name in a different profile was authorized")
	}
	for _, change := range []func(*userIsolationManifest){
		func(m *userIsolationManifest) { m.RestoreProviderSessions = false },
		func(m *userIsolationManifest) { m.Program = "Whale.exe" },
		func(m *userIsolationManifest) { m.Profile = "另一份资料" },
		func(m *userIsolationManifest) { m.Profile = "../独立资料" },
		func(m *userIsolationManifest) { m.Version = "" },
	} {
		m := base
		change(&m)
		write(m)
		if allowed() {
			t.Fatal("nonmatching or unmarked manifest unexpectedly authorized")
		}
	}
	if err := os.WriteFile(manifestPath, []byte(`{"restoreProviderSessions":"true"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if allowed() {
		t.Fatal("malformed/nonboolean marker authorized")
	}
	write(base)
	if err := os.Remove(filepath.Join(profile, "app")); err != nil {
		t.Fatal(err)
	}
	if allowed() {
		t.Fatal("missing isolated app directory authorized")
	}
	// A redirected app directory cannot authorize account access in another
	// scope. Windows may deny creating symlinks for non-developer accounts.
	if err := os.Symlink(filepath.Join(other, "app"), filepath.Join(profile, "app")); err == nil && allowed() {
		t.Fatal("app directory redirected to another data scope authorized")
	}
}

func TestProviderSessionBootDispatch(t *testing.T) {
	// This is the exact startup dispatcher used after constructing the
	// native window, but its injected hooks cannot contact any servers.
	for _, tc := range []struct {
		name    string
		restore bool
		demo    bool
		want    []string
	}{
		{"manual or normal", true, false, []string{"qq", "netease"}},
		{"qa", false, false, []string{"signed-out"}},
		{"explicit existing QQ demo", false, true, []string{"qq", "signed-out"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			add := func(name string) func() { return func() { got = append(got, name) } }
			startProviderSessions(tc.restore, tc.demo, add("qq"), add("netease"), add("signed-out"))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("boot dispatch %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProviderSessionRestoreIsolationGuard(t *testing.T) {
	originalIsolated, originalManual := isolatedProfile, isolatedProviderSessions
	t.Cleanup(func() {
		isolatedProfile, isolatedProviderSessions = originalIsolated, originalManual
	})
	isolatedProfile, isolatedProviderSessions = false, false
	if !providerSessionRestoreAllowed() {
		t.Fatal("regular desktop behavior changed")
	}
	isolatedProfile = true
	if providerSessionRestoreAllowed() {
		t.Fatal("default isolated profile is no longer signed out")
	}
	// The actual QQ entry point must also fail closed even if a future
	// caller bypasses the common startup dispatcher.
	t.Setenv("WHALE_QQ_DEMO", "")
	(&app{}).qqRestore()
	isolatedProviderSessions = true
	if !providerSessionRestoreAllowed() {
		t.Fatal("approved user isolation must not skip QQ or NetEase")
	}
}
