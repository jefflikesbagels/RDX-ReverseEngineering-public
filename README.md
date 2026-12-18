# Hackura

Hackura is an experimental full-screen Android Auto receiver for certain Honda and Acura widescreen head units. **Hackura Installer 0.3.0** adds a native desktop wizard for Windows, Linux and NixOS. You can verify the bundled diagnostic APK on your computer before connecting a car.

[User guide](https://github.com/jefflikesbagels/hackura-docs) · [Installer](installer/README.md) · [Developer quick start](START-HERE.md) · [Compatibility](docs/COMPATIBILITY.md) · [Changelog](CHANGELOG.md)

> **What comes with the installer?** Head Unit Diagnostics tests display, input and audio on the head unit. It cannot project Android Auto. To use Hackura itself, supply a trusted signed receiver APK or a separately prepared, authorized project. This fork excludes proprietary libraries, vehicle-specific inputs and signing keys.

## Try the desktop wizard

Check [GitHub Releases](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases) for available builds. Compare the download with the matching entry in that release's `SHA256SUMS`. If a package is unavailable, see [building the desktop wizard](installer/README.md#build-the-desktop-wizard).

| Platform | Desktop package | What you need |
| --- | --- | --- |
| [Windows x64](installer/README.md#windows-x64) | `Hackura-Setup.exe` | Microsoft Edge WebView2 Runtime |
| [Linux x86-64](installer/README.md#linux-x86-64) | `Hackura.AppImage` | GTK 3 and WebKitGTK 4.1 |
| [NixOS x86-64](installer/README.md#nixos) | `hackura-nixos-source.tar.gz` or `hackura-nixos-x86_64.nar.zst` | Nix source build or prebuilt closure |

1. Open **Hackura Installer** and leave the phone and vehicle disconnected.
2. Select **Try Diagnostics**. The wizard verifies the bundled APK on your computer without installing anything on the head unit.
3. For a vehicle session, read the [illustrated walkthrough](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/install.md) and choose **Get started**. Use **Manage** for existing installations.

Prefer a terminal? The [separate CLI](installer/README.md#terminal-reference) shares the same Go engine. With Go 1.22 or later, run the following from the repository root to verify the public APK. The CLI also retains the [classic browser interface](installer/README.md#classic-browser-interface).

```text
cd installer
go run . verify --target diagnostic
```

## What the receiver does

The original project reported these features on test vehicles.

| Feature | Behavior |
| --- | --- |
| Widescreen projection | Android Auto fills the display using a separate overlay. |
| Wired and wireless sessions | The head unit handles phone projection and reconnection. |
| Touchpad and buttons | A cursor follows finger position. The receiver supports button mapping and day/night changes. |
| Factory controls | The original tests exercised calls, the reverse camera, audio controls and navigation prompts alongside projection. |

The receiver runs alongside the factory software. Vehicle speed, gear and built-in microphone modes remain subject to the head unit's permissions. See [compatibility findings](docs/COMPATIBILITY.md) for limitations and [the development log](docs/DEVELOPMENT-LOG.md) for prior experiments, unresolved wireless freezes and test history.

## Which cars were tested?

The upstream receiver was tested on a **2019 and a 2021 Acura RDX**. The 2020 RDX and 2021–2023 TLX were identified as candidates. Model year alone cannot establish compatibility. Refreshed 2022+ RDX and MDX models are outside the original target.

The Go installer still needs physical vehicle validation. It checks the reference hardware and software profile before any package change. Work only on an authorized, parked vehicle. Stop if the profile differs. Installation does not configure special Android permissions, restore prior system settings or clear manufacturer warnings. Read the [installation and removal instructions](installer/README.md#use-the-desktop-wizard) before changing a device.

## Repository guide

| Location | Purpose |
| --- | --- |
| [`installer/desktop/`](installer/desktop/) | Wails v2 native desktop wizard and bundled diagnostic preparation |
| [`installer/`](installer/) | Go engine, CLI, browser interface, Java builds and [release workflow](installer/RELEASING.md) |
| [`receiver/`](receiver/) | Public receiver Java sources, manifest and resources |
| [`tests/`](tests/) | Portable Java regression suites and public file inventory tool |
| [`diagnostic-app/`](diagnostic-app/) | Separate Java test app and validation notes |
| [`downloads/`](downloads/) | Public diagnostic APK and build report |
| [`docs/`](docs/) | [Porting](docs/PORTING.md), compatibility, development history and [archived research](docs/ARCHIVE.md) |

The [original research snapshot](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/tree/research-pre-phase-3) preserves the complete tree before the reorganization. Keep used tester kits, personal keys, Android build outputs and raw vehicle logs outside public commits.

Based on [bustinjon/RDX-ReverseEngineering-public](https://github.com/bustinjon/RDX-ReverseEngineering-public). Independent research, unaffiliated with Honda, Acura or Google.
