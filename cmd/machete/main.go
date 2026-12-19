package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/OMT-Global/machete/v2/pkg/machete"
	"github.com/spf13/cobra"
)

var profileFlag string

// Release builds set this to the exact tag and commit via -ldflags -X.
var buildVersion = "dev"

func projectDir() string {
	if d, ok := os.LookupEnv("MACHETE_REPO_DIR"); ok {
		return d
	}
	cd, err := os.Getwd()
	if err == nil {
		return cd
	}
	return ""
}

func resolveProfile() (string, error) {
	return machete.ResolveProfile(projectDir(), profileFlag)
}

func main() {
	rootCmd := &cobra.Command{
		Use:     "machete",
		Version: buildVersion,
		Short:   "Swiss army knife for macOS setup and maintenance",
		Long: `machete is a swiss army knife for macOS setup and maintenance.

It snapshots your current Mac into Git, restores it on a new machine in one
command, and keeps everything in sync over time.

Usage:
    machete <command> [flags]`,
		SilenceUsage:  false,
		SilenceErrors: false,
	}
	rootCmd.PersistentFlags().StringVar(&profileFlag, "profile", "", "profile name")

	setupCmd := &cobra.Command{
		Use:   "setup [flags]",
		Short: "Bootstrap a new Mac",
		Args:  cobra.NoArgs,
		RunE:  runSetup,
	}
	setupCmd.Flags().BoolVar(&setupYes, "yes", false, "apply the setup plan without prompting")
	rootCmd.AddCommand(setupCmd)
	rootCmd.AddCommand(&cobra.Command{
		Use:   "plan",
		Short: "Show the setup plan without changing the machine",
		Args:  cobra.NoArgs,
		RunE:  runPlan,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "snapshot [flags]",
		Short: "Export current state to the active profile",
		RunE:  runSnapshot,
	})
	scheduleCmd := &cobra.Command{
		Use:   "schedule [flags]",
		Short: "Install a daily launchd agent",
		Args:  cobra.NoArgs,
		RunE:  runSchedule,
	}
	scheduleCmd.Flags().IntVar(&scheduleHour, "hour", 9, "daily hour (0-23)")
	scheduleCmd.Flags().IntVar(&scheduleMinute, "minute", 0, "daily minute (0-59)")
	rootCmd.AddCommand(scheduleCmd)
	rootCmd.AddCommand(&cobra.Command{
		Use:   "track PATH [PATH ...]",
		Short: "Add files to dotfiles/ and symlink them",
		Args:  cobra.MinimumNArgs(1),
		RunE:  runTrack,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "untrack PATH [PATH ...]",
		Short: "Remove files from dotfiles/ and stop managing",
		Args:  cobra.MinimumNArgs(1),
		RunE:  runUntrack,
	})
	uninstallCmd := &cobra.Command{
		Use:   "uninstall [flags]",
		Short: "Restore files displaced by managed dotfile links",
		Args:  cobra.NoArgs,
		RunE:  runUninstall,
	}
	uninstallCmd.Flags().Bool("dotfiles", false, "select managed dotfiles (the default)")
	uninstallCmd.Flags().BoolVar(&uninstallApply, "apply", false, "apply the displayed dotfile teardown")
	rootCmd.AddCommand(uninstallCmd)
	rootCmd.AddCommand(&cobra.Command{
		Use:   "services",
		Short: "Start Homebrew services from saved state",
		RunE:  runServices,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "history",
		Short: "List rollback snapshot tags",
		RunE:  runHistory,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "rollback [tag]",
		Short: "Restore a snapshot tag and re-apply setup",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runRollback,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "update",
		Short: "Upgrade all Homebrew packages",
		Args:  cobra.NoArgs,
		RunE:  runUpdate,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "doctor",
		Short: "Check installed, symlinked, and in-sync state",
		Args:  cobra.NoArgs,
		RunE:  runInspection,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "diff [PATH ...]",
		Short: "Compare the profile to live state or check specific dotfiles",
		RunE:  runInspection,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "sync",
		Short: "Pull changes and re-apply setup",
		Args:  cobra.NoArgs,
		RunE:  runSync,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "profile SUBCOMMAND [args]",
		Short: "List or scaffold machine profiles",
		RunE:  runProfile,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "defaults [flags]",
		Short: "Apply macOS system defaults",
		RunE:  runDefaults,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "verify [flags]",
		Short: "Checksum verification (unsupported)",
		RunE:  runUnsupported,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "audit [flags]",
		Short: "Full-home audit (unsupported)",
		RunE:  runUnsupported,
	})
	rootCmd.AddCommand(&cobra.Command{
		Use:   "inventory",
		Short: "List managed tools and application adoption candidates",
		RunE:  runInventory,
	})

	if err := rootCmd.Execute(); err != nil {
		if err == errDrift {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

// --- setup ---

var homebrewShellEnv bool
var setupYes bool

// The default profile lives at the checkout root and has no mandatory
// manifest. Validate that root before planning or saving a selection.
func setupRepoDir() (string, error) {
	repo := projectDir()
	if repo == "" {
		return "", fmt.Errorf("set MACHETE_REPO_DIR to an existing directory or unset it to use the working directory")
	}
	info, err := os.Stat(repo)
	if err != nil {
		return "", fmt.Errorf("check profile checkout (MACHETE_REPO_DIR): %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("expected a profile checkout directory at %q (MACHETE_REPO_DIR)", repo)
	}
	return repo, nil
}

func runSetup(cmd *cobra.Command, args []string) error {
	if !setupYes {
		return fmt.Errorf("setup changes this machine; use the same executable with the same working directory and MACHETE_REPO_DIR setting; keep the same --profile selection (or leave it omitted). Run plan first; only after reviewing the plan, run setup --yes")
	}
	repoDir, err := setupRepoDir()
	if err != nil {
		return err
	}
	profile, err := machete.ResolveProfile(repoDir, profileFlag)
	if err != nil {
		return err
	}
	if runtime.GOOS == "linux" {
		return runLinuxSetup(repoDir, profile)
	}
	return runMacSetup(repoDir, profile)
}

func runMacSetup(repoDir, profile string) error {
	fmt.Println("==> Creating rollback snapshot")
	if tag, err := machete.CreateSnapshotTag(repoDir, "setup"); err == nil && tag != "" {
		fmt.Printf("     - %s\n", tag)
	} else {
		fmt.Println("     - Not in a git worktree; skipping rollback snapshot.")
	}

	fmt.Println("==> Ensuring Xcode Command Line Tools are installed")
	xcodeOut, xcodeErr := machete.CombinedOutput("xcode-select", "-p")
	if xcodeErr != nil || strings.TrimSpace(xcodeOut) == "" {
		if out, err := machete.CombinedOutput("xcode-select", "--install"); err != nil {
			return fmt.Errorf("request Xcode Command Line Tools: %w: %s", err, out)
		}
		return fmt.Errorf("setup incomplete: Xcode Command Line Tools requested; re-run setup after installation completes")
	}

	fmt.Println("==> Ensuring Homebrew is installed")
	brewBin, brewErr := machete.FindBrewBin()
	if brewErr != nil {
		fmt.Println("    Installing Homebrew...")
		bashCmd := exec.Command("bash", "-c",
			"/bin/bash -c \"$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)\"")
		bashCmd.Stdout = os.Stdout
		bashCmd.Stderr = os.Stderr
		if err := bashCmd.Run(); err != nil {
			return fmt.Errorf("install Homebrew: %w", err)
		}
		brewBin, brewErr = machete.FindBrewBin()
		if brewErr != nil {
			return fmt.Errorf("Homebrew not found after install attempt")
		}
	}
	if homebrewShellEnv {
		if shellPath := machete.HasCommand("SHELL"); shellPath != "" {
			fmt.Printf("    eval $(%s shellenv)\n", brewBin)
		}
	}
	if machete.HasCommand("brew") == "" {
		fmt.Println("    Warning: brew may not be on PATH after install")
	}

	check := profileCheck{apply: true}
	if err := check.managed(repoDir, profile, brewBin); err != nil {
		return err
	}

	fmt.Println("==> Restoring Homebrew services")
	brewServicesFile := machete.BrewServicesFile(repoDir, profile)
	if err := machete.BrewServicesRestore(brewServicesFile); err != nil {
		return fmt.Errorf("restore Homebrew services: %w", err)
	}

	fmt.Println("==> Applying macOS defaults")
	defaultsScript := machete.DefaultsScriptPath(repoDir, profile)
	if machete.FileExists(defaultsScript) {
		if err := machete.ExecCmd(defaultsScript); err != nil {
			return fmt.Errorf("apply macOS defaults: %w", err)
		}
	} else {
		fmt.Printf("    No macOS defaults script found for profile '%s'.\n", profile)
	}

	fmt.Println("")
	fmt.Println("    ==> Setup complete. Open a new terminal to pick up your shell config.")
	return nil
}

// Resolve overrides before making changes so reapplying a layered profile
// never alternates a home link between the base and profile copies.
type profileDotfile struct {
	dir string
	rel string
}

func resolvedDotfiles(repoDir, profile string) ([]profileDotfile, error) {
	entries := make(map[string]profileDotfile)
	layers, err := machete.ResolveProfileLayers(repoDir, profile)
	if err != nil {
		return nil, err
	}
	for _, layer := range layers {
		dir := filepath.Join(layer, "dotfiles")
		files, err := machete.DotfilesList(dir)
		if err != nil {
			return nil, fmt.Errorf("list dotfiles in %s: %w", dir, err)
		}
		for _, path := range files {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return nil, err
			}
			entries[rel] = profileDotfile{dir: dir, rel: rel}
		}
	}
	files := make([]profileDotfile, 0, len(entries))
	for _, file := range entries {
		files = append(files, file)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, nil
}

func runPlan(cmd *cobra.Command, args []string) error {
	repoDir, err := setupRepoDir()
	if err != nil {
		return err
	}
	profile, err := machete.LookupProfile(repoDir, profileFlag)
	if err != nil {
		return err
	}

	fmt.Printf("==> Setup plan for profile %q\n", profile)
	if runtime.GOOS == "linux" {
		return runLinuxPlan(repoDir, profile)
	}
	return runMacPlan(repoDir, profile)
}

// A missing optional list is fine, but a broken link or unreadable list is not.
func readLinuxList(path string) ([]string, bool, error) {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("expected a regular list file at %s", path)
	}
	entries, err := machete.ReadPackageList(path)
	return entries, true, err
}

func runLinuxPlan(repoDir, profile string) error {
	if machete.HasCommand("apt-get") != "" {
		fmt.Println("     [ok] apt-get is available")
	} else {
		fmt.Println("     [!] apt-get is required")
	}
	packages := machete.AptPackagesFile(repoDir, profile)
	if entries, present, err := readLinuxList(packages); err != nil {
		return err
	} else if present {
		fmt.Printf("     [will] Reconcile %d apt package(s) from %s\n", len(entries), packages)
	}
	var check profileCheck
	if err := check.mise(repoDir, profile, nil); err != nil {
		return err
	}
	services := machete.SystemdServicesFile(repoDir, profile)
	if entries, present, err := readLinuxList(services); err != nil {
		return err
	} else if present {
		fmt.Printf("     [will] Enable %d systemd service(s)\n", len(entries))
	}
	fmt.Printf("\nNo changes were made. To apply this plan, use the same executable as root with the same working directory and MACHETE_REPO_DIR setting. Arguments: setup --yes --profile %s\n", profile)
	return nil
}

func runLinuxSetup(repoDir, profile string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("Ubuntu setup must run as root")
	}
	if machete.HasCommand("apt-get") == "" {
		return fmt.Errorf("apt-get is required for Ubuntu setup")
	}
	packages, _, err := readLinuxList(machete.AptPackagesFile(repoDir, profile))
	if err != nil {
		return err
	}
	services, _, err := readLinuxList(machete.SystemdServicesFile(repoDir, profile))
	if err != nil {
		return err
	}
	if len(packages) > 0 {
		if err := machete.ExecCmd("apt-get", "update"); err != nil {
			return err
		}
		if err := machete.ExecCmd("apt-get", append([]string{"install", "--yes"}, packages...)...); err != nil {
			return err
		}
	}
	check := profileCheck{apply: true}
	if err := check.mise(repoDir, profile, bootstrapLinuxMise); err != nil {
		return err
	}
	for _, service := range services {
		if err := machete.ExecCmd("systemctl", "enable", "--now", service); err != nil {
			return err
		}
	}
	fmt.Println("\n    ==> Ubuntu setup complete.")
	return nil
}

const linuxMiseInstallPath = "/usr/local/bin/mise"

func bootstrapLinuxMise() (string, error) {
	if _, err := os.Stat(linuxMiseInstallPath); err == nil {
		return linuxMiseInstallPath, nil
	}

	installer, err := os.CreateTemp("", "machete-mise-install-*")
	if err != nil {
		return "", err
	}
	installerPath := installer.Name()
	if err := installer.Close(); err != nil {
		return "", err
	}
	defer os.Remove(installerPath)

	fmt.Printf("==> Bootstrapping Mise at %s\n", linuxMiseInstallPath)
	if err := machete.ExecCmd("curl", "-fsSL", "https://mise.run", "-o", installerPath); err != nil {
		return "", fmt.Errorf("download mise installer: %w", err)
	}
	cmd := linuxMiseInstallCommand(installerPath, linuxMiseInstallPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	if _, err := os.Stat(linuxMiseInstallPath); err != nil {
		return "", fmt.Errorf("mise installer completed without creating %s: %w", linuxMiseInstallPath, err)
	}
	return linuxMiseInstallPath, nil
}

func linuxMiseInstallCommand(installerPath, installPath string) *exec.Cmd {
	cmd := exec.Command("sh", installerPath)
	cmd.Env = append(os.Environ(), "MISE_INSTALL_PATH="+installPath)
	return cmd
}

// --- snapshot ---

var snapshotWithExtensions bool

func runSnapshot(cmd *cobra.Command, args []string) error {
	repoDir := projectDir()
	profile, err := resolveProfile()
	if err != nil {
		return err
	}

	fmt.Println("==> Creating rollback snapshot")
	if tag, err := machete.CreateSnapshotTag(repoDir, "snapshot"); err == nil && tag != "" {
		fmt.Printf("     - %s\n", tag)
	} else {
		fmt.Println("     - Not in a git worktree; skipping rollback snapshot.")
	}

	fmt.Println("==> Exporting Homebrew packages to Brewfile")
	if machete.HasCommand("brew") != "" {
		profileBrewfile := machete.BrewfilePath(repoDir, profile)
		if _, err := os.Stat(profileBrewfile); err == nil {
			rawFile := filepath.Join(os.TempDir(), "machete-brewfile-raw."+strconv.Itoa(int(time.Now().UnixNano())))
			defer os.Remove(rawFile)
			machete.CombinedOutput("brew", "bundle", "dump", "--file="+rawFile,
				"--no-vscode", "--no-cargo", "--no-go", "--no-uv", "--no-flatpak")
			machete.BrewfileFilter(rawFile, profileBrewfile)
			fmt.Println("     - Brewfile updated with portable filters")
		}
	} else {
		fmt.Println("     - Homebrew not found; skipping Brewfile export.")
	}

	fmt.Println("==> Exporting global packages")
	fmt.Println("     - npm globals")
	fmt.Println("     - pip globals")
	fmt.Println("     - cargo globals")

	if snapshotWithExtensions {
		fmt.Println("==> Exporting editor extensions")
		extFile := machete.EditorExtensionsFile(repoDir, profile)
		extBins := []string{"code", "cursor", "codium"}
		for _, bin := range extBins {
			if machete.HasCommand(bin) != "" {
				fmt.Printf("     - Extensions saved to %s\n", extFile)
				break
			}
		}
	}

	fmt.Println("==> Copying dotfiles")
	if err := machete.SnapshotDotfiles(machete.DotfilesDir(repoDir, profile)); err != nil {
		return fmt.Errorf("snapshot dotfiles: %w", err)
	}

	fmt.Println("==> Ensuring defaults/macos-defaults.sh exists")
	defaultsScript := machete.DefaultsScriptPath(repoDir, profile)
	if !machete.FileExists(defaultsScript) {
		fmt.Printf("     - Creating defaults preset.\n")
		scriptContent := machete.RenderDefaultsScript("minimal")
		os.MkdirAll(filepath.Dir(defaultsScript), 0755)
		os.WriteFile(defaultsScript, []byte(scriptContent), 0755)
	} else {
		fmt.Printf("     - macOS defaults already exist for profile '%s'; not overwriting.\n", profile)
	}

	fmt.Println("")
	fmt.Printf("     ==> Snapshot complete. Review changes and commit:\n")
	fmt.Printf("        cd %s\n", repoDir)
	fmt.Println("        git diff --stat")
	fmt.Println("        git add .")
	os.Stdout.WriteString("        git commit -m 'snapshot: $(date +%Y-%m-%d)' && git push\n")
	return nil
}

// --- schedule ---

var scheduleHour int
var scheduleMinute int

func scheduleShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func runSchedule(cmd *cobra.Command, args []string) error {
	if scheduleHour < 0 || scheduleHour > 23 {
		return fmt.Errorf("hour must be 0-23")
	}
	if scheduleMinute < 0 || scheduleMinute > 59 {
		return fmt.Errorf("minute must be 0-59")
	}
	repoDir, err := setupRepoDir()
	if err != nil {
		return err
	}
	repoDir, err = filepath.Abs(repoDir)
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return err
	}
	profile, err := machete.ResolveProfile(repoDir, profileFlag)
	if err != nil {
		return err
	}

	profileSlug := strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, profile)
	if profileSlug == "" {
		profileSlug = "default"
	}

	label := fmt.Sprintf("dev.omt-global.machete.schedule.%s", profileSlug)
	home := os.Getenv("HOME")
	launchAgentsDir := filepath.Join(home, "Library/LaunchAgents")
	stateDir := filepath.Join(home, ".machete", "schedule", profile)
	logDir := filepath.Join(home, ".machete", "logs")
	runnerPath := filepath.Join(stateDir, "run.sh")
	plistPath := filepath.Join(launchAgentsDir, label+".plist")

	os.MkdirAll(launchAgentsDir, 0755)
	os.MkdirAll(stateDir, 0755)
	os.MkdirAll(logDir, 0755)

	runnerContent := fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail

export MACHETE_REPO_DIR=%s
cd -- %s
%s sync --profile %s
%s update --profile %s
`, scheduleShellQuote(repoDir), scheduleShellQuote(repoDir),
		scheduleShellQuote(executable), scheduleShellQuote(profile),
		scheduleShellQuote(executable), scheduleShellQuote(profile))
	os.WriteFile(runnerPath, []byte(runnerContent), 0755)

	plistContent := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "https://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
     <key>Label</key>
     <string>%s</string>
     <key>ProgramArguments</key>
     <array>
         <string>%s</string>
     </array>
     <key>RunAtLoad</key>
     <true/>
     <key>StartCalendarInterval</key>
     <dict>
         <key>Hour</key>
         <integer>%d</integer>
         <key>Minute</key>
         <integer>%d</integer>
     </dict>
     <key>StandardOutPath</key>
     <string>%s/%s.schedule.log</string>
     <key>StandardErrorPath</key>
     <string>%s/%s.schedule.log</string>
</dict>
</plist>
`, label, runnerPath, scheduleHour, scheduleMinute, logDir, profileSlug, logDir, profileSlug)
	os.WriteFile(plistPath, []byte(plistContent), 0644)

	if machete.HasCommand("launchctl") != "" {
		machete.CombinedOutput("launchctl", "unload", plistPath)
		machete.CombinedOutput("launchctl", "load", plistPath)
		fmt.Printf("Installed and loaded launchd agent: %s\n", label)
	} else {
		fmt.Printf("Installed launchd plist at %s\n", plistPath)
		fmt.Printf("launchctl not found; load manually with: launchctl load \"%s\"\n", plistPath)
	}

	fmt.Printf("Scheduled daily sync/update at %02d:%02d for profile %s\n", scheduleHour, scheduleMinute, profile)
	return nil
}

