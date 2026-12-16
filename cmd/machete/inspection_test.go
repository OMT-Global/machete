package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the same flags and exit statuses users see. The Linux test runner
// does not have a Mac or permission to provision its host.
func inspectCLI(t *testing.T, profile string, status int, args ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], append(args, "--profile", profile)...)
	cmd.Env = append(os.Environ(), "MACHETE_TEST_CLI=1")
	if runtime.GOOS != "darwin" && args[0] == "plan" {
		cmd.Env = append(cmd.Env, "MACHETE_TEST_MAC_PLAN=1", "MACHETE_TEST_PROFILE="+profile)
	}
	output, err := cmd.CombinedOutput()
	got := 0
	if err != nil {
		var failure *exec.ExitError
		if !errors.As(err, &failure) {
			t.Fatal(err)
		}
		got = failure.ExitCode()
	}
	if got != status {
		t.Fatalf("%q exited %d, want %d\n%s", args, got, status, output)
	}
	return string(output)
}

func TestInspectEffectiveProfileWithoutChangingIt(t *testing.T) {
	f := newLifecycleFixture(t)
	home, base, work := f.home, filepath.Join(f.repo, "profiles", "base"), filepath.Join(f.repo, "profiles", "work")
	writeFixtureFile(t, filepath.Join(base, "dotfiles", ".one"), "base", 0600)
	writeFixtureFile(t, filepath.Join(base, "dotfiles", ".two"), "overridden", 0600)
	writeFixtureFile(t, filepath.Join(work, "dotfiles", ".two"), "work", 0600)
	wrong := filepath.Join(base, "dotfiles", ".two")
	if err := os.Symlink(wrong, filepath.Join(home, ".two")); err != nil {
		t.Fatal(err)
	}
	active := []string{filepath.Join(home, ".machete", "profile"), filepath.Join(f.repo, ".machete", "profile")}
	for _, file := range active {
		writeFixtureFile(t, file, "default\n", 0600)
	}
	for _, command := range []string{"plan", "doctor", "diff"} {
		want := 2
		if command == "plan" {
			want = 0
		}
		out := inspectCLI(t, "work", want, command)
		if command == "plan" && !strings.Contains(out, "setup --yes --profile work") {
			t.Fatalf("plan must apply the selected profile: %s", out)
		}
		for _, message := range []string{".one: missing", ".two: wrong symlink"} {
			if !strings.Contains(out, message) {
				t.Fatalf("%s omitted %q:\n%s", command, message, out)
			}
		}
		for _, file := range active {
			checkUntrackedContents(t, file, "default\n")
		}
		if _, err := os.Lstat(filepath.Join(home, ".one")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s changed a missing file: %v", command, err)
		}
		requireManagedLink(t, filepath.Join(home, ".two"), wrong)
		requireBackups(t, filepath.Join(home, ".two"), 0)
	}
	runLifecycleCommand(t, "work", true, "setup", "--yes")
	for _, command := range []string{"plan", "doctor", "diff"} {
		out := inspectCLI(t, "work", 0, command)
		if !strings.Contains(out, "No managed changes") || strings.Contains(out, "[drift]") {
			t.Fatalf("%s did not report a clean profile:\n%s", command, out)
		}
	}
	requireBackups(t, filepath.Join(home, ".two"), 1)
}

