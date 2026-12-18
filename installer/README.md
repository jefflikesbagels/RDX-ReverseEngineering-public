# Hackura Installer for Windows, Linux and NixOS

[Project overview](../README.md) · [Receiver tests](../tests/README.md) · [Compatibility](../docs/COMPATIBILITY.md) · [Changelog](../CHANGELOG.md)

One Go executable contains both the graphical installer and the CLI. The GUI opens in your computer's default browser and runs on the local loopback interface. Both interfaces use the same Go engine and Java build tools. No PowerShell, Node.js, web hosting or Go module downloads are needed at runtime.

| What you have | Choose | What you can do |
| --- | --- | --- |
| This public fork | **Diagnostics** | Verify the [published APK](../downloads/headunit-diagnostics-0.1.0.apk), rebuild the Java test app or check a head unit. The app tests display, input and sound. |
| An authorized, signed Hackura APK | **Hackura** | Verify the package, review the intended head unit and install or update it. |
| A prepared, private tester project | **Hackura** | Compile local Java sources, package prepared resources and sign with the owner's identity. |

The [public Java source](../receiver/) is available for review and host tests. Keep the prepared project in a separate folder outside this checkout. The public checkout does **not** contain a working Hackura receiver or the vehicle-specific inputs. A clean T400b ZIP by itself lacks the prepared inputs for a receiver build. This installer never retrieves credentials or vendor libraries from a vehicle. Its install action uses the standard Android package manager. Startup, accessibility and Android settings permissions remain manual. Package installation alone cannot establish that projection works.

## Start without a vehicle

Use Go 1.22 or newer to build the program. Start in the repository's `installer` directory. Running the executable without arguments opens the GUI. If you already have the executable, skip the build command.

### Windows x64

```bat
go build -trimpath -o hackura.exe .
hackura.exe verify --target diagnostic
hackura.exe gui --target diagnostic
```

Use Command Prompt or double-click `hackura.exe` and select **Diagnostics**. Keep the console open during the session.

### Linux x86-64

```sh
go build -trimpath -o hackura .
./hackura verify --target diagnostic
./hackura gui --target diagnostic
```

The launcher uses `xdg-open`. If the browser does not open, use the private link printed in your terminal. Use `gui --no-open` to print the link without launching a browser. Never share or forward that link. Choose **Quit** to stop the local server. Closing the browser tab alone leaves it running.

### NixOS

