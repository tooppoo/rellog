# rellog

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)
[![CI](https://github.com/tooppoo/rellog/actions/workflows/ci.yml/badge.svg)](https://github.com/tooppoo/rellog/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/tooppoo/rellog/graph/badge.svg?token=E8b5Wgllwi)](https://codecov.io/gh/tooppoo/rellog)
[![CodeQL](https://github.com/tooppoo/rellog/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/tooppoo/rellog/actions/workflows/github-code-scanning/codeql)
[![Dependency Graph](https://github.com/tooppoo/rellog/actions/workflows/dependabot/update-graph/badge.svg)](https://github.com/tooppoo/rellog/actions/workflows/dependabot/update-graph)

**Git log is not a release log.**

rellog keeps the purpose, result and supporting evidence of a change together while the context is still available. A person or an AI agent can record the final outcome once across several commits or pull requests. At release time, the same CLI supplies a deterministic set of records for review and writing.

## Install

[v0.2.0](https://github.com/tooppoo/rellog/releases/tag/v0.2.0) is the first release of the change-record workflow. Download a prebuilt binary for macOS, Linux or Windows from the release page, or install on macOS or Linux with:

```sh
curl -fsSL https://raw.githubusercontent.com/tooppoo/rellog/v0.2.0/install.sh | sh -s -- --version v0.2.0
rellog --version
```

See the [installation instructions](docs/installation.md) for other installation options. Building from source requires Go 1.27.5 or newer.

## Record a change

Run the following commands in a new example project directory with `rellog` on PATH. No initialization, Git metadata, interactive input or AI runtime is required.

```sh
rellog record create - <<'JSON'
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
rellog record validate
rellog record list --source issue:42
rellog record export cli/v2 --format json
```

Use `issue:42`, `pr:61` or `commit:<ID>` in `sources` to connect related work. A lookup returns every record with that exact reference.

Review and commit `.rellog/records/offline-preview.json` alongside the change. To revise it, edit a separate copy, increment `revision` and run `rellog record update FILE`. Record decisions are `pending`, `included` or `excluded` for each release ID. Resolve pending decisions before preparation. See the [record and CLI contract](docs/records.md) and [JSON Schema](schema/record.schema.json).

## Prepare a release

Write the user-facing Markdown body from the included outcomes. Review the decisions, the evidence references and the draft, then use the explicit release ID.

```sh
printf 'Preview release notes offline.\n' > notes.md
rellog prepare cli/v2 --notes notes.md
rellog prepare cli/v2 --notes notes.md --run
rellog ready cli/v2
```

Preparation previews the note and planned file changes by default. Add `--run` to write the following artifacts:

- `.rellog/release-notes/cli/v2.md`
- `CHANGELOG.md`
- `.rellog/releases/cli/v2.json` (record decisions and content hashes)

Successful preparation consumes eligible records by default. Commit reviewed records before preparing if you need their full contents in Git history. Pass `--keep-records` to prepare to retain all selected records. Records needed by other releases or retained relationships also remain available.

Use `amend` with a full replacement Markdown body for revisions. Amendment inherits the release's retention policy. `ready` checks the prepared artifacts and current record scope without modifying files. Missing or unverified evidence is reported for review. Publication and approval are handled by the project's release process.

All operational commands support `--format json` for automation. Run `rellog --help`, `rellog record create --help` and `rellog prepare --help` for command examples and schemas. See the [release contract](docs/releases.md) for details.

## Agent skill and runnable example

The [rellog skill](skills/rellog/SKILL.md) guides an agent through recording an outcome, updating a related record and drafting Markdown from a release export. With v0.2.0 on PATH, try the following from a checkout of this repository using a POSIX shell and `mktemp`. The example uses an isolated temporary record store.

```sh
sh skills/rellog/scripts/example.sh
```

The example prints progress on stderr and a single JSON export on stdout. Ask the agent to draft notes for `cli/v2` from that export and list open decisions separately. Compare the result with the sample draft in the skill.

For manual installation, copy the entire `skills/rellog` directory to `.agents/skills/rellog` or `.claude/skills/rellog` in the consuming project. Put the CLI on PATH.

When use [enozunu](https://github.com/tooppoo/enozunu), insert following entries into an existing `enozunu.kdl` manifest.

```kdl
enozunu config-version=1 {
  provider {
    skills {
      skill "rellog" {
        git {
          url "https://github.com/tooppoo/rellog"
          branch "main"
          path "skills/rellog"
        }
      }
    }
  }
  consumer {
    codex {
      use-skills "rellog" {
        when "completing a change whose intent or outcome should be preserved for future releases"
        when "reviewing, revising, or tracing existing change records"
        when "selecting changes for a release, drafting or reviewing release notes, or preparing, amending, or checking the readiness of a release"
      }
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

v0.2.0 replaces the entry-based workflow with change records. Existing release notes, CHANGELOG sections, configuration and pending entries are preserved without automatic conversion. Finish pending entry-based releases using [v0.1.4](https://github.com/tooppoo/rellog/releases/tag/v0.1.4), or manually create and review equivalent change records before switching. The v0.2.0 readiness check requires a managed manifest. See [migration and retention](docs/records.md#migration-and-retention) before upgrading.

## Development

When developing rellog itself, follow the [project-specific skill](skills/rellog-development/SKILL.md), selected by this repository's enozunu manifest. For the project's own releases, explicitly pass `--keep-records` when preparing or amending release notes so we can evaluate record retention across releases.

Run `just test` for Go tests and [reportage E2E scenarios](e2e/README.md). `just ci` also checks combined coverage, formatting, vet, vulnerabilities and licenses. Tool versions live in [mise.toml](mise.toml).
