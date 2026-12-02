# The stock check as a GTK 3 app in Python (stock_gtk3.py), with GTK 3's typelibs, schemas and icons in its
# environment, on Wayland. See vm.nix for what every toolkit's app does.
{
  pkgs,
  task,
  launcher,
  ...
}:
let
  python = pkgs.python3.withPackages (ps: [
    ps.pygobject3
    ps.pycairo
  ]);
in
{
  app = pkgs.stdenv.mkDerivation {
    pname = "hyprmasq-bench-stock-gtk3";
    version = "1";
    dontUnpack = true;
    nativeBuildInputs = [
      pkgs.wrapGAppsHook3
      pkgs.gobject-introspection
    ];
    buildInputs = [ pkgs.gtk3 ];
    installPhase = ''
      mkdir -p $out/bin
      ${launcher "env GDK_BACKEND=wayland ${python}/bin/python3 ${task}/stock_gtk3.py"}
    '';
  };
}
