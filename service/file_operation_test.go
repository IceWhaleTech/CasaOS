package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	"github.com/moby/sys/mount"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func requireContent(t *testing.T, path, content string) {
	t.Helper()
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, content, string(got))
}

func requireEntries(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	got := []string{}
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	require.ElementsMatch(t, names, got)
}

func mountSmallDisk(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := mount.Mount("tmpfs", dir, "tmpfs", "size=1m"); err != nil {
		t.Skip("mounting needs root: ", err)
	}
	t.Cleanup(func() { _ = mount.Unmount(dir) })
	return dir
}

func TestMoveToFullDiskKeepsBothSides(t *testing.T) {
	disk := mountSmallDisk(t)
	from := filepath.Join(t.TempDir(), "photos")
	big := string(make([]byte, 3<<20))
	write(t, filepath.Join(from, "big"), big)
	write(t, filepath.Join(disk, "photos", "old"), "old")

	require.Error(t, moveItem(context.Background(), from, disk, ""))
	requireContent(t, filepath.Join(from, "big"), big)
	requireEntries(t, disk, "photos")
	requireEntries(t, filepath.Join(disk, "photos"), "old")
}

func TestMoveToAnotherDisk(t *testing.T) {
	disk := mountSmallDisk(t)
	from := filepath.Join(t.TempDir(), "photos")
	write(t, filepath.Join(from, "sub", "a"), "a")
	require.NoError(t, os.Symlink("sub", filepath.Join(from, "link")))
	require.NoError(t, os.Symlink("missing", filepath.Join(from, "broken")))

	require.NoError(t, moveItem(context.Background(), from, disk, ""))
	require.NoFileExists(t, from)
	requireContent(t, filepath.Join(disk, "photos", "sub", "a"), "a")
	target, err := os.Readlink(filepath.Join(disk, "photos", "link"))
	require.NoError(t, err)
	require.Equal(t, "sub", target)
	target, err = os.Readlink(filepath.Join(disk, "photos", "broken"))
	require.NoError(t, err)
	require.Equal(t, "missing", target)
}

func TestMoveReplacesOrSkipsExisting(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	from := filepath.Join(src, "a")
	write(t, from, "new")
	write(t, filepath.Join(dst, "a"), "old")

	require.NoError(t, moveItem(context.Background(), from, dst, "skip"))
	requireContent(t, from, "new")
	requireContent(t, filepath.Join(dst, "a"), "old")

	require.NoError(t, moveItem(context.Background(), from, dst, "overwrite"))
	require.NoFileExists(t, from)
	requireContent(t, filepath.Join(dst, "a"), "new")
	requireEntries(t, dst, "a")
}

func TestOperationsOnItselfKeepFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	folder := filepath.Join(dir, "folder")
	write(t, filepath.Join(folder, "a"), "a")
	write(t, filepath.Join(folder, "sub", "b"), "b")
	require.NoError(t, os.Symlink(folder, filepath.Join(dir, "alias")))

	require.NoError(t, file.CopyDir(ctx, filepath.Join(folder, "a"), folder, "overwrite"))
	require.NoError(t, moveItem(ctx, filepath.Join(folder, "a"), folder, "overwrite"))
	require.NoError(t, file.CopyDir(ctx, filepath.Join(folder, "a"), filepath.Join(dir, "alias"), "overwrite"))
	require.Error(t, moveItem(ctx, folder, folder, ""))
	require.Error(t, moveItem(ctx, folder, filepath.Join(folder, "sub"), ""))
	require.Error(t, moveItem(ctx, folder, filepath.Join(dir, "alias", "sub"), ""))
	require.Error(t, file.CopyDir(ctx, folder, filepath.Join(folder, "sub"), ""))

	requireContent(t, filepath.Join(folder, "a"), "a")
	requireContent(t, filepath.Join(folder, "sub", "b"), "b")
	requireEntries(t, filepath.Join(folder, "sub"), "b")
}

func TestMoveDoesNotReplaceItsParent(t *testing.T) {
	dir := t.TempDir()
	from := filepath.Join(dir, "a", "a")
	write(t, filepath.Join(from, "file"), "x")

	require.Error(t, moveItem(context.Background(), from, dir, "overwrite"))
	requireContent(t, filepath.Join(from, "file"), "x")
}

func TestHasMount(t *testing.T) {
	disk := mountSmallDisk(t)
	require.True(t, HasMount(disk))
	require.True(t, HasMount(filepath.Dir(disk)))
	require.False(t, HasMount(t.TempDir()))

	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(disk, link))
	require.False(t, HasMount(link))

	write(t, filepath.Join(disk, "a"), "a")
	require.Error(t, moveItem(context.Background(), filepath.Dir(disk), t.TempDir(), ""))
	requireContent(t, filepath.Join(disk, "a"), "a")
}

func TestFileOperationQueue(t *testing.T) {
	logger.LogInitConsoleOnly()
	fileOperationLock.Lock()
	fileOperationSending = true // the message bus is not available here
	fileOperationLock.Unlock()

	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "a"), "a")
	write(t, filepath.Join(src, "empty"), "")

	add := func(kind, name string) {
		AddFileOperation(model.FileOperate{Type: kind, To: dst, Item: []model.FileItem{{From: filepath.Join(src, name)}}})
	}
	add("copy", "missing")
	add("copy", "a")
	add("move", "empty")

	statuses := []string{}
	require.Eventually(t, func() bool {
		for _, task := range takeFileOperationStatus(false) {
			if task.Finished {
				statuses = append(statuses, task.Status)
			}
		}
		return len(statuses) == 3
	}, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, []string{"FAILED", "FINISHED", "FINISHED"}, statuses)
	requireEntries(t, src, "a")
	requireEntries(t, dst, "a", "empty")
	require.Empty(t, FileOperationTargets())
}

func TestCancelFileOperationKeepsSourceAndRunsNext(t *testing.T) {
	logger.LogInitConsoleOnly()
	fileOperationLock.Lock()
	fileOperationSending = true
	fileOperationLock.Unlock()

	disk := mountSmallDisk(t)
	src := t.TempDir()
	write(t, filepath.Join(src, "next"), "next")
	for _, name := range []string{"a", "b", "c", "d"} {
		write(t, filepath.Join(src, "many", name), name)
	}
	AddFileOperation(model.FileOperate{Type: "move", To: disk, Item: []model.FileItem{{From: filepath.Join(src, "many")}}})
	CancelFileOperation("0")
	AddFileOperation(model.FileOperate{Type: "copy", To: disk, Item: []model.FileItem{{From: filepath.Join(src, "next")}}})

	require.Eventually(t, func() bool {
		for _, task := range takeFileOperationStatus(false) {
			if task.Finished {
				return true
			}
		}
		return false
	}, 5*time.Second, 5*time.Millisecond)
	requireContent(t, filepath.Join(disk, "next"), "next")
	_, sourceErr := os.Stat(filepath.Join(src, "many", "d"))
	_, targetErr := os.Stat(filepath.Join(disk, "many", "d"))
	require.True(t, (sourceErr == nil) != (targetErr == nil), "the files must be in exactly one place")
}
