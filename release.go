package rellog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type releaseEntry struct {
	ID          recordID `json:"id"`
	Decision    decision `json:"decision"`
	SHA256      string   `json:"sha256"`
	Consumed    bool     `json:"consumed,omitzero"`
	HadEvidence bool     `json:"hadEvidence,omitzero"`
}

type manifest struct {
	SchemaVersion int             `json:"schemaVersion"`
	Release       releaseID       `json:"release"`
	Records       []releaseEntry  `json:"records"`
	NoteSHA256    string          `json:"noteSHA256"`
	Retention     retentionPolicy `json:"retention,omitempty"`
}

type releaseResult struct {
	Manifest           manifest   `json:"manifest"`
	Note               string     `json:"note"`
	WithoutEvidence    []recordID `json:"withoutEvidence"`
	UnverifiedEvidence []recordID `json:"unverifiedEvidence"`
}

func digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// Release IDs become file paths here. Keep the logical slash separator and
// reject ambiguous or nonportable path characters before constructing paths.
func validReleasePath(id releaseID) bool {
	value := string(id)
	if !validRelease(id) || !utf8.ValidString(value) || !filepath.IsLocal(value) || strings.ContainsAny(value, `\:*?"<>|`) {
		return false
	}
	for part := range strings.SplitSeq(value, "/") {
		if strings.TrimSpace(part) != part || strings.HasSuffix(part, ".") || strings.ContainsFunc(part, unicode.IsControl) {
			return false
		}
	}
	return true
}

func releaseConflict(code, path, recovery string) *diagnostic {
	return &diagnostic{code, "conflict", "Release state does not satisfy the requested operation.", true, recovery, nil, path, ""}
}

func (s selection) validateRelations() *diagnostic {
	if len(s.Unresolved) > 0 {
		return &diagnostic{"UNRESOLVED_RELATION", "input", "Missing relation target.", true, "Add the target or correct the relation.", nil, recordPath(s.Unresolved[0]), "relations"}
	}
	if len(s.Conflicts) > 0 {
		return &diagnostic{"RELEASE_CONFLICT", "input", "An included record was withdrawn or superseded in the same release.", true, "Review the relation and explicitly exclude the obsolete record for that release.", nil, recordPath(s.Conflicts[0]), "releases"}
	}
	return nil
}

// Previously consumed entries are the retained release baseline. Live entries
// override them when a record has been restored into this release's scope.
func releaseSelection(s selection, prior manifest) (releaseResult, *diagnostic) {
	result := releaseResult{Manifest: manifest{SchemaVersion: 1, Release: s.Release, Retention: prior.policy()}}
	if e := s.validateRelations(); e != nil {
		return result, e
	}
	entries := map[recordID]releaseEntry{}
	evidence := map[recordID]bool{}
	for _, entry := range prior.Records {
		if entry.Consumed {
			entries[entry.ID] = entry
			evidence[entry.ID] = entry.HadEvidence
		}
	}
	for _, r := range s.Records {
		d := r.Releases[s.Release]
		if d == "pending" {
			return result, releaseConflict("PENDING", recordPath(r.ID), "Decide whether to include or exclude this record.")
		}
		evidence[r.ID] = len(r.Evidence) > 0
		// Other release assignments and revision bumps do not change this release.
		r.Revision = 0
		r.Releases = map[releaseID]decision{s.Release: d}
		entries[r.ID] = releaseEntry{ID: r.ID, Decision: d, SHA256: digest(encodeRecord(r))}
	}
	if len(entries) == 0 {
		return result, releaseConflict("UNRECORDED", directory, "Assign records to the requested release before preparing it.")
	}
	for _, id := range slices.Sorted(maps.Keys(entries)) {
		result.Manifest.Records = append(result.Manifest.Records, entries[id])
		if evidence[id] {
			result.UnverifiedEvidence = append(result.UnverifiedEvidence, id)
		} else {
			result.WithoutEvidence = append(result.WithoutEvidence, id)
		}
	}
	return result, nil
}

