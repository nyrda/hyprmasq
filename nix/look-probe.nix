{ stdenv, pkg-config, wayland, wayland-scanner, wayland-protocols }:
stdenv.mkDerivation {
  pname = "hyprmasq-look-probe";
  version = "1";
  src = ./look-probe.c;
  dontUnpack = true;
  nativeBuildInputs = [ pkg-config wayland-scanner ];
  buildInputs = [ wayland ];
  buildPhase = ''
    cp ${./probe-common.h} probe-common.h
    protocols=${wayland-protocols}/share/wayland-protocols
    sources=
    for xml in stable/xdg-shell/xdg-shell unstable/relative-pointer/relative-pointer-unstable-v1 unstable/pointer-constraints/pointer-constraints-unstable-v1; do
      name=$(basename $xml)
      wayland-scanner client-header $protocols/$xml.xml $name-client-protocol.h
      wayland-scanner private-code $protocols/$xml.xml $name-protocol.c
      sources="$sources $name-protocol.c"
    done
    $CC -std=gnu17 -Wall -Wextra -Wno-unused-parameter -I. -x c "$src" -x none $sources \
      $(pkg-config --cflags --libs wayland-client) -o hyprmasq-look-probe
  '';
  installPhase = ''
    install -Dm755 hyprmasq-look-probe $out/bin/hyprmasq-look-probe
  '';
}
