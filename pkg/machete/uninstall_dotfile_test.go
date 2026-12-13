package machete

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewestDotfileBackup(t *testing.T) {
	home := filepath.Join(t.TempDir(), "settings[1]")
	prefix := home + ".bak."
	legacy := prefix + "20260424121212"
	// Treat the basename literally, and ignore unrelated suffixes and special entries.
	for _, path := range []string{legacy, prefix + "z-manual", prefix + "20269999000000", prefix + "20260424121213.1"} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(prefix+"20260425121212", 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := newestDotfileBackup(home); err != nil || got != legacy {
		t.Fatalf("legacy backup = %q, %v; want %q", got, err, legacy)
	}

	// A displaced symlink remains a valid backup even when its target is offline.
	recent := prefix + "20260424121212000000001"
	if err := os.Symlink("offline-volume", recent); err != nil {
		t.Fatal(err)
	}
	if got, err := newestDotfileBackup(home); err != nil || got != recent {
		t.Fatalf("newest backup = %q, %v; want %q", got, err, recent)
	}
}
