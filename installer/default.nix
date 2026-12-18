# Build the Go executable without fetching the Android SDK or accepting its license.
{
  pkgs ? import (import ./nixpkgs.nix) {
    config = { };
    overlays = [ ];
  },
}:
pkgs.buildGoModule {
  pname = "hackura-installer";
  version = "0.4.1";

  # Only copy Go sources and the embedded interface into the world-readable store.
  src = builtins.path {
    name = "hackura-installer-src";
    path = ./.;
    filter =
      path: type:
      let
        rel = pkgs.lib.removePrefix (toString ./. + "/") path;
      in
      if type == "directory" then
        rel == "internal" || pkgs.lib.hasPrefix "internal/" rel
      else
        type == "regular" && (
          pkgs.lib.hasSuffix ".go" rel
          || builtins.elem rel [
            "go.mod"
            "internal/gui/assets/index.html"
            "internal/gui/assets/style.css"
            "internal/gui/assets/app.js"
          ]
        );
  };

  vendorHash = null;
  env.CGO_ENABLED = "0";
  postInstall = ''
    mv "$out/bin/installer" "$out/bin/hackura"
  '';

  meta = {
    description = "Hackura command-line installer and classic browser interface";
    mainProgram = "hackura";
    platforms = pkgs.lib.platforms.linux;
  };
}
