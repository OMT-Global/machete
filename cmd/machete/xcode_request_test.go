package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacSetupPendingTools(t *testing.T) {
	for _, scenario := range []string{"missing", "blank", "denied"} {
		t.Run(scenario, func(t *testing.T) {
			f := newLifecycleFixture(t)
			home := filepath.Join(f.home, ".editor")
			source := filepath.Join(f.repo, "profiles", "work", "dotfiles", ".editor")
			writeFixtureFile(t, source, "managed", 0600)
			writeFixtureFile(t, home, "personal", 0600)
			t.Setenv("TOOLS_CASE", scenario)
			writeFixtureFile(t, filepath.Join(os.Getenv("PATH"), "xcode-select"), `#!/bin/sh
case "$1" in
 -p)
   if [ -f "$HOME/ready" ]; then echo /fake/xcode; exit 0; fi
   if [ "$TOOLS_CASE" = blank ]; then echo "   "; exit 0; fi
   exit 1 ;;
 --install)
   echo request >> "$HOME/requests"
   if [ "$TOOLS_CASE" = denied ]; then echo denied >&2; exit 7; fi
   exit 0 ;;
 *) exit 8 ;;
esac
`, 0700)
			out := runLifecycleCommand(t, "work", false, "setup", "--yes")
			want := "after installation completes"
			if scenario == "denied" {
				want = "denied"
			}
			if !strings.Contains(out, "Xcode Command Line Tools") || !strings.Contains(out, want) || strings.Contains(out, "Ensuring Homebrew") || strings.Contains(out, "Setup complete") {
				t.Fatal(out)
			}
			record := filepath.Join(f.home, "requests")
			checkUntrackedContents(t, record, "request\n")
			checkUntrackedContents(t, home, "personal")
			requireBackups(t, home, 0)
			writeFixtureFile(t, filepath.Join(f.home, "ready"), "", 0600)
			runLifecycleCommand(t, "work", true, "setup", "--yes")
			requireManagedLink(t, home, source)
			runLifecycleCommand(t, "work", true, "setup", "--yes")
			requireBackups(t, home, 1)
			checkUntrackedContents(t, record, "request\n")
			runLifecycleCommand(t, "work", true, "uninstall", "--dotfiles", "--apply")
			checkUntrackedContents(t, home, "personal")
		})
	}
}
