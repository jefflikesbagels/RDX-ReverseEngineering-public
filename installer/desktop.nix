# Native Wails desktop app. The Android SDK is optional and stays outside the closure.
{
  pkgs ? import (import ./nixpkgs.nix) {
    config = { };
    overlays = [ ];
  },
}:
let
  inherit (pkgs) lib;
  tools = import ./nix-tools.nix { inherit pkgs; };
  scripts = map (name: "installer/" + name) tools.scripts;
  diagnostic = "downloads/headunit-diagnostics-0.1.0.apk";
  diagnosticHash = "6727ea2dbbd93f19e477dc9467573adfce50a9081c1b889be771c31e03718473";
in
pkgs.buildGoModule {
  pname = "hackura-desktop";
  version = "0.6.0";

  # Preserve the relative paths for the local Go module and go:generate.
  # Do not copy local APKs, user kits, signing material or build outputs into Nix.
  src =
    assert lib.assertMsg (builtins.hashFile "sha256" (../. + "/${diagnostic}") == diagnosticHash)
      "Refusing to add an unrecognized diagnostic APK to the Nix store.";
    builtins.path {
      name = "hackura-desktop-src";
      path = ../.;
      filter =
        path: type:
        let
          rel = lib.removePrefix (toString ../. + "/") path;
        in
        if type == "directory" then
          builtins.elem rel [
            "receiver"
            "downloads"
            "installer"
            "installer/desktop"
            "installer/desktop/assets"
            "installer/desktop/brand"
            "installer/desktop/cmd"
            "installer/desktop/cmd/prepare"
            "installer/internal"
          ]
          || lib.hasPrefix "installer/internal/" rel
          || lib.hasPrefix "receiver/" rel
        else
          type == "regular" && (
            (lib.hasSuffix ".go" rel && lib.hasPrefix "installer/" rel)
            || (lib.hasPrefix "receiver/" rel && (lib.hasSuffix ".java" rel || lib.hasSuffix ".xml" rel))
            || builtins.elem rel scripts
            || builtins.elem rel [
              "PUBLIC-MANIFEST.json"
              diagnostic
              "installer/go.mod"
              "installer/desktop/go.mod"
              "installer/desktop/go.sum"
              "installer/desktop/brand/icon.png"
              "installer/desktop/brand/icon.ico"
              "installer/desktop/brand/icon.svg"
              "installer/desktop/assets/index.html"
              "installer/desktop/assets/road.svg"
              "installer/desktop/assets/app.js"
              "installer/desktop/assets/style.css"
              "installer/internal/gui/assets/index.html"
              "installer/internal/gui/assets/app.js"
              "installer/internal/gui/assets/style.css"
            ]
          );
    };

  inherit (tools) ldflags;
  modRoot = "installer/desktop";
  # Cache only the external modules. The local replace directive resolves to
  # the included Go engine, so editing it does not change the dependency hash.
  proxyVendor = true;
  vendorHash = "sha256-Cq3n2+2ndn7XvFh1aQzHrmaMLoKAr//BVU6cVjtmawY=";

  nativeBuildInputs = [
    pkgs.pkg-config
    pkgs.copyDesktopItems
    pkgs.wrapGAppsHook3
  ];
  buildInputs = [
    pkgs.gtk3
    pkgs.webkitgtk_4_1
  ];

  env.CGO_ENABLED = "1";
  subPackages = [ "." ];
  tags = [ "desktop" "production" "webkit2_41" ];

  postConfigure = ''
    go generate .
  '';
  postInstall = ''
    mv "$out/bin/desktop" "$out/bin/hackura-desktop"
    install -Dm644 brand/icon.png "$out/share/icons/hicolor/256x256/apps/hackura-desktop.png"
  '';
  preFixup = ''
    gappsWrapperArgs+=(${tools.wrapperArgs} --suffix PATH : "${lib.makeBinPath [ pkgs.libsecret ]}")
  '';

  doInstallCheck = true;
  installCheckPhase = ''
    runHook preInstallCheck
    "$out/bin/hackura-desktop" --self-test
    runHook postInstallCheck
  '';

  desktopItems = [
    (pkgs.makeDesktopItem {
      name = "hackura-desktop";
      desktopName = "Hackura Installer";
      comment = "Check a head unit and manage local Hackura packages";
      exec = "hackura-desktop";
      icon = "hackura-desktop";
      startupWMClass = "hackura-desktop";
      categories = [ "Utility" ];
    })
  ];

  meta = {
    description = "Native Hackura installer for GTK and WebKitGTK";
    mainProgram = "hackura-desktop";
    platforms = [ "x86_64-linux" ];
  };
}
