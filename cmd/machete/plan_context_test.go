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
