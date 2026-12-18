# Changelog

## Phase 3 · Repository modernization

- Preserved the 218-file tree at [`research-pre-phase-3`](docs/ARCHIVE.md). Retired the 130 reviewed research and tooling paths from active development.
- Moved Java receiver code to [`receiver/`](receiver/) and retained Java tests to [`tests/`](tests/). Replaced two PowerShell test wrappers with a Go runner covering five suites on JDK 17.
- Added a repeatable Git index check for [`PUBLIC-MANIFEST.json`](PUBLIC-MANIFEST.json). See [inventory maintenance](START-HERE.md#update-the-public-inventory).
- Added [GitHub Actions validation](.github/workflows/validate.yml) for Windows and Linux builds, Java host tests, the public inventory and the Nix package and shell.
- Separated [compatibility evidence](docs/COMPATIBILITY.md), [upstream development history](docs/DEVELOPMENT-LOG.md) and [porting guidance](docs/PORTING.md) from current installer instructions.

The installer remains at version 0.2.0. This reorganization does not change the receiver's Java implementation, the published diagnostic APK or the existing signing identity.

## Phase 2 · Go installer 0.2.0

[Merged in PR #1](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/pull/1). Added a browser GUI and CLI sharing the same Go code, portable Java build orchestration, local package verification, compatibility checks and a pinned Nix development shell. Public diagnostics and privately prepared receiver builds remain separate.
