# Research archive

[Home](../README.md) · [Current tests](../tests/README.md) · [Browse the complete snapshot](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/tree/research-pre-phase-3)

The annotated tag **`research-pre-phase-3`** points to [`788528a`](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/commit/788528afe56c34e5809e63e87c6d4a99d185b570), the merge of the Phase 2 Go installer. It preserves all 218 tracked files and their original paths, including the [file inventory](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/blob/research-pre-phase-3/PUBLIC-MANIFEST.json). The parent [`30552c5`](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/tree/30552c57d26e84d939882a30876b350a72774a1c) is the upstream snapshot before the installer.

## What moved

| Before | Now |
| --- | --- |
| `analysis/parallel-aa-receiver/` | [`receiver/`](../receiver/) |
| `tools/car-test/` Java files | [`tests/`](../tests/) |
| `CURRENT-FINDINGS.md` | [Compatibility](COMPATIBILITY.md) |
| `LATEST-TEST-PLAN.md` | [Development log](DEVELOPMENT-LOG.md) |
| `PORTING.md` | [Porting](PORTING.md) |

## What stayed in the tag

The 130 paths reviewed for archival form four groups. Preserve their original layout when inspecting historical dependencies.

| Historical paths | Files | Purpose |
| --- | ---: | --- |
| [`scripts/`](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/tree/research-pre-phase-3/scripts) | 98 | Earlier experiments, analysis, builds and developer launchers |
| [`tools/`](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/tree/research-pre-phase-3/tools) outside `car-test/` | 28 | API 22, evening, M5 and M6 tools and offline integrity checks |
| `tools/car-test/CarTest.Core.ps1`, `Test-CarTestOffline.ps1` and `fixtures/api22-service-response.json` | 3 | Earlier car-test harness and its fixture |
| `tools/car-test/Test-PublicReceiverChanges.ps1` | 1 | Obsolete test command whose archived inputs had already been removed |

Separately, [the Go host runner](../tests/host_test.go) replaces `Test-PublicInputPcm.ps1` and `Test-VideoGeometry.ps1`. The two old wrappers are also available on the tag. The optional Windows diagnostic builder remains in `diagnostic-app/`.

## Inspect an older revision

Run from a clone of this fork. The worktree command uses a separate directory and leaves your current checkout in place.

```sh
git fetch origin tag research-pre-phase-3
git rev-parse "research-pre-phase-3^{commit}"
git worktree add --detach ../hackura-research research-pre-phase-3
```

The earlier media and navigation test fixtures are available at [`b0f4e87`](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/tree/b0f4e87910f87a2a9febb6a5ea0a99239653621d). The pre-Phase 3 tag preserves the tree as it was at the merge, including the missing fixtures. Use the archived scripts as historical references. Some rely on private inputs, machine-specific paths or physical hardware.
