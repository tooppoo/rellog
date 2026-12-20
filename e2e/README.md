# CLI scenarios

Run `just e2e` with reportage 0.0.9 on Linux or macOS. The recipe builds rellog and puts it first on PATH. Each case uses an isolated workspace. The runner writes artifacts under ignored `tmp/.reportage/`.

Scenarios exercise the Phase 1 command contract. Legacy command cases remain available in Git history. Run `just coverage` to combine Go test coverage with the instrumented binary executed by reportage. CI requires 90% statement coverage.

For a structured report after `just build`, run from the repository root.

```sh
mkdir -p tmp
(cd tmp && PATH="$PWD/../bin:$PATH" reportage ../e2e/record.repor --format=json)
```
