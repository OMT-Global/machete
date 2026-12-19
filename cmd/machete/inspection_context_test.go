package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func inspectionContextCLI(t *testing.T, cwd, home, emptyPath string, repo *string, profile string, want int, args ...string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if profile != "" {
		args = append(args, "--profile", profile)
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = cwd
	cmd.Env = []string{
		"HOME=" + home, "PATH=" + emptyPath, "TMPDIR=" + t.TempDir(), "MACHETE_TEST_CLI=1",
	}
	if repo != nil {
		cmd.Env = append(cmd.Env, "MACHETE_REPO_DIR="+*repo)
	}
	out, err := cmd.CombinedOutput()
	status := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		status = exit.ExitCode()
	}
	if status != want {
		t.Fatalf("%q exited %d, want %d: %s", args, status, want, out)
	}
	return string(out)
}

func inspectionSelectionsUnchanged(t *testing.T, home, repo string) {
	t.Helper()
	for _, file := range []string{
		filepath.Join(home, ".machete", "profile"), filepath.Join(repo, ".machete", "profile"),
	} {
		data, err := os.ReadFile(file)
		if err != nil || string(data) != "default\n" {
			t.Fatalf("inspection changed selection %s: %q, %v", file, data, err)
		}
	}
}

func TestInspectionRejectsCheckoutBeforeLookupOrOutput(t *testing.T) {
	for _, command := range [][]string{{"doctor"}, {"diff"}, {"diff", ".only"}} {
		for _, kind := range []string{"empty", "missing", "file", "dangling"} {
			for _, profile := range []string{"", "absent"} {
				t.Run(strings.Join(command, " ")+"/"+kind+"/"+profile, func(t *testing.T) {
					cwd, home, emptyPath := t.TempDir(), t.TempDir(), t.TempDir()
					for _, dir := range []string{cwd, home} {
						writeFixtureFile(t, filepath.Join(dir, ".machete", "profile"), "default\n", 0600)
					}
					writeFixtureFile(t, filepath.Join(cwd, "file"), "fixture", 0600)
					if err := os.Symlink("missing", filepath.Join(cwd, "dangling")); err != nil {
						t.Fatal(err)
					}
					repo := kind
					if kind == "empty" {
						repo = ""
					}
					out := inspectionContextCLI(t, cwd, home, emptyPath, &repo, profile, 1, command...)
					if !strings.Contains(out, "MACHETE_REPO_DIR") {
						t.Fatalf("missing checkout diagnostic: %s", out)
					}
					for _, forbidden := range []string{"==> Managed state", "No managed changes", "[drift]", "unknown profile:"} {
						if strings.Contains(out, forbidden) {
							t.Fatalf("checkout validation was too late (%q): %s", forbidden, out)
						}
					}
					inspectionSelectionsUnchanged(t, home, cwd)
				})
			}
		}
	}
}

func TestInspectionValidCheckoutContextsKeepCleanAndDrift(t *testing.T) {
	for _, command := range [][]string{{"doctor"}, {"diff"}, {"diff", ".only"}} {
		for _, kind := range []string{"omitted", "explicit", "relative", "unset", "symlink"} {
			t.Run(strings.Join(command, " ")+"/"+kind, func(t *testing.T) {
				root, home, emptyPath := t.TempDir(), t.TempDir(), t.TempDir()
				repo := filepath.Join(root, "profile checkout")
				for _, dir := range []string{repo, home} {
					writeFixtureFile(t, filepath.Join(dir, ".machete", "profile"), "default\n", 0600)
				}
				profile := "sample"
				if kind == "omitted" || kind == "unset" {
					profile = ""
				}
				selected := "sample"
				if profile == "" {
					selected = "default"
				}
				profileDir := filepath.Join(repo, "profiles", "sample")
				if selected == "default" {
					profileDir = repo
				}
				source := filepath.Join(profileDir, "dotfiles", ".only")
				writeFixtureFile(t, source, "synthetic managed content", 0600)
				link := filepath.Join(home, ".only")
				if err := os.Symlink(source, link); err != nil {
					t.Fatal(err)
				}
				cwd, configured := root, repo
				checkout := &configured
				switch kind {
				case "relative":
					configured = "profile checkout"
				case "unset":
					cwd, checkout = repo, nil
				case "symlink":
					configured = filepath.Join(root, "checkout link")
					if err := os.Symlink(repo, configured); err != nil {
						t.Fatal(err)
					}
				}
				out := inspectionContextCLI(t, cwd, home, emptyPath, checkout, profile, 0, command...)
				if !strings.Contains(out, "==> Managed state for profile \""+selected+"\"") ||
					!strings.Contains(out, "No managed changes") || strings.Contains(out, "[drift]") {
					t.Fatalf("valid clean checkout: %s", out)
				}
				inspectionSelectionsUnchanged(t, home, repo)
				requireManagedLink(t, link, source)
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				out = inspectionContextCLI(t, cwd, home, emptyPath, checkout, profile, 2, command...)
				if !strings.Contains(out, "[drift] .only: missing") || strings.Contains(out, "No managed changes") {
					t.Fatalf("named drift not preserved: %s", out)
				}
				inspectionSelectionsUnchanged(t, home, repo)
				if _, err := os.Lstat(link); !os.IsNotExist(err) {
					t.Fatalf("inspection repaired a missing file: %v", err)
				}
				data, err := os.ReadFile(source)
				if err != nil || string(data) != "synthetic managed content" {
					t.Fatalf("inspection changed source: %q, %v", data, err)
				}
			})
		}
	}
}
