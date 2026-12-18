# Start here

[Home](README.md) · [Installer guide](installer/README.md) · [Receiver tests](tests/README.md) · [Research archive](docs/ARCHIVE.md)

## Choose a starting point

- **Try the installer.** Start with [Windows](installer/README.md#windows-x64), [Linux](installer/README.md#linux-x86-64) or [NixOS](installer/README.md#nixos). Select **Diagnostics** to check the distributed APK entirely on your computer.
- **Test the Java receiver.** Run the [offline host tests](tests/README.md) with Go and JDK 17. These exercise input, audio, geometry and policy logic without a phone or car.
- **Build the public diagnostic app.** Follow the [diagnostic guide](diagnostic-app/README.md). Building an APK uses a local signing identity. Keep its password out of command arguments and Git.
- **Understand a vehicle result.** Read [compatibility](docs/COMPATIBILITY.md) and the [development log](docs/DEVELOPMENT-LOG.md). The [porting notes](docs/PORTING.md) describe how to evaluate another head unit.

A checkout contains the receiver's public source only. The Go installer can use an existing signed receiver APK or a separately prepared local project. It does not retrieve proprietary inputs from a car. The diagnostic app and receiver have separate package IDs and signing identities.

## Check your changes locally

Run the following in order, starting at the repository root. Both directories are independent Go modules. The receiver suites need JDK 17 on `PATH` or a valid `JAVA_HOME`.

```text
cd installer
go vet ./...
go test -count=1 ./...
go run . verify --target diagnostic
cd ../tests
go vet ./...
go test -count=1 -v ./...
```

The installer tests use simulated devices. To test APK compilation with disposable keys, see [Android integration tests](installer/README.md#troubleshooting-and-tests). For the standalone Nix package, run `nix-build` in `installer/`. To validate the development shell without entering it, run `nix-instantiate shell.nix` there.

## Automated validation

The [validation workflow](.github/workflows/validate.yml) runs on pushes to `main` and `phase-*` branches, pull requests targeting `main` and manual dispatch. It uses read-only repository access. Windows and Linux jobs build the CLI and embedded GUI, run the installer tests and JDK 17 receiver checks, and verify the public diagnostic APK. Linux also checks the file inventory.

The Nix job on a Linux runner builds the pinned Nix package, runs the resulting executable and evaluates the NixOS development shell. It does not boot a vehicle or a NixOS VM. Android signing tests remain opt-in for local development. GitHub may require the fork owner to enable workflows in the Actions tab.

## Update the public inventory

[PUBLIC-MANIFEST.json](PUBLIC-MANIFEST.json) lists the path, byte count and SHA-256 of every tracked file except the inventory itself. The [manifest command](tests/cmd/manifest/main.go) reads the Git index so local line endings, untracked build outputs and private working directories do not change the recorded hashes.

1. Stage only reviewed public files. Inspect `git diff --cached --stat` and check for private material. The inventory records what is staged and cannot determine whether a file is safe to share.
2. From `tests/` run `go run ./cmd/manifest -write`.
3. Review and stage `../PUBLIC-MANIFEST.json`. Run `go run ./cmd/manifest` from `tests/` to check it. Repeat after any change to the staged contents.

## Before using a vehicle

Obtain the owner's permission, park, maintain stable power and check the USB connection. Verify the target and the APK's trusted origin. Stop if the installer reports a mismatch or the platform refuses a request. Restore the previous USB mode after disconnecting. Keep raw logs local and redact identifiers before sharing a report.

For old scripts and paths, use the [archive guide](docs/ARCHIVE.md).