func TestCheckAndApplyOnlyMissingTools(t *testing.T) {
	f := newLifecycleFixture(t)
	base := filepath.Join(f.repo, "profiles", "base")
	work := filepath.Join(f.repo, "profiles", "work")
	writeFixtureFile(t, filepath.Join(base, "Brewfile"), "brew \"jq\"\n", 0600)
	writeFixtureFile(t, filepath.Join(work, "Brewfile"), "brew \"rg\"\n", 0600)
	writeFixtureFile(t, filepath.Join(work, "mise.toml"), "[tools]\nnode = \"24\"\n", 0600)
	bin := os.Getenv("PATH")
	writeFixtureFile(t, filepath.Join(bin, "brew"), `#!/bin/sh
[ "$1" = bundle ] || exit 3
case "$2" in
  check)
    for arg do
      case "$arg" in --file=*) file=${arg#--file=} ;; esac
    done
    { read -r first && read -r second; } < "$file" || exit 4
    [ "$first" = 'brew "jq"' ] && [ "$second" = 'brew "rg"' ] || exit 5
    if [ -e "$HOME/brew.done" ]; then
      echo "The Brewfile's dependencies are satisfied."
      exit 0
    fi
    echo "brew bundle can't satisfy your Brewfile's dependencies." >&2
    echo "→ Formula jq needs to be installed" >&2
    exit 1 ;;
  install)
    [ ! -e "$HOME/brew.done" ] || exit 6
    : > "$HOME/brew.done" ;;
  *) exit 7 ;;
esac
`, 0700)
	writeFixtureFile(t, filepath.Join(bin, "mise"), `#!/bin/sh
case " $* " in *" --cd $MACHETE_REPO_DIR/profiles/work "*) ;; *) exit 3 ;; esac
case "$1" in
  ls)
    if [ -e "$HOME/mise.done" ]; then
      echo '{}'
    else
      echo '{"node":[{"version":"24.0.0","requested_version":"24"}]}'
    fi ;;
  install)
    [ "$5" = -- ] && [ "$6" = node ] && [ "$#" = 6 ] || exit 6
    [ ! -e "$HOME/mise.done" ] || exit 4
    : > "$HOME/mise.done" ;;
  *) exit 5 ;;
esac
`, 0700)
	for _, command := range []string{"plan", "doctor", "diff"} {
		want := 2
		if command == "plan" {
			want = 0
		}
		out := inspectCLI(t, "work", want, command)
		if !strings.Contains(out, "jq") || !strings.Contains(out, "node") {
			t.Fatalf("%s omitted a missing tool:\n%s", command, out)
		}
		for _, name := range []string{"brew.done", "mise.done"} {
			if _, err := os.Stat(filepath.Join(f.home, name)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("%s ran an installer: %v", command, err)
			}
		}
	}
	runLifecycleCommand(t, "work", true, "setup", "--yes")
	inspectCLI(t, "work", 0, "diff")
	out := runLifecycleCommand(t, "work", true, "setup", "--yes")
	if !strings.Contains(out, "No managed changes") {
		t.Fatalf("unexpected repeat setup: %s", out)
	}
}

func TestToolInspectionErrorsNeverTriggerInstallation(t *testing.T) {
	for _, test := range []struct{ tool, config, script string }{
		{"brew", "Brewfile", "echo 'invalid Brewfile' >&2\nexit 1"},
		{"mise", "mise.toml", "echo 'invalid manifest' >&2\nexit 1"},
		{"mise", "mise.toml", "echo 'not JSON'"},
		{"mise", "mise.toml", "echo 'null'"},
		{"mise", "mise.toml", "echo '{\"node\":[null]}'"},
		{"brew", "Brewfile", "echo \"invalid line: brew bundle can't satisfy your Brewfile's dependencies.\" >&2\nexit 1"},
	} {
		t.Run(test.tool, func(t *testing.T) {
			f := newLifecycleFixture(t)
			writeFixtureFile(t, filepath.Join(f.repo, test.config), "fixture", 0600)
			writeFixtureFile(t, filepath.Join(os.Getenv("PATH"), test.tool), "#!/bin/sh\ncase \"$*\" in *install*) : > \"$HOME/installed\" ;; esac\n"+test.script+"\n", 0700)
			out := inspectCLI(t, "default", 1, "doctor")
			if !strings.Contains(strings.ToLower(out), test.tool) {
				t.Fatalf("missing cause: %s", out)
			}
			runLifecycleCommand(t, "default", false, "setup", "--yes")
			if _, err := os.Stat(filepath.Join(f.home, "installed")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("installation attempted on inspection failure: %v", err)
			}
		})
	}
}

