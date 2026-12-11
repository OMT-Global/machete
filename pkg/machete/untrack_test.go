package machete

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Exercise the copy used after EXDEV even on machines with one writable volume.
func TestMoveDotfileAcrossDevices(t *testing.T) {
	for _, scenario := range []string{"success", "home replaced during untrack"} {
		t.Run(scenario, func(t *testing.T) {
			source := filepath.Join(t.TempDir(), "settings")
			homeDir := t.TempDir()
			dest := filepath.Join(homeDir, "settings")
			const contents = "private shell settings\x00\n"
			if err := os.WriteFile(source, []byte(contents), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(source, 0750); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(source, dest); err != nil {
				t.Fatal(err)
			}
			sourceInfo, err := os.Lstat(source)
			if err != nil {
				t.Fatal(err)
			}
			linkInfo, err := os.Lstat(dest)
			if err != nil {
				t.Fatal(err)
			}
			const replacement = "changed by another process"
			if scenario == "home replaced during untrack" {
				newFile := filepath.Join(homeDir, "new-settings")
				if err := os.WriteFile(newFile, []byte(replacement), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(newFile, dest); err != nil {
					t.Fatal(err)
				}
			}
			err = moveDotfileAcrossDevices(source, dest, sourceInfo, linkInfo)
			switch scenario {
			case "success":
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("expected source to be removed, got %v", err)
				}
				info, err := os.Lstat(dest)
				if err != nil {
					t.Fatal(err)
				}
				if !info.Mode().IsRegular() || info.Mode().Perm() != sourceInfo.Mode().Perm() {
					t.Fatalf("restored file mode = %v, want %v", info.Mode(), sourceInfo.Mode())
				}
				if data, err := os.ReadFile(dest); err != nil || string(data) != contents {
					t.Fatalf("restored file = %q, %v", data, err)
				}
			case "home replaced during untrack":
				if err == nil {
					t.Fatal("expected a changed home entry to stop the copy")
				}
				if data, err := os.ReadFile(dest); err != nil || string(data) != replacement {
					t.Fatalf("new home file = %q, %v", data, err)
				}
				if data, err := os.ReadFile(source); err != nil || string(data) != contents {
					t.Fatalf("source = %q, %v", data, err)
				}
			}
			entries, err := os.ReadDir(homeDir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("home directory should contain only settings, got %v, %v", entries, err)
			}
		})
	}
}
