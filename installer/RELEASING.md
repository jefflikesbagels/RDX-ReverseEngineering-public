[Installer guide](README.md) · [Packaging scripts](packaging/README.md) · [Workflow](../.github/workflows/validate.yml) · [Changelog](../CHANGELOG.md)

# Release Hackura Installer

**Pushing a matching version tag publishes a GitHub Release.** The workflow marks `v0.3.0` as a prerelease and excludes it from Latest. Other matching versions keep the standard release behavior. To rehearse the complete build, select **Actions → Validate Hackura → Run workflow** and choose the candidate branch. A manual run never publishes, even if its ref is a tag.

Run the commands below from the repository root. The examples use installer version `0.3.0`. Use a clean checkout of the public fork. Keep private projects, receiver APKs, signing keys, vehicle data and logs outside it. Releases include **Head Unit Diagnostics**. A working Hackura receiver requires separately prepared inputs.

## 1. Prepare the version

1. Set the single line `const Version = "0.3.0"` in [app.go](internal/app/app.go). The workflow reads that line and accepts three decimal components without leading zeros. Use the **v** prefix only in the Git tag.
2. Update `version` in [default.nix](default.nix) and [desktop.nix](desktop.nix) to the same value. Review the [changelog](../CHANGELOG.md), [project overview](../README.md), [installer guide](README.md) and [packaging examples](packaging/README.md).
3. Check the [desktop module](desktop/go.mod) and [checksums](desktop/go.sum) for dependency changes. If they changed, [refresh the Nix dependency hash](#refresh-the-nix-dependency-hash).
4. Keep the public diagnostic version independent of the installer version. [Resource generation](desktop/cmd/prepare/main.go) verifies the APK against [its pinned SHA-256](internal/artifact/artifact.go). Investigate any mismatch before continuing. Never substitute a locally signed or private APK for the reviewed public file.

## 2. Check the code and public inventory

Use Go 1.26 or later for the desktop module and JDK 17 for the Java checks. Install the [platform build dependencies](README.md#build-the-desktop-wizard). Stop at the first failure.

```sh
go -C tests vet ./...
go -C tests test -count=1 -v ./...
go -C installer vet ./...
go -C installer test -count=1 ./...
go -C installer run . verify --target diagnostic
go -C installer/desktop generate .
go -C installer/desktop mod verify
```

The desktop is a nested Go module, so tests in `installer/` alone skip it. Choose the appropriate production build below. The [packaging guide](packaging/README.md) lists the dependencies for NSIS and AppImage.

### Windows x64

Run in PowerShell with NSIS 3 installed. Keep the desktop and CLI in separate folders because Windows treats `Hackura.exe` and `hackura.exe` as the same filename.

```powershell
New-Item -ItemType Directory -Force dist
go -C installer/desktop test -count=1 -tags desktop,production ./...
go -C installer/desktop build -trimpath -tags desktop,production -ldflags '-H windowsgui' -o ../../dist/Hackura.exe .
powershell -NoProfile -File installer/packaging/setup.ps1 -Binary dist/Hackura.exe -Output dist/Hackura-Setup.exe -Version 0.3.0
```

### Linux x86-64

The Ubuntu 24.04 job uses `xvfb`, `xauth` and `dbus-x11` for the window test. The packager uses the pinned AppImage runtime and `squashfs-tools`.

```sh
mkdir -p dist
go -C installer/desktop test -count=1 -tags desktop,production,webkit2_41 ./...
go -C installer/desktop build -trimpath -tags desktop,production,webkit2_41 -o ../../dist/hackura-desktop .
WEBKIT_DISABLE_DMABUF_RENDERER=1 LIBGL_ALWAYS_SOFTWARE=1 \
  xvfb-run -a dbus-run-session -- dist/hackura-desktop --ui-test
bash installer/packaging/appimage.sh dist/hackura-desktop dist/Hackura.AppImage 0.3.0
dist/Hackura.AppImage --appimage-extract-and-run --self-test
```

For NixOS, use the [desktop derivation](README.md#nixos). The release workflow builds it from the same source archive that users download.

### Update the inventory

Stage only the reviewed public changes. Inspect the staged file list and diff before regenerating [PUBLIC-MANIFEST.json](../PUBLIC-MANIFEST.json). The inventory hashes the Git index. It cannot tell whether a file is safe to publish.

```sh
git diff --cached --stat
git diff --cached --check
go -C tests run ./cmd/manifest -write
git diff -- PUBLIC-MANIFEST.json
git add PUBLIC-MANIFEST.json
go -C tests run ./cmd/manifest
```

Repeat the inventory step after any further staged change. Commit the reviewed files and inventory together.

## 3. Review the candidate builds

| Event | What [Validate Hackura](../.github/workflows/validate.yml) does |
| --- | --- |
| Pull request to `main` or push to `phase-*` | Checks the public inventory, Java tests, Go packages and desktop builds. Also evaluates the Nix shell and builds the CLI and desktop with Nix. |
| Push to `main` or manual run | Runs those checks, packages all platforms and uploads the packages and checksums as workflow artifacts. |
| Push of a `v*` tag | Rejects any tag that differs from `v` followed by the exact installer version. A matching tag runs the full build and publishes after all checks pass. |

Download the artifacts from **one successful run**. Extract the outer GitHub Actions ZIPs into a common directory. Keep the six inner packages intact.

| Artifact | Expected files |
| --- | --- |
| `packages-Windows` | `Hackura-Setup.exe`, `hackura-cli-windows-amd64.zip` |
| `packages-Linux` | `Hackura.AppImage`, `hackura-cli-linux-amd64.tar.gz` |
| `packages-NixOS` | `hackura-nixos-source.tar.gz`, `hackura-nixos-x86_64.nar.zst` |
| `checksums` | `SHA256SUMS` with one entry per package |

In that directory, run `sha256sum --strict -c SHA256SUMS` on Linux. All six entries should report `OK`. In PowerShell, compare each `Get-FileHash -Algorithm SHA256` result with the matching filename in `SHA256SUMS`. For example, use `Get-FileHash -Algorithm SHA256 .\Hackura-Setup.exe`.

**The workflow does not code-sign the desktop installers or CLI binaries.** Checksums detect changed files. They cannot establish who published a package if the checksum file came from the same compromised source. Confirm the repository, run, tag and commit independently. The bundled Android diagnostic has its own signature.

### Smoke tests and limits

- **Desktop** · `--version` identifies the build. `--self-test` checks the embedded interface files and verifies the public diagnostic without opening a window. On Linux, `--ui-test` opens the wizard in a virtual display, selects **Try Diagnostics** and waits for the **Diagnostics verified** dialog.
- **Windows** · CI runs the per-user NSIS setup silently, checks the installed program, uninstalls it and checks that an unrelated file survives. Test visible setup, shortcuts and the WebView2 experience on a Windows desktop.
- **Linux** · CI runs the AppImage with `--appimage-extract-and-run`. Check normal launch on a host with FUSE, GTK 3 and WebKitGTK 4.1 as well.
- **CLI** · The workflow extracts each archive and runs `verify --target diagnostic`. Keep the bundled `diagnostic-app/` and `downloads/` directories with the executable.
- **NixOS** · CI builds from the archived source, checks the desktop entry, icon and executable, then exports the runtime closure and checks its compressed stream. Exercise the [import or source build](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/nixos.md) on NixOS. If trust policy rejects the closure, build from the reviewed source.

These checks do not establish physical USB access, vehicle compatibility or Android Auto behavior. Record any hands-on results separately and identify the tested build.

## 4. Publish the tested commit

After the reviewed change lands on `main`, find the full commit SHA of the successful `main` run. Fetch the branch and compare the printed SHA with that run. Stop if they differ.

```sh
git fetch origin main
git rev-parse origin/main
```

When ready to publish, create an annotated tag on that commit and push only the new tag. Substitute the release version in both commands.

```sh
git tag -a v0.3.0 origin/main -m "Hackura Installer 0.3.0"
git push origin refs/tags/v0.3.0
```

Watch the **tag run**. It rebuilds the packages. Only the publish job receives repository write access. It rechecks the tag's commit and the downloaded checksums before creating the [GitHub Release](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases). Verify the six assets against that release's own `SHA256SUMS`. GitHub's automatic source archives are additional downloads outside this checksum list.

If a run fails, inspect its first failing step. Retry a transient failure on the same commit after checking for an existing release or draft. For a code or packaging correction, prepare a fresh version and tag. Keep published tags and assets immutable.

## Refresh the Nix dependency hash

The desktop derivation uses `proxyVendor = true` for external Go dependencies. The shared installer engine comes from the local parent module. The standalone CLI has its own [derivation](default.nix) with `vendorHash = null`.

1. Review the module changes and run `go -C installer/desktop mod tidy` and `go -C installer/desktop mod verify`. Review the resulting diff.
2. Temporarily set `vendorHash = pkgs.lib.fakeHash;` in [desktop.nix](desktop.nix). Run `nix-build installer/desktop.nix --no-out-link` on x86-64 Linux with Nix. The dependency fetch should fail with a fixed-output hash mismatch.
3. Confirm the mismatch refers to the desktop Go dependencies. Copy the complete `sha256-…` value reported under `got` into the quoted `vendorHash`. The separate [nixpkgs pin](nixpkgs.nix) covers a different download.
4. Run the checks below and stage the reviewed changes before refreshing the inventory. Never commit the temporary hash.

```sh
nix-build installer/desktop.nix -o installer/result-desktop
installer/result-desktop/bin/hackura-desktop --version
installer/result-desktop/bin/hackura-desktop --self-test
```
