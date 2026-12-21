# Change records v1

## Persistence

One UTF-8 JSON object per `.rellog/records/<id>.json`, relative to the working directory. Choose a stable ID independent of the release or commit containing the record. Use 1–80 lowercase ASCII letters, digits, hyphens or underscores, starting with a letter or digit. IDs are immutable. The filename must match. The [schema](../schema/record.schema.json) specifies required fields and allowed values. The CLI rejects duplicate keys, trailing documents, unknown fields, nulls, self-relations and blank text. Use decimal integer literals for version and revision.

| Field | Meaning |
| --- | --- |
| `schemaVersion` | Format version, currently 1 |
| `id`, `revision` | Caller-assigned identity and positive revision counter |
| `intent` | Problem or final purpose of the change |
| `outcome` | What actually changed and who is affected |
| `sources` | Optional distinct opaque references to work, such as issue or PR IDs |
| `evidence` | Optional distinct opaque references to checks or artifacts |
| `relations` | Optional map from another record ID to one directed relation |
| `releases` | Optional map from release ID to an explicit decision |

Intent and outcome are claims. Absent or empty evidence means none supplied. Every supplied reference is **unverified**. No external lookup, test execution, approval or proof of success is implied. A record may span PRs, or describe work without a PR. Avoid embedding the SHA of a commit that contains the record itself. Use safe reference IDs and store confidential details elsewhere. List and export return full records, including references and decisions for other releases. Never supply secrets, signed URLs, private data or unreleased vulnerability details.

## Source references

Register one or more sources in the JSON passed to `record create` or `record update`. Use lowercase prefixes and project-local identifiers. For another project, use a stable full URL after the prefix to avoid collisions.

```json
{"sources": ["issue:50", "pr:61", "commit:abc123", "pr:https://example.org/team/project/pull/3"]}
```

These are conventions. The store also accepts other nonblank, distinct strings. Use the same spelling consistently. The CLI treats each reference as a whole string, without normalizing case, expanding commit IDs, opening URLs or contacting a hosting service.

```sh
rellog record list --source pr:61 --format json
```

Supply the flag once with a nonblank value or omit it to list everything. The query returns all exact matches in ID order across releases, including unassigned records. Only `sources` is searched. Relation targets are checked against the whole store, even when outside the results. Zero matches succeed with `state` set to `unrecorded` and an empty `records` array. A replacement update removes any previous associations omitted from the new document.

## Lifecycle and selection

A record can start unassigned. Add an exact, case-sensitive release key to bring it into scope. Slash-separated IDs such as `cli/v2` are opaque. Empty, whitespace-only, dot and dot-dot segments and CR, LF or NUL are invalid. No date range, tag ordering or VCS history is implied.

- `pending` keeps the decision open.
- `included` selects material for drafting.
- `excluded` explicitly omits a known change. An entirely excluded scope records a deliberate decision to publish no changes. An empty scope is `unrecorded`.

Use `related` for shared purpose and `extends` to build on a prior result. Record a reversal or replacement as a new record with `"relations":{"old-id":"withdraws"}` or `"relations":{"old-id":"supersedes"}`. Keep the original available while the relationship is evaluated. Choose the keep policy if future releases need the original record as a relationship target. If both are in scope, explicitly exclude the obsolete change for that release. Prior release decisions stay independent. The CLI never guesses relationships, changes other records or silently removes withdrawn material.

List and export return ID-sorted `records`, `state` (recorded or unrecorded), missing relation target IDs in `unresolved`, and original IDs in `conflicts` when both sides of a withdrawal or replacement are included in the same release. Export limits decisions to the requested scope for selection and conflict detection, with no transitive inclusion. A target stored outside this scope resolves by ID. Both operations validate the entire store before selection and fail on malformed files. Successful export can contain open questions. It makes no readiness, completeness, semantic accuracy or approval guarantee.

## Operations

- `record create FILE` starts at revision 1. `record update FILE` replaces the entire record at the next revision. Copy the current record outside the store before editing. Omitted optional fields are cleared. Empty collections normalize to absent. Repeating an identical stored document is a no-op. A different create, stale update or skipped revision fails. Read the latest record and reconcile edits before retrying.
- Both writes support `--dry-run`. Real writes create missing directories, take the shared release write lock, reserve a sibling `.json.tmp` exclusively, recheck the revision and rename the completed file into place. A competing writer may receive `WRITE_BUSY`. Check for interrupted writers before removing a stale staging file or write lock. New files use read/write permissions `0666` filtered by the process umask. Updates preserve existing permission bits. This protects cooperating writers on a local filesystem. Direct edits bypass revision checks. There is no multi-file snapshot or Git merge coordination.
- `record validate FILE` checks one document. Use `-` for explicit stdin on create, update or single-document validation. `record validate` checks stored files, filenames, relation targets and release conflicts. An empty store is structurally valid. References may be recorded before their targets arrive.
- `record list` reads all records. `record export RELEASE-ID --format json` reads one release. Neither consumes records. These commands return the live store. A prepared release manifest retains metadata for consumed records.

All operations accept `--format text` (default) or `--format json`. JSON emits one envelope on stdout for success or stderr for failure. Schema version `"1"` includes `command`, `status`, `exitCode`, `dryRun`, `fileChanges`, `warnings`, `logs` and either `result` or `error`. Changes list record files with action create or modify and state planned or completed. No-op retries report an empty array. Errors include a stable code, category, recovery guidance and applicable path or field.

| Exit | Category | Codes |
| --- | --- | --- |
| 0 | success | |
| 2 | filesystem | STORAGE_ERROR |
| 3 | input | INVALID_RECORD, UNRESOLVED_RELATION, RELEASE_CONFLICT |
| 5 | conflict | RECORD_EXISTS, RECORD_MISSING, REVISION_CONFLICT, WRITE_BUSY |
| 7 | usage | INVALID_ARGUMENT |

## Migration and retention

Keep past release notes, CHANGELOG, pending entries, configuration and any consumed cache in place. They have no automatic mapping to intent, outcome or release decisions. Finish pending work with v0.1.4 or manually create reviewed records and reconcile duplicates before switching workflows. Preserve explicit empty releases as historical decisions. Never infer them from missing records. No automatic conversion, cleanup or backfill occurs.

Track records in Git during development. Updates replace the current document. By default release preparation consumes eligible records, so commit their reviewed versions before consumption when historical reproduction is needed. Use `--keep-records` at prepare time for cross-release reuse of full records. [Release preparation](releases.md) retains the per-release record and note hashes. Use the previous CLI for legacy preparation and readiness checks on historical entry-based releases. New releases use `rellog ready RELEASE-ID` to verify the current selection against a prepared manifest.
