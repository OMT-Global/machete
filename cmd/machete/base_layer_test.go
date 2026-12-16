package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBaseLayerResolution(t *testing.T) {
	for _, profile := range []string{"default", "work"} {
		for _, args := range [][]string{{"plan"}, {"doctor"}, {"diff"}, {"diff", ".one"}} {
			t.Run(profile+"/"+strings.Join(args, "-"), func(t *testing.T) {
				f := newLifecycleFixture(t)
				root := f.repo
				if profile != "default" {
					root = filepath.Join(root, "profiles", profile)
				}
				src := filepath.Join(root, "dotfiles", ".one")
				writeFixtureFile(t, src, "managed", 0600)
				dest := filepath.Join(f.home, ".one")
				if err := os.Symlink(src, dest); err != nil {
					t.Fatal(err)
				}
				base := filepath.Join(f.repo, "profiles", "base")
				if err := os.MkdirAll(filepath.Dir(base), 0700); err != nil {
					t.Fatal(err)
				}
				inspectCLI(t, profile, 0, args...)
				if err := os.Symlink("shared", base); err != nil {
					t.Fatal(err)
				}
				t.Run("broken", func(t *testing.T) {
					out := inspectCLI(t, profile, 1, args...)
					if !strings.Contains(out, base) || strings.Contains(out, "No managed changes") {
						t.Fatal(out)
					}
				})
				shared := filepath.Join(f.repo, "profiles", "shared")
				writeFixtureFile(t, filepath.Join(shared, "dotfiles", ".one"), "overridden", 0600)
				inspectCLI(t, profile, 0, args...)
				requireManagedLink(t, dest, src)
				writeFixtureFile(t, filepath.Join(shared, "dotfiles", ".two"), "base only", 0600)
				if len(args) == 1 {
					want := 2
					if args[0] == "plan" {
						want = 0
					}
					if out := inspectCLI(t, profile, want, args...); !strings.Contains(out, ".two: missing") {
						t.Fatal(out)
					}
				} else {
					inspectCLI(t, profile, 0, args...)
				}
			})
		}
	}
}
