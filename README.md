# Hackura

[Downloads](#downloads) · [Wiki](https://github.com/jefflikesbagels/hackura-docs) · [Vehicle compatibility](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/compatibility.md) · [ADB connection help](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/adb-troubleshooting.md) · [Releases](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases)

Hackura is an experimental Android Auto receiver for select Acura widescreen head units. On the original test cars, factory Android Auto occupied a small window in the center of the display. The project explores how to use the full screen while retaining the factory touchpad, physical controls and access to the original interface.

The receiver runs as a separate Android app. Earlier builds demonstrated wired and wireless projection and an optional cursor that follows your finger on the touchpad. Occasional wireless freezes remain under investigation.

**Apple CarPlay is currently out of scope.** Factory CarPlay already shows useful information on the RDX’s side screen, so we’re focusing on full-screen Android Auto.

## Downloads

**[Hackura v0.5.0 prerelease](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/tag/v0.5.0)** · Choose the desktop wizard for your x86-64 computer. It runs in its own window and includes **Head Unit Diagnostics** for display, input and sound checks.

**This public prerelease installs Head Unit Diagnostics. It cannot install Android Auto projection.** The installer includes the public receiver source. A working receiver also requires a vendor runtime and authorized projection data. These are absent from the public project and the original T400 and T400b ZIPs.

| Platform | Desktop download | Setup guide |
| --- | --- | --- |
| Windows 10 or 11 | [Hackura.exe](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/download/v0.5.0/Hackura.exe) | [Open on Windows](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/windows.md) |
| Linux | [Hackura.AppImage](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/download/v0.5.0/Hackura.AppImage) | [Open the AppImage](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/linux.md) |
| NixOS | [Prebuilt Nix closure](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/download/v0.5.0/hackura-nixos-x86_64.nar.zst) · [Nix source archive](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/download/v0.5.0/hackura-nixos-source.tar.gz) | [Import or build on NixOS](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/nixos.md) |

**Windows quick start** · Double-click `Hackura.exe`. Hackura runs directly from the file. If the WebView2 runtime is missing or outdated, Hackura offers to download it, verify Microsoft’s signature and install it. To remove the portable app, delete the file.

**Before going to the car** · Choose **Get started** while online. On Windows and Linux the wizard checks your computer and offers to download missing USB tools (ADB) after you accept the Android SDK terms. It keeps them in your user cache for next time. On NixOS, the desktop package supplies ADB. You can test the included Diagnostics app without downloading Java or an Android SDK.

**Included receiver source** · The wizard prepares and verifies its own source automatically. There’s no project to select or import. For an optional local compilation check, choose **Computer → Build Hackura → Build source**. Windows and Linux offer to download missing tools. On NixOS use the pinned development shell. This checks the source without creating an installable APK. See the [desktop walkthrough](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/install.md).

**Optional command line** · [Windows CLI (ZIP)](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/download/v0.5.0/hackura-cli-windows-amd64.zip) · [Linux CLI (tar.gz)](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/download/v0.5.0/hackura-cli-linux-amd64.tar.gz) · [CLI instructions](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/cli.md). On Windows, extract the CLI in a separate folder because its filename differs from the desktop app only by capitalization. On NixOS, use the source archive above.

**Verify your download** · Save [SHA256SUMS](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/download/v0.5.0/SHA256SUMS) and follow your setup guide to check the file before opening it. The desktop and CLI binaries are unsigned. For a first check, leave the car disconnected and choose **Try Diagnostics** in the wizard.

**Standalone diagnostic** · The [Head Unit Diagnostics 0.1.0 APK](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/raw/refs/tags/v0.5.0/downloads/headunit-diagnostics-0.1.0.apk) is already bundled with the installer. For the separate APK, use its [published SHA-256](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/diagnostics.md#verify-the-published-apk) and [build report](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/blob/v0.5.0/downloads/headunit-diagnostics-0.1.0-build.json).

## Which vehicles have been tested?

| Evidence | Vehicles |
| --- | --- |
| Owners reported working receiver builds | 2019 and 2021 Acura RDX |
| Candidates awaiting confirmation | 2020 Acura RDX and 2021–2023 Acura TLX |
| Outside the original scope | Refreshed 2022+ RDX and newer MDX systems |

Both tested cars used a Gen1 D-generation touchpad unit with software `D.1.6.4`, Android 5.1.1 and a 1920 × 720 display. **Model year alone cannot confirm compatibility.** These results came from private receiver builds. The Go installer still needs physical vehicle testing.

Work only on an authorized, parked vehicle with stable power. Stop on a profile mismatch. Follow the [installation guide](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/install.md) to restore phone mode when you finish.

## A confession from the developers

We’re not professional software developers. We’re car enthusiasts who **shamelessly abused AI** to help reverse-engineer the head unit. We couldn’t have pulled this off without it. AI deserves a lot of the credit. The bugs are on us.

## Dear automakers, we paid for the whole screen

[Owners of 2019 and 2021 Acura RDX models](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/compatibility.md#vehicles-and-head-units) got full-screen Android Auto working on their factory head units. The original team even got [wireless projection working without a dongle](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/receiver-research.md#wireless-android-auto).

We think Hackura’s touchpad controls beat what came from the factory, too. In Acura’s own menus, you touch the upper-right corner of the pad to reach the upper-right corner of the screen. Open factory Android Auto and suddenly you’re nudging a highlight around as if you’re using arrow keys. We enabled [**absolute touchpad positioning**](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/receiver-research.md#feature-bundle-visits-nov-5) so the same gesture works in both. **Why should we have to learn the same touchpad twice?**

**Shame on any automaker that deliberately drops software support to push owners into buying a new car.** When a feature works on hardware we already own but only shows up in the next model year’s sales brochure, that looks like planned obsolescence to us.

We know a factory update takes testing. We also think making Android Auto fill the screen should take relatively little effort for a team with the original source code and factory tools. Ship the update to compatible cars. If there’s a technical reason you can’t, tell owners what it is.

## Development

**0.6.0 development build** · The download links above still point to v0.5.0. The new portable wizard and CLI use [two embedded PowerShell routines](installer/internal/t400) adapted from the T400 and T400b compatibility checks and Java compiler. Go handles USB communication, tool downloads, signing and confirmation. The public build can install Diagnostics and check the public receiver source. It cannot provision Android Auto.

The wizard offers ADB and PowerShell 7 for the detailed compatibility report. The USB-only option keeps basic checks available. Source compilation adds JDK 17, Android SDK 33 and Build-Tools 32.0.0. Windows and Linux x64 cache verified downloads for the current user. The NixOS packages supply PowerShell, Java and ADB, then request the pinned Android SDK through Nix after license acceptance. The CLI offers `setup-check`, `setup-adb`, `setup-powershell` and `setup` for the same choices.

The [contributor guide](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/contributing.md) covers the public Java receiver sources, Go installer, Wails desktop builds and offline tests. See the [development log](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/development-log.md) and [research archive](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/archive.md) for earlier results and the original source tree.

Based on [bustinjon/RDX-ReverseEngineering-public](https://github.com/bustinjon/RDX-ReverseEngineering-public). Independent research, unaffiliated with Honda, Acura or Google.
