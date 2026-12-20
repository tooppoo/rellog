#!/usr/bin/env bash
# GitHub-hosted Ubuntu x86_64 runners only.
set -euo pipefail
cd "$RUNNER_TEMP"
curl -fsSL https://github.com/tooppoo/reportage/releases/download/0.0.9/reportage_0.0.9_Linux_x86_64.tar.gz |
  tar -xzO --wildcards '*reportage' > reportage
echo '0ed3294efd94d3c51d3c864f784ca222a401023d1b78ceb3464a020c9bee574b  reportage' | sha256sum -c -
mkdir -p reportage-bin
install -m 755 reportage reportage-bin/
echo "$RUNNER_TEMP/reportage-bin" >> "$GITHUB_PATH"
