package machete

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotDotfilesSeedsAndRefreshesPortableFiles(t *testing.T) {
	home, profile := t.TempDir(), filepath.Join(t.TempDir(), "dotfiles")
	t.Setenv("HOME", home)
	live := filepath.Join(home, ".zshrc")
	tracked := filepath.Join(profile, ".zshrc")
	if err := os.WriteFile(live, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SnapshotDotfiles(profile); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(tracked)
	if err != nil || first.Mode().Perm() != 0600 {
		t.Fatalf("snapshot did not preserve file permissions: %v, %v", first, err)
	}
	if err := SnapshotDotfiles(profile); err != nil {
		t.Fatal(err)
	}
	repeated, err := os.Stat(tracked)
	if err != nil || !os.SameFile(first, repeated) || !first.ModTime().Equal(repeated.ModTime()) {
		t.Fatalf("an unchanged file was rewritten: %v, %v", repeated, err)
	}
	if err := os.WriteFile(live, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(live, 0750); err != nil {
		t.Fatal(err)
	}
	if err := SnapshotDotfiles(profile); err != nil {
		t.Fatal(err)
	}
	refreshed, err := os.Stat(tracked)
	if err != nil || refreshed.Mode().Perm() != 0750 {
		t.Fatalf("mode after refresh: %v, %v", refreshed, err)
	}
	if got, err := os.ReadFile(tracked); err != nil || string(got) != "edited" {
		t.Fatalf("contents after refresh: %q, %v", got, err)
	}
}

func TestSnapshotDotfilesKeepsExistingCopy(t *testing.T) {
	for _, tc := range []struct {
		name, rel string
		wantError bool
	}{
		{"missing", ".vimrc", false},
		{"managed link", ".vimrc", false},
		{"foreign link", ".vimrc", false},
		{"foreign parent", ".config/editor", false},
		{"directory", ".vimrc", true},
		{"environment", ".env.local", false},
		{"nested environment", ".config/.env.work", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, profile := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			live := filepath.Join(home, tc.rel)
			tracked := filepath.Join(profile, tc.rel)
			if err := os.MkdirAll(filepath.Dir(tracked), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(tracked, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			var err error
			switch tc.name {
			case "managed link":
				err = os.Symlink(tracked, live)
			case "foreign link":
				foreign := filepath.Join(t.TempDir(), "other")
				if err = os.WriteFile(foreign, []byte("unrelated"), 0600); err == nil {
					err = os.Symlink(foreign, live)
				}
			case "foreign parent":
				if err = os.Symlink(t.TempDir(), filepath.Dir(live)); err == nil {
					err = os.WriteFile(live, []byte("unrelated"), 0600)
				}
			case "directory":
				err = os.Mkdir(live, 0700)
			case "environment", "nested environment":
				if err = os.MkdirAll(filepath.Dir(live), 0700); err == nil {
					err = os.WriteFile(live, []byte("local only"), 0600)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := SnapshotDotfiles(profile); (err != nil) != tc.wantError {
				t.Fatalf("snapshot error = %v, want error %v", err, tc.wantError)
			}
			if got, err := os.ReadFile(tracked); err != nil || string(got) != "original" {
				t.Fatalf("tracked file changed: %q, %v", got, err)
			}
		})
	}
}

func TestSnapshotDotfilesResumesAnIncompleteSeed(t *testing.T) {
	home, profile := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range DotfilesDefaultPaths() {
		if name == ".zprofile" {
			if err := os.Mkdir(filepath.Join(home, name), 0700); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(filepath.Join(home, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := SnapshotDotfiles(profile); err == nil {
		t.Fatal("expected the non-regular .zprofile to interrupt the seed")
	}
	first := filepath.Join(profile, ".zshrc")
	if got, err := os.ReadFile(first); err != nil || string(got) != ".zshrc" {
		t.Fatalf("first starter before retry = %q, %v", got, err)
	}
	if err := os.WriteFile(first, []byte("edited during recovery"), 0600); err != nil {
		t.Fatal(err)
	}
	failed := filepath.Join(home, ".zprofile")
	if err := os.Remove(failed); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(failed, []byte(".zprofile"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SnapshotDotfiles(profile); err != nil {
		t.Fatal(err)
	}
	for _, name := range DotfilesDefaultPaths() {
		want := name
		if name == ".zshrc" {
			want = "edited during recovery"
		}
		if got, err := os.ReadFile(filepath.Join(profile, name)); err != nil || string(got) != want {
			t.Fatalf("%s after retry = %q, %v; want %q", name, got, err, want)
		}
	}
	if _, err := os.Lstat(filepath.Join(profile, ".machete-stage-seed")); !os.IsNotExist(err) {
		t.Fatalf("completed seed left a marker: %v", err)
	}
}
