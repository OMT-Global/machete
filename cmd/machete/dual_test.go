package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Check both postconditions in one profile. Success, silent omission, or
// successful install followed by a transient inventory error for each tool.
func TestMacCombinedPostconditions(t *testing.T) {
	outcomes := []string{"ok", "missing", "error"}
	for _, brew := range outcomes {
		for _, mise := range outcomes {
			t.Run(brew+"-"+mise, func(t *testing.T) {
				f := newLifecycleFixture(t)
				work := filepath.Join(f.repo, "profiles", "work")
				home := filepath.Join(f.home, ".editor")
				src := filepath.Join(work, "dotfiles", ".editor")
				writeFixtureFile(t, src, "managed", 0600)
				writeFixtureFile(t, home, "personal", 0600)
				writeFixtureFile(t, filepath.Join(work, "Brewfile"), "brew \"jq\"\n", 0600)
				writeFixtureFile(t, filepath.Join(work, "mise.toml"), "[tools]\nnode = \"24\"\n", 0600)
				t.Setenv("BREW_RESULT", brew)
				t.Setenv("MISE_RESULT", mise)
				for _, tool := range []string{"brew", "mise"} {
					writeFixtureFile(t, filepath.Join(os.Getenv("PATH"), tool), `#!/bin/sh
set -eu
case "$1" in
  bundle) tool=brew; result=$BREW_RESULT; shift ;;
  ls|install) tool=mise; result=$MISE_RESULT ;;
  *) exit 80 ;;
esac
echo "$tool $1" >> "$HOME/trace"
case "$1" in
  install)
    : > "$HOME/$tool.attempt"
    if [ "$result" != missing ] || [ -f "$HOME/$tool.retry" ]; then
      : > "$HOME/$tool.ready"
    fi
    exit 0 ;;
  check|ls)
    if [ "$result" = error ] && [ -f "$HOME/$tool.attempt" ] && [ ! -f "$HOME/$tool.retry" ]; then
      echo "$tool inventory unavailable" >&2; exit 7
    fi
    if [ -f "$HOME/$tool.ready" ]; then echo '{}'; exit 0; fi
    if [ "$tool" = brew ]; then
      echo "brew bundle can't satisfy your Brewfile's dependencies."
      echo "Formula jq needs to be installed"
      exit 1
    fi
    echo '{"node":[{"version":"24"}]}' ;;
  *) exit 81 ;;
esac
`, 0700)
				}
				trace := filepath.Join(f.home, "trace")
				setup := func(success bool) string {
					t.Helper()
					return runLifecycleCommand(t, "work", success, "setup", "--yes")
				}
				checkFailure := func(tool, result, item string) {
					t.Helper()
					out := setup(false)
					if result == "error" {
						item = tool + " inventory unavailable"
					}
					if !strings.Contains(out, "after install") || !strings.Contains(out, item) || strings.Contains(out, "Setup complete") {
						t.Fatal(out)
					}
					checkUntrackedContents(t, home, "personal")
					requireBackups(t, home, 0)
					writeFixtureFile(t, filepath.Join(f.home, tool+".retry"), "", 0600)
				}
				expected := "brew check\nbrew install\nbrew check\n"
				if brew != "ok" {
					checkFailure("brew", brew, "jq")
					checkUntrackedContents(t, trace, expected)
					expected += "brew check\n"
					if brew == "missing" {
						expected += "brew install\nbrew check\n"
					}
				}
				expected += "mise ls\nmise install\nmise ls\n"
				if mise != "ok" {
					checkFailure("mise", mise, "node")
					checkUntrackedContents(t, trace, expected)
					expected += "brew check\nmise ls\n"
					if mise == "missing" {
						expected += "mise install\nmise ls\n"
					}
				}
				setup(true)
				checkUntrackedContents(t, trace, expected)
				requireManagedLink(t, home, src)
				checkUntrackedContents(t, requireBackups(t, home, 1)[0], "personal")
				setup(true)
				checkUntrackedContents(t, trace, expected+"brew check\nmise ls\n")
				requireBackups(t, home, 1)
				runLifecycleCommand(t, "work", true, "uninstall", "--dotfiles", "--apply")
				checkUntrackedContents(t, home, "personal")
				requireBackups(t, home, 0)
			})
		}
	}
}
