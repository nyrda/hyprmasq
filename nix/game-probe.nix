{ stdenv, pkg-config, wayland, wayland-scanner, wayland-protocols, mingw }:
stdenv.mkDerivation {
  pname = "hyprmasq-game-probe";
  version = "1";
  src = ./game-probe.c;
  dontUnpack = true;
  nativeBuildInputs = [ pkg-config wayland-scanner mingw ];
  buildInputs = [ wayland ];
  buildPhase = ''
    cp ${./probe-common.h} probe-common.h
    protocols=${wayland-protocols}/share/wayland-protocols
    sources=
    for xml in stable/xdg-shell/xdg-shell staging/content-type/content-type-v1 unstable/pointer-constraints/pointer-constraints-unstable-v1; do
      name=$(basename $xml)
      wayland-scanner client-header $protocols/$xml.xml $name-client-protocol.h
      wayland-scanner private-code $protocols/$xml.xml $name-protocol.c
      sources="$sources $name-protocol.c"
    done
    $CC -std=gnu17 -Wall -Wextra -Wno-unused-parameter -I. -x c "$src" -x none $sources \
      $(pkg-config --cflags --libs wayland-client) -o hyprmasq-game-probe
    x86_64-w64-mingw32-gcc -std=gnu17 -O2 -Wall -static ${./game-probe-win.c} -lgdi32 -lwinmm -o hyprmasq-game-probe.exe
  '';
  installPhase = ''
    install -Dm755 hyprmasq-game-probe $out/bin/hyprmasq-game-probe
    install -Dm755 hyprmasq-game-probe.exe $out/share/hyprmasq-game-probe.exe
  '';
}
