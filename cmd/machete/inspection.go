package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/OMT-Global/machete/v2/pkg/machete"
	"github.com/spf13/cobra"
)

var errDrift = errors.New("managed profile drift detected")

// A check observes one effective profile. Only setup enables changes, and it
// consumes the same observations as the read-only commands.
type profileCheck struct {
	apply bool
	drift bool
}

func (c *profileCheck) change(item, detail string) {
	c.drift = true
	fmt.Printf("     [drift] %s: %s\n", item, detail)
}

func (c *profileCheck) managed(repo, profile, brew string, paths ...string) error {
	files, err := resolvedDotfiles(repo, profile)
	if err != nil {
		return err
	}
	// Exact overrides have already been merged. A file cannot also be
	// a directory for another layer, even when both are missing at home.
	tracked := make(map[string]bool, len(files))
	for _, file := range files {
		for parent := filepath.Dir(file.rel); parent != "."; parent = filepath.Dir(parent) {
			if tracked[parent] {
				return fmt.Errorf("dotfile conflict: %q is both a file and a parent of %q", parent, file.rel)
			}
		}
		// resolvedDotfiles sorts relative paths, so parents precede children.
		tracked[file.rel] = true
	}
	if len(paths) == 0 {
		if err := c.homebrew(repo, profile, brew); err != nil {
			return err
		}
		if err := c.mise(repo, profile, nil); err != nil {
			return err
		}
	}
	selected := make(map[string]bool)
	for _, path := range paths {
		rel, err := machete.NormalizeDotfilePath(path)
		if err != nil {
			return err
		}
		selected[rel] = true
	}
	for _, file := range files {
		if len(paths) > 0 && !selected[file.rel] {
			continue
		}
		delete(selected, file.rel)
		reason, err := machete.ReconcileDotfile(file.dir, file.rel, c.apply)
		if err != nil {
			return fmt.Errorf("dotfile %s: %w", file.rel, err)
		}
		if reason != "" {
			c.change(file.rel, reason)
		}
	}
	for path := range selected {
		return fmt.Errorf("untracked dotfile %q", path)
	}
	if !c.drift {
		fmt.Println("     No managed changes.")
	}
	return nil
}

