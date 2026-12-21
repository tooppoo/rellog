package rellog

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
)

type recordID string
type releaseID string
type decision string
type relation string

type record struct {
	SchemaVersion int                    `json:"schemaVersion"`
	ID            recordID               `json:"id"`
	Revision      uint64                 `json:"revision"`
	Intent        string                 `json:"intent"`
	Outcome       string                 `json:"outcome"`
	Sources       []string               `json:"sources,omitempty"`
	Evidence      []string               `json:"evidence,omitempty"`
	Relations     map[recordID]relation  `json:"relations,omitempty"`
	Releases      map[releaseID]decision `json:"releases,omitempty"`
}

var identifier = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,79}$")

func validRelease(id releaseID) bool {
	for segment := range strings.SplitSeq(string(id), "/") {
		if strings.TrimSpace(segment) == "" || segment == "." || segment == ".." || strings.ContainsAny(segment, "\r\n\x00") {
			return false
		}
	}
	return true
}

func parseRecord(data []byte) (record, string) {
	var r record
	if json.Unmarshal(data, &r, json.RejectUnknownMembers(true)) != nil {
		return r, "json"
	}
	// JSON null otherwise silently decodes to a Go zero value.
	d := jsontext.NewDecoder(bytes.NewReader(data))
	for {
		t, err := d.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil || t.Kind() == 'n' {
			return r, "json"
		}
	}
	switch {
	case r.SchemaVersion != 1:
		return r, "schemaVersion"
	case !identifier.MatchString(string(r.ID)):
		return r, "id"
	case r.Revision == 0:
		return r, "revision"
	case strings.TrimSpace(r.Intent) == "":
		return r, "intent"
	case strings.TrimSpace(r.Outcome) == "":
		return r, "outcome"
	case !validRefs(r.Sources):
		return r, "sources"
	case !validRefs(r.Evidence):
		return r, "evidence"
	}
	for id, k := range r.Relations {
		if id == r.ID || !identifier.MatchString(string(id)) || (k != "related" && k != "extends" && k != "withdraws" && k != "supersedes") {
			return r, "relations"
		}
	}
	for id, s := range r.Releases {
		if !validRelease(id) || (s != "included" && s != "excluded" && s != "pending") {
			return r, "releases"
		}
	}
	return r, ""
}

func validRefs(refs []string) bool {
	seen := map[string]bool{}
	for _, ref := range refs {
		if strings.TrimSpace(ref) == "" || seen[ref] {
			return false
		}
		seen[ref] = true
	}
	return true
}

type selection struct {
	Release    releaseID  `json:"release,omitempty"`
	State      string     `json:"state"`
	Records    []record   `json:"records"`
	Unresolved []recordID `json:"unresolved"`
	Conflicts  []recordID `json:"conflicts"`
}

func selectRecords(records map[recordID]record, release releaseID, source string) selection {
	s := selection{Release: release, State: "unrecorded"}
	missing := map[recordID]bool{}
	conflicts := map[recordID]bool{}
	for _, id := range slices.Sorted(maps.Keys(records)) {
		r := records[id]
		if source != "" && !slices.Contains(r.Sources, source) {
			continue
		}
		if release != "" && r.Releases[release] == "" {
			continue
		}
		s.State = "recorded"
		s.Records = append(s.Records, r)
		for target, kind := range r.Relations {
			other, ok := records[target]
			if !ok {
				missing[target] = true
				continue
			}
			if kind != "withdraws" && kind != "supersedes" {
				continue
			}
			for rid, d := range r.Releases {
				if (release == "" || rid == release) && d == "included" && other.Releases[rid] == "included" {
					conflicts[target] = true
				}
			}
		}
	}
	s.Conflicts = slices.Sorted(maps.Keys(conflicts))
	s.Unresolved = slices.Sorted(maps.Keys(missing))
	return s
}
