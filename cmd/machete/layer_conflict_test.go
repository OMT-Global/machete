package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayerPathConflict(t *testing.T) {
	for _, fileLayer := range []string{"base", "work"} {
		for _, command := range []string{"plan", "doctor", "diff", "setup"} {
			t.Run(fileLayer+"/"+command, func(t *testing.T) {
				f := newLifecycleFixture(t)
				put := func(layer, path string) {
					writeFixtureFile(t, filepath.Join(f.repo, "profiles", layer, "dotfiles", path), "tracked", 0600)
				}
				dirLayer := "work"
				if fileLayer == "work" {
					dirLayer = "base"
				}
				put(fileLayer, ".editor")
				put(dirLayer, ".editor/sub/settings")
				put(fileLayer, ".editor-backup")
				put(fileLayer, ".before")
				var out string
				if command == "setup" {
					out = runLifecycleCommand(t, "work", false, "setup", "--yes")
				} else {
					out = inspectCLI(t, "work", 1, command)
				}
				for _, name := range []string{".before", ".editor", ".editor-backup"} {
					if _, err := os.Lstat(filepath.Join(f.home, name)); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("unexpected home change %s: %v", name, err)
					}
				}
				if !strings.Contains(out, ".editor/sub/settings") || !strings.Contains(out, "conflict") {
					t.Fatal(out)
				}
			})
		}
	}
}

func TestLayerSiblingNames(t *testing.T) {
	f := newLifecycleFixture(t)
	writeFixtureFile(t, filepath.Join(f.repo, "profiles/base/dotfiles/.editor"), "file", 0600)
	writeFixtureFile(t, filepath.Join(f.repo, "profiles/work/dotfiles/.editor-backup/sub/settings"), "other", 0600)
	runLifecycleCommand(t, "work", true, "setup", "--yes")
	inspectCLI(t, "work", 0, "doctor")
}