func (result releaseResult) withNote(notes []byte, source string) (releaseResult, *diagnostic) {
	included := false
	for _, entry := range result.Manifest.Records {
		included = included || entry.Decision == "included"
	}
	body := strings.Trim(normalizeLF(strings.TrimPrefix(string(notes), "\ufeff")), "\n")
	if !utf8.Valid(notes) || strings.ContainsAny(body, "\x00\r") || strings.TrimSpace(body) == "" && included || !included && strings.TrimSpace(body) != "" {
		return result, badNotes(source)
	}
	result.Note = "## " + string(result.Manifest.Release) + "\n"
	if included {
		for line := range strings.SplitSeq(body, "\n") {
			if strings.Contains(line, "<!-- rellog:") {
				return result, badNotes(source)
			}
		}
		result.Note += "\n<!-- rellog:body:start -->\n" + body + "\n<!-- rellog:body:end -->\n"
	}
	result.Manifest.NoteSHA256 = digest([]byte(result.Note))
	return result, nil
}

func badNotes(path string) *diagnostic {
	return &diagnostic{"INVALID_NOTES", "input", "Invalid release body.", true, "Supply UTF-8 Markdown via --notes without rellog markers. Leave the body empty only for an entirely excluded release.", nil, path, "notes"}
}

// A Markdown block heading or fence may have up to three leading spaces.
func blockLine(line string) string {
	content := strings.TrimLeft(line, " ")
	if len(line)-len(content) > 3 || strings.HasPrefix(content, "\t") {
		return ""
	}
	return strings.TrimSpace(content)
}

// Only the top-level headings and the generated body boundaries define
// release sections. Skip fenced examples and HTML comment blocks.
type markdownBlock struct {
	fence   string
	comment bool
}

func (b *markdownBlock) active() bool { return b.fence != "" || b.comment }

func (b *markdownBlock) consume(line string) bool {
	text := blockLine(line)
	if b.fence != "" {
		if strings.HasPrefix(text, b.fence) && strings.Trim(text, string(b.fence[0])) == "" {
			b.fence = ""
		}
		return true
	}
	if b.comment {
		if strings.Contains(line, "-->") {
			b.comment = false
		}
		return true
	}
	if strings.HasPrefix(text, "<!--") {
		b.comment = !strings.Contains(text, "-->")
		return true
	}
	if strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~") {
		marker := text[:len(text)-len(strings.TrimLeft(text, string(text[0])))]
		if marker[0] == '~' || !strings.Contains(text[len(marker):], "`") {
			b.fence = marker
			return true
		}
	}
	return false
}

const changelog = "CHANGELOG.md"

func drift(path string) *diagnostic {
	return releaseConflict("RELEASE_DRIFT", path, "Restore the matching note, manifest and CHANGELOG section from version control before amending.")
}

type changelogSections struct {
	first, start, end int
}

func invalidChangelog() *diagnostic {
	return releaseConflict("RELEASE_DRIFT", changelog, "Fix the CHANGELOG body markers, unclosed Markdown blocks or duplicate release headings before retrying.")
}

// Legacy entry bodies and managed release bodies may contain headings.
func section(log string, id releaseID) (changelogSections, *diagnostic) {
	positions := changelogSections{first: len(log), start: -1, end: len(log)}
	inBody := false
	var block markdownBlock
	content := strings.TrimPrefix(log, "\ufeff")
	offset := len(log) - len(content)
	for line := range strings.SplitAfterSeq(content, "\n") {
		start := offset
		offset += len(line)
		text := strings.TrimSpace(line)
		if !block.active() {
			switch text {
			case "<!-- rellog:body:start -->", "<!-- rellog:body:end -->":
				opening := text == "<!-- rellog:body:start -->"
				if opening == inBody {
					return positions, invalidChangelog()
				}
				inBody = opening
				continue
			}
		}
		if inBody || block.consume(line) {
			continue
		}
		text = blockLine(line)
		if text != "##" && !strings.HasPrefix(text, "## ") && !strings.HasPrefix(text, "##\t") {
			continue
		}
		if positions.first == len(log) {
			positions.first = start
		}
		if positions.start >= 0 && positions.end == len(log) {
			positions.end = start
		}
		if strings.TrimSpace(text[2:]) == string(id) {
			if positions.start >= 0 {
				return positions, invalidChangelog()
			}
			positions.start = start
		}
	}
	if inBody || block.active() {
		return positions, invalidChangelog()
	}
	return positions, nil
}

func normalizeLF(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}

// Follow the first line ending in an existing file or section.
func lineEnding(text string) string {
	first, _, _ := strings.Cut(text, "\n")
	if strings.HasSuffix(first, "\r") {
		return "\r\n"
	}
	return "\n"
}

