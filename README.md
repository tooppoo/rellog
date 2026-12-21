# rellog

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)
[![CI](https://github.com/tooppoo/rellog/actions/workflows/ci.yml/badge.svg)](https://github.com/tooppoo/rellog/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/tooppoo/rellog/graph/badge.svg?token=E8b5Wgllwi)](https://codecov.io/gh/tooppoo/rellog)
[![CodeQL](https://github.com/tooppoo/rellog/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/tooppoo/rellog/actions/workflows/github-code-scanning/codeql)
[![Dependency Graph](https://github.com/tooppoo/rellog/actions/workflows/dependabot/update-graph/badge.svg)](https://github.com/tooppoo/rellog/actions/workflows/dependabot/update-graph)

**Git log is not a release log.**

rellog keeps the purpose, result and supporting evidence of a change together while the context is still available. A person or an AI agent can record the final outcome once across several commits or pull requests. At release time, the same CLI supplies a deterministic set of records for review and writing.

## Try it

This branch introduces a **breaking CLI change** for [Phase 1 of #50](https://github.com/tooppoo/rellog/issues/50). Build with Go 1.27 and run from the project root. No initialization, Git metadata, interactive input or AI runtime is required.

```sh
go build -o bin/rellog ./cmd/rellog
bin/rellog record create - <<'JSON'
{
  "schemaVersion": 1,
  "id": "offline-preview",
  "revision": 1,
  "intent": "Let reviewers inspect notes without network access",
  "outcome": "Preview reads local records offline",
  "sources": ["issue:42"],
  "evidence": ["ci:run-318"],
  "releases": {"cli/v2": "included"}
}
JSON
bin/rellog record validate
bin/rellog record list --source issue:42
bin/rellog record export cli/v2 --format json
```

Use `issue:42`, `pr:61` or `commit:<ID>` in `sources` to connect related work. A lookup returns every record with that exact reference.

Review and commit `.rellog/records/offline-preview.json` alongside the change. To revise it, edit a separate copy, increment `revision` and run `bin/rellog record update FILE`. See the [record and CLI contract](docs/records.md) and [JSON Schema](schema/record.schema.json).

## Prepare a release

Write the user-facing Markdown body from the included outcomes. Review the decisions, the evidence references and the draft, then use the explicit release ID.

```sh
printf 'Preview release notes offline.\n' > notes.md
bin/rellog prepare cli/v2 --notes notes.md
bin/rellog prepare cli/v2 --notes notes.md --run
bin/rellog ready cli/v2
```

The first command taking a release ID previews the note and planned files. The second writes the note, CHANGELOG and a manifest describing the selected records, then consumes eligible records. Pass `--keep-records` to preserve the full records for later use. Use `amend` with a full replacement body for revisions. `ready` checks the prepared artifacts against the current release scope without writing files. See the [release contract](docs/releases.md) and `rellog prepare --help`.

## Agent skill and runnable example

The [rellog skill](skills/rellog/SKILL.md) guides an agent through recording an outcome, updating a related record and drafting Markdown from a release export. Use a build that supports `record list --source`. To try it from this checkout without writing to your project's record store, run the following with a POSIX shell and `mktemp`.

```sh
go build -o bin/rellog ./cmd/rellog
PATH="$PWD/bin:$PATH" sh skills/rellog/scripts/example.sh
```

The example prints progress on stderr and a single JSON export on stdout. Ask the agent to draft notes for `cli/v2` from that export and list open decisions separately. Compare the result with the sample draft in the skill.

For manual installation, copy the entire `skills/rellog` directory to `.agents/skills/rellog` or `.claude/skills/rellog` in the consuming project. Put the CLI on PATH. Alternatively, with a sibling checkout named `rellog`, use this enozunu manifest and run `enozunu summon` in the consuming project. Merge the entries into an existing manifest if needed.

```kdl
enozunu config-version=1 {
  provider {
    skills {
      skill "rellog" {
        local {
          path "../rellog/skills/rellog"
        }
      }
    }
  }
  consumer {
    codex {
      use-skills "rellog"
    }
  }
}
```

Neither enozunu nor an AI runtime is required to run the example or use the CLI.

## What belongs here

- Capture intent, outcome, source references, evidence references and explicit relationships. Keep the meaning that would be hard to reconstruct from a diff. Leave conversation logs, intermediate reasoning and evidence payloads at their sources.
- Select records by explicit release ID. Missing evidence, unresolved relations and pending decisions need review. People and agents interpret the impact and write the notes. rellog does not infer changes from Git, invoke an LLM or approve claims.
- Leave version selection, manifest edits, tags, builds, publishing, deployment and workflow orchestration to external tools.

## Upgrading

The new binary uses change records and supports preparing and amending managed release notes while retaining historical Markdown, CHANGELOG sections, config and pending entries. Keep [v0.1.4](https://github.com/tooppoo/rellog/releases/tag/v0.1.4) for the existing entry workflow. The new readiness check requires a managed manifest. See [migration and retention](docs/records.md#migration-and-retention) before upgrading. [Installation instructions](docs/installation.md) target published builds.

## Development

When developing rellog itself, follow the [project-specific skill](skills/rellog-development/SKILL.md), selected by this repository's enozunu manifest. For the project's own releases, explicitly pass `--keep-records` when preparing or amending release notes so we can evaluate record retention across releases.

Run `just test` for Go tests and [reportage E2E scenarios](e2e/README.md). `just ci` also checks combined coverage, formatting, vet, vulnerabilities and licenses. Tool versions live in [mise.toml](mise.toml).