// --- track ---

func runTrack(cmd *cobra.Command, args []string) error {
	repoDir, err := setupRepoDir()
	if err != nil {
		return err
	}
	profile, err := machete.ResolveProfile(repoDir, profileFlag)
	if err != nil {
		return err
	}
	dotfilesDir := machete.DotfilesDir(repoDir, profile)

	for _, p := range args {
		rel, err := machete.NormalizeDotfilePath(p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Invalid dotfile path: %s\n", p)
			return err
		}
		if !machete.IsPortablePath(rel) {
			reason := machete.PortableReason(rel)
			return fmt.Errorf("Refusing to track %s: %s.", rel, reason)
		}
		if err := machete.TrackDotfile(dotfilesDir, rel); err != nil {
			return fmt.Errorf("cannot track %s: %w", rel, err)
		}
		fmt.Printf("Tracked %s\n", rel)
	}
	return nil
}

// --- untrack ---

func runUntrack(cmd *cobra.Command, args []string) error {
	repoDir, err := setupRepoDir()
	if err != nil {
		return err
	}
	profile, err := machete.ResolveProfile(repoDir, profileFlag)
	if err != nil {
		return err
	}
	dotfilesDir := machete.DotfilesDir(repoDir, profile)

	for _, p := range args {
		rel, err := machete.NormalizeDotfilePath(p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Invalid dotfile path: %s\n", p)
			return err
		}
		if err := machete.UntrackDotfile(dotfilesDir, rel); err != nil {
			return fmt.Errorf("cannot untrack %s: %w", rel, err)
		}
		fmt.Printf("Untracked %s\n", rel)
	}
	return nil
}

