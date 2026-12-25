package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/assert"
)

func TestReleaseMountPointsKeepsFilesItCannotUnmount(t *testing.T) {
	base := filepath.Join(t.TempDir(), "192.0.2.10")
	busy := filepath.Join(base, "busy")
	assert.NilError(t, os.MkdirAll(busy, 0o755))
	assert.NilError(t, os.Mkdir(filepath.Join(base, "free"), 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(busy, "photo.jpg"), []byte("x"), 0o644))

	err := ReleaseMountPoints(base, func(path string) error {
		if path == busy {
			return errors.New("device or resource busy")
		}
		return nil
	})

	assert.ErrorContains(t, err, "resource busy")
	_, err = os.Stat(filepath.Join(busy, "photo.jpg"))
	assert.NilError(t, err)
	_, err = os.Stat(filepath.Join(base, "free"))
	assert.Assert(t, os.IsNotExist(err))
}

func TestReleaseMountPointsKeepsLocalFiles(t *testing.T) {
	base := filepath.Join(t.TempDir(), "192.0.2.10")
	assert.NilError(t, os.MkdirAll(filepath.Join(base, "share"), 0o755))
	local := filepath.Join(base, "share", "written-while-offline.txt")
	assert.NilError(t, os.WriteFile(local, []byte("x"), 0o644))

	assert.NilError(t, ReleaseMountPoints(base, func(string) error { return nil }))
	_, err := os.Stat(local)
	assert.NilError(t, err)
	assert.NilError(t, ReleaseMountPoints(filepath.Join(base, "missing"), nil))
}
