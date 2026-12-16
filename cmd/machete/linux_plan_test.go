package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUbuntuPlanManifestRead(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux CLI dispatch")
	}
	for _, rel := range []string{"packages/apt.txt", "defaults/systemd-services.txt"} {
		for _, kind := range []string{"absent", "directory", "dangling", "linked", "regular", "empty"} {
			t.Run(rel+"/"+kind, func(t *testing.T) {
				f := newLifecycleFixture(t)
				path := filepath.Join(f.repo, "profiles", "ubuntu", rel)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				active := filepath.Join(f.home, ".machete", "profile")
				writeFixtureFile(t, active, "default\n", 0600)
				const data = "one\ntwo\none\n# ignored\n"
				switch kind {
				case "directory":
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
				case "linked", "dangling":
					if err := os.Symlink("list", path); err != nil {
						t.Fatal(err)
					}
					if kind == "linked" {
						writeFixtureFile(t, filepath.Join(filepath.Dir(path), "list"), data, 0600)
					}
				case "regular":
					writeFixtureFile(t, path, data, 0600)
				case "empty":
					writeFixtureFile(t, path, "", 0600)
				}
				invalid := kind == "directory" || kind == "dangling"
				out := runLifecycleCommand(t, "ubuntu", !invalid, "plan")
				if invalid {
					if !strings.Contains(out, rel) || strings.Contains(out, "setup --yes") {
						t.Fatal(out)
					}
				} else {
					if !strings.Contains(out, "setup --yes --profile ubuntu") {
						t.Fatal(out)
					}
					if (kind == "linked" || kind == "regular") && !strings.Contains(out, " 2 ") {
						t.Fatal(out)
					}
				}
				checkUntrackedContents(t, active, "default\n")
			})
		}
	}
}
