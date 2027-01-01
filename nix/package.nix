{ pkgs, self, ... }:
let
  # The release workflow writes nix/version into the commit that the latest tag names.
  version =
    if builtins.pathExists ./version then
      pkgs.lib.trim (builtins.readFile ./version)
    else
      "0.0.0-${self.sourceInfo.shortRev or (self.sourceInfo.dirtyShortRev or "dirty")}";
in
pkgs.buildGo127Module {
  pname = "tailor";
  inherit version;
  src = self;
  vendorHash = "sha256-kvNj6AeOYRFh6NfCEaNm/Fe4T/X+7gcpNfTy0VNjcc0=";
  subPackages = [ "cmd/tailor" ];
  ldflags = [
    "-s"
    "-w"
    "-X main.version=${version}"
  ];
}
