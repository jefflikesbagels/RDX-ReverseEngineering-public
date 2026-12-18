# Assessing another head unit

[Project overview](../README.md) · [Compatibility](COMPATIBILITY.md) · [Development log](DEVELOPMENT-LOG.md)

## What the evidence covers

The upstream team reported working Hackura builds on two Acura RDX vehicles with the same Gen1 D-generation touchpad unit and software version `D.1.6.4`. See the [tested configurations](COMPATIBILITY.md#compatibility-confirmed). A change in firmware or hardware can affect display geometry, USB accessory handling, audio routing and the factory apps and services the receiver interacts with.

This fork's [Go installer](../installer/README.md) can compare a head unit with the reference profile, work with a prepared private project or verify an authorized signed package. A profile match leaves actual projection, touchpad behavior and audio routing untested. The [public diagnostic app](../diagnostic-app/README.md) provides a separate way to evaluate display, input and sound.

The public [receiver source](../receiver/) omits protocol credentials and the proprietary native library. The Go installer does not retrieve either from a vehicle. Keep all vehicle-specific material and signing keys private. Never use another person's credentials or replace factory apps to get past a failed check.

## Review a proposed port offline

1. **Describe the target.** Record the vehicle model and year, head-unit hardware, Android version and API level, firmware, display and input hardware. Identify which behavior you want to change.
2. **Review evidence you have permission to use.** Compare the app and service layout, UI behavior, USB handling, display geometry, native ABI and input and audio interfaces. Keep identifiers and raw captures private.
3. **Separate potential failure points.** Compare USB connectivity, protocol behavior and factory UI, input and audio policies with the [upstream observations](COMPATIBILITY.md#discoveries-useful-for-another-car). Input events, PCM accounting, audio focus, screen geometry and independent cleanup are useful starting points.
4. **Verify assumptions for this firmware.** Package names, service bindings, transaction IDs and low-level calls can vary. Even a read-only call needs evidence that the target supports it.
5. **Document the configuration and recovery plan.** Preserve identity and safety checks. Record what a successful test would establish, what would stop it and how to confirm restoration.
6. **Run the [offline checks](DEVELOPMENT-LOG.md#offline-checks-in-this-fork).** Passing results establish only the behaviors the tests exercise. Any later vehicle test needs a separate, bounded plan, the owner's authorization and a parked vehicle.

For context on the original experiments and questions still open in December 2026, see the [upstream research log](DEVELOPMENT-LOG.md).
