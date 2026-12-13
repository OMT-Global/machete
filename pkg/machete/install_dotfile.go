package machete

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// InstallDotfile links a home entry to the profile. An existing file or foreign
// symlink is backed up before replacement. An already-owned link is a no-op.
func InstallDotfile(dotfilesDir, rel string) (bool, error) {
	homeFile, repoFile, err := checkedDotfilePaths(dotfilesDir, rel)
	if err != nil {
		return false, err
	}
	source, err := os.Lstat(repoFile)
	if err != nil {
		return false, err
	}
	if !source.Mode().IsRegular() {
		return false, fmt.Errorf("expected a regular profile file at %s", repoFile)
	}
	existing, err := os.Lstat(homeFile)
	if errors.Is(err, os.ErrNotExist) {
		if err := MakeDirs(homeFile); err != nil {
			return false, err
		}
		err = os.Symlink(repoFile, homeFile)
		return err == nil, err
	}
	if err != nil {
		return false, err
	}
	if DotfileSymlinkPointsTo(homeFile, repoFile) {
		return false, nil
	}
	if !existing.Mode().IsRegular() && existing.Mode()&os.ModeSymlink == 0 {
		return false, fmt.Errorf("cannot replace %s: expected a regular file or symlink", homeFile)
	}
	if os.SameFile(existing, source) {
		return false, fmt.Errorf("home entry %s already aliases the profile file", homeFile)
	}

	// Stage the replacement beside the home entry. If backup or rename fails,
	// the original stays in place; there is no window with a missing home file.
	staging, err := os.MkdirTemp(filepath.Dir(homeFile), ".machete-link-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(staging)
	link := filepath.Join(staging, "link")
	if err := os.Symlink(repoFile, link); err != nil {
		return false, err
	}
	defer os.Remove(link)
	backup, err := backupDotfile(homeFile, existing)
	if err != nil {
		return false, err
	}
	current, err := os.Lstat(homeFile)
	if err != nil || !os.SameFile(current, existing) {
		return false, fmt.Errorf("home entry %s changed during setup; backup retained at %s", homeFile, backup)
	}
	if err := os.Rename(link, homeFile); err != nil {
		return false, fmt.Errorf("replace home entry (backup at %s): %w", backup, err)
	}
	return true, nil
}

func backupDotfile(path string, existing os.FileInfo) (string, error) {
	var target string
	var err error
	if existing.Mode()&os.ModeSymlink != 0 {
		target, err = os.Readlink(path)
		if err != nil {
			return "", err
		}
		current, err := os.Lstat(path)
		if err != nil || !os.SameFile(current, existing) {
			return "", fmt.Errorf("home symlink %s changed before backup", path)
		}
	}
	now := time.Now().UTC()
	for {
		stamp := now.Format("20060102150405") + fmt.Sprintf("%09d", now.Nanosecond())
		backup := path + ".bak." + stamp
		if target != "" {
			err = os.Symlink(target, backup)
		} else {
			err = os.Link(path, backup)
		}
		if errors.Is(err, os.ErrExist) {
			now = now.Add(time.Nanosecond)
			continue
		}
		if err != nil {
			return "", err
		}
		if existing.Mode().IsRegular() {
			saved, err := os.Lstat(backup)
			if err != nil {
				return "", err
			}
			if !os.SameFile(saved, existing) {
				// Another install replaced the source before Link. Do not leave
				// the newer entry looking like the latest restorable backup.
				if err := os.Remove(backup); err != nil {
					return "", err
				}
				return "", fmt.Errorf("home entry %s changed before backup", path)
			}
		}
		return backup, nil
	}
}

// TrackDotfile captures a regular home file and installs its managed link.
// Publishing via a hard link leaves an existing profile file intact on collision.
func TrackDotfile(dotfilesDir, rel string) error {
	homeFile, repoFile, err := checkedDotfilePaths(dotfilesDir, rel)
	if err != nil {
		return err
	}
	home, err := os.Lstat(homeFile)
	if err != nil {
		return err
	}
	if DotfileSymlinkPointsTo(homeFile, repoFile) {
		_, err := InstallDotfile(dotfilesDir, rel)
		return err
	}
	if !home.Mode().IsRegular() {
		return fmt.Errorf("expected a regular home file at %s", homeFile)
	}
	data, err := os.ReadFile(homeFile)
	if err != nil {
		return err
	}
	if err := MakeDirs(repoFile); err != nil {
		return err
	}
	if err := publishTrackedFile(repoFile, data, home.Mode()); err != nil {
		return err
	}
	current, err := os.Lstat(homeFile)
	if err != nil {
		return err
	}
	if !os.SameFile(home, current) || home.Size() != current.Size() ||
		home.Mode() != current.Mode() || !home.ModTime().Equal(current.ModTime()) {
		return fmt.Errorf("%s changed during capture; review both copies before retrying", homeFile)
	}
	_, err = InstallDotfile(dotfilesDir, rel)
	return err
}

func publishTrackedFile(path string, data []byte, mode os.FileMode) error {
	existing, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		temp, err := stageDotfile(filepath.Dir(path), data, mode)
		if err != nil {
			return err
		}
		defer os.Remove(temp)
		return os.Link(temp, path)
	}
	if err != nil {
		return err
	}
	if existing.Mode().IsRegular() && existing.Mode().Perm() == mode.Perm() {
		other, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Equal(data, other) {
			return nil
		}
	}
	return fmt.Errorf("conflicting profile file at %s; resolve it before tracking", path)
}
