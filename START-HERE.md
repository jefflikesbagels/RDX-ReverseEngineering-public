# Start here

[Home](README.md) · [User guide](https://github.com/jefflikesbagels/hackura-docs) · [Installer guide](installer/README.md) · [Receiver tests](tests/README.md) · [Research archive](docs/ARCHIVE.md)

## Choose a starting point

- **Try the desktop wizard.** Start with [Windows](installer/README.md#windows-x64), [Linux](installer/README.md#linux-x86-64) or [NixOS](installer/README.md#nixos). Select **Try Diagnostics** to verify the bundled APK entirely on your computer. Choose **Get started** for the [guided installation](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/install.md).
- **Work from a terminal.** Use the [CLI reference](installer/README.md#terminal-reference). The CLI executable opens the classic local browser interface when run without arguments or with `gui`.
- **Test the Java receiver.** Run the [offline host tests](tests/README.md) with Go and JDK 17. These exercise input, audio, geometry and policy logic without a phone or car.
- **Build the public diagnostic app.** Follow the [diagnostic guide](diagnostic-app/README.md). Building an APK uses a local signing identity. Keep its password out of command arguments and Git.
- **Understand a vehicle result.** Read [compatibility](docs/COMPATIBILITY.md) and the [development log](docs/DEVELOPMENT-LOG.md). The [porting notes](docs/PORTING.md) describe how to evaluate another head unit.

A checkout contains the receiver's public source only. The Go installer can use an existing signed receiver APK or a separately prepared local project. It does not retrieve proprietary inputs from a car. The diagnostic app and receiver have separate package IDs and signing identities.

## Check your changes locally

The repository has three Go modules. Each requires its own test command. The nested desktop module imports the installer engine through a local `replace` directive, so keep the repository layout intact.

| Module | Purpose | Requirements |
| --- | --- | --- |
| [`installer/desktop/`](installer/desktop/) | Wails v2 wizard | Go 1.26+ and the [platform dependencies](installer/README.md#build-the-desktop-wizard) |
| [`installer/`](installer/) | Shared Go engine, CLI and browser interface | Go 1.22+ |
| [`tests/`](tests/) | Java receiver checks | Go 1.22+ and JDK 17 on `PATH` or via `JAVA_HOME` |

### Desktop wizard

Start at the repository root. The first run may download Go modules. The generator verifies the public diagnostic, copies it into the desktop bundle and prepares Windows resources on Windows.

```text
cd installer/desktop
go generate .
go mod verify
go test ./...
```

Next, follow the [platform build instructions](installer/README.md#build-the-desktop-wizard) and run the resulting desktop executable with `--self-test`. This checks the interface files and embedded APK without opening a window. Launch the wizard normally and choose **Try Diagnostics** to check the interface itself. Keep generated files out of commits.

### Installer and receiver

Start again at the repository root.

```text
cd installer
go vet ./...
go test -count=1 ./...
go run . verify --target diagnostic
cd ../tests
go vet ./...
go test -count=1 -v ./...
```

The installer tests use simulated devices. To test APK compilation with disposable keys, see [Android integration tests](installer/README.md#troubleshooting-and-tests). In `installer/`, run `nix-build desktop.nix` for the wizard or `nix-build default.nix` for the CLI. To evaluate the development shell without entering it, run `nix-instantiate shell.nix` there.

## Automated validation

The [validation workflow](.github/workflows/validate.yml) runs on pushes to `main`, `phase-*` branches and `v*` tags, pull requests targeting `main` and manual dispatch. Windows and Linux jobs build the desktop wizard and CLI, run the Go tests and JDK 17 receiver checks, and verify the public diagnostic APK. Linux also checks the file inventory.

The Nix job evaluates the development shell and builds the CLI and desktop packages on Ubuntu. These checks leave NixOS USB permissions and real vehicle behavior untested. Android signing tests remain opt-in for local development.

Pushes to `main`, manual runs and matching version tags also exercise packaging. Only the publication job has write access. It requires a pushed tag matching the installer version, verifies the tag still points to the tested commit and checks the package hashes. A manual run can test packaging without publishing. See [release instructions](installer/RELEASING.md) and [available releases](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases).

## Update the public inventory

[PUBLIC-MANIFEST.json](PUBLIC-MANIFEST.json) lists the path, byte count and SHA-256 of every tracked file except the inventory itself. The [manifest command](tests/cmd/manifest/main.go) reads the Git index so local line endings, untracked build outputs and private working directories do not change the recorded hashes.

1. Stage only reviewed public files. Inspect `git diff --cached --stat` and check for private material. The inventory records what is staged and cannot determine whether a file is safe to share.
2. From `tests/` run `go run ./cmd/manifest -write`.
3. Review and stage `../PUBLIC-MANIFEST.json`. Run `go run ./cmd/manifest` from `tests/` to check it. Repeat after any change to the staged contents.

## Before using a vehicle

Obtain the owner's permission, park, maintain stable power and check the USB connection. Verify the target and the APK's trusted origin. Stop if the installer reports a mismatch or the platform refuses a request. Restore the previous USB mode after disconnecting. Keep raw logs local and redact identifiers before sharing a report.

For old scripts and paths, use the [archive guide](docs/ARCHIVE.md).
