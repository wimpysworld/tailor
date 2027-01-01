# Managed by Tailor: nix/python.nix
{ pkgs, ... }:
let
  python = pkgs.python3.withPackages (ps: [
    ps.packaging
    # pip-audit 2.10.1 pins flit_core <4, but builds with flit_core 4.
    (ps.toPythonModule (
      (pkgs.pip-audit.override { python3 = pkgs.python3; }).overridePythonAttrs (_: {
        pypaBuildFlags = [ "--skip-dependency-check" ];
      })
    ))
  ]);
in
[
  python
  (pkgs.writeShellScriptBin "tailor-python" ''
    exec ${python}/bin/python3 "$@"
  '')
  pkgs.uv
  pkgs.ruff
  pkgs.basedpyright
]
