# CHANGELOG

## v0.2.0

<!-- rellog:body:start -->
This release redesigns rellog around persistent change records. Capture the intent and outcome of a change while its context is available, then use the selected records to write and review release notes.

### Breaking changes and migration

- Versioned JSON change records under `.rellog/records/` replace the entry-based workflow and interactive form. Use `rellog record create`, `update`, `validate`, `list` and `export`. Initialization is unnecessary.
- `prepare` and `amend` accept a reviewed Markdown body through `--notes FILE` or `--notes -`. Both preview by default and write with `--run`. `ready` requires a release manifest and uses the new structured diagnostics. Use `--format json` for automation.
- Existing release notes and CHANGELOG history are preserved. Finish entry-based releases with v0.1.4 or manually create and review change records before migrating. Legacy entries and configuration are not converted automatically.

### Change records and traceability

- Record a stable identity, intent, outcome, source and evidence references, and explicit relations such as extensions, withdrawals and replacements. Assign release-specific pending, included or excluded decisions. Keep records across releases when later reuse is needed.
- Retrieve related work with `rellog record list --source REF` using references such as `issue:50`, `pr:61` or `commit:ID`. Export the selected release as JSON. Revision checks and idempotent writes support noninteractive human and AI workflows.

### AI-assisted drafting

- The rellog Skill guides change capture, updates, review and Markdown drafting from a release export. It includes an isolated runnable example and can be installed manually or through enozunu.
- CLI help includes the record and manifest schemas and runnable command examples.

### Release management

- Prepare or amend a release using its explicit ID. rellog writes a Markdown release note, updates CHANGELOG and saves a manifest containing selected record identities, decisions and content hashes. A deliberately empty release can be prepared when all scoped records are explicitly excluded.
- Preparation consumes eligible records by default after writing the release artifacts. Pass `--keep-records` to retain them, including for future reuse. Records needed by other releases or surviving references remain available. Amendment inherits the original retention policy; the manifest retains consumed decisions and hashes.
- Pending decisions, broken relations, conflicting withdrawals or replacements and inconsistent managed artifacts prevent preparation. Existing historical sections and introductory text are preserved. Content comparison tolerates CRLF conversion, and cooperating writers use exclusive staging and rollback on write errors.
- `rellog ready RELEASE-ID` performs a read-only check of the current record selection and prepared artifacts. It detects changed live records, note or CHANGELOG drift, missing artifacts and outstanding writes. Consumed entries remain represented by the manifest. Missing or unverified evidence is reported for review. Human approval, external evidence validation and publication remain the responsibility of the release process.

### Build requirements

Building from source now requires Go 1.27.5 or newer. Runtime dependencies have been reduced. Published binaries report their packaged version through `--version`.

See the project README and `rellog --help` for the new workflow.
<!-- rellog:body:end -->

## v0.1.4

### changed

#### actions

<!-- rellog:entry:start -->
<!-- rellog:body:start -->
Manage GitHub actions on another repository.
this change is accpeted to separate rellog's version and actions version.
<!-- rellog:body:end -->
<!-- rellog:entry:end -->

## v0.1.3

### changed

#### cli / core

<!-- rellog:entry:start -->
<!-- rellog:body:start -->
create `.rellog/.gitignore` and ignore `.rellog/consumed` as defautl
<!-- rellog:body:end -->
<!-- rellog:entry:end -->

## v0.1.2

### fixed

#### cli / docs

<!-- rellog:entry:start -->
<!-- rellog:body:start -->
update installer version and add installer documents.
<!-- rellog:body:end -->
<!-- rellog:entry:end -->

## v0.1.1

### fixed

#### cli

<!-- rellog:entry:start -->
<!-- rellog:body:start -->
ensure .rellog/entries before add entry
<!-- rellog:body:end -->
<!-- rellog:entry:end -->

### added

#### actions

<!-- rellog:entry:start -->
<!-- rellog:body:start -->
add `tooppoo/rellog/actions/create-release-note`
<!-- rellog:body:end -->
<!-- rellog:entry:end -->

## v0.1.0

### changed

#### actions

<!-- rellog:entry:start -->
<!-- rellog:body:start -->
exclude version header for Github release, because it is alreay contained as release title
<!-- rellog:body:end -->
<!-- rellog:entry:end -->

#### cli

<!-- rellog:entry:start -->
<!-- rellog:body:start -->
implements TUI to add new rellog entry.
it is enabled to use rich interface.
<!-- rellog:body:end -->

Refs:
- https://github.com/tooppoo/rellog/issues/11
<!-- rellog:entry:end -->

### fixed

#### core

<!-- rellog:entry:start -->
<!-- rellog:body:start -->
use target as section and discarded target-policy config
<!-- rellog:body:end -->
<!-- rellog:entry:end -->

## v0.1.0

### changed

#### Details

<!-- rellog:body:start -->
implements TUI for interactive addition command `rellog add`
<!-- rellog:body:end -->

#### Targets

- cli

#### Links

- https://github.com/tooppoo/rellog/issues/11

## v0.0.4

### changed

#### Details

<!-- rellog:body:start -->
resolve version via ldflags
<!-- rellog:body:end -->

#### Targets

- cli

## v0.0.3

### changed

#### Details

<!-- rellog:body:start -->
update release workflow
<!-- rellog:body:end -->

#### Targets

- cli

## v0.0.1

### added

#### Details

<!-- rellog:body:start -->
First Release
<!-- rellog:body:end -->

#### Targets

- cli
