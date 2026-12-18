# Hackura

Hackura is an experimental full-screen Android Auto receiver for certain Honda and Acura widescreen head units. This fork includes a **[Go installer for Windows, Linux and NixOS](installer/README.md)**, the public Java receiver sources, a standalone diagnostic app and offline tests.

[Quick start](START-HERE.md) · [Installer](installer/README.md) · [Compatibility](docs/COMPATIBILITY.md) · [Development log](docs/DEVELOPMENT-LOG.md) · [Changelog](CHANGELOG.md)

> **What you can run today**
> The public diagnostic app tests the screen, input and audio. It does not project Android Auto. Running Hackura requires an independently prepared, authorized project or a trusted signed receiver APK. This fork excludes proprietary libraries, vehicle-specific inputs and signing keys.

## Try the installer without a vehicle

With Go 1.22 or later installed, start at the repository root.

```text
cd installer
go run . verify --target diagnostic
go run . gui --target diagnostic
```

Verification checks the distributed APK against its pinned SHA-256. The second command opens a private local browser session. Choose **Quit** to stop the server. Neither command requires a connected vehicle or a signing key.

To compile a standalone executable, run `go build -o hackura.exe .` on Windows or `go build -o hackura .` on Linux from the same directory. See the [NixOS instructions](installer/README.md#nixos) for the pinned development shell and standalone package.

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

The Go installer still needs physical vehicle validation. It checks the reference hardware and software profile before any package change. Work only on an authorized, parked vehicle. Stop if the profile differs. Installation does not configure special Android permissions, restore prior system settings or clear manufacturer warnings. Read the [installation and removal instructions](installer/README.md#use-the-gui) before changing a device.

## Repository guide

| Location | Purpose |
| --- | --- |
| [`installer/`](installer/) | Go CLI, local GUI, Java build orchestration and Nix expressions |
| [`receiver/`](receiver/) | Public receiver Java sources, manifest and resources |
| [`tests/`](tests/) | Portable Java regression suites and public file inventory tool |
| [`diagnostic-app/`](diagnostic-app/) | Separate Java test app and validation notes |
| [`downloads/`](downloads/) | Public diagnostic APK and build report |
| [`docs/`](docs/) | [Porting](docs/PORTING.md), compatibility, development history and [archived research](docs/ARCHIVE.md) |

The [original research snapshot](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/tree/research-pre-phase-3) preserves the complete tree before the reorganization. Keep used tester kits, personal keys, Android build outputs and raw vehicle logs outside public commits.

Based on [bustinjon/RDX-ReverseEngineering-public](https://github.com/bustinjon/RDX-ReverseEngineering-public). Independent research, unaffiliated with Honda, Acura or Google.
