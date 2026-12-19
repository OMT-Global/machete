package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanOutsideRepository(t *testing.T) {
	f := newLifecycleFixture(t)
	repo := filepath.Join(f.repo, "separate profile")
	writeFixtureFile(t, filepath.Join(repo, "profiles", "sample", "packages", "apt.txt"), "one\ntwo\n", 0600)
	writeFixtureFile(t, filepath.Join(f.home, ".machete", "profile"), "default\n", 0600)
	t.Setenv("MACHETE_REPO_DIR", repo)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "plan", "--profile", "sample")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "MACHETE_TEST_CLI=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("plan: %v: %s", err, out)
	}
	text := string(out)
	for _, want := range []string{"same executable", "MACHETE_REPO_DIR", "setup --yes --profile sample"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	if strings.Contains(text, "./machete setup") {
		t.Error("plan assumed the executable was in the working directory")
	}
	data, err := os.ReadFile(filepath.Join(f.home, ".machete", "profile"))
	if err != nil || string(data) != "default\n" {
		t.Fatalf("plan changed the active profile: %q, %v", data, err)
	}
}

func TestPlanRequiresExistingCheckoutDirectory(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		valid      bool
	}{
		{"unset", "", true},
		{"empty", "", false},
		{"missing", "not present", false},
		{"file", "not a directory", false},
		{"dangling", "broken link", false},
		{"directory", "private checkout", true},
		{"directory link", "working link", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, home := t.TempDir(), t.TempDir()
			writeFixtureFile(t, filepath.Join(dir, "not a directory"), "", 0600)
			if err := os.Mkdir(filepath.Join(dir, "private checkout"), 0700); err != nil {
				t.Fatal(err)
			}
			for link, target := range map[string]string{"broken link": "not present", "working link": "private checkout"} {
				if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(exe, "plan", "--profile", "default")
			cmd.Dir = dir
			cmd.Env = []string{"HOME=" + home, "PATH=" + home, "MACHETE_TEST_CLI=1"}
			if tc.name != "unset" {
				cmd.Env = append(cmd.Env, "MACHETE_REPO_DIR="+tc.path)
			}
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.valid || strings.Contains(string(out), "setup --yes") != tc.valid {
				t.Fatalf("plan: %v: %s", err, out)
			}
			if !tc.valid && !strings.Contains(string(out), "MACHETE_REPO_DIR") {
				t.Fatalf("missing checkout diagnostic: %s", out)
			}
		})
	}
}

func TestSetupRefusalOutsideRepositoryPreservesContext(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		name := "omitted profile"
		if explicit {
			name = "explicit profile"
		}
		t.Run(name, func(t *testing.T) {
			f := newLifecycleFixture(t)
			repo := filepath.Join(f.repo, "separate profile")
			writeFixtureFile(t, filepath.Join(repo, "profiles", "sample", "packages", "apt.txt"), "one\n", 0600)
			selections := []string{
				filepath.Join(f.home, ".machete", "profile"),
				filepath.Join(repo, ".machete", "profile"),
			}
			for _, file := range selections {
				writeFixtureFile(t, file, "default\n", 0600)
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"setup"}
			if explicit {
				args = append(args, "--profile", "sample")
			}
			cmd := exec.Command(exe, args...)
			cmd.Dir = t.TempDir()
			cmd.Env = []string{"HOME=" + f.home, "PATH=" + f.home, "MACHETE_REPO_DIR=" + repo, "MACHETE_TEST_CLI=1"}
			out, err := cmd.CombinedOutput()
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 1 {
				t.Fatalf("setup refusal: %v: %s", err, out)
			}
			text := string(out)
			for _, want := range []string{"same executable", "same working directory", "MACHETE_REPO_DIR", "same --profile selection (or leave it omitted)", "Run plan first", "only after reviewing the plan, run setup --yes"} {
				if !strings.Contains(text, want) {
					t.Errorf("missing %q in %s", want, text)
				}
			}
			for _, unwanted := range []string{"./machete", "--profile sample", "--profile default"} {
				if strings.Contains(text, unwanted) {
					t.Errorf("unexpected context assumption %q in %s", unwanted, text)
				}
			}
			for _, file := range selections {
				data, err := os.ReadFile(file)
				if err != nil || string(data) != "default\n" {
					t.Fatalf("setup refusal changed active profile: %q, %v", data, err)
				}
			}
		})
	}
}

