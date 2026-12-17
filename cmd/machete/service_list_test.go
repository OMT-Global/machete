package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavedServiceList(t *testing.T) {
	for _, cmd := range []string{"services", "setup"} {
		for _, mode := range []string{"normal", "absent", "longcomment", "dangling", "dir", "validlink", "loop", "blank", "windows", "unknown"} {
			t.Run(cmd+"-"+mode, func(t *testing.T) {
				f := newLifecycleFixture(t)
				path := filepath.Join(f.repo, "defaults", "brew-services.txt")
				writeFixtureFile(t, filepath.Join(os.Getenv("PATH"), "brew"), "#!/bin/sh\nif [ \"$1\" = services ]; then echo \"$3\" >> \"$HOME/calls\"; fi\nif [ \"$3\" = unknown ]; then exit 1;fi\nexit 0\n", 0700)
				want := ""
				success := true
				switch mode {
				case "validlink":
					writeFixtureFile(t, path+".save", "- alpha\n- beta\n", 0600)
					if err := os.Symlink(path+".save", path); err != nil {
						t.Fatal(err)
					}
					want = "alpha\nbeta\n"
				case "loop":
					success = false
					if err := os.Symlink(path, path); err != nil {
						t.Fatal(err)
					}
				case "blank":
					writeFixtureFile(t, path, "  # comment\n\n", 0600)
				case "windows":
					writeFixtureFile(t, path, "- alpha\r\n# ignored\r\nbeta\r\n", 0600)
					want = "alpha\nbeta\n"
				case "unknown":
					writeFixtureFile(t, path, "unknown\nbeta\n", 0600)
					want = "unknown\nbeta\n"
				case "normal", "longcomment":
					n := 5
					if mode == "longcomment" {
						n = 70000
					}
					writeFixtureFile(t, path, "alpha\n#"+strings.Repeat("x", n)+"\nbeta\n", 0600)
					want = "alpha\nbeta\n"
				case "dir":
					success = false
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
				case "dangling":
					success = false
					if err := os.Symlink("missing", path); err != nil {
						t.Fatal(err)
					}
				}
				args := []string{cmd}
				if cmd == "setup" {
					args = append(args, "--yes")
				}
				out := runLifecycleCommand(t, "default", success, args...)
				if !success && (!strings.Contains(out, "brew-services.txt") || strings.Contains(out, "Applying macOS defaults") || strings.Contains(out, "Setup complete")) {
					t.Fatal(out)
				}
				got, _ := os.ReadFile(filepath.Join(f.home, "calls"))
				if string(got) != want {
					t.Fatalf("calls=%q want=%q output=%s", got, want, out)
				}
			})
		}
	}
}
