# Keep the optional Android SDK out of the downloadable desktop and CLI closures.
# Reference the immutable recipe, not a project folder or user-supplied script.
{ pkgs }:
let
  recipe = builtins.path {
    path = ./.;
    name = "hackura-nix-tools";
    filter =
      path: type:
      type == "regular" && builtins.elem (builtins.baseNameOf path) [ "sdk.nix" "nixpkgs.nix" ];
  };
in
{
  ldflags = [
    "-X=github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain.nixSDKExpression=${recipe}/sdk.nix"
  ];

  wrapperArgs = ''--prefix PATH : "${pkgs.lib.makeBinPath [ pkgs.android-tools pkgs.powershell pkgs.temurin-bin-17 ]}" --set JAVA_HOME "${pkgs.temurin-bin-17}"'';

  scripts = [ "internal/t400/compat.ps1" "internal/t400/compile.ps1" ];
}
