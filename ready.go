package rellog

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type readyResult struct {
	Ready              bool            `json:"ready"`
	Release            releaseID       `json:"release"`
	Retention          retentionPolicy `json:"retention"`
	Records            []releaseEntry  `json:"records"`
	WithoutEvidence    []recordID      `json:"withoutEvidence"`
	UnverifiedEvidence []recordID      `json:"unverifiedEvidence"`
}

func checkWritePath(path string) *diagnostic {
	_, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return ioFailure(path)
	}
	return &diagnostic{"WRITE_BUSY", "conflict", "An active or interrupted write may affect readiness.", true, "Wait for the writer or inspect and recover interrupted work before retrying.", nil, path, ""}
}

func checkReadyWrites(a releaseArtifacts) *diagnostic {
	for _, path := range []string{writeLock, a.note.path + ".tmp", a.meta.path + ".tmp", a.log.path + ".tmp"} {
		if e := checkWritePath(path); e != nil {
			return e
		}
	}
	files, err := os.ReadDir(directory)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return ioFailure(directory)
	}
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".json.tmp") {
			return checkWritePath(filepath.Join(directory, f.Name()))
		}
	}
	return nil
}

func (p *report) ready(id releaseID) *diagnostic {
	if e := checkDirectory(); e != nil {
		return e
	}
	if e := checkWritePath(writeLock); e != nil {
		return e
	}
	records, e := loadRecords()
	if e != nil {
		return e
	}
	scope := selectRecords(records, id, "")
	artifacts, e := readRelease(id)
	if e != nil {
		return e
	}
	if e := checkReadyWrites(artifacts); e != nil {
		return e
	}
	var stored manifest
	if artifacts.meta.before == nil {
		// Report unrecorded or pending scope before a missing prepared artifact.
		if _, e := releaseSelection(scope, manifest{}); e != nil {
			return e
		}
	}
	stored, e = artifacts.validate(id)
	if e != nil {
		return e
	}
	current, e := releaseSelection(scope, stored)
	if e != nil {
		return e
	}
	if !slices.Equal(current.Manifest.Records, stored.Records) {
		return releaseConflict("RECORD_DRIFT", artifacts.meta.path, "Review the current release export and amend the managed note against the updated record selection.")
	}
	// Reconstruct the stored body using the same generation rules as prepare.
	// This also checks the shape of intentionally empty releases.
	note := normalizeLF(string(artifacts.note.before))
	header := "## " + string(id) + "\n"
	body := ""
	if note != header {
		var ok bool
		body, ok = strings.CutPrefix(note, header+"\n<!-- rellog:body:start -->\n")
		if !ok {
			return drift(artifacts.note.path)
		}
		body, ok = strings.CutSuffix(body, "\n<!-- rellog:body:end -->\n")
		if !ok {
			return drift(artifacts.note.path)
		}
	}
	rebuilt, e := current.withNote([]byte(body), artifacts.note.path)
	if e != nil || rebuilt.Note != note {
		return drift(artifacts.note.path)
	}
	if e := checkReadyWrites(artifacts); e != nil {
		return e
	}
	p.Result = readyResult{true, id, stored.policy(), stored.Records, current.WithoutEvidence, current.UnverifiedEvidence}
	return nil
}
