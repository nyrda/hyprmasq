{
  system ? "x86_64-linux",
  # The areas of nix/vm-test/areas.json to run, as a list or a string of names separated by spaces, with the areas
  # they require. null runs them all.
  areas ? null,
  # Ends the test's name when it runs only some areas, which tells builds that run at once apart in their logs.
  label ? "areas",
  # Runs the machine as a systemd-nspawn container instead of a VM, with Hyprland headless on the host's GPU.
  # The build needs the uid-range and gpu system features, see docs/vm-test.md.
  container ? false,
  # Hyprland's package set at the commit locked in flake.lock.
  pkgs ? import ./pkgs.nix { inherit system; },
  # pkgs is Hyprland's package set at the commit of its main branch that flake.lock locks as hyprland-main, whose
  # version is the one HYPRLAND_MAIN_VERSION names.
  hyprlandMain ? false,
  # The nixpkgs whose Go builds hyprmasq-mcp: the flake's nixpkgs input, read from flake.lock.
  goPkgs ?
    let
      lock = builtins.fromJSON (builtins.readFile ../flake.lock);
      locked = lock.nodes.${lock.nodes.root.inputs.nixpkgs}.locked;
    in
    import (builtins.fetchTarball {
      url = "https://github.com/NixOS/nixpkgs/archive/${locked.rev}.tar.gz";
      sha256 = locked.narHash;
    }) { inherit system; },
}:
let
  # Hyprland's flake versions its package "<release>+date=<date>_<commit>".
  targetVersions = pkgs.lib.splitString "\n" (
    pkgs.lib.fileContents (if hyprlandMain then ../HYPRLAND_MAIN_VERSION else ../HYPRLAND_VERSION)
  );
  pinnedVersion = builtins.head (pkgs.lib.splitString "+" pkgs.hyprland.version);

  # Bumping a pin is a port: the pinned Hyprland has to be a release that the plugin targets.
  hyprland =
    if builtins.elem pinnedVersion targetVersions then
      pkgs.hyprland
    else
      throw "hyprmasq targets Hyprland ${toString targetVersions} (${
        if hyprlandMain then "HYPRLAND_MAIN_VERSION" else "HYPRLAND_VERSION"
      }), the test pins ${pkgs.hyprland.version}";

  # The release in the test's name, such as 0.57, or main, which the areas read as hyprland_release where Hyprland itself
  # behaves differently.
  release = if hyprlandMain then "main" else pkgs.lib.versions.majorMinor pinnedVersion;

  # Same compiler as Hyprland, so the plugin shares its C++ runtime.
  plugin = pkgs.callPackage ./package.nix {
    inherit hyprland;
    inherit (hyprland) stdenv;
    inherit (goPkgs) buildGoModule;
  };

  # The VM installs through the NixOS module, fed with the packages this test pins.
  module = import ./module.nix {
    packages.${system} = {
      hyprmasq = plugin;
      inherit hyprland;
      inherit (pkgs) xdg-desktop-portal-hyprland;
    };
  };
  focusProbe = pkgs.callPackage ./focus-probe.nix { };
  dndProbe = pkgs.callPackage ./dnd-probe.nix { };
  clipProbe = pkgs.callPackage ./clip-probe.nix { };
  comboProbe = pkgs.callPackage ./combo-probe.nix { };
  swapchainProbe = pkgs.callPackage ./swapchain-probe.nix { };
  qtProbe = pkgs.callPackage ./qt-probe.nix { };
  sliderProbe = pkgs.callPackage ./slider-probe.nix { };
  textProbe = pkgs.callPackage ./text-probe.nix { };
  scrollProbe = pkgs.callPackage ./scroll-probe.nix { };
  clickProbe = pkgs.callPackage ./click-probe.nix { };
  suspendProbe = pkgs.callPackage ./suspend-probe.nix { };
  lookProbe = pkgs.callPackage ./look-probe.nix { };
  # hyprland-dialog, without which Hyprland does not watch for apps that stop answering its pings. This one logs each
  # dialog that it opens, with its arguments on one line, also one that closes again within milliseconds. It comes from
  # hyprland-qtutils of the flake's own nixpkgs: Hyprland's nixpkgs no longer has it, and the hyprland-dialog of its
  # successor, hyprland-guiutils, crashes in the VM before it maps its window.
  dialog = pkgs.writeShellScriptBin "hyprland-dialog" ''
    args="$*"
    printf '%s %s\n' "$(date +%s.%N)" "''${args//$'\n'/ }" >> /tmp/hyprmasq-dialogs.log
    exec ${goPkgs.hyprland-qtutils}/bin/hyprland-dialog "$@"
  '';
  userInput = pkgs.callPackage ./user-input.nix { inherit hyprland; };
  # The user's keyboard and pointer, in the container.
  parentSeat = pkgs.callPackage ./parent-seat.nix { inherit hyprland; };
  # Aquamarine whose headless backend allocates on a render node, which the container's Hyprland loads in place of its
  # own. Only the library differs, so Hyprland and the plugin are the builds that the VM runs.
  headlessAquamarine = pkgs.aquamarine.overrideAttrs (old: {
    patches = (old.patches or [ ]) ++ [ ./aquamarine-headless-render-node.patch ];
  });
  hyprctlCaller = pkgs.callPackage ./hyprctl-caller.nix {
    inherit plugin;
    inherit (hyprland) stdenv;
  };
  # A plugin that calls two hooked functions as an optimizing build of Hyprland does, which the qt-popups area loads.
  callProbe = pkgs.callPackage ./call-probe.nix {
    inherit plugin;
    inherit (hyprland) stdenv;
  };
  # Plugins that hook a function of hyprmasq's each, which the hooks area loads beside it.
  hookTaker = pkgs.callPackage ./hook-taker.nix {
    inherit plugin;
    inherit (hyprland) stdenv;
  };
  python = pkgs.python3.withPackages (ps: [ ps.pillow ]);
  inherit (pkgs) lib;

  # In the container, libseat takes its builtin backend, which forks the compositor for a seat server of its own. In
  # seatd 0.9.3 that child leaves through exit(), which runs Hyprland's static destructors in it, and one of them takes
  # Hyprland's event socket out of the epoll that both share. Aquamarine drops its session without DRM, since Hyprland
  # main 6d6e935, so the child then exits while Hyprland runs, and no client gets Hyprland's events again. seatd fixed it
  # after 0.9.3 (737d3ca, _exit in the child). Until nixpkgs has a seatd release with the fix, the container's Hyprland
  # loads a libseat of the same seatd with that patch.
  seatLibraryPath = lib.optionalString (container && lib.versionOlder pkgs.seatd.version "0.9.4") "${
    (pkgs.seatd.overrideAttrs (old: {
      patches = (old.patches or [ ]) ++ [ ./seatd-exit-in-child.patch ];
    })).out
  }/lib";

  # The test script: common.py, then the code of each area inside a try block, in the order of areas.json.
  allAreas = builtins.fromJSON (builtins.readFile ./vm-test/areas.json);
  areaNames = map (area: area.name) allAreas;
  requires = lib.listToAttrs (map (area: lib.nameValuePair area.name area.requires) allAreas);
  requested =
    if areas == null then
      areaNames
    else if builtins.isList areas then
      areas
    else
      lib.filter (name: name != "") (lib.splitString " " areas);
  unknown = lib.filter (name: !(requires ? ${name})) requested;
  withRequired =
    names:
    let
      more = lib.unique (names ++ lib.concatMap (name: requires.${name}) names);
    in
    if lib.length more == lib.length names then names else withRequired more;
  selected =
    if unknown != [ ] then
      throw "unknown VM test areas ${toString unknown}; the areas are ${toString areaNames}"
    else
      lib.filter (area: lib.elem area.name (withRequired (lib.unique requested))) allAreas;
  indentLine = line: if line == "" then "" else "    " + line;
  areaCode =
    area:
    let
      code = builtins.readFile (./vm-test + "/${area.name}.py");
    in
    lib.concatMapStringsSep "\n" indentLine ([ "# ${area.name}.py" ] ++ lib.splitString "\n" code);
  # Fails the build when an area's code would not survive the indentation, or uses what an area it does not require
  # defines.
  areasChecked = pkgs.runCommand "hyprmasq-vm-test-areas" { nativeBuildInputs = [ pkgs.python3 ]; } ''
    python3 ${./vm-test}/check.py
    touch $out
  '';
  testScript = lib.concatStringsSep "\n" (
    [
      "# Areas: ${toString (map (area: area.name) selected)}, checked by ${areasChecked}"
      "expected_version = ${builtins.toJSON plugin.version}"
      "in_container = ${if container then "True" else "False"}"
      # The headless Aquamarine, and the patched libseat while it is needed.
      "headless_library_path = ${
        builtins.toJSON (
          lib.optionalString container (
            lib.concatStringsSep ":" (
              [ "${lib.getLib headlessAquamarine}/lib" ] ++ lib.optional (seatLibraryPath != "") seatLibraryPath
            )
          )
        )
      }"
      "hyprland_release = ${builtins.toJSON release}"
      (builtins.readFile ./vm-test/common.py)
      "try:"
      "    wait_for_hyprland()"
    ]
    ++ map areaCode selected
    ++ [
      "finally:"
      "    save_logs()"
      ""
    ]
  );

  testConfig = pkgs.writeText "hyprmasq-test.lua" ''
    dofile("/etc/xdg/hypr/hyprmasq_plugin.lua")

    hl.monitor({ output = "HYPRMASQ-TEST", mode = "640x480@60", position = "0x0", scale = "1" })
    hl.monitor({ output = "", disabled = true })

    hl.config({
      general = {
        gaps_in = 0,
        gaps_out = 0,
        border_size = 0,
      },
      decoration = {
        rounding = 0,
        shadow = { enabled = false },
        blur = { enabled = false },
      },
      animations = {
        enabled = false,
      },
      misc = {
        force_default_wallpaper = -1,
        disable_hyprland_logo = true,
        -- Activation requests move focus, so the test can check that driven X11 apps cannot.
        focus_on_activate = true,
      },
      input = {
        kb_layout = "us",
        follow_mouse = 0,
      },
      debug = {
        disable_logs = false,
      },
    })
  '';

  # The machine, the same as a VM and as a container but for what the end of this file adds to each.
  machine =
    { pkgs, ... }:
    {
      # The benchmark's GTK 4 questionnaire, as hyprmasq-bench-form, which the anr and settle areas drive.
      imports = [
        module
        ../bench/tasks/form/vm.nix
      ];
      _module.args.benchVariant = "25";
      programs.hyprmasq.enable = true;
      # The recording area reads its recordings here, and checks that the module writes these settings.
      programs.hyprmasq.mcpSettings.record = {
        dir = "/tmp/hm-recordings";
        gif = true;
      };

      users.users.alice = {
        isNormalUser = true;
        extraGroups = [ "video" ];
      };
      # No doc outputs of the packages: the test reads none, and Hydra does not always build them, as for Python
      # 3.14.11's in nixpkgs of 2026-12-24, which Nix then builds and fails on.
      documentation.doc.enable = false;

      environment.systemPackages = [
        pkgs.foot
        pkgs.grim
        # An idle client, as the user's that turns the monitors off and on again.
        pkgs.hypridle
        pkgs.jq
        # strings, and perl, which patch a copy of the plugin in the unload area.
        pkgs.binutils
        pkgs.perl
        pkgs.procps
        # Over the questionnaire module's python3, which has no Pillow.
        (lib.hiPrio python)
        pkgs.wev
        # A virtual pointer, whose clicks are real input to Hyprland.
        pkgs.wlrctl
        focusProbe
        dndProbe
        clipProbe
        comboProbe
        swapchainProbe
        qtProbe
        sliderProbe
        textProbe
        scrollProbe
        clickProbe
        suspendProbe
        lookProbe
        dialog
        # The user's own clipboard: wl-copy and wl-paste use data-control, as clipboard managers do.
        pkgs.wl-clipboard
        # The user's held button and input method, as real input to Hyprland.
        userInput
        pkgs.xterm
        pkgs.xev
        # The raw motion that XWayland gives an X11 app.
        pkgs.xinput
        pkgs.xdotool
        pkgs.xclip
        pkgs.xprop
        pkgs.xwayland-satellite
        # A select on X11, whose popup Chromium closes once its window loses the X focus.
        pkgs.chromium
        # Another engine that long text is typed into, and an app with a loop of its own on GTK.
        pkgs.firefox
        pkgs.libreoffice
        # Notepad on X11 and on Wayland: the prebuilt Wine that has both drivers.
        goPkgs.wine64Packages.base
        # ffprobe and ffmpeg, which read the recordings of hyprmasq-mcp.
        pkgs.ffmpeg-headless
      ];

      environment.etc."hyprmasq-test.lua".source = testConfig;
      # Scripts that the test runs in the VM.
      environment.etc."hyprmasq-test".source = ./vm-test/guest;
      environment.etc."hyprmasq-libreoffice.xcu".source = ../bench/tasks/calc/registrymodifications.xcu;
      environment.etc."hyprmasq-plugin".text = "${plugin}/lib/hyprmasq.so";
      environment.etc."hyprmasq-hyprctl-caller".text = "${hyprctlCaller}/lib/hyprmasq-hyprctl-caller.so";
      environment.etc."hyprmasq-hook-taker".text = "${hookTaker}/lib";
      environment.etc."hyprmasq-call-probe".text = "${callProbe}/lib/hyprmasq-call-probe.so";

      environment.variables = {
        AQ_TRACE = "1";
        HYPRLAND_TRACE = "1";
        XDG_CACHE_HOME = "/tmp";
        TERM = "xterm-256color";
      };

      xdg.portal.enable = pkgs.lib.mkForce false;
      services.speechd.enable = false;
      services.getty.autologinUser = "alice";
      # Its Compose table makes the dead acute and c a ç, where that of en_US.UTF-8, the default, makes them a ć.
      i18n.extraLocales = [ "pt_BR.UTF-8/UTF-8" ];

      system.stateVersion = "24.11";
    };

in
pkgs.testers.runNixOSTest (
  {
    passthru = { inherit plugin; };
    name =
      "hyprmasq-window-automation-${if container then "container" else "vm"}-hyprland-${release}"
      + lib.optionalString (areas != null) "-${label}";
    inherit testScript;
  }
  // (
    if container then
      {
        containers.machine = {
          imports = [ machine ];
          # Mesa for Hyprland, which renders on the host's render node. The sandbox has it when the build
          # requires the gpu feature, through nix-required-mounts on the host.
          hardware.graphics.enable = true;
          virtualisation.systemd-nspawn.options = [ "--bind=/dev/dri" ];
          environment.systemPackages = [ parentSeat ];
        };
        requiredFeatures.gpu = true;
      }
    else
      {
        nodes.machine = {
          imports = [ machine ];
          virtualisation = {
            cores = 4;
            memorySize = 8192;
            resolution = {
              x = 1024;
              y = 768;
            };
            qemu.options = [ "-vga none -device virtio-gpu-pci" ];
          };
        };
      }
  )
)
