package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMisePostconditionPaths(t *testing.T) {
	for _, provider := range []string{"path", "bootstrap"} {
		for _, result := range []string{"ok", "partial", "malformed", "unknown", "error", "already", "install-error", "dry"} {
			t.Run(provider+"/"+result, func(t *testing.T) {
				f := newLifecycleFixture(t)
				dir := filepath.Join(f.repo, "profiles", "ubuntu")
				writeFixtureFile(t, filepath.Join(dir, "mise.toml"), "[tools]\nnode = \"24\"\npython = \"3.12\"\n", 0600)
				bin := filepath.Join(os.Getenv("PATH"), "mise")
				if provider == "bootstrap" {
					bin = filepath.Join(t.TempDir(), "private tools", "mise")
				}
				t.Setenv("RESULT", result)
				t.Setenv("CHECK_DIR", dir)
				writeFixtureFile(t, bin, `#!/bin/sh
set -eu
case "$1" in
ls)
  [ "$#" = 6 ] && [ "$2" = --project ] && [ "$3" = --missing ] &&
  [ "$4" = --json ] && [ "$5" = --cd ] && [ "$6" = "$CHECK_DIR" ] &&
  [ "$MISE_OFFLINE" = 1 ] && [ "$MISE_AUTO_INSTALL" = 0 ] || exit 81
  echo ls >> "$HOME/calls"
  if [ "$RESULT" = already ]; then echo '{}'; exit 0; fi
  if [ ! -f "$HOME/install-started" ]; then echo '{"python":[{"requested_version":"3.12"}],"node":[{"version":"24"}]}'; exit 0; fi
  case "$RESULT" in
  ok) echo '{}' ;;
  partial) echo '{"python":[{"version":"3.12"}]}' ;;
  malformed) echo '!not_json' ;;
  unknown) echo '{"node":[]}' ;;
  error) echo "unreadable inventory" >&2; exit 9 ;;
  *) exit 82 ;;
  esac ;;
install)
  [ "$#" = 7 ] && [ "$2" = --yes ] && [ "$3" = --cd ] && [ "$4" = "$CHECK_DIR" ] &&
  [ "$5" = -- ] && [ "$6" = node ] && [ "$7" = python ] || exit 83
  echo install >> "$HOME/calls"
  : > "$HOME/install-started"
  if [ "$RESULT" = install-error ]; then exit 8; fi ;;
*) exit 84 ;;
esac
`, 0700)
				check := profileCheck{apply: result != "dry"}
				calls := 0
				err := check.mise(f.repo, "ubuntu", func() (string, error) { calls++; return bin, nil })
				wantCalls := 0
				if provider == "bootstrap" && result != "dry" {
					wantCalls = 1
				}
				if calls != wantCalls {
					t.Fatalf("bootstrap %d", calls)
				}
				log, readErr := os.ReadFile(filepath.Join(f.home, "calls"))
				want := "ls\ninstall\nls\n"
				if result == "dry" || result == "already" {
					want = "ls\n"
				}
				if result == "dry" && provider == "bootstrap" {
					want = ""
				}
				if result == "install-error" {
					want = "ls\ninstall\n"
				}
				if (readErr != nil && want != "") || string(log) != want {
					t.Errorf("trace %q want %q", log, want)
				}
				msg := map[string]string{"partial": "after install: python", "malformed": "invalid JSON", "unknown": "invalid missing tool", "error": "unreadable inventory", "install-error": "install Mise tools"}[result]
				if (err == nil) != (msg == "") || (err != nil && !strings.Contains(err.Error(), msg)) {
					t.Errorf("got %v, want %q", err, msg)
				}
			})
		}
	}
}
