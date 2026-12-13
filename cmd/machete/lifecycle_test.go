package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type lifecycleFixture struct {
	repo string
	home string
}

func newLifecycleFixture(t *testing.T) lifecycleFixture {
	t.Helper()
	f := lifecycleFixture{repo: t.TempDir(), home: t.TempDir()}
	bin := t.TempDir()
	t.Setenv("HOME", f.home)
	t.Setenv("MACHETE_REPO_DIR", f.repo)
	t.Setenv("PATH", bin)
	writeFixtureFile(t, filepath.Join(bin, "brew"), "#!/bin/sh\nexit 0\n", 0700)
	writeFixtureFile(t, filepath.Join(bin, "xcode-select"), "#!/bin/sh\necho /fake/xcode\n", 0700)
	writeFixtureFile(t, filepath.Join(f.repo, "defaults", "macos-defaults.sh"), "#!/bin/sh\nexit 0\n", 0700)
	return f
}

func writeFixtureFile(t *testing.T, file, contents string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
}

func runLifecycleCommand(t *testing.T, profile string, wantSuccess bool, args ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], append(args, "--profile", profile)...)
	cmd.Env = append(os.Environ(), "MACHETE_TEST_CLI=1")
	// On Linux the public setup command provisions an Ubuntu server as root.
	// Exercise the same Mac setup function with fake tools on the Linux PR runner.
	if runtime.GOOS != "darwin" && args[0] == "setup" {
		cmd.Env = append(cmd.Env, "MACHETE_TEST_MAC_SETUP=1", "MACHETE_TEST_PROFILE="+profile)
	}
	out, err := cmd.CombinedOutput()
	if (err == nil) != wantSuccess {
		t.Fatalf("%s: success = %t, want %t\n%s", strings.Join(args, " "), err == nil, wantSuccess, out)
	}
	return string(out)
}

func requireManagedLink(t *testing.T, homeFile, source string) {
	t.Helper()
	if _, err := os.Readlink(homeFile); err != nil {
		t.Fatalf("expected a symlink at %s: %v", homeFile, err)
	}
	want, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(homeFile)
	if err != nil || !os.SameFile(got, want) {
		t.Fatalf("%s does not point to %s: %v", homeFile, source, err)
	}
}

func requireBackups(t *testing.T, homeFile string, count int) []string {
	t.Helper()
	backups, err := filepath.Glob(homeFile + ".bak.*")
	if err != nil || len(backups) != count {
		t.Fatalf("%s backups = %v, %v; want %d", homeFile, backups, err, count)
	}
	return backups
}

func TestTrackSnapshotUntrack(t *testing.T) {
	f := newLifecycleFixture(t)
	name := ".config/editor/settings"
	homeFile := filepath.Join(f.home, name)
	source := filepath.Join(f.repo, "dotfiles", name)
	writeFixtureFile(t, homeFile, "original", 0600)

	runLifecycleCommand(t, "default", true, "track", name)
	requireManagedLink(t, homeFile, source)
	backup := requireBackups(t, homeFile, 1)[0]
	checkUntrackedContents(t, backup, "original")
	runLifecycleCommand(t, "default", true, "track", name)
	requireBackups(t, homeFile, 1)

	// An editor may save atomically, replacing the managed link with a file.
	edited := filepath.Join(f.home, "edited")
	writeFixtureFile(t, edited, "edited", 0600)
	if err := os.Rename(edited, homeFile); err != nil {
		t.Fatal(err)
	}
	runLifecycleCommand(t, "default", true, "snapshot")
	checkUntrackedContents(t, source, "edited")
	runLifecycleCommand(t, "default", true, "setup", "--yes")
	requireManagedLink(t, homeFile, source)
	runLifecycleCommand(t, "default", true, "untrack", name)
	if info, err := os.Lstat(homeFile); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("expected untrack to leave a regular home file: %v", err)
	}
	checkUntrackedContents(t, homeFile, "edited")
	if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected untrack to remove the repository entry: %v", err)
	}
}

