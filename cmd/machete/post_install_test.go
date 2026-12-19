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

func TestMacSetupReportsMiseMissingOnPath(t *testing.T) {
	f := newLifecycleFixture(t)
	profile := filepath.Join(f.repo, "profiles", "work")
	home := filepath.Join(f.home, ".editor")
	writeFixtureFile(t, filepath.Join(profile, "mise.toml"), "[tools]\nnode = \"24\"\n", 0600)
	writeFixtureFile(t, filepath.Join(profile, "dotfiles", ".editor"), "managed", 0600)
	writeFixtureFile(t, home, "personal", 0600)
	// An executable outside PATH does not establish how it was installed.
	offPath := filepath.Join(t.TempDir(), "private tools", "mise")
	writeFixtureFile(t, offPath, "#!/bin/sh\nexit 90\n", 0700)
	out := runLifecycleCommand(t, "work", false, "setup", "--yes")
	for _, want := range []string{
		"mise is missing on PATH for " + filepath.Join(profile, "mise.toml"),
		"mise is required by " + filepath.Join(profile, "mise.toml") + " but is missing on PATH",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing PATH diagnostic %q: %s", want, out)
		}
	}
	if strings.Contains(out, "not installed by Homebrew") || strings.Contains(out, "Setup complete") {
		t.Fatal(out)
	}
	checkUntrackedContents(t, home, "personal")
	requireBackups(t, home, 0)
}

func TestMacSetupReportsAttemptedMiseToolsAndRetriesRemaining(t *testing.T) {
	f := newLifecycleFixture(t)
	profile := filepath.Join(f.repo, "profiles", "work")
	home := filepath.Join(f.home, ".editor")
	source := filepath.Join(profile, "dotfiles", ".editor")
	writeFixtureFile(t, source, "managed", 0600)
	writeFixtureFile(t, home, "personal", 0600)
	writeFixtureFile(t, filepath.Join(profile, "mise.toml"), "[tools]\npython = \"3.12\"\nnode = \"24\"\n", 0600)
	writeFixtureFile(t, filepath.Join(os.Getenv("PATH"), "mise"), `#!/bin/sh
set -eu
case "$1" in
ls)
  [ "$#" = 6 ] && [ "$2" = --project ] && [ "$3" = --missing ] &&
  [ "$4" = --json ] && [ "$5" = --cd ] && [ "$6" = "$MACHETE_REPO_DIR/profiles/work" ] &&
  [ "$MISE_OFFLINE" = 1 ] && [ "$MISE_AUTO_INSTALL" = 0 ] || exit 81
  printf 'ls\n' >> "$HOME/mise.trace"
  if [ -f "$HOME/python.done" ]; then
    printf '{}\n'
  elif [ -f "$HOME/node.done" ]; then
    printf '{"python":[{"version":"3.12"}]}\n'
  else
    printf '{"python":[{"version":"3.12"}],"node":[{"version":"24"}]}\n'
  fi ;;
install)
  [ "$#" -ge 6 ] && [ "$2" = --yes ] && [ "$3" = --cd ] &&
  [ "$4" = "$MACHETE_REPO_DIR/profiles/work" ] && [ "$5" = -- ] || exit 82
  shift 5
  { printf install; for name do printf ' %s' "$name"; done; printf '\n'; } >> "$HOME/mise.trace"
  if [ ! -f "$HOME/node.done" ]; then
    [ "$#" = 2 ] && [ "$1" = node ] && [ "$2" = python ] || exit 83
    : > "$HOME/node.done"
    exit 8
  fi
  [ "$#" = 1 ] && [ "$1" = python ] || exit 84
  : > "$HOME/python.done" ;;
*) exit 85 ;;
esac
`, 0700)
	trace := filepath.Join(f.home, "mise.trace")
	out := runLifecycleCommand(t, "work", false, "setup", "--yes")
	if !strings.Contains(out, "install Mise tools for profile \"work\" (attempted: node, python): exit status 8") ||
		strings.Contains(out, "Setup complete") {
		t.Fatal(out)
	}
	checkUntrackedContents(t, trace, "ls\ninstall node python\n")
	checkUntrackedContents(t, filepath.Join(f.home, "node.done"), "")
	if _, err := os.Stat(filepath.Join(f.home, "python.done")); !os.IsNotExist(err) {
		t.Fatalf("silent partial failure unexpectedly satisfied python: %v", err)
	}
	checkUntrackedContents(t, home, "personal")
	requireBackups(t, home, 0)
	out = runLifecycleCommand(t, "work", true, "setup", "--yes")
	if !strings.Contains(out, "Setup complete") {
		t.Fatal(out)
	}
	checkUntrackedContents(t, trace, "ls\ninstall node python\nls\ninstall python\nls\n")
	requireManagedLink(t, home, source)
	backups := requireBackups(t, home, 1)
	checkUntrackedContents(t, backups[0], "personal")
	runLifecycleCommand(t, "work", true, "setup", "--yes")
	checkUntrackedContents(t, trace, "ls\ninstall node python\nls\ninstall python\nls\nls\n")
	requireManagedLink(t, home, source)
	requireBackups(t, home, 1)
}
