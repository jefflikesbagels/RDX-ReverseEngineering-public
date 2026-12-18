# Hackura Installer for Windows, Linux and NixOS

[Project overview](../README.md) · [Illustrated user guide](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/install.md) · [Build from source](#build-the-desktop-wizard) · [CLI](#terminal-reference) · [Releases](RELEASING.md)

**Hackura Desktop 0.3.0** opens a native wizard using Wails v2 and the operating system's webview. The interface and public diagnostic APK are embedded in the executable. Help links open in the default browser. The separate [CLI](#terminal-reference) shares the same Go engine and retains the [classic browser interface](#classic-browser-interface).

## Start without a vehicle

Open **Hackura Installer** and select **Try Diagnostics** on the welcome screen. The **Diagnostics verified** dialog shows the app and its SHA-256. This checks the bundled APK against its pinned digest on your computer. It requires no USB connection, signing key or Android SDK. The display, input and sound tests themselves run on Android.

| What you have | Choose | What you can do |
| --- | --- | --- |
| The desktop installer | **Diagnostics** | Verify the bundled [public APK](../downloads/headunit-diagnostics-0.1.0.apk) and review installation on a matching head unit. To rebuild the app, use the [CLI](#build-a-signed-android-app). |
| An authorized, signed Hackura APK | **Hackura** | Verify the package, review the intended head unit and install or update it. |
| A prepared, private tester project | **Hackura** | Compile local Java sources, package prepared resources and sign with the owner's identity. |

The [public Java source](../receiver/) is available for review and host tests. Keep the prepared project in a separate folder outside this checkout. The public checkout does **not** contain a working Hackura receiver or the vehicle-specific inputs. A clean T400b ZIP by itself lacks the prepared inputs for a receiver build. This installer never retrieves credentials or vendor libraries from a vehicle. Its install action uses the standard Android package manager. Startup, accessibility and Android settings permissions remain manual. Package installation alone cannot establish that projection works.

## Get the desktop app

Check [GitHub Releases](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases) for your platform. Download the package and `SHA256SUMS` from the same trusted release. Compare the full digest with the entry for the exact filename. Stop on a mismatch. A matching checksum helps detect damaged or changed files. It cannot establish the publisher's identity independently of the download source.

If the desired release is unavailable, [build from source](#build-the-desktop-wizard). The [release workflow](RELEASING.md) publishes packages only after a matching version tag passes validation.

### Windows x64

Use PowerShell in the download folder to check the installer.

```powershell
(Get-FileHash -Algorithm SHA256 .\Hackura-Setup.exe).Hash
```

Run `Hackura-Setup.exe`. If prompted, install the [Microsoft Edge WebView2 Evergreen Runtime](https://developer.microsoft.com/microsoft-edge/webview2/#download-section) and run Setup again. Setup installs the wizard for your account under `%LOCALAPPDATA%\Programs\Hackura` and adds Start menu and desktop shortcuts. Launch **Hackura** from either shortcut.

Removing the Windows program leaves your projects, keys, downloaded tools and head-unit applications in place. For driver and USB guidance, see [Windows setup](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/windows.md).

### Linux x86-64

The AppImage uses the host's GTK 3 and WebKitGTK 4.1 libraries. Ubuntu 24.04 and Debian 13 provide them as `libgtk-3-0t64` and `libwebkit2gtk-4.1-0`. Check the download first.

```sh
sha256sum Hackura.AppImage
```

After matching the digest, run the AppImage as your regular user.

```sh
chmod +x Hackura.AppImage
./Hackura.AppImage --self-test
./Hackura.AppImage
```

If mounting the image fails, use `./Hackura.AppImage --appimage-extract-and-run`. See [Linux setup](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/linux.md) for USB access.

### NixOS

On x86-64 NixOS, build the [desktop package](desktop.nix) in the repository's `installer/` directory. From a verified `hackura-nixos-source.tar.gz`, extract the archive and use `hackura/installer/` instead. The desktop package includes ADB and its graphical dependencies. The Android SDK stays separate.

```sh
nix-build desktop.nix -o result-desktop
./result-desktop/bin/hackura-desktop --self-test
./result-desktop/bin/hackura-desktop
```

The [NixOS guide](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/nixos.md) covers the prebuilt `hackura-nixos-x86_64.nar.zst` closure and USB permissions. For the standalone CLI, use `nix-build default.nix -o result-cli` and `./result-cli/bin/hackura`.

To build Android apps or inspect a private APK, review the [Android SDK terms](https://developer.android.com/studio#terms). The pinned [shell.nix](shell.nix) allows unfree packages and accepts that license for this import. If you agree, run `nix-shell` in `installer/` and launch the program from inside the shell.

The shell uses [pinned nixpkgs](nixpkgs.nix) for Go, GTK 3, WebKitGTK 4.1, xdg-utils, Temurin 17, Platform 33, Build-Tools 32.0.0 and platform-tools. It sets `JAVA_HOME`, `ANDROID_HOME`, `ANDROID_SDK_ROOT` and `PATH` for that terminal. The generic downloader stays off on NixOS.

## Prepare the computer

1. In the desktop wizard, select **Get started**. The **Computer** screen checks your tools automatically. Use **Check tools** to repeat the check. From the CLI, use `hackura doctor` to print detected paths. On Linux, prefix local commands with `./`.
2. On Windows or other Linux distributions, run `hackura setup` or **Set up tools** on Wi-Fi if needed. You must agree to the [SDK terms](https://developer.android.com/studio#terms) before the download. Setup checks the pinned Temurin and Android tool archives and installs missing packages under your user cache. Windows uses command-line tools build 11076708 to avoid the T400b SDK Manager problem.
3. For manual setup, set `JAVA_HOME` to a JDK 17 home and `ANDROID_HOME` or `ANDROID_SDK_ROOT` to an SDK with `platform-tools`, `platforms/android-33` and `build-tools/32.0.0`. The CLI also recognizes common system and tester-kit paths. Only select trusted project folders, since they may supply executable tools.

The exact public diagnostic can be verified by its pinned SHA-256 alone. Head unit checks use ADB. Rebuilt and private APKs require Java and Android tools to inspect their signatures and package identity.

## Use the desktop wizard

**Physical vehicle validation is still pending.** The [compatibility observations](../docs/COMPATIBILITY.md) cover earlier receiver builds. Use only a head unit you own or have permission to test. Work while parked, maintain stable power and disconnect the phone.

1. **Computer** · Choose **Get started**, then **Check tools**. Use **Set up tools** if needed or enter the Nix shell. Choose **Continue**.
2. **Connect** · Record the original USB mode. Follow the [head-unit guide](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/developer-mode.md) and connect one head unit to the laptop's data cable. Disconnect other Android devices and close emulators. Authorize only your own computer. Select **Check connection**.
3. **Compatibility** · Review the profile, select **Save report** and choose **Continue**. Stop on a mismatch. The reference profile compares hardware, software, physical screen size and factory packages. A match alone cannot establish safe operation.
4. **Application** · Choose **Diagnostics** for the embedded test app. For **Hackura**, use **Choose APK** for a trusted signed package or **Build from source** for a [prepared private project](#build-a-signed-android-app). Select **Verify package**. Check the app identity and SHA-256 against a trusted source.
5. **Review install** · Check the head unit, package, digest and intended change. A valid APK signature alone cannot establish who supplied the file. Cancel if anything is unexpected. Select **Install** only when ready. Confirmations expire after three minutes. The installer rechecks the device and package before applying changes.
6. **Finish** · Read the result. Check the version on the unit after an update. If interrupted, check the installed state before retrying. Disconnect the laptop, restore the original USB mode and verify normal operation while parked. Select **Finish** to return to the welcome screen.

### Manage and remove apps

**Manage** is available from the sidebar throughout the wizard. Check installed packages, copy saved Hackura reports, list or rename saved phones and review app removal. Select a main phone and configure projection inside Hackura. Before removal, disable wireless projection and restore previous settings using the procedure for the installed version. **Uninstall removes the selected app and its data.** It does not restore changed system settings or clear manufacturer warnings. See [logs, updates and removal](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/maintenance.md).

### Where files go

The default desktop workspace is `%APPDATA%\Hackura\Workspace` on Windows and `$XDG_CONFIG_HOME/Hackura/Workspace` on Linux (normally `~/.config/Hackura/Workspace`). Expand **Project and report folder** on **Computer** to see or change the location. Choosing a private project changes the active folder for subsequent operations.

Reports go under `build/reports/`, copied logs under `build/car-logs/` and generated APKs under `build/` in the active folder. Keep these files private. The desktop program checks the bundled diagnostic before using a temporary copy and removes that copy on normal exit.

## Build the desktop wizard

Start in the **repository root** with Go 1.26 or later. The [desktop module](desktop/go.mod) uses Wails v2 and a local `replace` directive pointing to its parent Go module. Keep the source tree intact. The first build may fetch modules. The interface uses embedded HTML, CSS and JavaScript, so no Node.js or separate Wails CLI is required.

`go generate .` verifies the public diagnostic against its pinned digest and stages it for embedding. On Windows it also creates the icon and display scaling resources. Repeat generation after changing revisions. Stop at the first failure to avoid testing a stale executable.

### Windows build

Use PowerShell on Windows x64 with the WebView2 Runtime.

```powershell
cd installer/desktop
go generate .
go test ./...
go build -trimpath -tags 'desktop,production' -ldflags '-H windowsgui' -o Hackura.exe .
$test = Start-Process -FilePath .\Hackura.exe -ArgumentList '--self-test' -Wait -PassThru
$test.ExitCode
```

Expect exit code `0`. Launch `.\Hackura.exe` for the wizard. Keep the desktop and CLI executables in separate directories because Windows treats their names as identical.

### Linux build

Use cgo with GTK 3, WebKitGTK 4.1 and `pkg-config`. On Ubuntu 24.04 the required development packages are `build-essential`, `pkg-config`, `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`. On NixOS use the [pinned desktop derivation](#nixos).

```sh
cd installer/desktop
go generate .
go test ./...
go build -trimpath -tags desktop,production,webkit2_41 -o hackura-desktop .
./hackura-desktop --version
./hackura-desktop --self-test
```

Launch `./hackura-desktop` for the wizard. On both systems `--self-test` checks the bundled interface files and verifies the diagnostic without opening a window or contacting a vehicle. Test the rendered interface separately with **Try Diagnostics**.

## Terminal reference

The separate [CLI](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/cli.md) is available as a build target in the parent `installer/` module. For release builds, look for `hackura-cli-windows-amd64.zip` or `hackura-cli-linux-amd64.tar.gz`. Verify the archive against `SHA256SUMS` and keep the extracted binary, `diagnostic-app/` and `downloads/` together.

To build from source, use Go 1.22 or later from `installer/`. The CLI needs no Wails dependencies.

| Platform | Build | Verify the public APK |
| --- | --- | --- |
| Windows | `go build -trimpath -o hackura.exe .` | `.\hackura.exe verify --target diagnostic` |
| Linux | `go build -trimpath -o hackura .` | `./hackura verify --target diagnostic` |
| NixOS | `nix-build default.nix -o result-cli` | `./result-cli/bin/hackura verify --target diagnostic` |

Supply options **after** the command. Use `--root DIR` for a trusted local project, `--target hackura` (default) or `--target diagnostic`, and `--apk FILE` for a specific signed APK. The default paths under the detected project root are `installer/app/hackura.apk` and `downloads/headunit-diagnostics-0.1.0.apk` respectively. Repeat the target and project options for each command. Use the path printed by `build` as `--apk` to select that output in a later command.

| Command | Result |
| --- | --- |
| `hackura doctor` | Print tool paths and report anything missing. |
| `hackura setup` | Prompt before installing missing prerequisites. |
| `hackura check` | Inspect one authorized head unit and report package status. |
| `hackura compat` | Save a compatibility report in `build/reports/` without the device serial. |
| `hackura verify --target diagnostic` | Check the diagnostic included in this repository. |
| `hackura build --root DIR` | Produce a new signed APK and `build.json` under `DIR/build/`. |
| `hackura install --root DIR --apk FILE` | Verify, check compatibility and prompt before installing or updating. |
| `hackura auto --root DIR` | Check compatibility, build from local inputs and review the fresh APK for install. |
| `hackura devices` | List saved Hackura phones with abbreviated, vehicle-specific IDs. |
| `hackura rename --id ID --name "My phone"` | Review a nickname change for a listed phone. |
| `hackura logs --root DIR` | Copy saved Hackura reports to `DIR/build/car-logs/`. |
| `hackura uninstall --target diagnostic` | Review removal of the diagnostic app. |

Type `YES` when ready, or press Enter to cancel. Exit codes are `0` for success, `1` for failures including mismatches, and `2` for cancellation or invalid options. There is no unattended approval switch.

## Classic browser interface

Running the **CLI executable** with no arguments or with `gui` starts its classic browser interface on the local loopback address. Use `.\hackura.exe gui --target diagnostic` on Windows or `./hackura gui --target diagnostic` on Linux. The desktop executable opens its own native window when launched without arguments.

Keep the terminal open. On Linux the launcher uses `xdg-open`. If the browser does not open, use the private URL in your terminal. The `gui --no-open` option prints the link without launching a browser. Never share or forward the URL. Use **Quit** to stop the server. Closing the browser tab alone leaves it running.

In this interface, choose **Hackura** or **Diagnostics** and set **Project folder** to the trusted project root. Relative APK paths resolve under that folder. **Verify** checks an existing package. **Build from source** compiles a prepared project. **Check unit** compares the connected head unit with the profile. The same [safety checks](#use-the-desktop-wizard) apply. **Review install** and **Build & install** both require confirmation before changing a package.

## Build a signed Android app

Keep the project private. Set the relevant password through your local secret manager or a hidden terminal prompt **before** launching the installer or build command. Ensure the process inherits the signing environment. Avoid passwords in command arguments, screenshots, logs and Git. Back up the keystore and its password separately. In-place updates require the same signing identity.

To rebuild the public app, use `hackura build --target diagnostic` in the CLI with the [diagnostic sources](../diagnostic-app/README.md). The desktop wizard uses the bundled version of Diagnostics and supports source builds for prepared Hackura projects.

| Target | Local input | Signing identity |
| --- | --- | --- |
| Diagnostics | `diagnostic-app/AndroidManifest.xml` and `diagnostic-app/source/` from the repository | `RDX_DIAGNOSTIC_SIGNING_PASSWORD`, `diagnostic-app/build/local-signing/public-diagnostic.p12` |
| Hackura | Prepared `app-source/` with `usb-helper/AndroidManifest.xml`, `usb-helper/source/`, `usb-helper/res/`, `src/`, `assets/` and `libs/<abi>/` | `HACKURA_SIGNING_PASSWORD`, `owner-key/owner-signing.p12`, alias `hackura-owner` |

Set `HACKURA_KEYSTORE` and `HACKURA_KEY_ALIAS` for an existing custom identity. For a new default identity the builder creates a keystore only in a new or empty signing folder. The original T400b password file is never loaded. A newly generated diagnostic key cannot update the distributed diagnostic in place.

The Java pipeline preserves the existing Java 7 source and bytecode targets on JDK 17, helper-source precedence, D8 with minimum API 21, AAPT resources and assets, APK alignment, local signing and signature checks. Each run uses a new directory. Keep the APK, metadata, owner project, signing keys, raw logs and all generated files out of Git.

## Troubleshooting and tests

- **Desktop window unavailable** · Check WebView2 on Windows or GTK 3 and WebKitGTK 4.1 on Linux. A passing `--self-test` checks packaged files only. For the native wizard, launch the desktop executable instead of the CLI's `gui` command.
- **Missing embedded diagnostic during compilation** · Restore the public APK in `downloads/` from a trusted checkout and repeat `go generate .` from `installer/desktop/`. Do not substitute an unverified file.
- **Missing project or APK** · Check the project root and target. A checkout of this fork has only the public diagnostic APK. A private receiver build requires its own prepared local inputs.
- **Signature or hash mismatch** · Stop. Check the matching `build.json` and the original signing identity. A failed build leaves earlier artifacts separate.
- **No device, offline or unauthorized** · Recheck ADB mode, USB data cable, permissions and the prompt on the head unit. A Nix shell alone cannot grant USB permissions.
- **Profile mismatch** · Review the report and stop. Do not force installation.
- **Package change unconfirmed** · Inspect the package state again. The installer requires both Android's success response and a matching package list.
- **Setup download failed** · Verify the network or use a manually installed toolchain. Keep checksum validation enabled.

Run `go test ./...` and `go vet ./...` in `installer/` for the CLI and shared engine. By default the device tests simulate ADB. The opt-in `RDX_TEST_ANDROID_BUILD=1 go test -count=1 ./internal/build` uses a real JDK and SDK to compile the public app and a synthetic owner project in temporary directories. It generates disposable test signing identities. No vehicle is involved.

The [desktop module](#build-the-desktop-wizard) and [receiver tests](../tests/README.md) run separately. See the [test guide](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/host-tests.md) for platform-specific commands and [troubleshooting](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/troubleshooting.md) for common errors.
