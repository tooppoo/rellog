package rellog

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const directory = ".rellog/records"

func recordPath(id recordID) string { return filepath.Join(directory, string(id)+".json") }

func readInput(path string) ([]byte, *diagnostic) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		info, statErr := os.Lstat(path)
		if statErr != nil || !info.Mode().IsRegular() {
			return nil, ioFailure(path)
		}
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, ioFailure(path)
	}
	return data, nil
}

func readRecord(path string) (record, *diagnostic) {
	data, e := readInput(path)
	if e != nil {
		return record{}, e
	}
	r, field := parseRecord(data)
	if field != "" {
		return record{}, invalid(path, field)
	}
	return r, nil
}

// Never follow a symlink in the managed storage hierarchy.
func checkDirectory() *diagnostic {
	for _, path := range []string{".rellog", directory} {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil || !info.IsDir() {
			return ioFailure(path)
		}
	}
	return nil
}

func loadRecords() (map[recordID]record, *diagnostic) {
	records := map[recordID]record{}
	if e := checkDirectory(); e != nil {
		return nil, e
	}
	files, err := os.ReadDir(directory)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, ioFailure(directory)
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		path := filepath.Join(directory, f.Name())
		r, e := readRecord(path)
		if e != nil {
			return nil, e
		}
		if path != recordPath(r.ID) {
			return nil, invalid(path, "id")
		}
		records[r.ID] = r
	}
	return records, nil
}

func encodeRecord(r record) []byte {
	data, _ := json.Marshal(r, json.Deterministic(true), jsontext.WithIndent("  "))
	return append(data, '\n')
}

// Plan twice so a concurrent writer cannot invalidate the revision check
// between validation and acquisition of the exclusive staging file.
func plan(r record, create bool) (string, *diagnostic) {
	path := recordPath(r.ID)
	_, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if !create {
			return "", conflict(path, "RECORD_MISSING", "Create the record first.")
		}
		if r.Revision != 1 {
			return "", invalid(path, "revision")
		}
		return "create", nil
	}
	old, e := readRecord(path)
	if e != nil {
		return "", e
	}
	if old.ID != r.ID {
		return "", invalid(path, "id")
	}
	if bytes.Equal(encodeRecord(old), encodeRecord(r)) {
		return "", nil
	}
	if create {
		return "", conflict(path, "RECORD_EXISTS", "Use update with the next revision.")
	}
	if r.Revision != old.Revision+1 {
		return "", conflict(path, "REVISION_CONFLICT", "Read the latest revision, merge your changes and increment it once.")
	}
	return "modify", nil
}

func save(r record, create, dry bool) (string, *diagnostic) {
	if e := checkDirectory(); e != nil {
		return "", e
	}
	action, e := plan(r, create)
	if e != nil || action == "" || dry {
		return action, e
	}
	if os.MkdirAll(directory, 0755) != nil {
		return "", ioFailure(directory)
	}
	unlock, problem := lockStore()
	if problem != nil {
		return "", problem
	}
	defer unlock()
	path := recordPath(r.ID)
	stage := path + ".tmp"
	f, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return "", conflict(stage, "WRITE_BUSY", "Retry after the writer finishes. Remove a stale staging file only after checking for active writers.")
	}
	if err != nil {
		return "", ioFailure(stage)
	}
	defer func() { _ = os.Remove(stage) }()
	_, err = f.Write(encodeRecord(r))
	if f.Close() != nil || err != nil {
		return "", ioFailure(stage)
	}
	action, e = plan(r, create)
	if e != nil || action == "" {
		return "", e
	}
	if os.Rename(stage, path) != nil {
		return "", ioFailure(path)
	}
	return action, nil
}