func TestSetupRetryAndReversibleUninstall(t *testing.T) {
	f := newLifecycleFixture(t)
	source := filepath.Join(f.repo, "dotfiles", ".a")
	homeFile := filepath.Join(f.home, ".a")
	blocked := filepath.Join(f.home, ".z")
	writeFixtureFile(t, source, "managed", 0600)
	writeFixtureFile(t, homeFile, "before setup", 0600)
	writeFixtureFile(t, homeFile+".bak.20200101010101", "older backup", 0600)
	writeFixtureFile(t, filepath.Join(f.repo, "dotfiles", ".z"), "other", 0600)
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	out := runLifecycleCommand(t, "default", false, "setup", "--yes")
	if !strings.Contains(out, ".z") {
		t.Fatalf("setup failure did not identify the colliding file: %s", out)
	}
	requireManagedLink(t, homeFile, source)
	requireBackups(t, homeFile, 2)
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(homeFile)
	if err != nil {
		t.Fatal(err)
	}
	runLifecycleCommand(t, "default", true, "setup", "--yes")
	runLifecycleCommand(t, "default", true, "setup", "--yes")
	after, err := os.Lstat(homeFile)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("repeat setup replaced the existing managed link: %v", err)
	}
	requireBackups(t, homeFile, 2)
	requireManagedLink(t, blocked, filepath.Join(f.repo, "dotfiles", ".z"))
	runLifecycleCommand(t, "default", true, "uninstall", "--dotfiles")
	requireManagedLink(t, homeFile, source)
	runLifecycleCommand(t, "default", true, "uninstall", "--dotfiles", "--apply")
	runLifecycleCommand(t, "default", true, "uninstall", "--dotfiles", "--apply")
	checkUntrackedContents(t, homeFile, "before setup")
	checkUntrackedContents(t, source, "managed")
	checkUntrackedContents(t, requireBackups(t, homeFile, 1)[0], "older backup")
	if _, err := os.Lstat(blocked); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected uninstall to remove the managed link with no backup: %v", err)
	}
}

func TestUninstallPreservesUnmanagedEntries(t *testing.T) {
	f := newLifecycleFixture(t)
	target := filepath.Join(f.home, "other")
	link := filepath.Join(f.home, ".linked")
	writeFixtureFile(t, target, "foreign file", 0600)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	writeFixtureFile(t, filepath.Join(f.home, ".regular"), "regular file", 0600)
	for _, name := range []string{".linked", ".regular"} {
		writeFixtureFile(t, filepath.Join(f.repo, "dotfiles", name), "profile file", 0600)
		writeFixtureFile(t, filepath.Join(f.home, name+".bak.20200101010101"), "prior file", 0600)
	}
	runLifecycleCommand(t, "default", true, "uninstall", "--dotfiles", "--apply")
	if got, err := os.Readlink(link); err != nil || got != target {
		t.Fatalf("expected foreign link to %s, got %s: %v", target, got, err)
	}
	checkUntrackedContents(t, target, "foreign file")
	checkUntrackedContents(t, filepath.Join(f.home, ".regular"), "regular file")
	for _, name := range []string{".linked", ".regular"} {
		requireBackups(t, filepath.Join(f.home, name), 1)
	}
}

func TestTrackRefusesDivergentProfileEntry(t *testing.T) {
	f := newLifecycleFixture(t)
	source := filepath.Join(f.repo, "dotfiles", ".editor")
	home := filepath.Join(f.home, ".editor")
	writeFixtureFile(t, source, "profile settings", 0600)
	writeFixtureFile(t, home, "local settings", 0600)
	out := runLifecycleCommand(t, "default", false, "track", ".editor")
	if !strings.Contains(out, ".editor") {
		t.Fatalf("track error should identify the conflicting file: %s", out)
	}
	checkUntrackedContents(t, source, "profile settings")
	checkUntrackedContents(t, home, "local settings")
	requireBackups(t, home, 0)
}

func TestSetupAndUninstallUseEffectiveProfile(t *testing.T) {
	f := newLifecycleFixture(t)
	base := filepath.Join(f.repo, "profiles", "base", "dotfiles")
	work := filepath.Join(f.repo, "profiles", "work", "dotfiles")
	writeFixtureFile(t, filepath.Join(base, ".shared"), "from base", 0600)
	writeFixtureFile(t, filepath.Join(base, ".shell"), "base version", 0600)
	writeFixtureFile(t, filepath.Join(work, ".shell"), "work version", 0600)
	runLifecycleCommand(t, "work", true, "setup", "--yes")
	requireManagedLink(t, filepath.Join(f.home, ".shared"), filepath.Join(base, ".shared"))
	requireManagedLink(t, filepath.Join(f.home, ".shell"), filepath.Join(work, ".shell"))
	requireBackups(t, filepath.Join(f.home, ".shell"), 0)
	runLifecycleCommand(t, "work", true, "uninstall", "--dotfiles", "--apply")
	for _, name := range []string{".shared", ".shell"} {
		if _, err := os.Lstat(filepath.Join(f.home, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected uninstall to remove %s: %v", name, err)
		}
	}
}

func TestDotfilePreviewsPreserveActiveProfile(t *testing.T) {
	f := newLifecycleFixture(t)
	if err := os.MkdirAll(filepath.Join(f.repo, "profiles", "spare"), 0700); err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Join(f.home, ".machete", "profile"), filepath.Join(f.repo, ".machete", "profile")}
	for _, path := range paths {
		writeFixtureFile(t, path, "default\n", 0600)
	}
	runLifecycleCommand(t, "spare", true, "plan")
	runLifecycleCommand(t, "spare", true, "uninstall", "--dotfiles")
	for _, path := range paths {
		checkUntrackedContents(t, path, "default\n")
	}
}
