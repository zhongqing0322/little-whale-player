package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// The user-launched development bundle may restore its OWN independent
// file-backed credentials. An ordinary MCP/QA profile is intentionally
// signed out. Merely having session files, or running with a visible window,
// never authorizes automatic account access.
var isolatedProviderSessions bool

func providerSessionRestoreAllowed() bool {
	return !isolatedProfile || isolatedProviderSessions
}

type userIsolationManifest struct {
	Program                 string `json:"program"`
	Profile                 string `json:"profile"`
	Version                 string `json:"version"`
	RestoreProviderSessions bool   `json:"restoreProviderSessions"`
}

// userIsolationSessionRestore requires an explicit opt-in in the manifest
// delivered beside the user's launcher. The version, core and canonical
// profile all have to identify this exact bundle. A production/keychain
// build, another profile, diagnostic launch or explicitly disabled run
// fails closed. No credential file is opened during this check.
func userIsolationSessionRestore(exe, profile, version string, dev bool, args []string, override string) bool {
	if !dev || version == "" || !filepath.IsAbs(exe) || !filepath.IsAbs(profile) {
		return false
	}
	if override != "" && override != "1" {
		return false
	}
	// The user's direct launcher normally supplies no arguments. Only the
	// ordinary explicit show flag is also accepted; hidden tools, helpers
	// and diagnostics must stay signed out even with an opt-in manifest.
	for _, arg := range args {
		if arg != "--show" {
			return false
		}
	}
	actualExe, err := filepath.EvalSymlinks(exe)
	if err != nil || filepath.Base(actualExe) != "Whale.core.bin" {
		return false
	}
	bundle := filepath.Dir(actualExe)
	manifestPath := filepath.Join(bundle, "Whale.exe.isolation.json")
	info, err := os.Lstat(manifestPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 4096 {
		return false
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return false
	}
	var manifest userIsolationManifest
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}), &manifest) != nil ||
		!manifest.RestoreProviderSessions || manifest.Program != filepath.Base(actualExe) ||
		manifest.Version != version || manifest.Profile != "独立资料" {
		return false
	}
	actualProfile, err := filepath.EvalSymlinks(profile)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(bundle, actualProfile)
	if err != nil || rel != manifest.Profile {
		return false
	}
	// prepareIsolatedProfile has already created the app directory. Do not
	// restore from a junction/symlink which points to another data scope.
	actualApp, err := filepath.EvalSymlinks(filepath.Join(profile, "app"))
	if err != nil {
		return false
	}
	rel, err = filepath.Rel(actualProfile, actualApp)
	return err == nil && rel == "app"
}

func prepareProviderSessionRestore(profile string) {
	exe, err := os.Executable()
	isolatedProviderSessions = err == nil && userIsolationSessionRestore(
		exe, profile, mygo.App.Version(), mygo.IsDev(), os.Args[1:], os.Getenv("CLOUDY_MCP_RESTORE_SESSIONS"),
	)
}

// Both providers share the startup decision. QQ's explicit, existing demo
// remains independently available, but never auto-restores a QA account.
func startProviderSessions(restore, demoQQ bool, qq, net, signedOut func()) {
	if restore || demoQQ {
		qq()
	}
	if restore {
		net()
	} else {
		signedOut()
	}
}

func (a *app) bootProviderSessions() {
	restore := providerSessionRestoreAllowed()
	if isolatedProfile {
		// Report eligibility only, not account identities or session contents.
		if restore {
			startupTrace("provider-session-restore-enabled", nil)
		} else {
			startupTrace("provider-session-restore-disabled", nil)
		}
	}
	startProviderSessions(restore,
		os.Getenv("WHALE_QQ_DEMO") != "",
		a.qqRestore, a.boot, func() { a.signedIn(nil) })
}
