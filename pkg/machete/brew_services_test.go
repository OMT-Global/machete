package machete

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBrewServicesRestoreSelectedBinary(t *testing.T) {
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	t.Setenv("CALLS", calls)
	t.Setenv("PATH", t.TempDir())
	list := filepath.Join(dir, "brew-services.txt")
	if err := os.WriteFile(list, []byte("- alpha\nunknown\n# skip\nbeta\n"), 0600); err != nil {
		t.Fatal(err)
	}
	brew := filepath.Join(dir, "selected brew")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$CALLS\"\n[ \"$3\" != unknown ]\n"
	if err := os.WriteFile(brew, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err := BrewServicesRestoreWithBin(list, brew); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	const want = "services start alpha\nservices start unknown\nservices start beta\n"
	if string(got) != want {
		t.Fatalf("service calls: got %q, want %q", got, want)
	}
}
