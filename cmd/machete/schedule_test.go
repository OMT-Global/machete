package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func scheduleTestCommand(t *testing.T, dir, home, bin, repo string, args ...string) ([]byte, error) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, append([]string{"schedule"}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{
		"HOME=" + home, "PATH=" + bin, "MACHETE_REPO_DIR=" + repo,
		"MACHETE_TEST_CLI=1", "SCHEDULE_CALLS=" + filepath.Join(home, "launchctl.calls"),
	}
	return cmd.CombinedOutput()
}

func TestScheduleBindsExecutableCheckoutAndTime(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		hour int
		min  int
	}{
		{"default", nil, 9, 0},
		{"midnight", []string{"--hour", "0", "--minute", "0"}, 0, 0},
		{"custom", []string{"--hour", "23", "--minute", "59"}, 23, 59},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, home, bin := t.TempDir(), t.TempDir(), t.TempDir()
			relativeRepo := "profile checkout's $literal"
			repo := filepath.Join(dir, relativeRepo)
			writeFixtureFile(t, filepath.Join(repo, "profiles", "sample", "packages", "apt.txt"), "", 0600)
			writeFixtureFile(t, filepath.Join(bin, "launchctl"), "#!/bin/sh\nprintf '%s\\n' \"$@\" >> \"$SCHEDULE_CALLS\"\n", 0700)
			args := append([]string{"--profile", "sample"}, tc.args...)
			out, err := scheduleTestCommand(t, dir, home, bin, relativeRepo, args...)
			if err != nil {
				t.Fatalf("schedule: %v: %s", err, out)
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			runner := filepath.Join(home, ".machete", "schedule", "sample", "run.sh")
			data, err := os.ReadFile(runner)
			if err != nil {
				t.Fatal(err)
			}
			// Check the complete script, including fail-fast mode and ordered calls.
			quotedRepo := "'" + filepath.Join(dir, "profile checkout") + "'\"'\"'s $literal'"
			quotedExe := "'" + strings.ReplaceAll(exe, "'", "'\"'\"'") + "'"
			want := "#!/usr/bin/env bash\nset -euo pipefail\n\nexport MACHETE_REPO_DIR=" + quotedRepo +
				"\ncd -- " + quotedRepo + "\n" + quotedExe + " sync --profile 'sample'\n" +
				quotedExe + " update --profile 'sample'\n"
			if string(data) != want {
				t.Fatalf("runner = %q, want %q", data, want)
			}
			info, err := os.Stat(runner)
			if err != nil || info.Mode().Perm()&0111 == 0 {
				t.Fatalf("runner not executable: %v", err)
			}
			plist := filepath.Join(home, "Library", "LaunchAgents", "dev.omt-global.machete.schedule.sample.plist")
			data, err = os.ReadFile(plist)
			if err != nil {
				t.Fatal(err)
			}
			for _, value := range []string{
				fmt.Sprintf("<key>Hour</key>\n         <integer>%d</integer>", tc.hour),
				fmt.Sprintf("<key>Minute</key>\n         <integer>%d</integer>", tc.min),
				runner,
			} {
				if !strings.Contains(string(data), value) {
					t.Errorf("plist missing %q", value)
				}
			}
			data, err = os.ReadFile(filepath.Join(home, "launchctl.calls"))
			if err != nil || string(data) != "unload\n"+plist+"\nload\n"+plist+"\n" {
				t.Fatalf("stub launchctl calls: %q, %v", data, err)
			}
		})
	}
}

func TestScheduleRejectsInvalidInputsBeforeSelection(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		repo string
	}{
		{"negative hour", []string{"--hour", "-1"}, "checkout"},
		{"large hour", []string{"--hour", "24"}, "checkout"},
		{"negative minute", []string{"--minute", "-1"}, "checkout"},
		{"large minute", []string{"--minute", "60"}, "checkout"},
		{"empty checkout", nil, ""},
		{"missing checkout", nil, "missing"},
		{"file checkout", nil, "file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, home, bin := t.TempDir(), t.TempDir(), t.TempDir()
			writeFixtureFile(t, filepath.Join(dir, "checkout", "profiles", "sample", "packages", "apt.txt"), "", 0600)
			writeFixtureFile(t, filepath.Join(dir, "file"), "", 0600)
			selections := []string{
				filepath.Join(home, ".machete", "profile"),
				filepath.Join(dir, "checkout", ".machete", "profile"),
			}
			for _, selection := range selections {
				writeFixtureFile(t, selection, "default\n", 0600)
			}
			out, err := scheduleTestCommand(t, dir, home, bin, tc.repo, append([]string{"--profile", "sample"}, tc.args...)...)
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 1 {
				t.Fatalf("invalid schedule: %v: %s", err, out)
			}
			for _, selection := range selections {
				data, err := os.ReadFile(selection)
				if err != nil || string(data) != "default\n" {
					t.Fatalf("selection changed: %q, %v", data, err)
				}
			}
			for _, path := range []string{filepath.Join(home, ".machete", "schedule"), filepath.Join(home, "Library", "LaunchAgents")} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("invalid schedule created %s: %v", path, err)
				}
			}
		})
	}
}

func TestScheduleShellQuote(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"", "''"},
		{"/a b/$x;`cmd`\nnext", "'/a b/$x;`cmd`\nnext'"},
		{"/a'b", "'/a'\"'\"'b'"},
	} {
		if got := scheduleShellQuote(tc.value); got != tc.want {
			t.Errorf("quote(%q) = %q, want %q", tc.value, got, tc.want)
		}
	}
}
