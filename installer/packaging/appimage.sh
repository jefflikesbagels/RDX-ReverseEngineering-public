#!/usr/bin/env bash
# Package an already compiled Wails desktop with a pinned type-2 runtime.
set -euo pipefail
umask 022
export LC_ALL=C
if [[ $# != 3 ]]; then
    echo "Usage: bash appimage.sh INPUT_ELF OUTPUT.AppImage VERSION" >&2
    exit 2
fi

binary=$1
output=$2
version=${3#v}
here=$(cd -- "$(dirname -- "$0")" && pwd)
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ || ! -f $binary || -d $output || $binary -ef $output ]]; then
    echo 'Expected a desktop executable, a different output file and a version like 0.5.0.' >&2
    exit 2
fi
if [[ $(file -b -- "$binary") != 'ELF 64-bit'*'x86-64'* ]]; then
    echo 'Build the Linux x86-64 desktop first.' >&2
    exit 1
fi
# Reject a CLI or the obsolete WebKitGTK 4.0 ABI before publishing.
needed=$(readelf -d -- "$binary")
if [[ $needed != *'[libgtk-3.so.0]'* || $needed != *'[libwebkit2gtk-4.1.so.0]'* ]]; then
    echo 'Expected the Wails desktop built with GTK 3 and webkit2_41.' >&2
    exit 1
fi

mkdir -p -- "$(dirname -- "$output")"
stage=$(mktemp -d -- "$(dirname -- "$output")/.hackura-image.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
runtime=$stage/runtime
# Official dated release. Update the URL and SHA-256 together.
url=https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64
digest=2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d
if [[ -n ${APPIMAGE_RUNTIME_FILE:-} ]]; then
    cp -- "$APPIMAGE_RUNTIME_FILE" "$runtime"
else
    curl --fail --silent --show-error --location --proto '=https' \
        --retry 3 --max-time 180 --output "$runtime" "$url"
fi
actual=$(sha256sum < "$runtime")
if [[ ${actual%% *} != "$digest" ]]; then
    echo 'AppImage runtime checksum mismatch. Refusing to package.' >&2
    exit 1
fi

app=$stage/AppDir
install -Dm755 -- "$binary" "$app/usr/bin/hackura-desktop"
install -m755 -- "$here/AppRun" "$app/AppRun"
install -m644 -- "$here/../desktop/brand/icon.png" "$app/hackura.png"
ln -s hackura.png "$app/.DirIcon"
cat > "$app/hackura.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Hackura Installer
Comment=Check a head unit and manage Hackura or Head Unit Diagnostics
Exec=hackura-desktop
Icon=hackura
Terminal=false
Categories=Utility;
X-AppImage-Version=$version
EOF
# Use the distribution's ABI-matched GTK, WebKitGTK and GLib stack.
# No host libraries, user data or checkout files belong in the image.
mksquashfs "$app" "$stage/root.squashfs" -noappend -no-progress \
    -quiet -processors 2 -comp gzip -all-root -no-xattrs
cat "$runtime" "$stage/root.squashfs" > "$stage/image"
chmod 755 "$stage/image"
mv -fT -- "$stage/image" "$output"
printf 'Packaged %s (%s)\n' "$output" "$version"
