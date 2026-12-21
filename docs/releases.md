# Release preparation and amendments

## Commands

Run from the project root with an explicit release ID such as `cli/v2`.

```sh
rellog record export cli/v2 --format json
rellog prepare cli/v2 --notes notes.md
rellog prepare cli/v2 --notes notes.md --run
rellog amend cli/v2 --notes revised.md
rellog amend cli/v2 --notes revised.md --run
```

Write the Markdown body from the reviewed outcomes. The CLI adds the release heading and body delimiters. Use `--notes -` to read UTF-8 Markdown from stdin. Input can contain Markdown headings and code examples. Leave out generated release headings and reserved comments beginning with `<!-- rellog:`. A leading UTF-8 BOM is removed and CRLF input is normalized to LF. An entirely excluded release accepts an omitted or blank body and generates just the release heading. At least one included record requires a nonblank body.

Preview is the default. `--dry-run` is an explicit preview, and `--run` enables writes. Supply at most one of these modes. Both operations accept `--format json` and use the same validation and planning. The JSON success result provides the proposed note, manifest, IDs without evidence, and IDs with unverified evidence references. All evidence references remain unverified. Review the note and selected records immediately before writing. Execution resolves the current store again. Each run is independent of prior previews.

The ID becomes a path and a heading. Use slash-separated segments without leading or trailing whitespace, trailing dots, control characters, or path punctuation disallowed by the CLI (`\ : * ? " < > |`). Absolute paths, empty segments, dot segments and paths rejected by the host filesystem are invalid. Use unique IDs on case-insensitive filesystems.

## Requirements and files

The requested scope must contain at least one explicit record decision. Every scoped record must be included or excluded, relation targets must exist, and an included withdrawal or replacement cannot coexist with its included target. Missing evidence is reported.

## Record retention

Successful `prepare --run` consumes the records assigned exclusively to the release, including explicitly excluded records. Records assigned to other releases and targets required by retained records (including transitive relations) remain in the live store. The plan lists each eligible deletion. A preview leaves all files intact.

Use `--keep-records` on prepare to retain every selected record. The manifest records the policy as `consume` or `keep`. Amendment inherits that policy. An explicit `--keep-records` on amend asserts an existing keep policy. A conflicting option is rejected with `RETENTION_CONFLICT`. Older manifests without a policy represent retained releases.

Consumed entries keep their IDs, decisions, hashes, consumption status and whether evidence references were present in the manifest. Commit records before consumption if their full content must remain recoverable from Git history. Consumed record contents and external reference values are removed from the live store. They are no longer returned by record list/export.

Amend can replace the existing note body or add newly selected records while retaining the consumed manifest entries. Restore a consumed record into the requested release's scope from version control to revise its decision or content, then review and amend. Relationships that require a consumed record's content must restore the required records or use the keep policy from the start. The CLI does not automatically archive the deleted record bodies.

For ID `cli/v2`, preparation writes these files:

- `.rellog/release-notes/cli/v2.md` with the generated release heading and the body surrounded by `<!-- rellog:body:start -->` and `<!-- rellog:body:end -->`.
- `CHANGELOG.md` with the same section before the first release heading outside body delimiters, top-level fenced code blocks and HTML comment blocks. Unclosed blocks prevent preparation. The section scan handles top-level blocks and generated delimiters. Nested list fences in unmanaged preambles can cause a structural error. Use standalone fences in that case. Existing preamble text is preserved. If no release headings exist, append the section after the existing content.
- `.rellog/releases/cli/v2.json` with the [release manifest](../schema/release.schema.json).

Commit these files and, when historical record contents are needed, preserve the corresponding pre-consumption revisions in version control. The manifest contains the release ID, ID-sorted records with their explicit decisions, and lowercase hex SHA-256 digests. The note digest covers UTF-8 bytes including heading, delimiters and final LF, after converting CRLF sequences to LF. Note and CHANGELOG comparisons use the same normalization, so Git newline conversion does not cause drift. Amendments preserve the existing newline style of the revised note and section. Each record digest covers the deterministic v1 record JSON written with two-space indentation and final LF, setting revision to zero and retaining only the selected release decision. All other fields are included. Changing only another release association or increasing the revision counter therefore leaves the digest stable. A change to purpose, outcome, references, relations or the selected decision changes the digest.

