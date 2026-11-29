# The stock check as a Tk app in Python (stock_tk.py, tkinter). Tk only runs on X11, so it runs on Hyprland's
# XWayland. See vm.nix for what every toolkit's app does.
{
  pkgs,
  task,
  launcher,
  xwayland,
  ...
}:
let
  python = pkgs.python3.withPackages (ps: [ ps.tkinter ]);
in
{
  app = pkgs.stdenv.mkDerivation {
    pname = "hyprmasq-bench-stock-tk";
    version = "1";
    dontUnpack = true;
    installPhase = ''
      mkdir -p $out/bin
      ${launcher "${xwayland} ${python}/bin/python3 ${task}/stock_tk.py"}
    '';
  };
}
