{
  stdenv,
  python3,
  gtk3,
  gtk4,
  gobject-introspection,
  wrapGAppsHook3,
}:
let
  python = python3.withPackages (ps: [
    ps.pyside6
    ps.pygobject3
    ps.tkinter
  ]);
in
stdenv.mkDerivation {
  pname = "hyprmasq-text-probe";
  version = "1";
  src = ./text-probe.py;
  dontUnpack = true;
  nativeBuildInputs = [
    wrapGAppsHook3
    gobject-introspection
  ];
  buildInputs = [
    gtk3
    gtk4
  ];
  installPhase = ''
    install -Dm644 $src $out/share/hyprmasq-text-probe.py
    mkdir -p $out/bin
    printf '#!%s\nexec %s %s "$@"\n' ${stdenv.shell} ${python}/bin/python3 $out/share/hyprmasq-text-probe.py > $out/bin/hyprmasq-text-probe
    chmod +x $out/bin/hyprmasq-text-probe
  '';
}
