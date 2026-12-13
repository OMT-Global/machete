package machete

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Resolve parents, leaving the last entry (which may be a managed link)
// untouched. The dotfiles directory itself must belong to the selected profile.
func checkedDotfilePaths(dotfilesDir, rel string) (homePath, repoPath string, err error) {
	rel = filepath.Clean(rel)
	if !filepath.IsLocal(rel) || rel == "." {
		return "", "", fmt.Errorf("expected a relative dotfile path: %q", rel)
	}
	dotfilesDir = filepath.Clean(dotfilesDir)
	root, err := os.Lstat(dotfilesDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	if root != nil && !root.IsDir() {
		return "", "", fmt.Errorf("expected a profile directory at %s", dotfilesDir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	homePath, err = dotfileWithinRoot(home, rel)
	if err != nil {
		return "", "", err
	}
	repoPath, err = dotfileWithinRoot(dotfilesDir, rel)
	return homePath, repoPath, err
}

func dotfileWithinRoot(root, rel string) (string, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	root, err = resolveDotfileDir(absolute)
	if err != nil {
		return "", err
	}
	parent, err := resolveDotfileDir(filepath.Join(root, filepath.Dir(rel)))
	if err != nil {
		return "", err
	}
	within, err := filepath.Rel(root, parent)
	if err != nil || !filepath.IsLocal(within) {
		return "", fmt.Errorf("parent of %s resolves outside %s", rel, root)
	}
	return filepath.Join(parent, filepath.Base(rel)), nil
}

// A missing parent can be created by setup or track. Resolve its existing
// ancestors first so a missing suffix cannot conceal a redirected directory.
func resolveDotfileDir(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if !errors.Is(err, os.ErrNotExist) {
		return resolved, err
	}
	if _, statErr := os.Lstat(path); !errors.Is(statErr, os.ErrNotExist) {
		return "", err // A dangling symlink is not a missing directory.
	}
	parent, err := resolveDotfileDir(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}