func TestPlanAndSetupRejectPositionalArguments(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"plan", "setup"} {
		for _, tc := range []struct {
			name       string
			args       []string
			positional string
		}{
			{"profile positional", []string{"work"}, "work"},
			{"extra with profile", []string{"--profile", "work", "typo"}, "typo"},
			{"after separator", []string{"--", "work"}, "work"},
		} {
			t.Run(command+"/"+tc.name, func(t *testing.T) {
				home, repo, cwd, emptyPath := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
				writeFixtureFile(t, filepath.Join(repo, "profiles", "work", "packages", "apt.txt"), "one\ntwo\n", 0600)
				selections := []string{
					filepath.Join(home, ".machete", "profile"), filepath.Join(repo, ".machete", "profile"),
				}
				for _, file := range selections {
					writeFixtureFile(t, file, "default\n", 0600)
				}
				cmd := exec.Command(exe, append([]string{command}, tc.args...)...)
				cmd.Dir = cwd
				cmd.Env = []string{
					"HOME=" + home, "PATH=" + emptyPath, "TMPDIR=" + t.TempDir(),
					"MACHETE_REPO_DIR=" + repo, "MACHETE_TEST_CLI=1",
				}
				out, err := cmd.CombinedOutput()
				exit, ok := err.(*exec.ExitError)
				if !ok || exit.ExitCode() != 1 {
					t.Fatalf("argument rejection: %v: %s", err, out)
				}
				text := string(out)
				if !strings.Contains(text, "unknown command \""+tc.positional+"\"") ||
					!strings.Contains(text, "machete "+command) {
					t.Fatalf("missing positional-argument diagnostic: %s", out)
				}
				for _, forbidden := range []string{"==> Setup plan", "setup changes this machine"} {
					if strings.Contains(text, forbidden) {
						t.Fatalf("command ran before argument rejection: %s", out)
					}
				}
				for _, file := range selections {
					data, err := os.ReadFile(file)
					if err != nil || string(data) != "default\n" {
						t.Fatalf("argument rejection changed selection: %q, %v", data, err)
					}
				}
			})
		}
	}
}

func TestScheduleSyncAndUpdateRejectPositionalArguments(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"schedule", "sync", "update"} {
		for _, tc := range []struct {
			name       string
			args       []string
			positional string
		}{
			{"profile positional", []string{"work"}, "work"},
			{"extra with profile", []string{"--profile", "work", "typo"}, "typo"},
			{"after separator", []string{"--", "work"}, "work"},
		} {
			t.Run(command+"/"+tc.name, func(t *testing.T) {
				home, repo, cwd, emptyPath := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
				writeFixtureFile(t, filepath.Join(repo, "profiles", "work", "packages", "apt.txt"), "one\ntwo\n", 0600)
				selections := []string{
					filepath.Join(home, ".machete", "profile"), filepath.Join(repo, ".machete", "profile"),
				}
				for _, file := range selections {
					writeFixtureFile(t, file, "default\n", 0600)
				}
				cmd := exec.Command(exe, append([]string{command}, tc.args...)...)
				cmd.Dir = cwd
				cmd.Env = []string{
					"HOME=" + home, "PATH=" + emptyPath, "TMPDIR=" + t.TempDir(),
					"MACHETE_REPO_DIR=" + repo, "MACHETE_TEST_CLI=1",
				}
				out, err := cmd.CombinedOutput()
				exit, ok := err.(*exec.ExitError)
				if !ok || exit.ExitCode() != 1 {
					t.Fatalf("argument rejection: %v: %s", err, out)
				}
				want := "unknown command \"" + tc.positional + "\" for \"machete " + command + "\""
				if !strings.Contains(string(out), want) || strings.Contains(string(out), "==>") {
					t.Fatalf("expected rejection before dispatch (%q): %s", want, out)
				}
				for _, file := range selections {
					data, err := os.ReadFile(file)
					if err != nil || string(data) != "default\n" {
						t.Fatalf("argument rejection changed selection: %q, %v", data, err)
					}
				}
				for _, path := range []string{
					filepath.Join(home, "Library", "LaunchAgents"), filepath.Join(home, ".machete", "schedule"),
				} {
					if _, err := os.Lstat(path); !os.IsNotExist(err) {
						t.Fatalf("argument rejection created launch artifacts at %s: %v", path, err)
					}
				}
			})
		}
	}
}
