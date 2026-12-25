package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/model/notify"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// fileOperation is a request to copy or move files. fileOperationLock guards
// all fields but ctx and cancel.
type fileOperation struct {
	id     string
	data   model.FileOperate
	failed bool
	ctx    context.Context
	cancel context.CancelFunc
}

var (
	fileOperationLock    sync.Mutex
	fileOperations       []*fileOperation
	fileOperationRunning bool
	fileOperationSending bool
)

// AddFileOperation queues an operation. Operations run one after another.
func AddFileOperation(data model.FileOperate) {
	ctx, cancel := context.WithCancel(context.Background())
	operation := &fileOperation{id: uuid.NewString(), data: data, ctx: ctx, cancel: cancel}

	fileOperationLock.Lock()
	defer fileOperationLock.Unlock()

	fileOperations = append(fileOperations, operation)
	if !fileOperationRunning {
		fileOperationRunning = true
		go runFileOperations()
	}
	if !fileOperationSending {
		fileOperationSending = true
		go MyService.Notify().SendFileOperateNotify(false)
	}
}

// CancelFileOperation stops an operation and removes it from the queue. The id
// "0" stands for all operations.
func CancelFileOperation(id string) {
	fileOperationLock.Lock()
	defer fileOperationLock.Unlock()

	remaining := []*fileOperation{}
	for _, operation := range fileOperations {
		if id == "0" || operation.id == id {
			operation.cancel()
		} else {
			remaining = append(remaining, operation)
		}
	}
	fileOperations = remaining
}

// FileOperationTargets returns the paths that are being written.
func FileOperationTargets() map[string]bool {
	fileOperationLock.Lock()
	defer fileOperationLock.Unlock()

	targets := map[string]bool{}
	for _, operation := range fileOperations {
		for _, item := range operation.data.Item {
			targets[filepath.Join(operation.data.To, filepath.Base(item.From))] = true
		}
	}
	return targets
}

// takeFileOperationStatus returns the state of every operation and forgets the
// finished ones. If there is none and stop is set, the caller must stop sending.
func takeFileOperationStatus(stop bool) []notify.File {
	fileOperationLock.Lock()
	defer fileOperationLock.Unlock()

	if len(fileOperations) == 0 && stop {
		fileOperationSending = false
	}
	tasks := []notify.File{}
	remaining := []*fileOperation{}
	for _, operation := range fileOperations {
		data := operation.data
		task := notify.File{
			Id:            operation.id,
			ProcessedSize: data.ProcessedSize,
			TotalSize:     data.TotalSize,
			To:            data.To,
			Type:          data.Type,
			Finished:      data.Finished,
			Status:        "PROCESSING",
		}
		switch {
		case operation.failed:
			task.Status = "FAILED"
		case data.Finished:
			task.Status = "FINISHED"
		case data.ProcessedSize == 0:
			task.Status = "STARTING"
		}
		if !data.Finished {
			for _, item := range data.Item {
				if !item.Finished {
					task.ProcessingPath = item.From
					break
				}
			}
			remaining = append(remaining, operation)
		}
		tasks = append(tasks, task)
	}
	fileOperations = remaining
	return tasks
}

func runFileOperations() {
	for {
		operation := nextFileOperation()
		if operation == nil {
			return
		}
		done := make(chan struct{})
		go operation.trackProgress(done)
		operation.run()
		close(done)
	}
}

func nextFileOperation() *fileOperation {
	fileOperationLock.Lock()
	defer fileOperationLock.Unlock()

	for _, operation := range fileOperations {
		if !operation.data.Finished {
			return operation
		}
	}
	fileOperationRunning = false
	return nil
}

