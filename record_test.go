package rellog

import (
	"encoding/json/v2"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

const base = `"schemaVersion":1,"id":"test","revision":1,"intent":"safer writes","outcome":"atomic rename"`

func TestInvalidDocuments(t *testing.T) {
	for _, tc := range []struct{ data, field string }{
		{"{}", "schemaVersion"},
		{`{"schemaVersion":1,"id":"../escape"}`, "id"},
		{`{"schemaVersion":1,"id":"test"}`, "revision"},
		{`{"schemaVersion":1,"id":"test","revision":1,"intent":" "}`, "intent"},
		{`{"schemaVersion":1,"id":"test","revision":1,"intent":"goal"}`, "outcome"},
		{`{` + base + `,"sources":["x","x"]}`, "sources"},
		{`{` + base + `,"evidence":[" "]}`, "evidence"},
		{`{` + base + `,"relations":{"test":"related"}}`, "relations"},
		{`{` + base + `,"relations":{"other":"unknown"}}`, "relations"},
		{`{` + base + `,"releases":{"v":"released"}}`, "releases"},
		{`{` + base + `,"releases":{"x/../y":"pending"}}`, "releases"},
		{`{` + base + `,"releases":{"v":"included","v":"excluded"}}`, "json"},
		{`{` + base + `,"evidence":null}`, "json"},
		{`{` + base + `,"Intent":"ambiguous"}`, "json"},
		{`{` + base + `}{}`, "json"},
	} {
		if _, field := parseRecord([]byte(tc.data)); field != tc.field {
			t.Errorf("%s: got %q, want %q", tc.data, field, tc.field)
		}
	}
}

// For any sequence of proposed revisions, only a successor or an identical
// retry can succeed. Rejections and retries preserve the exact stored bytes.
func TestRevisionSequences(t *testing.T) {
	t.Chdir(t.TempDir())
	rng := rand.New(rand.NewPCG(50, 1))
	var revision int
	var previous []byte
	for i := 0; i < 200; i++ {
		next := revision + rng.IntN(5) - 2
		if i == 0 {
			next = 1
		}
		retry := i > 0 && i%5 == 0
		data := fmt.Appendf(nil, `{"schemaVersion":1,"id":"a","intent":"test","revision":%d,"outcome":"step %d"}`, next, i)
		if retry {
			data = previous
		}
		if err := os.WriteFile("input", data, 0600); err != nil {
			t.Fatal(err)
		}
		op := "update"
		if i == 0 {
			op = "create"
		}
		var p report
		e := p.run(op, []string{"input"}, "")
		changed := !retry && next == revision+1
		if (e == nil) != (changed || retry) || (len(p.FileChanges) > 0) != changed {
			t.Fatalf("step %d revision %d -> %d: %+v", i, revision, next, e)
		}
		actual, err := os.ReadFile(".rellog/records/a.json")
		if err != nil {
			t.Fatal(err)
		}
		if changed {
			revision = next
			var got struct {
				Revision int    `json:"revision"`
				Outcome  string `json:"outcome"`
			}
			if json.Unmarshal(actual, &got) != nil || got.Revision != next || got.Outcome != fmt.Sprintf("step %d", i) {
				t.Fatalf("step %d: %s", i, actual)
			}
		} else if !slices.Equal(previous, actual) {
			t.Fatalf("unexpected mutation at step %d", i)
		}
		previous = actual
	}
}

func TestSelection(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, doc := range []string{
		`{"schemaVersion":1,"id":"b","revision":1,"intent":"replace","outcome":"new","sources":["issue:50"],"evidence":["run:7"],"relations":{"a":"supersedes"},"releases":{"v":"included"}}`,
		`{"schemaVersion":1,"id":"a","revision":1,"intent":"initial","outcome":"old","releases":{"v":"excluded","previous":"included"}}`,
		`{` + base + `,"releases":{"previous":"pending"}}`,
	} {
		if err := os.WriteFile("input", []byte(doc), 0600); err != nil {
			t.Fatal(err)
		}
		if e := new(report).run("create", []string{"input"}, ""); e != nil {
			t.Fatal(e)
		}
	}
	var p report
	if e := p.run("export", []string{"v"}, ""); e != nil {
		t.Fatal(e)
	}
	s := p.Result.(selection)
	if len(s.Records) != 2 || len(s.Unresolved) != 0 {
		t.Fatal(s)
	}
	a, b := s.Records[0], s.Records[1]
	if a.ID != "a" || a.Releases["v"] != "excluded" || b.ID != "b" || b.Relations["a"] != "supersedes" || b.Evidence[0] != "run:7" || b.Sources[0] != "issue:50" {
		t.Fatal(s)
	}
}

// Every source query returns exactly its associated IDs in ascending order,
// regardless of insertion order, shared evidence or similarly named sources.
func TestSourceLookup(t *testing.T) {
	t.Chdir(t.TempDir())
	refs := []string{"issue:5", "issue:50", "pr:5", "commit:abc", "commit:ABC", "pr:https://example.org/p/5", "ticket-7"}
	rng := rand.New(rand.NewPCG(50, 2))
	want := make(map[string][]recordID)
	for i := 63; i >= 0; i-- {
		id := recordID(fmt.Sprintf("item-%02d", i))
		var sources []string
		for _, ref := range refs {
			if rng.IntN(3) == 0 {
				sources = append(sources, ref)
				want[ref] = append(want[ref], id)
			}
		}
		data, err := json.Marshal(map[string]any{"schemaVersion": 1, "revision": 1, "id": id, "intent": "test", "outcome": "done", "sources": sources, "evidence": refs})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("input", data, 0600); err != nil {
			t.Fatal(err)
		}
		if e := new(report).run("create", []string{"input"}, ""); e != nil {
			t.Fatal(e)
		}
	}
	for _, ref := range append(refs, "issue:", "abc", "missing") {
		var p report
		if e := p.run("list", nil, ref); e != nil {
			t.Fatal(e)
		}
		var got []recordID
		for _, r := range p.Result.(selection).Records {
			got = append(got, r.ID)
		}
		slices.Sort(want[ref])
		if !slices.Equal(got, want[ref]) {
			t.Errorf("%q: got %v, want %v", ref, got, want[ref])
		}
	}
}
