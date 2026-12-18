# The wizard evaluates this expression only after Android SDK license consent.
# This import is also used by the development shell. It changes no system settings.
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
android.androidsdk
