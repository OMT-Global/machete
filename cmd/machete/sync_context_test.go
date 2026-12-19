package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/OMT-Global/machete/v2/pkg/machete"
)

func TestSyncContext(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"explicit", "active", "invalid", "unknown", "pull failure", "snapshot failure", "setup failure",
	} {
		t.Run(name, func(t *testing.T) {
			home, repo, bin, cwd := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
			writeFixtureFile(t, filepath.Join(repo, "profiles", "sample", "packages", "apt.txt"), "", 0600)
			writeFixtureFile(t, filepath.Join(home, ".machete", "profile"), "sample\n", 0600)
			writeFixtureFile(t, filepath.Join(bin, "git"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$SYNC_GIT_ARGS\"\nexit \"$SYNC_GIT_EXIT\"\n", 0700)
			code := "0"
			if name == "pull failure" {
				code = "1"
			}
			// Run the Go test helper, never the production CLI's setup command.
			// A fresh process also isolates the shared package's cached HOME.
			cmd := exec.Command(exe, "-test.run=^TestSyncContextProcess$")
			cmd.Dir = cwd
			cmd.Env = []string{
				"HOME=" + home, "PATH=" + bin, "MACHETE_REPO_DIR=" + repo,
				"MACHETE_SYNC_CONTEXT_CHILD=1", "MACHETE_SYNC_CASE=" + name,
				"SYNC_GIT_ARGS=" + filepath.Join(home, "git.args"), "SYNC_GIT_EXIT=" + code,
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("isolated sync case: %v: %s", err, out)
			}
		})
	}
}

func TestSyncContextProcess(t *testing.T) {
	if os.Getenv("MACHETE_SYNC_CONTEXT_CHILD") != "1" {
		return
	}
	name := os.Getenv("MACHETE_SYNC_CASE")
	repo, home := os.Getenv("MACHETE_REPO_DIR"), os.Getenv("HOME")
	profileFlag = "sample"
	switch name {
	case "active":
		profileFlag = ""
	case "invalid":
		profileFlag = "../invalid"
	case "unknown":
		profileFlag = "absent"
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("machete"); err == nil {
		t.Fatal("fixture unexpectedly has machete on PATH")
	}
	var events []string
	setupFailure := errors.New("synthetic setup failure")
	err = syncWithCommands(
		func(dir, prefix string) (string, error) {
			events = append(events, "snapshot")
			if dir != repo || prefix != "sync" {
				t.Fatalf("snapshot context: %q, %q", dir, prefix)
			}
			// Selection is already resolved: later changes cannot retarget setup.
			writeFixtureFile(t, filepath.Join(home, ".machete", "profile"), "default\n", 0600)
			if name == "snapshot failure" {
				return "", errors.New("synthetic snapshot failure")
			}
			return "synthetic-tag", nil
		},
		func(command string, args ...string) (string, error) {
			events = append(events, "pull")
			if command != "git" || !reflect.DeepEqual(args, []string{"pull", "--ff-only"}) {
				t.Fatalf("unexpected command: %q %q", command, args)
			}
			return machete.CombinedOutput(command, args...)
		},
		func(command string, args ...string) error {
			events = append(events, "setup")
			if command != exe || !filepath.IsAbs(command) || !reflect.DeepEqual(args, []string{"setup", "--yes", "--profile", "sample"}) {
				t.Fatalf("setup context: %q %q", command, args)
			}
			gotCwd, err := os.Getwd()
			if err != nil || gotCwd != cwd || os.Getenv("MACHETE_REPO_DIR") != repo {
				t.Fatal("sync changed checkout environment or working directory")
			}
			if name == "setup failure" {
				return setupFailure
			}
			return nil
		},
	)
	want := []string{"snapshot", "pull", "setup"}
	switch name {
	case "invalid", "unknown":
		want = nil
		if err == nil {
			t.Fatal("invalid selection accepted")
		}
		data, readErr := os.ReadFile(filepath.Join(home, ".machete", "profile"))
		if readErr != nil || string(data) != "sample\n" {
			t.Fatalf("invalid selection changed active profile: %q, %v", data, readErr)
		}
		if _, statErr := os.Stat(filepath.Join(repo, ".machete", "profile")); !os.IsNotExist(statErr) {
			t.Fatalf("invalid selection persisted local state: %v", statErr)
		}
	case "pull failure":
		want = []string{"snapshot", "pull"}
		if err == nil || !strings.HasPrefix(err.Error(), "git pull failed: ") {
			t.Fatalf("pull failure not preserved: %v", err)
		}
	case "setup failure":
		if !errors.Is(err, setupFailure) {
			t.Fatalf("setup failure not propagated: %v", err)
		}
	default:
		if err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	gitArgs, readErr := os.ReadFile(os.Getenv("SYNC_GIT_ARGS"))
	if name == "invalid" || name == "unknown" {
		if !os.IsNotExist(readErr) {
			t.Fatalf("invalid selection ran git: %q, %v", gitArgs, readErr)
		}
	} else if readErr != nil || string(gitArgs) != "pull\n--ff-only\n" {
		t.Fatalf("fake git arguments: %q, %v", gitArgs, readErr)
	}
}

func TestSyncCheckoutPullUsesSelectedDirectory(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"absolute", "relative", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			root, home, bin := t.TempDir(), t.TempDir(), t.TempDir()
			cwd, repo := filepath.Join(root, "caller cwd"), filepath.Join(root, "selected checkout")
			writeFixtureFile(t, filepath.Join(cwd, ".keep"), "caller sentinel", 0600)
			writeFixtureFile(t, filepath.Join(repo, "profiles", "work", "packages", "apt.txt"), "one\n", 0600)
			for _, dir := range []string{repo, home} {
				writeFixtureFile(t, filepath.Join(dir, ".machete", "profile"), "default\n", 0600)
			}
			configured := repo
			switch kind {
			case "relative":
				configured = filepath.Join("..", "selected checkout")
			case "symlink":
				configured = filepath.Join(root, "selected link")
				if err := os.Symlink(repo, configured); err != nil {
					t.Fatal(err)
				}
			}
			log := filepath.Join(home, "git.calls")
			writeFixtureFile(t, filepath.Join(bin, "git"), `#!/bin/sh
set -eu
{
  printf 'cwd=%s\n' "$(pwd -P)"
  printf 'arg=%s\n' "$@"
  printf 'end\n'
} >> "$SYNC_CHECKOUT_LOG"
if [ "$1" = pull ]; then exit 7; fi
exit 9
`, 0700)
			cmd := exec.Command(exe, "sync", "--profile", "work")
			cmd.Dir = cwd
			cmd.Env = []string{
				"HOME=" + home, "PATH=" + bin, "TMPDIR=" + t.TempDir(),
				"MACHETE_REPO_DIR=" + configured, "MACHETE_TEST_CLI=1", "SYNC_CHECKOUT_LOG=" + log,
			}
			out, err := cmd.CombinedOutput()
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 1 || !strings.Contains(string(out), "git pull failed: exit status 7") ||
				strings.Contains(string(out), "Re-applying setup") {
				t.Fatalf("failed pull not preserved: %v: %s", err, out)
			}
			physicalCwd, err := filepath.EvalSymlinks(cwd)
			if err != nil {
				t.Fatal(err)
			}
			physicalRepo, err := filepath.EvalSymlinks(repo)
			if err != nil {
				t.Fatal(err)
			}
			want := "cwd=" + physicalCwd + "\narg=-C\narg=" + configured +
				"\narg=rev-parse\narg=--is-inside-work-tree\nend\ncwd=" + physicalRepo +
				"\narg=pull\narg=--ff-only\nend\n"
			checkUntrackedContents(t, log, want)
			checkUntrackedContents(t, filepath.Join(cwd, ".keep"), "caller sentinel")
			for _, dir := range []string{repo, home} {
				checkUntrackedContents(t, filepath.Join(dir, ".machete", "profile"), "work\n")
			}
		})
	}
}

