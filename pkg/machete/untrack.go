package machete

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// UntrackDotfile leaves the home file usable before removing the repository entry.
func UntrackDotfile(dotfilesDir, rel string) error {
	homeFile, repoFile, err := checkedDotfilePaths(dotfilesDir, rel)
	if err != nil {
		return err
	}
	source, err := os.Lstat(repoFile)
	if err != nil {
		return err
	}
	if !source.Mode().IsRegular() {
		return fmt.Errorf("expected a regular file at %s", repoFile)
	}

	// Follow the home link first. If it is missing or broken, the repository may
	// hold the only usable copy.
	dest, err := os.Stat(homeFile)
	if err != nil {
		return fmt.Errorf("inspect home file (repository copy retained): %w", err)
	}
	if !dest.Mode().IsRegular() {
		return fmt.Errorf("expected a regular file or link to one at %s", homeFile)
	}
	if !os.SameFile(source, dest) {
		// An independent home file or link is already in place.
		return os.Remove(repoFile)
	}
	link, err := os.Lstat(homeFile)
	if err != nil {
		return err
	}
	if link.Mode()&os.ModeSymlink == 0 || !DotfileSymlinkPointsTo(homeFile, repoFile) {
		return fmt.Errorf("%s aliases the repository file without a managed symlink; repository copy retained", homeFile)
	}

	// On one filesystem rename replaces the link atomically and preserves the
	// original inode, including open writers, metadata, and permissions.
	if err := os.Rename(repoFile, homeFile); !errors.Is(err, syscall.EXDEV) {
		return err
	}
	return moveDotfileAcrossDevices(repoFile, homeFile, source, link)
}

func moveDotfileAcrossDevices(repoFile, homeFile string, source, link os.FileInfo) error {
	in, err := os.Open(repoFile)
	if err != nil {
		return err
	}
	defer in.Close()

	temp, err := os.CreateTemp(filepath.Dir(homeFile), ".machete-untrack-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := io.Copy(temp, in); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Chmod(source.Mode().Perm()); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}

	// An editor or another untrack may have replaced either entry during the copy.
	if err := checkDotfileUnchanged(repoFile, source); err != nil {
		return err
	}
	currentLink, err := os.Lstat(homeFile)
	if err != nil {
		return err
	}
	if !os.SameFile(link, currentLink) {
		return fmt.Errorf("%s changed while copying; retry untrack", homeFile)
	}
	if err := os.Rename(temp.Name(), homeFile); err != nil {
		return err
	}
	if err := checkDotfileUnchanged(repoFile, source); err != nil {
		return err
	}
	return os.Remove(repoFile)
}

func checkDotfileUnchanged(path string, original os.FileInfo) error {
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(original, current) || original.Size() != current.Size() ||
		original.Mode() != current.Mode() || !original.ModTime().Equal(current.ModTime()) {
		return fmt.Errorf("%s changed during the operation; inspect both files before retrying", path)
	}
	return nil
}
