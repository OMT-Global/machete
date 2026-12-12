package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Run the actual CLI for subprocess assertions. Each invocation gets a fresh
// process just as it would from the shell, including HOME resolution.
func TestMain(m *testing.M) {
	if os.Getenv("MACHETE_TEST_MAC_PLAN") == "1" {
		if err := runMacPlan(projectDir(), os.Getenv("MACHETE_TEST_PROFILE")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv("MACHETE_TEST_MAC_SETUP") == "1" {
		if err := runMacSetup(projectDir(), os.Getenv("MACHETE_TEST_PROFILE")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv("MACHETE_TEST_CLI") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func invokeUntrack() error {
	cmd := exec.Command(os.Args[0], "untrack", untrackName)
	cmd.Env = append(os.Environ(), "MACHETE_TEST_CLI=1")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, output)
	}
	return nil
}

const (
	untrackName     = ".config/editor/settings"
	untrackContents = "first line\x00\nlast line\n"
	untrackMode     = 0750
)

// Start with a tracked file and an empty home directory for each command.
func untrackFixture(t *testing.T) (source, homeFile string) {
	t.Helper()
	repo, home := t.TempDir(), t.TempDir()
	t.Setenv("MACHETE_REPO_DIR", repo)
	t.Setenv("HOME", home)
	source = filepath.Join(repo, "dotfiles", untrackName)
	homeFile = filepath.Join(home, untrackName)
	if err := os.MkdirAll(filepath.Dir(source), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(homeFile), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte(untrackContents), 0600); err != nil {
		t.Fatal(err)
	}
	// Set specific permission bits regardless of the runner's umask.
	if err := os.Chmod(source, untrackMode); err != nil {
		t.Fatal(err)
	}
	return source, homeFile
}

func checkUntrackedContents(t *testing.T, file, want string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("%s contains %q, want %q", file, data, want)
	}
}

func checkUntrackCompleted(t *testing.T, source, homeFile string) {
	t.Helper()
	info, err := os.Lstat(homeFile)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != untrackMode {
		t.Fatalf("restored home file has mode %v, want a regular file with mode %04o", info.Mode(), untrackMode)
	}
	checkUntrackedContents(t, homeFile, untrackContents)
	if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected tracked entry to be removed, got %v", err)
	}
}

func TestUntrackRestoresOwnedLinks(t *testing.T) {
	for _, kind := range []string{"absolute", "relative"} {
		t.Run(kind, func(t *testing.T) {
			source, homeFile := untrackFixture(t)
			target := source
			if kind == "relative" {
				var err error
				target, err = filepath.Rel(filepath.Dir(homeFile), source)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(target, homeFile); err != nil {
				t.Fatal(err)
			}
			if err := invokeUntrack(); err != nil {
				t.Fatal(err)
			}
			checkUntrackCompleted(t, source, homeFile)
		})
	}
}

func TestUntrackPreservesUnmanagedHomeEntries(t *testing.T) {
	for _, kind := range []string{"regular", "foreign symlink"} {
		t.Run(kind, func(t *testing.T) {
			source, homeFile := untrackFixture(t)
			const localContents = "local changes"
			localFile := homeFile
			if kind == "foreign symlink" {
				localFile = filepath.Join(t.TempDir(), "other-settings")
				if err := os.Symlink(localFile, homeFile); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(localFile, []byte(localContents), 0600); err != nil {
				t.Fatal(err)
			}
			if err := invokeUntrack(); err != nil {
				t.Fatal(err)
			}
			checkUntrackedContents(t, homeFile, localContents)
			if kind == "foreign symlink" {
				if got, err := os.Readlink(homeFile); err != nil || got != localFile {
					t.Fatalf("home link = %q, %v; want %q", got, err, localFile)
				}
			}
			if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected tracked entry to be removed, got %v", err)
			}
		})
	}
}

func TestUntrackRetainsOnlyCopyAndCanRetry(t *testing.T) {
	source, homeFile := untrackFixture(t)
	if err := invokeUntrack(); err == nil {
		t.Fatal("untracking with no home entry should report the missing entry")
	}
	checkUntrackedContents(t, source, untrackContents)
	if err := os.Symlink(source, homeFile); err != nil {
		t.Fatal(err)
	}
	if err := invokeUntrack(); err != nil {
		t.Fatal(err)
	}
	checkUntrackCompleted(t, source, homeFile)
}

func TestUntrackPreservesBrokenForeignLink(t *testing.T) {
	source, homeFile := untrackFixture(t)
	const target = "unavailable-settings"
	if err := os.Symlink(target, homeFile); err != nil {
		t.Fatal(err)
	}
	if err := invokeUntrack(); err == nil {
		t.Fatal("expected an error when the foreign link has no readable target")
	}
	if got, err := os.Readlink(homeFile); err != nil || got != target {
		t.Fatalf("home link = %q, %v; want %q", got, err, target)
	}
	checkUntrackedContents(t, source, untrackContents)
}

func TestUntrackReportsRepositoryRemovalFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory write permissions")
	}
	source, homeFile := untrackFixture(t)
	if err := os.Symlink(source, homeFile); err != nil {
		t.Fatal(err)
	}
	sourceDir := filepath.Dir(source)
	if err := os.Chmod(sourceDir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(sourceDir, 0700); err != nil {
			t.Error(err)
		}
	})
	if err := invokeUntrack(); err == nil {
		t.Fatal("untrack reported success while the tracked file could not be removed")
	}
	checkUntrackedContents(t, source, untrackContents)
	checkUntrackedContents(t, homeFile, untrackContents)
	if err := os.Chmod(sourceDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := invokeUntrack(); err != nil {
		t.Fatal(err)
	}
	checkUntrackCompleted(t, source, homeFile)
}
