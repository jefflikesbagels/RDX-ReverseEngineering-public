# Hackura

[Wiki and downloads](https://github.com/jefflikesbagels/hackura-docs) · [Vehicle compatibility](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/compatibility.md) · [ADB connection help](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/adb-troubleshooting.md) · [Releases](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases)

Hackura is an experimental Android Auto receiver for select Acura widescreen head units. On the original test cars, factory Android Auto occupied a small window in the center of the display. The project explores how to use the full screen while retaining the factory touchpad, physical controls and access to the original interface.

The receiver runs as a separate Android app. Earlier builds demonstrated wired and wireless projection and an optional cursor that follows your finger on the touchpad. Occasional wireless freezes remain under investigation.

## Which vehicles have been tested?

| Evidence | Vehicles |
| --- | --- |
| Owners reported working receiver builds | 2019 and 2021 Acura RDX |
| Candidates awaiting confirmation | 2020 Acura RDX and 2021–2023 Acura TLX |
| Outside the original scope | Refreshed 2022+ RDX and newer MDX systems |

Both tested cars used a Gen1 D-generation touchpad unit with software `D.1.6.4`, Android 5.1.1 and a 1920 × 720 display. **Model year alone cannot confirm compatibility.** These results came from private receiver builds. The Go installer still needs physical vehicle testing.

## What can I download?

The [v0.3.0 prerelease](https://github.com/jefflikesbagels/RDX-ReverseEngineering-public/releases/tag/v0.3.0) includes a desktop wizard for Windows, Linux and NixOS, a separate CLI and **Head Unit Diagnostics** for display, input and sound checks. Start with [the wiki](https://github.com/jefflikesbagels/hackura-docs#download-hackura-desktop) for downloads, checksums and illustrated setup. **Try Diagnostics** verifies the bundled test app on your computer with the car disconnected.

**The public download does not include a working Android Auto receiver.** Projection requires a trusted signed receiver APK or a separately prepared, authorized project. The repository excludes proprietary libraries, vehicle-specific inputs and signing keys.

Work only on an authorized, parked vehicle with stable power. Stop on a profile mismatch. Follow the [installation guide](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/install.md) to restore phone mode when you finish.

## A confession from the developers

We’re not professional software developers. We’re car enthusiasts who **shamelessly abused AI** to help reverse-engineer the head unit. We couldn’t have pulled this off without it. AI deserves a lot of the credit. The bugs are on us.

## Dear automakers, we paid for the whole screen

[Owners of 2019 and 2021 Acura RDX models](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/compatibility.md#vehicles-and-head-units) got full-screen Android Auto working on their factory head units. The original team even got [wireless projection working without a dongle](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/receiver-research.md#wireless-android-auto).

**Shame on any automaker that deliberately drops software support to push owners into buying a new car.** When a feature works on hardware we already own but only shows up in the next model year’s sales brochure, that looks like planned obsolescence to us.

We know a factory update takes testing. We also think making Android Auto fill the screen should take relatively little effort for a team with the original source code and factory tools. Ship the update to compatible cars. If there’s a technical reason you can’t, tell owners what it is.

## Development

The [contributor guide](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/contributing.md) covers the public Java receiver sources, Go installer, Wails desktop builds and offline tests. See the [development log](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/development-log.md) and [research archive](https://github.com/jefflikesbagels/hackura-docs/blob/main/docs/archive.md) for earlier results and the original source tree.

Based on [bustinjon/RDX-ReverseEngineering-public](https://github.com/bustinjon/RDX-ReverseEngineering-public). Independent research, unaffiliated with Honda, Acura or Google.
