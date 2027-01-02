# Built for Windows, so that it runs in any Wine.
{ pkgsCross }:
pkgsCross.mingwW64.stdenv.mkDerivation {
  pname = "hyprmasq-wine-probe";
  version = "1";
  src = ./wine-probe.c;
  dontUnpack = true;
  buildPhase = ''
    $CC -std=gnu17 -O2 -Wall -Wextra -x c "$src" -o hyprmasq-wine-probe.exe -lgdi32 -luser32 -lwinmm
  '';
  installPhase = ''
    install -Dm755 hyprmasq-wine-probe.exe $out/bin/hyprmasq-wine-probe.exe
  '';
}
