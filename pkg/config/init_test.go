package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestCreateDefaultConfigPreservesExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "casaos.conf")
	if err := createDefaultConfig(path, "initial"); err != nil {
		t.Fatal(err)
	}
	if err := createDefaultConfig(path, "replacement"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "initial" {
		t.Fatalf("configuration changed: %q, %v", b, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("unexpected permission mode: %o", info.Mode().Perm())
	}
}

func TestCreateDefaultConfigConcurrent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "casaos.conf")
	sample := strings.Repeat("sample configuration\n", 4096)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := createDefaultConfig(path, sample); err != nil {
				t.Error(err)
			}
			b, err := os.ReadFile(path)
			if err != nil || string(b) != sample {
				t.Error("configuration was missing or incomplete")
			}
		}()
	}
	wg.Wait()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "casaos.conf" {
		t.Fatal("temporary files were not cleaned up")
	}
}
