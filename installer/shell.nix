# This shell accepts the Android SDK license for this import only.
# Review https://developer.android.com/studio#terms before running nix-shell.
{ nixpkgs ? import ./nixpkgs.nix }:
let
  pkgs = import nixpkgs {
    overlays = [ ];
    config = { };
  };
  sdk = import ./sdk.nix { inherit nixpkgs; };
in
pkgs.mkShell rec {
  packages = [
    pkgs.go
    pkgs.pkg-config
    pkgs.gtk3
    pkgs.webkitgtk_4_1
    pkgs.xdg-utils
    pkgs.powershell
    pkgs.temurin-bin-17
    sdk
  ];

  JAVA_HOME = "${pkgs.temurin-bin-17}";
  ANDROID_HOME = "${sdk}/libexec/android-sdk";
  ANDROID_SDK_ROOT = ANDROID_HOME;

  shellHook = ''
    export PATH="$JAVA_HOME/bin:$ANDROID_HOME/platform-tools:$ANDROID_HOME/build-tools/32.0.0:$PATH"
  '';
}
