package rellog

import (
	"errors"
	"os"
	"path/filepath"
)

// Serialize cooperating writers while reading the release scope and updating
// the shared CHANGELOG. Read-only operations never take a lock.
func lockStore() (func(), *diagnostic) {
	const path = ".rellog/write.lock"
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
	a.before, err = os.ReadFile(a.path)
	if err != nil {
		return ioFailure(a.path)
	}
	return nil
}

func replaceFile(path string, data []byte) error {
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
	f, err := os.CreateTemp(dir, ".rellog-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if info != nil {
		if err := f.Chmod(info.Mode().Perm()); err != nil {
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
	return os.Rename(f.Name(), path)
}

func (p *report) apply(files []artifact, write func(string, []byte) error) *diagnostic {
	for i, a := range files {
		action := "modify"
		if a.before == nil {
			action = "create"
		}
		c := change{action, a.path, "planned"}
		if !p.DryRun {
			if write(a.path, a.after) != nil {
				problem := ioFailure(a.path)
				for j := i - 1; j >= 0; j-- {
					prev := files[j]
					p.FileChanges[j].State = "rolledBack"
					if write(prev.path, prev.before) != nil {
						p.FileChanges[j].State = "rollbackFailed"
						problem.Code = "ROLLBACK_FAILED"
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
