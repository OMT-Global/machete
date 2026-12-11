package machete

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// UninstallDotfile previews or removes a profile-owned link and restores its newest backup.
func UninstallDotfile(dotfilesDir, rel string, apply bool) (string, error) {
	home, repoFile, err := checkedDotfilePaths(dotfilesDir, rel)
	if err != nil {
		return "", err
	}
	link, err := os.Lstat(home)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Sprintf("Skipping %s (home entry missing)", rel), nil
	}
	if err != nil {
		return "", err
	}
	if link.Mode()&os.ModeSymlink == 0 || !DotfileSymlinkPointsTo(home, repoFile) {
		return fmt.Sprintf("Skipping %s (unmanaged home entry)", rel), nil
	}
	backup, err := newestDotfileBackup(home)
	if err != nil {
		return "", err
	}
	if !apply {
		plan := fmt.Sprintf("Would remove managed symlink %s", rel)
		if backup != "" {
			plan += fmt.Sprintf("\nWould restore backup %s from %s", rel, backup)
		}
		return plan, nil
	}

	// A second uninstall or an editor may have replaced the link during discovery.
	current, err := os.Lstat(home)
	if err != nil {
		return "", err
	}
	if !os.SameFile(link, current) {
		return "", fmt.Errorf("home entry changed during uninstall: %s", home)
	}
	if backup != "" {
		// Both paths are in the same directory. A failed rename leaves the link intact.
		if err := os.Rename(backup, home); err != nil {
			return "", err
		}
		return fmt.Sprintf("Restored backup %s from %s", rel, backup), nil
	}
	if err := os.Remove(home); err != nil {
		return "", err
	}
	return fmt.Sprintf("Removed managed symlink %s", rel), nil
}

func newestDotfileBackup(home string) (string, error) {
	dir := filepath.Dir(home)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	prefix := filepath.Base(home) + ".bak."
	// ReadDir returns names in ascending order. Both timestamp formats sort by date.
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		stamp, ok := strings.CutPrefix(entry.Name(), prefix)
		if !ok || !entry.Type().IsRegular() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		const layout = "20060102150405"
		parseLayout := layout
		if len(stamp) == len(layout)+9 {
			parseLayout += ".000000000"
			stamp = stamp[:len(layout)] + "." + stamp[len(layout):]
		} else if len(stamp) != len(layout) {
			continue
		}
		if _, err := time.Parse(parseLayout, stamp); err == nil {
			return filepath.Join(dir, entry.Name()), nil
		}
	}
	return "", nil
}