Preparation refuses any existing note, manifest or matching CHANGELOG heading. Amendment requires all three managed artifacts and matching prior note content and section. It replaces the body and corresponding manifest from the current record selection. The other sections are preserved. Identical amendments report zero file changes. Malformed legacy body delimiters, duplicate target headings, invalid manifests, and changes to the stored note or its CHANGELOG section require recovery from version control before amendment. Earlier release notes without manifests remain available for historical use.

A manifest records what was selected at write time. It provides data for subsequent readiness checks. Human review determines whether the Markdown accurately reflects those records and whether the release has been approved. The presence of a manifest cannot establish that review or external evidence validity.

## Write safety

Cooperating record and release writers share the exclusive directory `.rellog/write.lock`. Remove an abandoned lock only after confirming the writer has stopped. Previews and record queries are read-only and may observe an active writer's intermediate state. Review and execute in a quiescent project.

Artifact writes use exclusive temporary siblings (`.tmp`) and rename. New files use read/write permissions `0666` filtered by the process umask. Modified files retain their existing permission bits. A surviving staging file causes a `WRITE_BUSY` error identifying that path. Check for active writers before resolving the collision. Record deletions are applied after the note, CHANGELOG and manifest updates. On a write or deletion error, previously completed changes are rolled back in reverse order, restoring deleted record bytes and permission bits. Failure diagnostics include rolled-back changes or changes that could not be restored. Created parent directories may remain. A process crash or filesystem failure may leave partial results. Check the note, manifest and CHANGELOG against version control before retrying. Direct filesystem edits and Git operations bypass the lock.

Exit statuses extend the [record CLI contract](records.md#operations).

| Exit | Additional diagnostic codes |
| --- | --- |
| 2 | ROLLBACK_FAILED |
| 3 | INVALID_NOTES |
| 5 | UNRECORDED, PENDING, RELEASE_EXISTS, RELEASE_MISSING, RELEASE_DRIFT, RETENTION_CONFLICT |

## Readiness

```sh
rellog ready cli/v2 --format json
```

The command reads the current record store and checks the requested release. Success requires a nonempty, entirely decided release scope, valid live relations, a matching managed manifest with the consumed entries and exactly the selected live IDs, decisions and normalized record hashes, and the generated note and corresponding CHANGELOG section. Consumed entries are checked against their recorded manifest metadata. Their relations and content were checked at preparation time, and their deleted bodies cannot be revalidated afterward. If restored into the live release scope they require amendment. The note must match the stored hash and the expected note structure for the decisions. CRLF conversion is accepted. Changes to other releases alone do not invalidate the selection.

The command rejects a visible project write lock, residual staging files for the requested note or manifest, the CHANGELOG staging file and record staging files (including records not yet installed). It checks for these before returning success and never creates a lock or modifies files. Run it in a quiescent project. A read-only check cannot reserve a snapshot against a concurrent writer or subsequent filesystem changes.

A successful JSON envelope includes `result.ready: true`, `release`, the ID-sorted manifest `records`, the retention policy, and `withoutEvidence` and `unverifiedEvidence` lists. For consumed entries evidence status comes from the manifest. Human-readable output reports readiness and those evidence lists. Evidence is advisory. The structural check does not verify external evidence, human approval, semantic accuracy of prose, completeness of unknown changes, or the software's fitness for publication. Apply project-specific approval or publication policies externally.

Failures use the existing diagnostic envelope on stderr. Exit 5 covers incomplete or changed release state, including `RECORD_DRIFT` for a changed record set or content and `WRITE_BUSY` for active or interrupted writes. Repair the issue identified by the diagnostic. Use `amend` after reviewing an updated scope, or restore mismatched artifacts from version control. Input, filesystem and usage errors retain exits 3, 2 and 7.

This repository's release workflow and local release-tag recipe build the current CLI and invoke the new readiness check before release operations. Historical entry-based releases without manifests use the old CLI.
