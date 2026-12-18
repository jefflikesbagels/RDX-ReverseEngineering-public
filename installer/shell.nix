# This shell accepts the Android SDK license for this import only.
# Review https://developer.android.com/studio#terms before running nix-shell.
{ nixpkgs ? import ./nixpkgs.nix }:
let
  pkgs = import nixpkgs {
    overlays = [ ];
    config = {
      allowUnfree = true;
      android_sdk.accept_license = true;
    };
  };

  android = pkgs.androidenv.composeAndroidPackages {
    platformVersions = [ "33" ];
    buildToolsVersions = [ "32.0.0" ];
    includeCmake = false;
    includeEmulator = false;
    includeNDK = false;
  };
in
pkgs.mkShell rec {
  packages = [
    pkgs.go
    pkgs.pkg-config
    pkgs.gtk3
    pkgs.webkitgtk_4_1
    pkgs.xdg-utils
    pkgs.temurin-bin-17
    android.androidsdk
  ];

  JAVA_HOME = "${pkgs.temurin-bin-17}";
  ANDROID_HOME = "${android.androidsdk}/libexec/android-sdk";
  ANDROID_SDK_ROOT = ANDROID_HOME;

  shellHook = ''
    export PATH="$JAVA_HOME/bin:$ANDROID_HOME/platform-tools:$ANDROID_HOME/build-tools/32.0.0:$PATH"
  '';
}
