# Desktop packaging

[Installer guide](../README.md) · [Release workflow](../RELEASING.md) · [NixOS desktop derivation](../desktop.nix)

These scripts package an existing native desktop build. For a source build, follow [Build the desktop wizard](../README.md#build-the-desktop-wizard) first. The Wails executable already embeds its interface, icon and the pinned public diagnostic. The desktop packages ship independently of the CLI archives.

Run the commands below from the repository root. Use the version in `installer/internal/app/app.go`. The examples use `0.3.0`.

## Windows x64

Use NSIS 3 with the standard Modern UI components. The build helper searches `PATH` and both Program Files locations for `makensis.exe`. It checks that the input is a Windows x64 GUI executable.

```powershell
powershell -NoProfile -File installer/packaging/setup.ps1 -Binary dist/Hackura.exe -Output dist/Hackura-Setup.exe -Version 0.3.0
```

PowerShell is used on the build host only. The resulting setup program runs as the current user and installs `Hackura.exe` under `%LOCALAPPDATA%\Programs\Hackura`. It adds Start menu and desktop shortcuts and registers **Hackura** in Windows **Installed apps**. Close Hackura before updating or removing it.

Setup checks the [machine and per-user WebView2 registrations](https://learn.microsoft.com/microsoft-edge/webview2/concepts/distribution#detect-if-a-webview2-runtime-is-already-installed). If neither contains a runtime, setup offers to open Microsoft's download page and exits. Install the **Evergreen Runtime** and rerun setup. Silent mode (`/S`) exits with code 3 if WebView2 is missing.

Uninstall removes the shortcuts, installer registration and application binaries. It preserves the user's workspace, tool cache, signing keys and unrelated files. It does not connect to the car or remove an Android app.

## Linux x86-64

Build on a compatible glibc distribution. The release workflow uses Ubuntu 24.04. In addition to the [desktop build dependencies](../README.md#build-the-desktop-wizard), use Bash, GNU coreutils, `file`, binutils, `curl` and `squashfs-tools`.

```sh
bash installer/packaging/appimage.sh dist/hackura-desktop dist/Hackura.AppImage 0.3.0
dist/Hackura.AppImage --appimage-extract-and-run --version
dist/Hackura.AppImage --appimage-extract-and-run --self-test
```

The packager checks the ELF architecture and dynamic dependencies, then downloads the [AppImage type-2 runtime from the dated 20251108 release](https://github.com/AppImage/type2-runtime/releases/tag/20251108). It verifies the SHA-256 pinned in [appimage.sh](appimage.sh) before combining the runtime with a SquashFS image. For an offline build, set `APPIMAGE_RUNTIME_FILE` to an already downloaded `runtime-x86_64`. The same checksum check applies. Use `--appimage-help` to review the runtime notices.

**Host requirements** include GTK 3, WebKitGTK 4.1, `ldd` and a graphical session. On Ubuntu 24.04 and Debian 13 the runtime packages are `libgtk-3-0t64` and `libwebkit2gtk-4.1-0`. The host supplies GTK, GLib and WebKit, including matching helper processes. [AppRun](AppRun) checks library resolution before launch. If a library is missing, start from a terminal to see the details.

Make the downloaded file executable with `chmod +x Hackura.AppImage`. Run `./Hackura.AppImage` with FUSE available, or `./Hackura.AppImage --appimage-extract-and-run` without FUSE. The fallback still needs the same libraries. NixOS users should use the [NixOS package](../README.md#nixos).

## Before release

Check the package's `--version` and `--self-test` output against the build. On Windows, run the installed `Hackura.exe` with these options. On Linux, test the packaged AppImage as above. The self-test verifies the embedded assets and public diagnostic without opening a window or connecting to a vehicle. Check window launch, shortcuts and removal separately on each supported desktop. Publish the [release checksums](../RELEASING.md) alongside the packages.