// --- uninstall ---

var uninstallApply bool

func runUninstall(cmd *cobra.Command, args []string) error {
	repoDir, err := setupRepoDir()
	if err != nil {
		return err
	}
	selectProfile := machete.LookupProfile
	if uninstallApply {
		selectProfile = machete.ResolveProfile
	}
	profile, err := selectProfile(repoDir, profileFlag)
	if err != nil {
		return err
	}

	if !uninstallApply {
		fmt.Println("Dry run only. Re-run with --apply to make changes.")
	}

	fmt.Println("==> Dotfiles")
	dotfiles, err := resolvedDotfiles(repoDir, profile)
	if err != nil {
		return err
	}
	for _, file := range dotfiles {
		status, err := machete.UninstallDotfile(file.dir, file.rel, uninstallApply)
		if err != nil {
			return fmt.Errorf("uninstall dotfile %s: %w", file.rel, err)
		}
		fmt.Println(status)
	}
	return nil
}

// --- services ---

func runServices(cmd *cobra.Command, args []string) error {
	repoDir := projectDir()
	profile, err := resolveProfile()
	if err != nil {
		return err
	}
	if machete.HasCommand("brew") == "" {
		return fmt.Errorf("Homebrew not found; run ./machete setup first.")
	}

	fmt.Println("==> Restoring Homebrew services")
	servicesFile := machete.BrewServicesFile(repoDir, profile)
	return machete.BrewServicesRestore(servicesFile)
}