func (o *fileOperation) run() {
	defer o.cancel()

	failed := false
	for i, item := range o.data.Item {
		var err error
		switch o.data.Type {
		case "move":
			err = moveItem(o.ctx, item.From, o.data.To, o.data.Style)
		case "copy":
			err = file.CopyDir(o.ctx, item.From, o.data.To, o.data.Style)
		default:
			err = fmt.Errorf("unknown file operation %q", o.data.Type)
		}
		if o.ctx.Err() != nil {
			return
		}
		if err != nil {
			failed = true
			logger.Error("file operation failed", zap.Error(err), zap.String("type", o.data.Type), zap.String("from", item.From), zap.String("to", o.data.To))
		}

		fileOperationLock.Lock()
		o.data.Item[i].Finished = true
		if err == nil {
			o.setProcessed(i, item.Size)
		}
		fileOperationLock.Unlock()
	}

	fileOperationLock.Lock()
	o.failed = failed
	o.data.Finished = true
	fileOperationLock.Unlock()
}

// setProcessed must be called with fileOperationLock held.
func (o *fileOperation) setProcessed(i int, size int64) {
	o.data.Item[i].ProcessedSize = size
	o.data.ProcessedSize = 0
	for _, item := range o.data.Item {
		o.data.ProcessedSize += item.ProcessedSize
	}
}

// trackProgress measures how much of the current item has been written.
func (o *fileOperation) trackProgress(done <-chan struct{}) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
		}

		current := -1
		fileOperationLock.Lock()
		for i, item := range o.data.Item {
			if !item.Finished {
				current = i
				break
			}
		}
		fileOperationLock.Unlock()
		if current == -1 {
			return
		}

		size, err := file.GetFileOrDirSize(filepath.Join(o.data.To, filepath.Base(o.data.Item[current].From)))
		if err != nil {
			continue
		}
		fileOperationLock.Lock()
		if !o.data.Item[current].Finished {
			o.setProcessed(current, size)
		}
		fileOperationLock.Unlock()
	}
}

// moveItem moves the file or folder from into the folder to. The source, and
// whatever the move replaces, are only deleted once the move is complete.
func moveItem(ctx context.Context, from, to, style string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	target := filepath.Join(to, filepath.Base(from))
	if info.IsDir() && file.Contains(from, to) {
		return fmt.Errorf("cannot move %s into itself", from)
	}
	if HasMount(from) {
		return fmt.Errorf("something is mounted in %s", from)
	}

	targetInfo, err := os.Lstat(target)
	if err != nil {
		_, err := moveTo(ctx, from, to, target)
		return err
	}
	if os.SameFile(info, targetInfo) || style == "skip" {
		return nil
	}
	if targetInfo.IsDir() && file.Contains(target, from) {
		return fmt.Errorf("cannot replace %s, which contains %s", target, from)
	}
	if HasMount(target) {
		return fmt.Errorf("something is mounted in %s", target)
	}

	restore, discard, err := setAside(target)
	if err != nil {
		return err
	}
	moved, err := moveTo(ctx, from, to, target)
	if moved {
		return errors.Join(err, discard())
	}
	return errors.Join(err, restore())
}

// moveTo tells whether target is complete, which can be true even if deleting the
// source failed. Otherwise it removes the incomplete target.
func moveTo(ctx context.Context, from, to, target string) (moved bool, err error) {
	if err := os.Rename(from, target); err == nil {
		return true, nil
	}
	// It is on another disk.
	if err := file.CopyDir(ctx, from, to, "overwrite"); err != nil {
		return false, errors.Join(err, os.RemoveAll(target))
	}
	if err := os.RemoveAll(from); err != nil {
		return true, fmt.Errorf("copied, but the original could not be deleted: %w", err)
	}
	return true, nil
}

// setAside moves path into a temporary folder next to it.
func setAside(path string) (restore, discard func() error, err error) {
	dir, err := os.MkdirTemp(filepath.Dir(path), ".casaos-move-*")
	if err != nil {
		return nil, nil, err
	}
	aside := filepath.Join(dir, filepath.Base(path))
	if err := os.Rename(path, aside); err != nil {
		return nil, nil, errors.Join(err, os.Remove(dir))
	}
	restore = func() error {
		if err := os.Rename(aside, path); err != nil {
			return err
		}
		return os.Remove(dir)
	}
	discard = func() error { return os.RemoveAll(dir) }
	return restore, discard, nil
}
