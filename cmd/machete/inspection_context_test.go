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

func newUninstallCheckoutFixture(t *testing.T) (string, string, string) {
	t.Helper()
	cwd, home, emptyPath := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{cwd, home} {
		writeFixtureFile(t, filepath.Join(dir, ".machete", "profile"), "default\n", 0600)
	}
	writeFixtureFile(t, filepath.Join(cwd, "profiles", "work", "packages", "apt.txt"), "one\n", 0600)
	writeFixtureFile(t, filepath.Join(cwd, "dotfiles", ".only"), "managed", 0600)
	if err := os.Symlink(filepath.Join(cwd, "dotfiles", ".only"), filepath.Join(home, ".only")); err != nil {
		t.Fatal(err)
	}
	return cwd, home, emptyPath
}

func uninstallCheckoutUnchanged(t *testing.T, cwd, home string, before os.FileInfo) {
	t.Helper()
	inspectionSelectionsUnchanged(t, home, cwd)
	source, link := filepath.Join(cwd, "dotfiles", ".only"), filepath.Join(home, ".only")
	data, err := os.ReadFile(source)
	if err != nil || string(data) != "managed" {
		t.Fatalf("uninstall changed cwd source: %q, %v", data, err)
	}
	requireManagedLink(t, link, source)
	after, err := os.Lstat(link)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("uninstall replaced the managed link: %v", err)
	}
	requireBackups(t, link, 0)
}

func TestUninstallRejectsCheckoutBeforePreviewOrApply(t *testing.T) {
	for _, mode := range []string{"preview", "apply"} {
		for _, kind := range []string{"empty", "missing", "file", "dangling"} {
			for _, profile := range []string{"", "work"} {
				t.Run(mode+"/"+kind+"/"+profile, func(t *testing.T) {
					cwd, home, emptyPath := newUninstallCheckoutFixture(t)
					before, err := os.Lstat(filepath.Join(home, ".only"))
					if err != nil {
						t.Fatal(err)
					}
					writeFixtureFile(t, filepath.Join(cwd, "file"), "fixture", 0600)
					if err := os.Symlink("missing", filepath.Join(cwd, "dangling")); err != nil {
						t.Fatal(err)
					}
					repo := kind
					if kind == "empty" {
						repo = ""
					}
					args := []string{"uninstall", "--dotfiles"}
					if mode == "apply" {
						args = append(args, "--apply")
					}
					out := inspectionContextCLI(t, cwd, home, emptyPath, &repo, profile, 1, args...)
					if !strings.Contains(out, "MACHETE_REPO_DIR") {
						t.Fatalf("missing checkout diagnostic: %s", out)
					}
					for _, forbidden := range []string{
						"Dry run only.", "==> Dotfiles", "Would remove", "Removed managed", "Restored backup", "Skipping ",
					} {
						if strings.Contains(out, forbidden) {
							t.Fatalf("uninstall reached dotfile operations (%q): %s", forbidden, out)
						}
					}
					uninstallCheckoutUnchanged(t, cwd, home, before)
				})
			}
		}
	}
}

func TestUninstallPreviewUsesUnsetCheckoutCwd(t *testing.T) {
	cwd, home, emptyPath := newUninstallCheckoutFixture(t)
	before, err := os.Lstat(filepath.Join(home, ".only"))
	if err != nil {
		t.Fatal(err)
	}
	out := inspectionContextCLI(t, cwd, home, emptyPath, nil, "", 0, "uninstall", "--dotfiles")
	for _, want := range []string{"Dry run only.", "==> Dotfiles", "Would remove managed symlink .only"} {
		if !strings.Contains(out, want) {
			t.Fatalf("unset checkout preview omitted %q: %s", want, out)
		}
	}
	uninstallCheckoutUnchanged(t, cwd, home, before)
}

func TestTrackingCheckoutRejectsInvalidRoots(t *testing.T) {
	for _, command := range []string{"track", "untrack"} {
		for _, kind := range []string{"empty", "missing", "file", "dangling"} {
			for _, profile := range []string{"", "work"} {
				t.Run(command+"/"+kind+"/"+profile, func(t *testing.T) {
					cwd, home, emptyPath := t.TempDir(), t.TempDir(), t.TempDir()
					defaultDir := filepath.Join(cwd, "dotfiles")
					workDir := filepath.Join(cwd, "profiles", "work", "dotfiles")
					files := map[string]string{
						filepath.Join(cwd, ".machete", "profile"):  "default\n",
						filepath.Join(home, ".machete", "profile"): "default\n",
						filepath.Join(defaultDir, ".keep"):         "default sentinel",
						filepath.Join(workDir, ".keep"):            "work sentinel",
						filepath.Join(home, ".untouched"):          "personal sentinel",
						filepath.Join(cwd, "file"):                 "regular checkout candidate",
					}
					probe := filepath.Join(home, ".probe")
					if command == "track" {
						files[probe] = "personal probe"
					} else {
						files[filepath.Join(defaultDir, ".probe")] = "default managed probe"
						files[filepath.Join(workDir, ".probe")] = "work managed probe"
					}
					for path, contents := range files {
						writeFixtureFile(t, path, contents, 0600)
					}
					target := filepath.Join(defaultDir, ".probe")
					if profile == "work" {
						target = filepath.Join(workDir, ".probe")
					}
					if command == "untrack" {
						if err := os.Symlink(target, probe); err != nil {
							t.Fatal(err)
						}
					}
					before, err := os.Lstat(probe)
					if err != nil {
						t.Fatal(err)
					}
					dangling := filepath.Join(cwd, "dangling")
					if err := os.Symlink("missing", dangling); err != nil {
						t.Fatal(err)
					}
					repo := kind
					if kind == "empty" {
						repo = ""
					}
					out := inspectionContextCLI(t, cwd, home, emptyPath, &repo, profile, 1, command, ".probe")
					if !strings.Contains(out, "MACHETE_REPO_DIR") {
						t.Fatalf("missing checkout diagnostic: %s", out)
					}
					for _, forbidden := range []string{"Tracked ", "Untracked ", "cannot track", "cannot untrack", "Invalid dotfile path:"} {
						if strings.Contains(out, forbidden) {
							t.Fatalf("tracking reached an operation (%q): %s", forbidden, out)
						}
					}
					inspectionSelectionsUnchanged(t, home, cwd)
					for path, contents := range files {
						data, err := os.ReadFile(path)
						if err != nil || string(data) != contents {
							t.Fatalf("tracking changed fixture %s: %q, %v", path, data, err)
						}
					}
					after, err := os.Lstat(probe)
					if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
						t.Fatalf("tracking replaced home probe: %v", err)
					}
					if command == "untrack" {
						requireManagedLink(t, probe, target)
					} else {
						for _, dir := range []string{defaultDir, workDir} {
							if _, err := os.Lstat(filepath.Join(dir, ".probe")); !os.IsNotExist(err) {
								t.Fatalf("track created repository probe: %v", err)
							}
						}
					}
					requireBackups(t, probe, 0)
					if _, err := os.Lstat(filepath.Join(cwd, "missing")); !os.IsNotExist(err) {
						t.Fatalf("tracking created absent checkout: %v", err)
					}
					if target, err := os.Readlink(dangling); err != nil || target != "missing" {
						t.Fatalf("tracking changed dangling checkout: %q, %v", target, err)
					}
				})
			}
		}
	}
}