func insertNote(log string, at int, note string) string {
	prefix, suffix := log[:at], log[at:]
	eol := lineEnding(log)
	if log == "" {
		prefix = "# CHANGELOG\n\n"
	}
	if strings.TrimPrefix(prefix, "\ufeff") != "" {
		if !strings.HasSuffix(prefix, "\n") {
			prefix += eol
		}
		if !strings.HasSuffix(normalizeLF(prefix), "\n\n") {
			prefix += eol
		}
	}
	text := prefix + strings.ReplaceAll(note, "\n", eol)
	if suffix != "" {
		text += eol + suffix
	}
	if !strings.HasSuffix(text, "\n") {
		text += eol
	}
	return text
}

func validDigest(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func parseManifest(data []byte, id releaseID, note []byte) (manifest, bool) {
	var m manifest
	if json.Unmarshal(data, &m, json.RejectUnknownMembers(true)) != nil || m.SchemaVersion != 1 || m.Release != id || len(m.Records) == 0 || m.NoteSHA256 != digest([]byte(normalizeLF(string(note)))) {
		return m, false
	}
	if m.Retention != "" && m.Retention != consumeRecords && m.Retention != keepRecords {
		return m, false
	}
	var previous recordID
	for _, entry := range m.Records {
		if (entry.Consumed && m.policy() != consumeRecords) || (entry.HadEvidence && !entry.Consumed) {
			return m, false
		}
		if !identifier.MatchString(string(entry.ID)) || entry.ID <= previous || (entry.Decision != "included" && entry.Decision != "excluded") || !validDigest(entry.SHA256) {
			return m, false
		}
		previous = entry.ID
	}
	return m, true
}

type releaseArtifacts struct {
	note, meta, log artifact
	positions       changelogSections
}

func readRelease(id releaseID) (releaseArtifacts, *diagnostic) {
	a := releaseArtifacts{
		note: artifact{path: filepath.Join(".rellog", "release-notes", string(id)+".md")},
		meta: artifact{path: filepath.Join(".rellog", "releases", string(id)+".json")},
		log:  artifact{path: changelog},
	}
	for _, file := range []*artifact{&a.note, &a.meta, &a.log} {
		if e := file.read(); e != nil {
			return a, e
		}
	}
	var e *diagnostic
	a.positions, e = section(string(a.log.before), id)
	return a, e
}

func (a releaseArtifacts) validate(id releaseID) (manifest, *diagnostic) {
	var stored manifest
	for _, file := range []artifact{a.note, a.meta, a.log} {
		if file.before == nil || (file.path == changelog && a.positions.start < 0) {
			return stored, releaseConflict("RELEASE_MISSING", file.path, "Prepare the release or restore its missing managed artifacts from version control.")
		}
	}
	stored, ok := parseManifest(a.meta.before, id, a.note.before)
	if !ok {
		return stored, drift(a.meta.path)
	}
	priorNote := normalizeLF(string(a.note.before))
	priorSection := normalizeLF(string(a.log.before[a.positions.start:a.positions.end]))
	if !strings.HasPrefix(priorNote, "## "+string(id)+"\n") || !strings.HasPrefix(priorSection, priorNote) || strings.Trim(priorSection[len(priorNote):], "\n") != "" {
		return stored, drift(changelog)
	}
	return stored, nil
}

func (r releaseResult) plan(a releaseArtifacts, amend bool) ([]artifact, *diagnostic) {
	note, meta, log, positions := a.note, a.meta, a.log, a.positions
	note.after = []byte(r.Note)
	data, err := json.Marshal(r.Manifest, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return nil, ioFailure(meta.path)
	}
	meta.after = append(data, '\n')
	old := string(log.before)
	if amend {
		priorNote := normalizeLF(string(note.before))
		priorSection := old[positions.start:positions.end]
		if r.Note == priorNote {
			note.after = note.before
			log.after = log.before
		} else {
			// Preserve the existing section separator and the bytes outside it.
			tail := priorSection[len(strings.TrimRight(priorSection, "\r\n")):]
			separator := tail[strings.IndexByte(tail, '\n')+1:]
			note.after = []byte(strings.ReplaceAll(r.Note, "\n", lineEnding(string(note.before))))
			log.after = []byte(old[:positions.start] + strings.ReplaceAll(r.Note, "\n", lineEnding(priorSection)) + separator + old[positions.end:])
		}
		if normalizeLF(string(meta.before)) == string(meta.after) {
			meta.after = meta.before
		}
	} else {
		log.after = []byte(insertNote(old, positions.first, r.Note))
	}

	var files []artifact
	for _, a := range []artifact{note, log, meta} {
		if !bytes.Equal(a.before, a.after) {
			files = append(files, a)
		}
	}
	return files, nil
}
