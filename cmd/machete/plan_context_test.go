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