// --- history ---

func runHistory(cmd *cobra.Command, args []string) error {
	repoDir := projectDir()
	tags, err := machete.ListSnapshotTags(repoDir)
	if err != nil {
		return err
	}
	if len(tags) == 0 {
		fmt.Println("No snapshot tags found.")
		return nil
	}
	fmt.Println("==> Snapshot history")
	fmt.Printf("TAG\tCREATED\tMESSAGE\n")
	for _, tag := range tags {
		fmt.Printf("%s\t<latest>\n", tag)
	}
	return nil
}

// --- rollback ---

func runRollback(cmd *cobra.Command, args []string) error {
	repoDir := projectDir()
	_, err := resolveProfile()
	if err != nil {
		return err
	}

	var targetTag string
	if len(args) > 0 {
		targetTag = args[0]
		out, _ := machete.CombinedOutput("git", "rev-parse", "--verify", "--quiet", "refs/tags/"+targetTag)
		if out == "" {
			return fmt.Errorf("Snapshot tag not found: %s", targetTag)
		}
	} else {
		latest, err := machete.LatestSnapshotTag(repoDir)
		if err != nil || latest == "" {
			return fmt.Errorf("No snapshot tags found. Run './machete history' to list available rollbacks.")
		}
		targetTag = latest
	}

	fmt.Println("==> Creating rollback safety snapshot")
	safetyTag, err := machete.CreateSnapshotTag(repoDir, "rollback to "+targetTag)
	if err == nil && safetyTag != "" {
		fmt.Printf("     - %s\n", safetyTag)
	}

	fmt.Printf("==> Checking out %s\n", targetTag)
	_, err = machete.CombinedOutput("git", "checkout", targetTag)
	if err != nil {
		return err
	}

	fmt.Println("==> Re-applying setup")
	if err := machete.ExecCmd("machete", "setup", "--yes"); err != nil {
		return err
	}

	fmt.Println("")
	fmt.Printf("==> Rollback complete. Current state is detached at %s.\n", targetTag)
	return nil
}

