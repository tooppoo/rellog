---
name: rellog-development
description: Use rellog's own release-record workflow when developing or preparing a release of the rellog project.
---

Read and follow `skills/rellog/SKILL.md` from the repository root. It defines the shared change-record and release preparation workflow.

This repository experimentally keeps change records across releases. When preparing rellog's own release, explicitly include `--keep-records` in both the preview and the write command.

```sh
rellog prepare "$release_id" --notes notes.md --keep-records
rellog prepare "$release_id" --notes notes.md --keep-records --run
```

When amending the project's release notes, include `--keep-records` to assert the retained policy. Retain the records for evaluation of reuse, traceability and later revisions.