func TestSyncCheckoutInvalidRootsStopBeforeGit(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"empty", "missing", "file", "dangling"} {
		for _, profile := range []string{"", "work"} {
			t.Run(kind+"/"+profile, func(t *testing.T) {
				cwd, home, bin := t.TempDir(), t.TempDir(), t.TempDir()
				writeFixtureFile(t, filepath.Join(cwd, "profiles", "work", "packages", "apt.txt"), "one\n", 0600)
				for _, dir := range []string{cwd, home} {
					writeFixtureFile(t, filepath.Join(dir, ".machete", "profile"), "default\n", 0600)
				}
				writeFixtureFile(t, filepath.Join(cwd, "file"), "fixture", 0600)
				if err := os.Symlink("missing", filepath.Join(cwd, "dangling")); err != nil {
					t.Fatal(err)
				}
				configured := kind
				if kind == "empty" {
					configured = ""
				}
				log := filepath.Join(home, "git.calls")
				writeFixtureFile(t, filepath.Join(bin, "git"), "#!/bin/sh\nprintf reached >> \"$SYNC_CHECKOUT_LOG\"\nexit 7\n", 0700)
				args := []string{"sync"}
				if profile != "" {
					args = append(args, "--profile", profile)
				}
				cmd := exec.Command(exe, args...)
				cmd.Dir = cwd
				cmd.Env = []string{
					"HOME=" + home, "PATH=" + bin, "TMPDIR=" + t.TempDir(),
					"MACHETE_REPO_DIR=" + configured, "MACHETE_TEST_CLI=1", "SYNC_CHECKOUT_LOG=" + log,
				}
				out, err := cmd.CombinedOutput()
				exit, ok := err.(*exec.ExitError)
				if !ok || exit.ExitCode() != 1 || !strings.Contains(string(out), "MACHETE_REPO_DIR") ||
					strings.Contains(string(out), "==>") {
					t.Fatalf("invalid checkout was not rejected first: %v: %s", err, out)
				}
				if _, err := os.Lstat(log); !os.IsNotExist(err) {
					t.Fatalf("invalid checkout reached git: %v", err)
				}
				for _, dir := range []string{cwd, home} {
					checkUntrackedContents(t, filepath.Join(dir, ".machete", "profile"), "default\n")
				}
				if _, err := os.Lstat(filepath.Join(cwd, "missing")); !os.IsNotExist(err) {
					t.Fatalf("sync created invalid checkout: %v", err)
				}
			})
		}
	}
}
