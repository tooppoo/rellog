package rellog

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"testing"
)

func TestReleaseProjection(t *testing.T) {
	t.Chdir(t.TempDir())
	rng := rand.New(rand.NewPCG(50, 3))
	r := record{SchemaVersion: 1, ID: "change", Revision: 1, Intent: "original intent", Outcome: "actual result", Releases: map[releaseID]decision{"v1": "included"}}
	saveRecord := func(create bool) {
		t.Helper()
		if _, e := save(r, create, false); e != nil {
			t.Fatal(e)
		}
	}
	prepare := func(amend bool) report {
		t.Helper()
		if err := os.WriteFile("draft", []byte("## Details\n\nDraft\n"), 0600); err != nil {
			t.Fatal(err)
		}
		var p report
		if e := p.release("v1", "draft", amend); e != nil {
			t.Fatal(e)
		}
		return p
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	saveRecord(true)
	prepare(false)
	notePath, metaPath := ".rellog/release-notes/v1.md", ".rellog/releases/v1.json"
	note, log, meta := read(notePath), read(changelog), read(metaPath)
	for i := 0; i < 100; i++ {
		r.Revision++
		// Alternate between unrelated release decisions and release-relevant changes.
		other := releaseID(fmt.Sprintf("other/%d", rng.IntN(20)))
		r.Releases[other] = []decision{"pending", "included", "excluded"}[rng.IntN(3)]
		changed := i%4 == 0
		if changed {
			r.Outcome = fmt.Sprintf("result %d", i)
		}
		saveRecord(false)
		problem := new(report).ready("v1")
		if changed {
			if problem == nil || problem.Code != "RECORD_DRIFT" {
				t.Fatalf("step %d: expected record drift, got %+v", i, problem)
			}
		} else if problem != nil {
			t.Fatalf("step %d: unrelated release changed readiness: %+v", i, problem)
		}
		p := prepare(true)
		if problem := new(report).ready("v1"); problem != nil {
			t.Fatalf("step %d: amendment did not restore readiness: %+v", i, problem)
		}
		current := read(metaPath)
		if changed {
			if bytes.Equal(meta, current) || len(p.FileChanges) != 1 || p.FileChanges[0].Path != metaPath {
				t.Fatalf("step %d failed to update only manifest: %+v", i, p)
			}
		} else if !bytes.Equal(meta, current) || len(p.FileChanges) != 0 {
			t.Fatalf("step %d unrelated change modified release: %+v", i, p)
		}
		if !bytes.Equal(note, read(notePath)) || !bytes.Equal(log, read(changelog)) {
			t.Fatalf("step %d note changed", i)
		}
		var m manifest
		if err := json.Unmarshal(current, &m); err != nil || m.Release != "v1" || len(m.Records) != 1 || m.Records[0].ID != "change" || m.Records[0].Decision != "included" {
			t.Fatalf("step %d manifest: %s", i, current)
		}
		meta = current
	}
}

func TestRollbackFailureReportsActualState(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("old", []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	files := []artifact{
		{path: "old", before: []byte("before"), after: []byte("after")},
		{path: "new", after: []byte("created")},
		{path: "fail", after: []byte("unwritable")},
	}
	var p report
	e := p.apply(files, func(path string, data []byte) error {
		if path == "fail" || (path == "old" && string(data) == "before") {
			return errors.New("simulated filesystem failure")
		}
		return replaceFile(path, data)
	})
	if e == nil || e.Code != "ROLLBACK_FAILED" || len(p.FileChanges) != 2 || p.FileChanges[0].State != "rollbackFailed" || p.FileChanges[1].State != "rolledBack" {
		t.Fatalf("diagnostic=%+v changes=%+v", e, p.FileChanges)
	}
	got, err := os.ReadFile("old")
	if err != nil || string(got) != "after" {
		t.Fatalf("old: %q %v", got, err)
	}
	for _, path := range []string{"new", "fail"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s unexpectedly exists", path)
		}
	}
}

func TestPrepareAndAmendPreservePreamble(t *testing.T) {
	// Vary the preamble and the presence of a historical section. The
	// amendment must change only the new release body.
	for i, prefix := range []string{"# Changelog\n\nPreface\n\n", "Preface\n\n", "\ufeff# Changelog\n\nPreface\n\n", "<!-- comment -->\n# Changelog\n\nPreface\n\n", "# Changelog\n\nFormat:\n\n```md\n## VERSION\n```\n\n", "# Changelog\n\n<!-- example\n## VERSION\n-->\n\n", "# Changelog\n\n~~~~md\n~~~\n## VERSION\n~~~~\n\n", "\ufeff"} {
		for _, history := range []string{"", "## v1\n\nOld\n"} {
			t.Run(fmt.Sprintf("%d/history_%t", i, history != ""), func(t *testing.T) {
				t.Chdir(t.TempDir())
				r := record{SchemaVersion: 1, ID: "change", Revision: 1, Intent: "review", Outcome: "new", Releases: map[releaseID]decision{"v2": "included"}}
				if _, e := save(r, true, false); e != nil {
					t.Fatal(e)
				}
				if err := os.WriteFile(changelog, []byte(prefix+history), 0600); err != nil {
					t.Fatal(err)
				}
				for _, body := range []string{"first", "revised"} {
					if err := os.WriteFile("draft", []byte(body), 0600); err != nil {
						t.Fatal(err)
					}
					if e := new(report).release("v2", "draft", body == "revised"); e != nil {
						t.Fatal(e)
					}
					note, err := os.ReadFile(".rellog/release-notes/v2.md")
					if err != nil {
						t.Fatal(err)
					}
					log, err := os.ReadFile(changelog)
					if err != nil {
						t.Fatal(err)
					}
					want := prefix + string(note)
					if history != "" {
						want += "\n" + history
					}
					if string(log) != want || !bytes.Contains(note, []byte(body)) {
						t.Fatalf("want %q, got %q", want, log)
					}
				}
			})
		}
	}
}

func TestManagedFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file permissions")
	}
	t.Chdir(t.TempDir())
	reference, err := os.OpenFile("reference", os.O_CREATE|os.O_WRONLY, 0666)
	if err != nil {
		t.Fatal(err)
	}
	if err := reference.Close(); err != nil {
		t.Fatal(err)
	}
	mode := func(path string) os.FileMode {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Mode().Perm()
	}
	r := record{SchemaVersion: 1, ID: "change", Revision: 1, Intent: "review", Outcome: "new", Releases: map[releaseID]decision{"v2": "included"}}
	if _, e := save(r, true, false); e != nil {
		t.Fatal(e)
	}
	if err := os.WriteFile("draft", []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := new(report).release("v2", "draft", false); e != nil {
		t.Fatal(e)
	}
	paths := []string{recordPath(r.ID), changelog, ".rellog/release-notes/v2.md", ".rellog/releases/v2.json"}
	for _, path := range paths {
		if mode(path) != mode("reference") {
			t.Fatalf("%s mode %o, want %o", path, mode(path), mode("reference"))
		}
		if err := os.Chmod(path, 0660); err != nil {
			t.Fatal(err)
		}
	}
	r.Revision++
	r.Outcome = "revised"
	if _, e := save(r, false, false); e != nil {
		t.Fatal(e)
	}
	if err := os.WriteFile("draft", []byte("revised"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := new(report).release("v2", "draft", true); e != nil {
		t.Fatal(e)
	}
	for _, path := range paths {
		if mode(path) != 0660 {
			t.Fatalf("%s mode %o, want 0660", path, mode(path))
		}
	}
}

// An internally consistent hash cannot make an invalid note shape ready.
func TestReadyRejectsInvalidNoteStructure(t *testing.T) {
	t.Chdir(t.TempDir())
	r := record{SchemaVersion: 1, ID: "change", Revision: 1, Intent: "review", Outcome: "new", Releases: map[releaseID]decision{"v2": "included"}}
	if _, e := save(r, true, false); e != nil {
		t.Fatal(e)
	}
	if err := os.WriteFile("draft", []byte("reviewed"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := new(report).release("v2", "draft", false); e != nil {
		t.Fatal(e)
	}
	metaPath := ".rellog/releases/v2.json"
	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	for _, note := range []string{"## v2\n", "## v2\n\nUnmarked text\n", "## v2\n\n<!-- rellog:body:start -->\n \n<!-- rellog:body:end -->\n"} {
		m.NoteSHA256 = digest([]byte(note))
		meta, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		for path, body := range map[string][]byte{metaPath: meta, ".rellog/release-notes/v2.md": []byte(note), changelog: []byte(note)} {
			if err := os.WriteFile(path, body, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if e := new(report).ready("v2"); e == nil || e.Code != "RELEASE_DRIFT" {
			t.Fatalf("invalid note %q: %+v", note, e)
		}
	}
}
