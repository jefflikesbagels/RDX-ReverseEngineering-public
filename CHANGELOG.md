# Changelog

## Phase 4 · Desktop wizard and release packaging · 0.3.0 prerelease

- Added a [Wails v2 desktop wizard](installer/desktop/) that uses the same Go engine as the [CLI](installer/README.md). The wizard bundles the public diagnostic app. A working Hackura receiver still requires a trusted signed APK or separately prepared private inputs.
- Kept the CLI and local browser interface in `installer/`. Running `hackura` without arguments or with `gui` still opens the browser interface. The desktop wizard builds separately from `installer/desktop/` with Go 1.26 or later.
- Added `--self-test` to check the desktop interface files and embedded diagnostic without opening a window. [GitHub Actions](.github/workflows/validate.yml) builds Windows and Linux packages, separate CLI archives, NixOS source and a prebuilt Nix closure.
- Added a release workflow that checks all six artifacts against `SHA256SUMS`. Publication requires a pushed tag matching the installer version, such as `v0.3.0`, that still points to the tested commit. See the [v0.3.0 prerelease](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/tag/v0.3.0) for downloads and checksums.

The desktop and packaging checks provide no evidence of physical vehicle compatibility. See the [dated vehicle observations](docs/COMPATIBILITY.md) for the original receiver tests.

## Phase 3 · Repository modernization

- Preserved the 218-file tree at [`research-pre-phase-3`](docs/ARCHIVE.md). Retired the 130 reviewed research and tooling paths from active development.
- Moved Java receiver code to [`receiver/`](receiver/) and retained Java tests to [`tests/`](tests/). Replaced two PowerShell test wrappers with a Go runner covering five suites on JDK 17.
- Added a repeatable Git index check for [`PUBLIC-MANIFEST.json`](PUBLIC-MANIFEST.json). See [inventory maintenance](START-HERE.md#update-the-public-inventory).
- Added [GitHub Actions validation](.github/workflows/validate.yml) for Windows and Linux builds, Java host tests, the public inventory and the Nix package and shell.
- Separated [compatibility evidence](docs/COMPATIBILITY.md), [upstream development history](docs/DEVELOPMENT-LOG.md) and [porting guidance](docs/PORTING.md) from current installer instructions.

The installer stayed at version 0.2.0 during Phase 3. The reorganization left the receiver's Java implementation, published diagnostic APK and signing identity unchanged.

## Phase 2 · Go installer 0.2.0

[Merged in PR #1](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/pull/1). Added a browser GUI and CLI sharing the same Go code, portable Java build orchestration, local package verification, compatibility checks and a pinned Nix development shell. Public diagnostics and privately prepared receiver builds remain separate.
