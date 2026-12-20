#!/bin/sh
# Synthetic data only. Keep stdout usable as a single JSON export.
set -eu
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
(
  cd "$work"
  rellog record create - <<'JSON'
{
  "schemaVersion": 1, "id": "online-preview", "revision": 1,
  "intent": "Review notes before publishing",
  "outcome": "Preview requires a server connection",
  "releases": {"cli/v1": "included", "cli/v2": "excluded"}
}
JSON
  rellog record create - <<'JSON'
{
  "schemaVersion": 1, "id": "offline-preview", "revision": 1,
  "intent": "Review notes while disconnected",
  "outcome": "Reviewers can preview notes from local records offline",
  "sources": ["issue:42"],
  "relations": {"online-preview": "supersedes"},
  "releases": {"cli/v2": "pending"}
}
JSON
  rellog record list --source issue:42
  # A reviewer has chosen to include this change in the example release.
  cat > change.json <<'JSON'
{
  "schemaVersion": 1, "id": "offline-preview", "revision": 2,
  "intent": "Review notes while disconnected",
  "outcome": "Reviewers can preview notes from local records offline",
  "sources": ["issue:42", "pr:61"],
  "evidence": ["ci:run-318"],
  "relations": {"online-preview": "supersedes"},
  "releases": {"cli/v2": "included"}
}
JSON
  rellog record update change.json --dry-run
  rellog record update change.json
  rellog record create - <<'JSON'
{
  "schemaVersion": 1, "id": "pdf", "revision": 1,
  "intent": "Share printable notes",
  "outcome": "Reviewers can export a PDF",
  "releases": {"cli/v2": "pending"}
}
JSON
  rellog record validate
  rellog record export cli/v2 --format json >&3
) 3>&1 1>&2
