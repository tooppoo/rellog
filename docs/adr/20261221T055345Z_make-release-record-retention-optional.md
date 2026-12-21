# Make release record retention optional

- Status: Proposed
- Created: 2026-12-21T05:53:45Z

## Context

Keeping every change record supports multi-release traceability and later relationship queries, but it accumulates records even in projects that only need them while drafting release notes.

## Decision

Default to consuming eligible records during successful release preparation. Offer `--keep-records` for projects that need the full record history. Persist the initial retention policy in the release manifest and inherit it during amendment. Keep records associated with other releases or reachable from surviving records.

The manifest preserves the consumed identities, decisions, hashes and evidence presence. Full historical record contents can be retained in version control before consumption. Existing manifests from the earlier always-retain model remain readable.

## Consequences

Projects can keep a smaller active record store while preserving the prepared release's structural verification. Amendments carry consumed manifest entries forward and may incorporate new live records. The rellog project uses the keep option experimentally to evaluate the value of long-term record retention. The [release contract](../releases.md) describes the exact operations and recovery limits.
