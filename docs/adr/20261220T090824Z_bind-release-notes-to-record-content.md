# Bind release notes to the selected record content

- Status: Proposed
- Created: 2026-12-20T09:08:24Z

## Context

Issue #50 requires retained change records, explicit release membership and a way to detect changes after preparation. A record can belong to multiple releases. Updating its decision for a later release increments the record revision but has no effect on the earlier release's selected content.

## Decision

Keep a small release manifest beside the Markdown artifacts. Hash the selected record content and its decision for this release, independently of the revision counter and decisions for other releases. Hash the generated note bytes separately after CRLF-to-LF normalization, so a Git checkout does not invalidate the content hash. Keep the record files and use their Git history to reproduce earlier revisions. The [release preparation contract](../releases.md) defines the persisted format and operations.

The manifest is a claim about selection at preparation time. Human approval and the semantic adequacy of the note remain project decisions. Keep them independent of executing the preparation command.

## Alternatives considered

Hashing entire record files would flag unrelated release assignments as drift. Recording IDs and revisions alone would miss edits made without incrementing the revision. Embedding the manifest in Markdown would couple machine-readable metadata to the public release artifact.

## Consequences

A later release can reuse existing change records without automatically invalidating earlier selections. Changes to the selected content can be detected independently of Markdown edits. Updates to the three artifacts are serialized across cooperating writers, with best-effort rollback on errors. Process interruption still requires inspection and recovery. The subsequent readiness check can compare the current selection and artifacts against the manifest.
