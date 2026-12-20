package rellog

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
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
		p := prepare(true)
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
