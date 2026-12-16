package main

import (
	"os"
	"os/exec"
	"testing"
)

func TestVersionOutsideRepository(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cmd := exec.Command(exe, "--version")
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "PATH=" + dir, "MACHETE_TEST_CLI=1"}
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "machete version dev\n" {
		t.Fatalf("version: %v: %q", err, out)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("version changed the temporary home: %v, %v", files, err)
	}
}
