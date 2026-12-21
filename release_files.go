package rellog

import (
	"errors"
	"os"
	"path/filepath"
)

const writeLock = ".rellog/write.lock"

// Serialize cooperating writers while reading the release scope and updating
// the shared CHANGELOG. Read-only operations never take a lock.
func lockStore() (func(), *diagnostic) {
	const path = writeLock
	err := os.Mkdir(path, 0700)
	if errors.Is(err, os.ErrExist) {
		return nil, &diagnostic{"WRITE_BUSY", "conflict", "Another writer holds the project write lock.", true, "Retry once the writer finishes. Remove a stale lock only after checking for active writers.", nil, path, ""}
	}
	if err != nil {
		return nil, ioFailure(path)
	}
	return func() { _ = os.Remove(path) }, nil
}

type artifact struct {
	path          string
	before, after []byte
	mode          os.FileMode
}

func (a *artifact) read() *diagnostic {
	for dir := filepath.Dir(a.path); dir != "."; dir = filepath.Dir(dir) {
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() {
			return ioFailure(dir)
		}
	}
	info, err := os.Lstat(a.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return ioFailure(a.path)
	}
	a.mode = info.Mode().Perm()
	a.before, err = os.ReadFile(a.path)
	if err != nil {
		return ioFailure(a.path)
	}
	return nil
}

func replaceFile(path string, data []byte) error {
	return replaceFileWithMode(path, data, nil)
}

func replaceFileWithMode(path string, data []byte, mode *os.FileMode) error {
	if data == nil {
		return os.Remove(path)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	info, statErr := os.Lstat(path)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	if info != nil && !info.Mode().IsRegular() {
		return errors.New("target is not a regular file")
	}
	stage := path + ".tmp"
	f, err := os.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(stage) }()
	if mode == nil && info != nil {
		existing := info.Mode().Perm()
		mode = &existing
	}
	if mode != nil {
		if err := f.Chmod(*mode); err != nil {
			_ = f.Close()
			return err
		}
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(stage, path)
}

func writeFailure(path string, err error) *diagnostic {
	var pathErr *os.PathError
	if errors.Is(err, os.ErrExist) && errors.As(err, &pathErr) && pathErr.Path == path+".tmp" {
		return &diagnostic{"WRITE_BUSY", "conflict", "Staging file already exists.", true, "Check for active writers, then resolve the staging file collision before retrying.", nil, pathErr.Path, ""}
	}
	return ioFailure(path)
}

func (p *report) apply(files []artifact, write func(string, []byte, *os.FileMode) error) *diagnostic {
	for i, a := range files {
		action := "modify"
		if a.after == nil {
			action = "delete"
		} else if a.before == nil {
			action = "create"
		}
		c := change{action, a.path, "planned"}
		if !p.DryRun {
			if err := write(a.path, a.after, nil); err != nil {
				problem := writeFailure(a.path, err)
				for j := i - 1; j >= 0; j-- {
					prev := files[j]
					p.FileChanges[j].State = "rolledBack"
					var mode *os.FileMode
					if prev.after == nil && prev.before != nil {
						mode = &prev.mode
					}
					restoreErr := write(prev.path, prev.before, mode)
					if restoreErr != nil {
						p.FileChanges[j].State = "rollbackFailed"
						problem.Code = "ROLLBACK_FAILED"
						problem.Category = "filesystem"
						problem.Message = "A file write and rollback failed."
						problem.Recovery = "Restore the affected release files from version control before retrying."
					}
				}
				return problem
			}
			c.State = "completed"
		}
		p.FileChanges = append(p.FileChanges, c)
	}
	return nil
}
