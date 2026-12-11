package machete

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDotfileCommandsRejectExternalHomeParent(t *testing.T) {
	home, profile, outside := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	const rel = "settings/config"
	if err := os.Mkdir(filepath.Join(profile, "settings"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile, rel), []byte("profile"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, "settings")); err != nil {
		t.Fatal(err)
	}
	externalEntry := filepath.Join(outside, "config")
	if err := os.Symlink(filepath.Join(profile, rel), externalEntry); err != nil {
		t.Fatal(err)
	}
	operations := map[string]func() error{
		"install":   func() error { _, err := InstallDotfile(profile, rel); return err },
		"track":     func() error { return TrackDotfile(profile, rel) },
		"untrack":   func() error { return UntrackDotfile(profile, rel) },
		"uninstall": func() error { _, err := UninstallDotfile(profile, rel, true); return err },
	}
	for name, run := range operations {
		t.Run(name, func(t *testing.T) {
			if err := run(); err == nil {
				t.Fatal("expected an error for a home entry outside the managed root")
			}
			if _, err := os.Readlink(externalEntry); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTrackRejectsRedirectedProfile(t *testing.T) {
	for _, redirect := range []string{"dotfiles", "dotfiles/nested"} {
		t.Run(redirect, func(t *testing.T) {
			home, repo, outside := t.TempDir(), t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			const rel = "nested/new/config"
			if err := MakeDirs(filepath.Join(home, rel)); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, rel), []byte("local"), 0600); err != nil {
				t.Fatal(err)
			}
			alias := filepath.Join(repo, redirect)
			if err := MakeDirs(alias); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, alias); err != nil {
				t.Fatal(err)
			}
			if err := TrackDotfile(filepath.Join(repo, "dotfiles"), rel); err == nil {
				t.Fatal("expected an error for a redirected profile")
			}
			if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
				t.Fatalf("outside entries = %v, err = %v", entries, err)
			}
		})
	}
}

func TestTrackAllowsRootAliasAndMissingParents(t *testing.T) {
	home, location := t.TempDir(), t.TempDir()
	homeAlias := filepath.Join(location, "home")
	if err := os.Symlink(home, homeAlias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", homeAlias)
	profile := filepath.Join(location, "dotfiles")
	const rel = "nested/config"
	if err := MakeDirs(filepath.Join(home, rel)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, rel), []byte("config"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := TrackDotfile(profile, rel); err != nil {
		t.Fatal(err)
	}
	if !DotfileSymlinkPointsTo(filepath.Join(home, rel), filepath.Join(profile, rel)) {
		t.Fatal("expected the installed home link to point at the new profile file")
	}
}
