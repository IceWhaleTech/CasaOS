package file

import (
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
)

func TestReadLineFromEndRejectsDirectory(t *testing.T) {
	dir := t.TempDir()
	if runtime.GOOS == "linux" {
		// Prevent automatic GC from closing a leaked file before we inspect it.
		// This test must not run in parallel while changing the GC setting.
		previousGC := debug.SetGCPercent(-1)
		defer debug.SetGCPercent(previousGC)
	}

	reader, err := NewReadLineFromEnd(dir)
	if reader != nil {
		_ = reader.Close()
	}
	if err == nil || reader != nil {
		t.Fatal("expected directory to be rejected")
	}

	if runtime.GOOS != "linux" {
		return
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	const fdDir = "/proc/self/fd"
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		fdInfo, err := os.Stat(filepath.Join(fdDir, entry.Name()))
		if os.IsNotExist(err) {
			// The descriptor used by ReadDir may already have been closed.
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(info, fdInfo) {
			t.Fatalf("directory descriptor %s was not closed", entry.Name())
		}
	}
}
