# Public receiver source

[Project overview](../README.md) · [Offline tests](../tests/README.md) · [Porting notes](../docs/PORTING.md)

This directory preserves the Java source previously under `analysis/parallel-aa-receiver/`. No Java package names changed during the move.

- [`src/`](src/) contains the shared projection and protocol classes.
- [`usb-helper/source/`](usb-helper/source/) contains Android services, activities, and the head unit input and display code. The helper copy takes precedence when a Java filename also appears in the shared sources.
- [`usb-helper/AndroidManifest.xml`](usb-helper/AndroidManifest.xml) and [`usb-helper/res/`](usb-helper/res/) declare the helper and its Android resources.

The public source is sufficient for the [Java host checks](../tests/README.md). The [installer's receiver build](../installer/README.md#build-a-signed-android-app) takes a separate, prepared local project. Keep private assets, native libraries and signing material outside this repository. To build a complete public Android app, use [Head Unit Diagnostics](../diagnostic-app/README.md).