// --- update ---

func runUpdate(cmd *cobra.Command, args []string) error {
	if machete.HasCommand("brew") == "" {
		return fmt.Errorf("Homebrew not found; run ./machete setup first.")
	}

	fmt.Println("==> Updating Homebrew")
	machete.CombinedOutput("brew", "update")

	fmt.Println("==> Upgrading outdated packages")
	machete.CombinedOutput("brew", "upgrade")

	fmt.Println("==> Upgrading casks")
	machete.CombinedOutput("brew", "upgrade", "--cask")

	fmt.Println("==> Running bundle to install any new Brewfile entries")
	repoDir := projectDir()
	brewfile := filepath.Join(repoDir, "Brewfile")
	if machete.FileExists(brewfile) {
		machete.CombinedOutput("brew", "bundle", "--file="+brewfile)
	}

	fmt.Println("==> Cleaning up old versions")
	machete.CombinedOutput("brew", "cleanup", "--prune=7")

	fmt.Println("==> Running brew doctor")
	machete.CombinedOutput("brew", "doctor")

	fmt.Println("")
	fmt.Println("    ==> Update complete.")
	return nil
}

// --- sync ---

func runSync(cmd *cobra.Command, args []string) error {
	repoDir, err := setupRepoDir()
	if err != nil {
		return err
	}
	pull := func(name string, args ...string) (string, error) {
		child := exec.Command(name, args...)
		child.Dir = repoDir
		out, err := child.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	return syncWithCommands(machete.CreateSnapshotTag, pull, machete.ExecCmd)
}

// Keep setup injectable so sync tests cannot apply host configuration.
func syncWithCommands(
	snapshot func(string, string) (string, error),
	output func(string, ...string) (string, error),
	run func(string, ...string) error,
) error {
	repoDir, err := setupRepoDir()
	if err != nil {
		return err
	}
	profile, err := machete.ResolveProfile(repoDir, profileFlag)
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return err
	}

	fmt.Println("==> Creating rollback snapshot")
	if tag, err := snapshot(repoDir, "sync"); err == nil && tag != "" {
		fmt.Printf("     - %s\n", tag)
	} else {
		fmt.Println("     - Skipping rollback snapshot.")
	}

	fmt.Println("==> Pulling latest (fast-forward only)")
	_, err = output("git", "pull", "--ff-only")
	if err != nil {
		return fmt.Errorf("git pull failed: %v", err)
	}

	fmt.Println("==> Re-applying setup")
	return run(executable, "setup", "--yes", "--profile", profile)
}

