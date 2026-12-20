# Preserve change meaning before drafting release notes

- Status: Proposed
- Created: 2026-12-20T04:11:51Z

## Context

[Issue #50](https://github.com/tooppoo/rellog/issues/50) needs stable references and explicit decisions across releases. Consuming an entry on preparation loses that identity. A Git history or optional consumed cache cannot establish the author's original intent.

## Decision

Adopt [versioned records](../records.md) as the sole input model in the new CLI. Keep existing release artifacts intact and isolate the legacy release gate on v0.1.4. Replace the txtar harness with reportage against the compiled binary. Earlier ADRs describe the legacy workflow where they conflict with this contract.

## Alternatives considered

Maintaining both command sets would require two models and a policy for reconciling them. Inferring records from historical Markdown would invent missing intent and evidence.

## Consequences

The CLI breaks compatibility. Projects need the old binary for release preparation until the new lifecycle is implemented. Version control retains past record revisions. Tests exercise the distributed command boundary and need a separate coverage build.
