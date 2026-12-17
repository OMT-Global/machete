package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A zero installer exit does not prove that the profile is satisfied.
func TestMacSetupChecksInstallResult(t *testing.T) {
	for _, tc := range []struct{ tool, manifest, content, item string }{
		{"brew", "Brewfile", "brew \"jq\"\n", "jq"},
		{"mise", "mise.toml", "[tools]\nnode = \"24\"\n", "node"},
	} {
		outcomes := []string{"missing", "error"}
		if tc.tool == "mise" {
			outcomes = append(outcomes, "invalid")
		}
		for _, outcome := range outcomes {
			t.Run(tc.tool+"/"+outcome, func(t *testing.T) {
				f := newLifecycleFixture(t)
				profile := filepath.Join(f.repo, "profiles", "work")
				home := filepath.Join(f.home, ".editor")
				source := filepath.Join(profile, "dotfiles", ".editor")
				writeFixtureFile(t, source, "managed", 0600)
				writeFixtureFile(t, home, "personal", 0600)
				writeFixtureFile(t, filepath.Join(profile, tc.manifest), tc.content, 0600)
				t.Setenv("RESULT", outcome)
				writeFixtureFile(t, filepath.Join(os.Getenv("PATH"), tc.tool), `#!/bin/sh
if [ "$1" = bundle ]; then shift; fi
case "$1" in
  install)
    echo install >> "$HOME/attempts"
    if [ -f "$HOME/retry" ]; then : > "$HOME/installed"; fi
    exit 0 ;;
  check|ls)
    if [ -f "$HOME/installed" ]; then echo '{}'; exit 0; fi
    if [ -f "$HOME/attempts" ] && [ "$RESULT" = error ] && [ ! -f "$HOME/retry" ]; then
      echo "inventory unavailable" >&2; exit 7
    fi
    if [ -f "$HOME/attempts" ] && [ "$RESULT" = invalid ] && [ ! -f "$HOME/retry" ]; then
      echo null; exit 0
    fi
    if [ "$1" = check ]; then
      echo "brew bundle can't satisfy your Brewfile's dependencies."
      echo "Formula jq needs to be installed"
      exit 1
    fi
    echo '{"node":[{"version":"24"}]}' ;;
  *) exit 8 ;;
esac
`, 0700)
				out := runLifecycleCommand(t, "work", false, "setup", "--yes")
				want := tc.item
				if outcome == "invalid" {
					want = "invalid JSON tool inventory"
				} else if outcome == "error" {
					want = "inventory unavailable"
				}
				if !strings.Contains(out, "after install") || !strings.Contains(out, want) || strings.Contains(out, "Setup complete") {
					t.Fatal(out)
				}
				record := filepath.Join(f.home, "attempts")
				checkUntrackedContents(t, record, "install\n")
				checkUntrackedContents(t, home, "personal")
				requireBackups(t, home, 0)
				writeFixtureFile(t, filepath.Join(f.home, "retry"), "", 0600)
				runLifecycleCommand(t, "work", true, "setup", "--yes")
				requireManagedLink(t, home, source)
				inspectCLI(t, "work", 0, "diff")
				runLifecycleCommand(t, "work", true, "setup", "--yes")
				checkUntrackedContents(t, record, "install\ninstall\n")
				requireBackups(t, home, 1)
				runLifecycleCommand(t, "work", true, "uninstall", "--dotfiles", "--apply")
				checkUntrackedContents(t, home, "personal")
			})
		}
	}
}