// --- profile ---

func runProfile(cmd *cobra.Command, args []string) error {
	repoDir, err := setupRepoDir()
	if err != nil {
		return err
	}

	if len(args) == 0 || args[0] == "list" {
		if len(args) > 1 {
			return fmt.Errorf("profile list takes no arguments")
		}
		fmt.Println("==> Profiles")
		for _, p := range machete.ListProfiles(repoDir) {
			fmt.Printf("     %s\n", p)
		}
		return nil
	}

	switch args[0] {
	case "create":
		if len(args) < 2 {
			return fmt.Errorf("profile create requires a name")
		}
		if len(args) > 2 {
			return fmt.Errorf("profile create requires exactly one name")
		}
		name := args[1]
		if err := machete.ProfileValidName(name); err != nil {
			return err
		}
		profileRoot := machete.ProfileRoot(repoDir, name)
		for _, dir := range []string{"dotfiles", "defaults", "packages"} {
			path := filepath.Join(profileRoot, dir)
			if err := os.MkdirAll(path, 0755); err != nil {
				return fmt.Errorf("create profile directory %s: %w", path, err)
			}
		}
		if err := createProfileScaffold(filepath.Join(profileRoot, "Brewfile"), "", 0644); err != nil {
			return err
		}
		defaultsScript := filepath.Join(profileRoot, "defaults", "macos-defaults.sh")
		if err := createProfileScaffold(defaultsScript, "#!/usr/bin/env bash\nset -euo pipefail\n\n# Add profile-specific macOS defaults here.\n", 0755); err != nil {
			return err
		}
		fmt.Printf("Created profile scaffold at %s\n", profileRoot)
		return nil
	default:
		return fmt.Errorf("unknown profile subcommand: %s", args[0])
	}
}

