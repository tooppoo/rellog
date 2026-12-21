package rellog

import (
	"bytes"
	"maps"
	"slices"
)

type retentionPolicy string

const (
	consumeRecords retentionPolicy = "consume"
	keepRecords    retentionPolicy = "keep"
)

func (m manifest) policy() retentionPolicy {
	// Manifests written before retention was configurable always retained records.
	if m.Retention == "" {
		return keepRecords
	}
	return m.Retention
}

// Find the records exclusive to this release that are not reachable from
// any retained record. A relation from a retained record needs its target
// and, transitively, any records required by that target.
func consumptionCandidates(records map[recordID]record, id releaseID) map[recordID]bool {
	candidates := map[recordID]bool{}
	var retained []recordID
	for key, r := range records {
		if len(r.Releases) == 1 && r.Releases[id] != "" {
			candidates[key] = true
		} else {
			retained = append(retained, key)
		}
	}
	for len(retained) > 0 {
		key := retained[len(retained)-1]
		retained = retained[:len(retained)-1]
		for target := range records[key].Relations {
			if candidates[target] {
				delete(candidates, target)
				retained = append(retained, target)
			}
		}
	}
	return candidates
}

// Record deletion is planned alongside the release artifacts and is
// applied last, after the manifest has captured the consumed entries.
func (r *releaseResult) planConsumption(records map[recordID]record) ([]artifact, *diagnostic) {
	if r.Manifest.policy() != consumeRecords {
		return nil, nil
	}
	candidates := consumptionCandidates(records, r.Manifest.Release)
	var files []artifact
	for _, id := range slices.Sorted(maps.Keys(candidates)) {
		path := recordPath(id)
		if e := checkWritePath(path + ".tmp"); e != nil {
			return nil, e
		}
		a := artifact{path: path}
		if e := a.read(); e != nil {
			return nil, e
		}
		current, field := parseRecord(a.before)
		if field != "" || !bytes.Equal(encodeRecord(current), encodeRecord(records[id])) {
			return nil, releaseConflict("RECORD_DRIFT", path, "Reload the changed record and review the release again.")
		}
		files = append(files, a)
	}
	for i, entry := range r.Manifest.Records {
		if candidates[entry.ID] {
			entry.Consumed = true
			entry.HadEvidence = len(records[entry.ID].Evidence) > 0
			r.Manifest.Records[i] = entry
		}
	}
	return files, nil
}
