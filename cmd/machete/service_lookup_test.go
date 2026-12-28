package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceBrewLookup(t *testing.T) {
	for _, mode := range []string{"absent", "empty", "comments", "invalid", "no-brew", "services", "setup"} {
		t.Run(mode, func(t *testing.T) {
			f := newLifecycleFixture(t)
			brew := filepath.Join(t.TempDir(), "selected brew")
			if err := os.Rename(filepath.Join(os.Getenv("PATH"), "brew"), brew); err != nil {
				t.Fatal(err)
			}
			writeFixtureFile(t, brew, "#!/bin/sh\nif [ \"$1\" = services ]; then echo \"$*\" >> \"$HOME/calls\"; fi\n", 0700)
			old := findBrewBin
			t.Cleanup(func() { findBrewBin = old })
			lookups := 0
			findBrewBin = func() (string, error) {
				lookups++
				if mode == "services" || mode == "setup" {
					return brew, nil
				}
				return "", errors.New("brew not found")
			}
			path := filepath.Join(f.repo, "defaults", "brew-services.txt")
			var wantErr, wantCalls string
			wantLookups := 0
			switch mode {
			case "absent":
			case "empty":
				writeFixtureFile(t, path, "", 0600)
			case "comments":
				writeFixtureFile(t, path, "  # none\n- # skip\n\n", 0600)
			case "invalid":
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				wantErr = "expected a regular service list"
			default:
				writeFixtureFile(t, path, "alpha\n", 0600)
				wantLookups = 1
				if mode == "no-brew" {
					wantErr = "Homebrew not found"
				} else {
					wantCalls = "services start alpha\n"
				}
			}
			var err error
			if mode == "setup" {
				err = runMacSetup(f.repo, "default")
			} else {
				err = runServices(nil, nil)
			}
			if (err != nil) != (wantErr != "") || (err != nil && !strings.Contains(err.Error(), wantErr)) {
				t.Fatalf("error = %v, want %q", err, wantErr)
			}
			got, err := os.ReadFile(filepath.Join(f.home, "calls"))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if lookups != wantLookups || string(got) != wantCalls {
				t.Fatalf("lookups=%d calls=%q, want %d and %q", lookups, got, wantLookups, wantCalls)
			}
		})
	}
}
