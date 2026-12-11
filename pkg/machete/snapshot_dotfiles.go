package machete

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// SnapshotDotfiles refreshes the profile's tracked files, seeding starter files
// only when the profile has no tracked dotfiles.
func SnapshotDotfiles(dotfilesDir string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dotfilesDir, 0755); err != nil {
		return err
	}
	files, err := DotfilesList(dotfilesDir)
	if err != nil {
		return err
	}
	// A seed can fail after publishing one starter file. Keep an empty marker
	// directory until every starter has been considered, including after restart.
	marker := filepath.Join(dotfilesDir, ".machete-stage-seed")
	info, err := os.Lstat(marker)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info != nil && !info.IsDir() {
		return fmt.Errorf("expected a seed marker directory at %s", marker)
	}
	if len(files) == 0 || info != nil {
		if err := os.Mkdir(marker, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		for _, rel := range DotfilesDefaultPaths() {
			if err := snapshotDotfile(home, rel, filepath.Join(dotfilesDir, rel), true); err != nil {
				return fmt.Errorf("seed %s: %w; rerun snapshot to resume", rel, err)
			}
		}
		if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	for _, dst := range files {
		rel, err := filepath.Rel(dotfilesDir, dst)
		if err != nil {
			return err
		}
		if reason := PortableReason(rel); reason != "" {
			fmt.Printf("     - %s (skipped: %s)\n", rel, reason)
			continue
		}
		if err := snapshotDotfile(home, rel, dst, false); err != nil {
			return fmt.Errorf("snapshot %s: %w", rel, err)
		}
	}
	return nil
}

func snapshotDotfile(home, rel, dst string, seedOnly bool) error {
	dest, err := os.Lstat(dst)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if dest != nil {
		if !dest.Mode().IsRegular() {
			return fmt.Errorf("expected a regular profile file at %s", dst)
		}
		if seedOnly {
			// A previous seed already captured this file. Preserve later edits.
			return nil
		}
	}
	src := filepath.Join(home, rel)
	source, err := os.Lstat(src)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Printf("     - %s (missing from home; skipped)\n", rel)
		return nil
	}
	if err != nil {
		return err
	}
	if source.Mode()&os.ModeSymlink != 0 {
		if !DotfileSymlinkPointsTo(src, dst) {
			fmt.Printf("     - %s (skipped: unmanaged symlink)\n", rel)
		}
		return nil
	}
	if !source.Mode().IsRegular() {
		return fmt.Errorf("expected a regular home file at %s", src)
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(src))
	if err != nil {
		return err
	}
	if parent != filepath.Dir(src) {
		fmt.Printf("     - %s (skipped: symlinked home directory)\n", rel)
		return nil
	}

	if dest != nil && os.SameFile(source, dest) {
		return nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if dest != nil && dest.Mode().Perm() == source.Mode().Perm() && dest.Size() == int64(len(data)) {
		current, err := os.ReadFile(dst)
		if err != nil {
			return err
		}
		if bytes.Equal(data, current) {
			return nil
		}
	}

	temp, err := stageDotfile(filepath.Dir(dst), data, source.Mode())
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	if err := checkDotfileUnchanged(src, source); err != nil {
		return err
	}
	if dest == nil {
		// Avoid overwriting a file another process created since enumeration.
		err = os.Link(temp, dst)
	} else {
		if err := checkDotfileUnchanged(dst, dest); err != nil {
			return err
		}
		err = os.Rename(temp, dst)
	}
	if err != nil {
		return err
	}
	fmt.Printf("     - %s\n", rel)
	return nil
}

// stageDotfile writes a complete regular file beside its intended destination.
// The caller chooses how to publish it and removes the temporary name.
func stageDotfile(dir string, data []byte, mode os.FileMode) (string, error) {
	file, err := os.CreateTemp(dir, ".machete-stage-*")
	if err != nil {
		return "", err
	}
	if _, err = file.Write(data); err == nil {
		err = file.Chmod(mode.Perm())
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}