// Preserve existing regular scaffold files; never truncate or follow a new link.
func createProfileScaffold(path, contents string, mode os.FileMode) error {
	info, err := os.Stat(path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected a regular profile scaffold at %s", path)
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("inspect profile scaffold %s: %w", path, err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("create profile scaffold %s: %w", path, err)
	}
	if _, err := file.WriteString(contents); err != nil {
		file.Close()
		return fmt.Errorf("write profile scaffold %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close profile scaffold %s: %w", path, err)
	}
	return nil
}

// --- defaults ---

var defaultsPreset string

func runDefaults(cmd *cobra.Command, args []string) error {
	repoDir := projectDir()
	profile, err := resolveProfile()
	if err != nil {
		return err
	}

	defaultsScript := machete.DefaultsScriptPath(repoDir, profile)
	if defaultsPreset == "--init" || (len(args) > 0 && args[0] == "--init") {
		scriptContent := machete.RenderDefaultsScript("minimal")
		os.MkdirAll(filepath.Dir(defaultsScript), 0755)
		os.WriteFile(defaultsScript, []byte(scriptContent), 0755)
		fmt.Printf("- Created defaults/macos-defaults.sh from the minimal preset\n")
		return nil
	}

	if machete.FileExists(defaultsScript) {
		return machete.ExecCmd(defaultsScript)
	}
	fmt.Printf("No macOS defaults script found for profile '%s'. Run: ./machete defaults --init\n", profile)
	return nil
}

func runUnsupported(cmd *cobra.Command, args []string) error {
	cmd.SilenceUsage = true
	return fmt.Errorf("%s is unsupported: use 'machete doctor' to check the managed profile", cmd.Name())
}

func runInventory(cmd *cobra.Command, args []string) error {
	fmt.Println("==> Mise")
	if miseBin := machete.HasCommand("mise"); miseBin != "" {
		fmt.Printf("     [ok] mise found at %s\n", miseBin)
	} else {
		fmt.Println("     [!] Mise is not installed")
	}

	fmt.Println("\n==> Homebrew casks")
	var casks []string
	if brewBin := machete.HasCommand("brew"); brewBin != "" {
		out, err := machete.CombinedOutput(brewBin, "list", "--cask")
		if err != nil {
			return fmt.Errorf("list Homebrew casks: %w", err)
		}
		casks = strings.Fields(out)
		fmt.Printf("     [ok] %d cask(s) installed\n", len(casks))
	} else {
		fmt.Println("     [!] Homebrew is not installed")
	}

	apps, err := machete.InstalledApplications(os.Getenv("HOME"))
	if err != nil {
		return fmt.Errorf("inventory applications: %w", err)
	}
	candidates := machete.UnmanagedApplications(apps, casks)
	fmt.Println("\n==> Application adoption candidates")
	if len(candidates) == 0 {
		fmt.Println("     [ok] No unmatched application bundles found")
		return nil
	}
	for _, app := range candidates {
		fmt.Printf("     [!] %s\n", app)
	}
	fmt.Println("\nReview each candidate before adding a Homebrew cask. Name matching is conservative and does not prove how an app was installed.")
	return nil
}