func TestUnsupportedBaselinesAreExplicit(t *testing.T) {
	newLifecycleFixture(t)
	for _, command := range []string{"audit", "verify"} {
		out := inspectCLI(t, "default", 1, command)
		if !strings.Contains(out, "unsupported") || strings.Contains(out, "--init") {
			t.Fatalf("misleading %s output: %s", command, out)
		}
	}
}

func TestDiffSelectedPaths(t *testing.T) {
	f := newLifecycleFixture(t)
	writeFixtureFile(t, filepath.Join(f.repo, "dotfiles", ".only"), "tracked", 0600)
	writeFixtureFile(t, filepath.Join(f.repo, "dotfiles", ".other"), "other", 0600)
	writeFixtureFile(t, filepath.Join(f.home, ".only"), "local", 0600)
	writeFixtureFile(t, filepath.Join(f.repo, "Brewfile"), "invalid", 0600)
	writeFixtureFile(t, filepath.Join(os.Getenv("PATH"), "brew"), "#!/bin/sh\nexit 1\n", 0700)
	out := inspectCLI(t, "default", 2, "diff", "~/.only")
	if !strings.Contains(out, ".only: regular file") || strings.Contains(out, ".other") {
		t.Fatalf("incorrect selection: %s", out)
	}
	checkUntrackedContents(t, filepath.Join(f.home, ".only"), "local")
	inspectCLI(t, "default", 1, "diff", ".unknown")
	inspectCLI(t, "default", 1, "diff", "../outside")
	inspectCLI(t, "unknown", 1, "doctor")
}

func TestMiseUnavailableAndApplyFailure(t *testing.T) {
	f := newLifecycleFixture(t)
	writeFixtureFile(t, filepath.Join(f.repo, "mise.toml"), "[tools]\nnode = \"24\"\n", 0600)
	if out := inspectCLI(t, "default", 2, "doctor"); !strings.Contains(out, "mise is missing") {
		t.Fatal(out)
	}
	runLifecycleCommand(t, "default", false, "setup", "--yes")
	writeFixtureFile(t, filepath.Join(os.Getenv("PATH"), "mise"), `#!/bin/sh
if [ "$1" = ls ]; then
    echo '{"node":[{"version":"24"}]}'
    exit 0
fi
echo "fixture install failure" >&2
exit 7
`, 0700)
	if out := runLifecycleCommand(t, "default", false, "setup", "--yes"); !strings.Contains(out, "install Mise tools") {
		t.Fatal(out)
	}
}

func TestUnreadableLayerDoesNotLookClean(t *testing.T) {
	f := newLifecycleFixture(t)
	if err := os.Mkdir(filepath.Join(f.repo, "Brewfile"), 0700); err != nil {
		t.Fatal(err)
	}
	if out := inspectCLI(t, "default", 1, "diff"); !strings.Contains(out, "Brewfile") {
		t.Fatal(out)
	}
}

func TestManifestLinks(t *testing.T) {
	for _, name := range []string{"mise.toml", "Brewfile"} {
		for _, command := range []string{"plan", "doctor", "diff"} {
			t.Run(name+"/"+command, func(t *testing.T) {
				f := newLifecycleFixture(t)
				writeFixtureFile(t, filepath.Join(os.Getenv("PATH"), "mise"), "#!/bin/sh\necho '{}'\n", 0700)
				inspectCLI(t, "default", 0, command)
				link := filepath.Join(f.repo, name)
				if err := os.Symlink("manifest", link); err != nil {
					t.Fatal(err)
				}
				t.Run("broken", func(t *testing.T) {
					out := inspectCLI(t, "default", 1, command)
					if !strings.Contains(out, name) || strings.Contains(out, "No managed changes") {
						t.Fatal(out)
					}
				})
				writeFixtureFile(t, filepath.Join(f.repo, "manifest"), "# valid\n", 0600)
				inspectCLI(t, "default", 0, command)
			})
		}
	}
}
