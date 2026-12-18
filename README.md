<div align="center">

# Hackura

### Full‑screen Android Auto for Honda & Acura wide‑screen head units

*Fill the whole screen. Go wireless without a dongle. Point with your finger, not arrow keys.*

**Compatibility testing · [Go installer for Windows, Linux and NixOS](installer/README.md)**
Last updated 2026‑12‑18 · Not affiliated with Honda, Acura, or Google.

</div>

---

> This fork includes the **[Hackura Installer](installer/README.md)** with a local browser GUI and CLI. You can verify and build the public diagnostics app here. Installing the Hackura receiver requires a trusted local APK or a separately prepared project. The vehicle tests below describe the receiver, and the new Go installer still needs hardware validation.

## Contents

- [What Hackura does](#what-hackura-does)
- [Everything the car already did still works](#everything-the-car-already-did-still-works)
- [What it can't do](#what-it-cant-do-locked-by-the-carmaker)
- [It runs on top, not inside](#it-runs-on-top-not-inside)
- [Where the project stands](#where-the-project-stands)
- [Can I try it on my car?](#can-i-try-it-on-my-car)
- [Good to know](#good-to-know)
- [For developers](#for-developers)

---

## What Hackura does

Many Honda and Acura vehicles (roughly **2019–2021**, Android 5.1 head units) show Android Auto in a small box in the middle of a wide screen, with black bars down the sides, controlled only by the touchpad. Hackura is an experimental app that adds what the factory system doesn't.

| | Feature |
|---|---|
| 🖥️ | **Fills the whole widescreen.** Android Auto uses the entire display instead of the small centered box. *This is the core of what Hackura is for.* |
| 📶 | **Wireless Android Auto, hosted by the car.** The head unit itself hosts the connection over Wi‑Fi — no dongle, no root — so your phone stays in your pocket. Many of these cars have no wireless Android Auto at all from the factory. (Wired over USB works too.) |
| 👆 | **Finger‑tracking cursor** *(optional).* The stock touchpad only nudges a highlight around like arrow keys. Hackura can show a cursor that follows your **actual finger position**, so you point straight at what you want. Turn it off for stock behavior. |
| 🎛️ | **Remaps the car's buttons — including the steering wheel.** Physical controls map to the actions you choose, which the factory software won't let you do. |
| ✨ | **Covers the wireless warm‑up with its logo** *(optional).* For the first second of a wireless connection, while the Wi‑Fi link settles, Hackura shows its logo instead of the brief start‑up stutter, then hands off to full video. |
| 🔁 | **Comes back on its own** after an unplug or power‑off — no laptop needed. |

## Everything the car already did still works

Hackura draws **on top of** the car's system without taking it over, so the factory features keep working:

- Touchpad, physical selector, and Back button
- Reverse camera
- Bluetooth phone calls — answering, and the steering‑wheel call buttons
- Google Maps routes and turn‑by‑turn
- Navigation voice prompts (music ducks for them, then returns)
- Google Assistant — on‑screen mic and "Hey Google," even with the fan on high
- Console **Next / Previous** track buttons
- Day/night — the map follows the car's mode
- The on‑screen volume level as you adjust it

## What it can't do (locked by the carmaker)

Some things are reserved by the vehicle's own software and need system‑level permissions a normal app isn't allowed to have. Hackura **cannot**:

- Send the phone **vehicle speed or gear** information
- Switch the car's built‑in **microphone mode**

These aren't bugs — they're boundaries the car enforces, and Hackura deliberately stays inside them.

## It runs on top, not inside

Hackura does **not** replace or modify your car's built‑in Android Auto, or any factory software. It runs as an ordinary app that draws its screen as an **overlay on top** and talks to your phone itself. Nothing in the car is patched, and it isn't rooted — so turning Hackura off, or removing it, leaves the car exactly as it was.

---

## Where the project stands

Hackura is **experimental research**, built and car‑tested on real vehicles — **two so far** (a 2019 and a 2021 Acura RDX, owned and driven by different people). The public checkout does not include a ready-to-install Hackura receiver.

1. **It's still being tested.** Every change is flashed to a real car and checked one at a time. Compatibility across model years and firmware versions hasn't been worked out yet.
2. **It can't ship as one app for everyone.** Making Android Auto run this way depends on material that lives inside *your own car*. An app that already contained that material couldn't be handed out. The Go installer works with prepared local build inputs or a signed APK.

When something is ready for wider testing, it will be announced here.

## Can I try it on my car?

The [Go installer](installer/README.md) can check your head unit and run the installation workflow for a prepared app. The separate [diagnostic app](diagnostic-app/README.md) tests screen geometry, controls and sound without Android Auto.

**What matters is the head unit, not the model year.** These cars use a Gen1 "D‑generation" touchpad head unit (Android 5.1.1, 1920×720). Any RDX or TLX on that same head unit should behave the same — which is exactly what the testing is confirming.

**✅ Confirmed working** — built, installed, and driven:
- **Acura RDX 2021** — the primary development car
- **Acura RDX 2019** — an independent tester's car (different owner, different phone). The vehicle‑specific piece came out byte‑identical to the 2021, which is strong evidence the result doesn't depend on the model year.

**🔎 Expected to work** — same head unit, testers wanted:
- **Acura RDX 2020**
- **Acura TLX 2021–2023**

**🚫 Out of scope** — the refreshed **2022+ RDX / MDX** and the **2025+ MDX** already have full‑screen Android Auto built in (a newer head unit, or a different operating system), so they don't need Hackura and it won't run on them.

Not sure which head unit you have? The installer's **Check unit** action reads it (installs nothing) and produces a report — that's the first step to adding your car to the list.

➡️ More detail: **[What works today](CURRENT-FINDINGS.md)** · **[Latest build & test plan](LATEST-TEST-PLAN.md)**

---

## Good to know

- **Honda may show a warning about unauthorized apps.** Read it before acting. **Remove all** can uninstall apps. The Go installer leaves manufacturer warnings and system settings unchanged. Review the [removal procedure](installer/README.md#use-the-gui) before uninstalling.

- **Private project files stay local.** This fork excludes proprietary libraries, vehicle-specific inputs and owner signing keys. Do not share working directories or receiver APKs.

- **You can send logs to help.** Hackura can **save a log on the car** that you hand to the developer to diagnose problems and improve compatibility (**Save logs** in the app, or **Copy logs** in the installer). Right now, testing is focused on two things, and these logs are what move them forward:
  1. **Wireless Android Auto stability** — chasing occasional audio/video freezing.
  2. **Car compatibility** — confirming which vehicles work (see the list above).

- **Occasional wireless freeze?** A brief audio/video freeze on a wireless connection is a known wireless‑Android‑Auto quirk (it's the phone's Wi‑Fi power management, not the car). If it bothers you, these phone tweaks usually help — none are required: set **Android Auto** to **unrestricted battery**; turn off your phone's Wi‑Fi **"auto‑switch to mobile data" / Wi‑Fi assistant**; keep the car's **Bluetooth "Media audio" off** (phone calls stay on); and keep **Android Auto updated**. A proper car‑side fix is still being worked on — if it happens to you, a saved log helps (above).

---

## For developers

This fork adds a [Go installer](installer/README.md) to the public research snapshot. The original Java sources and research scripts remain available. The installer uses the Java and Android tools directly, without PowerShell.

- 🧭 **[START-HERE.md](START-HERE.md)** — a map of the whole repo
- 🔧 **[Porting to another car](PORTING.md)** — an honest rundown of what adapting it involves
- 📂 **Receiver source** — [`analysis/parallel-aa-receiver/`](analysis/parallel-aa-receiver/)
- ✅ **Portable host tests** (JDK 17, no car needed) — [`tools/car-test/`](tools/car-test/)

---

<div align="center">
<sub>Hackura is an independent research project. "Honda", "Acura", "Android Auto" and related marks belong to their respective owners.</sub>
</div>