Review the [Android SDK terms](https://developer.android.com/studio#terms) before launching the shell. The pinned [shell.nix](shell.nix) allows unfree packages and accepts that license for this import. Enter only if you agree.

```sh
nix-shell
go build -trimpath -o hackura .
./hackura doctor
./hackura gui
```

The shell selects Go, xdg-utils, Temurin 17, Platform 33, Build-Tools 32.0.0 and platform-tools using [pinned nixpkgs](nixpkgs.nix). It sets `JAVA_HOME`, `ANDROID_HOME`, `ANDROID_SDK_ROOT` and `PATH`. No `configuration.nix` changes or system rebuild are required for these tools. Use this shell in each new terminal. Android USB device permissions are separate. Keep the kit under your regular user account.

For the executable alone, `nix-build` in this directory produces `./result/bin/hackura`. The derivation includes only installer source and the embedded interface. To use the SDK, run the result inside the shell. The generic downloader stays off on NixOS.

## Prepare the computer

1. Run `hackura doctor` or select **Refresh**. The CLI prints detected paths. Hover over the GUI indicators to see them. On Linux, prefix local commands with `./`.
2. On Windows or other Linux distributions, run `hackura setup` or **Set up tools** on Wi-Fi if needed. You must agree to the [SDK terms](https://developer.android.com/studio#terms) before the download. Setup checks the pinned Temurin and Android tool archives and installs missing packages under your user cache. Windows uses command-line tools build 11076708 to avoid the T400b SDK Manager problem.
3. For manual setup, set `JAVA_HOME` to a JDK 17 home and `ANDROID_HOME` or `ANDROID_SDK_ROOT` to an SDK with `platform-tools`, `platforms/android-33` and `build-tools/32.0.0`. The CLI also recognizes common system and tester-kit paths. Only select trusted project folders, since they may supply executable tools.

The exact public diagnostic can be verified by its pinned SHA-256 alone. Head unit checks use ADB. Rebuilt and private APKs require Java and Android tools to inspect their signatures and package identity.

## Use the GUI

1. Choose **Hackura** or **Diagnostics**. Set **Project folder** to the absolute tester kit or repository root. A relative APK path resolves under this folder. The default paths are `installer/app/hackura.apk` and `downloads/headunit-diagnostics-0.1.0.apk` respectively.
2. Use **Verify** on an existing signed APK or **Build from source** on a prepared project. Check the hash against a trusted source. A valid signature alone cannot identify a trusted publisher.
3. Park the vehicle, maintain stable power and disconnect the phone. Use only a head unit you own or have permission to test. Record its original USB setting. Connect the laptop to the data port in ADB mode and authorize only your own computer.
4. Choose **Check unit**. Disconnect other Android devices and close emulators. Continue only on a **Match**. The T400b profile checks hardware and software properties, physical screen size and required factory packages. The result describes a reference profile, not proof of safe operation.
5. Select **Review install**. Check the target, file and SHA-256. Cancel if anything is unexpected. **Build & install** starts a fresh build and also stops for confirmation. Confirmations expire after three minutes. The installer rechecks the connected device and the selected package before applying changes.
6. Read the result. If an operation is interrupted, check the installed state again. Disconnect the laptop, restore the original USB mode and verify normal operation while parked.

Use **Manage** to check package status, copy saved Hackura reports, list and rename saved phones or remove the selected app. Select a main phone and configure projection inside Hackura. Before removal, disable wireless projection and restore any previous settings using the procedure for the installed version. **Uninstall removes app data.** It does not restore modified system settings or clear OEM warnings.

## Terminal reference

Supply options **after** the command. Use `--root DIR` for a trusted local project, `--target hackura` (default) or `--target diagnostic`, and `--apk FILE` for a specific signed APK. From this checkout the executable detects the repository root automatically.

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

## Build a signed Android app

Keep the project private. Set the relevant password through your local secret manager or a hidden terminal prompt **before** launching the GUI or build command. Avoid passwords in command arguments, screenshots, logs and Git. Back up the keystore and its password separately. In-place updates require the same signing identity.

| Target | Local input | Signing identity |
| --- | --- | --- |
| Diagnostics | `diagnostic-app/AndroidManifest.xml` and `diagnostic-app/source/` from the repository | `RDX_DIAGNOSTIC_SIGNING_PASSWORD`, `diagnostic-app/build/local-signing/public-diagnostic.p12` |
| Hackura | Prepared `app-source/` with `usb-helper/AndroidManifest.xml`, `usb-helper/source/`, `usb-helper/res/`, `src/`, `assets/` and `libs/<abi>/` | `HACKURA_SIGNING_PASSWORD`, `owner-key/owner-signing.p12`, alias `hackura-owner` |

Set `HACKURA_KEYSTORE` and `HACKURA_KEY_ALIAS` for an existing custom identity. For a new default identity the builder creates a keystore only in a new or empty signing folder. The original T400b password file is never loaded. A newly generated diagnostic key cannot update the distributed diagnostic in place.

The Java pipeline preserves the existing Java 7 source and bytecode targets on JDK 17, helper-source precedence, D8 with minimum API 21, AAPT resources and assets, APK alignment, local signing and signature checks. Each run uses a new directory. Keep the APK, metadata, owner project, signing keys, raw logs and all generated files out of Git.

## Troubleshooting and tests

- **Missing project or APK** · Check the project root and target. A checkout of this fork has only the public diagnostic APK. A private receiver build requires its own prepared local inputs.
- **Signature or hash mismatch** · Stop. Check the matching `build.json` and the original signing identity. A failed build leaves earlier artifacts separate.
- **No device, offline or unauthorized** · Recheck ADB mode, USB data cable, permissions and the prompt on the head unit. A Nix shell alone cannot grant USB permissions.
- **Profile mismatch** · Review the report and stop. Do not force installation.
- **Package change unconfirmed** · Inspect the package state again. The installer requires both Android's success response and a matching package list.
- **Setup download failed** · Verify the network or use a manually installed toolchain. Keep checksum validation enabled.

Run `go test ./...` and `go vet ./...` in this directory. By default the device tests simulate ADB. The opt-in `RDX_TEST_ANDROID_BUILD=1 go test -count=1 ./internal/build` uses a real JDK and SDK to compile the public app and a synthetic owner project in temporary directories. It generates disposable test signing identities. No vehicle is involved.