func (c *profileCheck) homebrew(repo, profile, brew string) error {
	dir, err := os.MkdirTemp("", "machete-bundle-*")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	file := filepath.Join(dir, "Brewfile")
	defer os.Remove(file)
	if err := machete.BrewfileMerge(repo, profile, file); err != nil {
		return fmt.Errorf("merge Brewfiles for %q: %w", profile, err)
	}
	contents, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(contents))) == 0 {
		return nil
	}
	if brew == "" {
		c.change("Homebrew", "brew is missing")
		if c.apply {
			return errors.New("Homebrew is required to install the Brewfile")
		}
		return nil
	}
	checkBundle := func() ([]byte, error) {
		cmd := exec.Command(brew, "bundle", "check", "--file="+file, "--no-upgrade", "--verbose")
		cmd.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1")
		return cmd.CombinedOutput()
	}
	out, err := checkBundle()
	if err == nil {
		return nil
	}
	// A malformed Brewfile can also exit 1. Only Bundle's explicit missing
	// dependency report is actionable. Other failures must never start installs.
	var exit *exec.ExitError
	message := strings.TrimSpace(string(out))
	const missing = "brew bundle can't satisfy your Brewfile's dependencies."
	_, details, found := strings.Cut("\n"+message+"\n", "\n"+missing+"\n")
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || !found {
		return fmt.Errorf("brew bundle check: %w: %s", err, message)
	}
	c.change("Homebrew", strings.TrimSpace(missing+"\n"+details))
	if c.apply {
		if out, err := machete.CombinedOutput(brew, "bundle", "install", "--file="+file, "--no-upgrade"); err != nil {
			return fmt.Errorf("install Brewfile for %q: %w: %s", profile, err, out)
		}
		if out, err := checkBundle(); err != nil {
			return fmt.Errorf("verify Brewfile for %q after install: %w: %s", profile, err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func (c *profileCheck) mise(repo, profile string, bootstrap func() (string, error)) error {
	config := machete.MiseConfigPath(repo, profile)
	info, err := os.Stat(config)
	if errors.Is(err, os.ErrNotExist) {
		// Only an absent manifest is optional, not a dangling symlink.
		if _, linkErr := os.Lstat(config); errors.Is(linkErr, os.ErrNotExist) {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("inspect %s: %w", config, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular Mise manifest at %s", config)
	}
	bin := machete.HasCommand("mise")
	if bin == "" {
		c.change("Mise", "mise is missing on PATH for "+config)
		if !c.apply {
			return nil
		}
		if bootstrap == nil {
			return fmt.Errorf("mise is required by %s but is missing on PATH", config)
		}
		bin, err = bootstrap()
		if err != nil {
			return fmt.Errorf("bootstrap mise for %s: %w", config, err)
		}
	}
	names, err := missingMiseTools(bin, config)
	if err != nil || len(names) == 0 {
		return err
	}
	c.change("Mise", "missing "+strings.Join(names, ", "))
	if c.apply {
		args := append([]string{"install", "--yes", "--cd", filepath.Dir(config), "--"}, names...)
		if err := machete.ExecCmd(bin, args...); err != nil {
			return fmt.Errorf("install Mise tools for profile %q (attempted: %s): %w", profile, strings.Join(names, ", "), err)
		}
		remaining, err := missingMiseTools(bin, config)
		if err != nil {
			return fmt.Errorf("verify Mise tools for %q after install: %w", profile, err)
		}
		if len(remaining) != 0 {
			return fmt.Errorf("Mise tools still missing for %q after install: %s", profile, strings.Join(remaining, ", "))
		}
	}
	return nil
}

func missingMiseTools(bin, config string) ([]string, error) {
	cmd := exec.Command(bin, "ls", "--project", "--missing", "--json", "--cd", filepath.Dir(config))
	cmd.Env = append(os.Environ(), "MISE_OFFLINE=1", "MISE_AUTO_INSTALL=0")
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("mise ls: %w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("mise ls: %w", err)
	}
	var missing map[string][]struct {
		Version          string `json:"version"`
		RequestedVersion string `json:"requested_version"`
	}
	if err := json.Unmarshal(out, &missing); err != nil || missing == nil {
		return nil, errors.New("mise ls returned invalid JSON tool inventory")
	}
	names := make([]string, 0, len(missing))
	for name, versions := range missing {
		if strings.TrimSpace(name) == "" || strings.HasPrefix(name, "-") || len(versions) == 0 {
			return nil, errors.New("mise ls returned an invalid missing tool")
		}
		for _, version := range versions {
			if version.Version == "" && version.RequestedVersion == "" {
				return nil, fmt.Errorf("mise ls returned an invalid version for %q", name)
			}
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func runInspection(cmd *cobra.Command, args []string) error {
	repo, err := setupRepoDir()
	if err != nil {
		return err
	}
	profile, err := machete.LookupProfile(repo, profileFlag)
	if err != nil {
		return err
	}
	fmt.Printf("==> Managed state for profile %q\n", profile)
	brew, _ := machete.FindBrewBin()
	var check profileCheck
	if err := check.managed(repo, profile, brew, args...); err != nil {
		return err
	}
	if cmd.Name() == "doctor" {
		printProfileContext(repo, profile)
	}
	if check.drift {
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		return errDrift
	}
	return nil
}

func printProfileContext(repo, profile string) {
	if machete.FileExists(machete.BrewServicesFile(repo, profile)) {
		fmt.Println("     Saved Homebrew services file present")
	}
	if machete.FileExists(machete.DefaultsScriptPath(repo, profile)) {
		fmt.Println("     macOS defaults script present")
	}
	if out, err := machete.CombinedOutput("git", "--no-optional-locks", "-C", repo, "status", "--porcelain"); err == nil {
		if out == "" {
			fmt.Println("     Working tree clean")
		} else {
			fmt.Println("     Uncommitted local changes")
		}
	}
}

func runMacPlan(repo, profile string) error {
	if output, err := machete.CombinedOutput("xcode-select", "-p"); err != nil || strings.TrimSpace(output) == "" {
		fmt.Println("     [will] Request Xcode Command Line Tools installation")
	}
	brew, err := machete.FindBrewBin()
	if err != nil {
		fmt.Println("     [will] Install Homebrew")
	}
	var check profileCheck
	if err := check.managed(repo, profile, brew); err != nil {
		return err
	}
	if machete.FileExists(machete.BrewServicesFile(repo, profile)) {
		fmt.Println("     [will] Restore saved Homebrew services")
	}
	if machete.FileExists(machete.DefaultsScriptPath(repo, profile)) {
		fmt.Println("     [will] Apply managed macOS defaults")
	}
	fmt.Printf("\nNo changes were made. To apply this plan, use the same executable with the same working directory and MACHETE_REPO_DIR setting. Arguments: setup --yes --profile %s\n", profile)
	return nil
}
