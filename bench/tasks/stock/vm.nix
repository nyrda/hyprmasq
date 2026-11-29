# The stock task's machine: a long list to check, in one of several UI toolkits. benchVariant, from default.nix, is
# the number of its entries, a multiple of 10 from 60 to 400, for the GTK 4 app, or TOOLKIT-N for the app of
# toolkits/TOOLKIT.nix with N entries, which items.py has.
#
# Every toolkit's app is the command hyprmasq-bench-stock STATE-DIR COUNT [STATE-FD], which the launcher below
# writes: it records its process id in STATE-DIR/app.pid and runs the app in that process. The app shows the first
# COUNT entries of items.py in a top-level window whose title is or starts with "Stock check", under a header that
# stays, and keeps and writes what the agent does through record.py: every tick and change of a field to
# STATE-DIR/events.jsonl, every press of Submit to STATE-DIR/submissions.jsonl, where the list is scrolled to to
# STATE-DIR/views.jsonl, and on SIGUSR1 to that process its state to the file descriptor STATE-FD, or without it to
# STATE-DIR/state.json, which check.py grades. A toolkit file is a function of { pkgs, lib, task, launcher,
# xwayland } to { app; packages ? [ ]; }, the packages being others the app needs in the VM. They are values only:
# the module's shape cannot depend on pkgs. An X11 app runs on Hyprland's XWayland, which the VM's Hyprland has:
# xwayland runs its arguments with DISPLAY set to it, since setup.py starts the app with Wayland's variables only.
# The firefox and chromium toolkits show the HTML page in the user's browser, which this module configures as the
# tasks with a browser do.
{
  pkgs,
  lib,
  benchVariant,
  ...
}:
let
  # The task's files without Python's caches, which a run of the checker on the host may leave.
  task = builtins.path {
    path = ./.;
    name = "hyprmasq-bench-stock";
    filter = path: _: baseNameOf path != "__pycache__";
  };
  # $out/bin/hyprmasq-bench-stock, which records its process id and execs COMMAND with its arguments.
  launcher = command: ''
    cat > $out/bin/hyprmasq-bench-stock <<SCRIPT
    #!${pkgs.runtimeShell}
    echo \$\$ > "\$1/app.pid"
    exec ${command} "\$@"
    SCRIPT
    chmod +x $out/bin/hyprmasq-bench-stock
  '';
  # Hyprland starts XWayland on the first free display, the only one in the VM, and listens on its socket from its
  # own start.
  xwayland = pkgs.writeShellScript "hyprmasq-bench-xwayland" ''
    for socket in /tmp/.X11-unix/X*; do
      export DISPLAY=:''${socket#/tmp/.X11-unix/X}
      break
    done
    exec "$@"
  '';
  parts = builtins.match "(([a-z0-9-]+)-)?([0-9]+)" benchVariant;
  toolkit =
    if parts == null || builtins.elemAt parts 1 == null then "gtk4" else builtins.elemAt parts 1;
  count = if parts == null then 0 else lib.toIntBase10 (builtins.elemAt parts 2);
  file = ./toolkits + "/${toolkit}.nix";
  chosen =
    if builtins.pathExists file then
      import file {
        inherit
          pkgs
          lib
          task
          launcher
          xwayland
          ;
      }
    else
      { app = pkgs.emptyDirectory; };
in
{
  assertions = [
    {
      assertion =
        parts != null
        && count >= 60
        && count <= 400
        && lib.mod count 10 == 0
        && builtins.pathExists file;
      message = "the stock task's variant is N or TOOLKIT-N, N a multiple of 10 from 60 to 400 and TOOLKIT one of toolkits/, not \"${benchVariant}\"";
    }
  ];

  environment.systemPackages = [
    chosen.app
    pkgs.python3
  ]
  ++ (chosen.packages or [ ]);

  # The user's Firefox, for the firefox toolkit: no first-run pages, onboarding, telemetry, updates or captive
  # portal checks. toolkits/html/user.js in the profile has the rest.
  programs.firefox = lib.mkIf (toolkit == "firefox") {
    enable = true;
    policies = {
      DisableTelemetry = true;
      DisableFirefoxStudies = true;
      DisablePocket = true;
      DisableAppUpdate = true;
      DisableProfileImport = true;
      DontCheckDefaultBrowser = true;
      NoDefaultBookmarks = true;
      OverrideFirstRunPage = "";
      OverridePostUpdatePage = "";
      CaptivePortal = false;
      OfferToSaveLogins = false;
      UserMessaging = {
        ExtensionRecommendations = false;
        FeatureRecommendations = false;
        UrlbarInterventions = false;
        SkipOnboarding = true;
        MoreFromMozilla = false;
        FirefoxLabs = false;
        Locked = true;
      };
    };
  };

  # The user's Chromium, for the chromium toolkit, with the policies of ../browser.nix: no sign-in, sync, password
  # prompts or promotions. Every VM has the package.
  programs.chromium = lib.mkIf (toolkit == "chromium") {
    enable = true;
    extraOpts = {
      BrowserSignin = 0;
      SyncDisabled = true;
      PasswordManagerEnabled = false;
      AutofillAddressEnabled = false;
      AutofillCreditCardEnabled = false;
      DefaultBrowserSettingEnabled = false;
      MetricsReportingEnabled = false;
      PromotionsEnabled = false;
      PrivacySandboxPromptEnabled = false;
      TranslateEnabled = false;
      SpellcheckEnabled = false;
    };
  };

  environment.etc."hyprmasq-bench/stock".source = task;
  # Root's log of Hyprland's events with the process of each window, the form task's.
  environment.etc."hyprmasq-bench/stock-windows.py".source = ../form/windows.py;
  environment.etc."hyprmasq-bench/stock-count".text = toString count;
  environment.etc."hyprmasq-bench/stock-toolkit".text = toolkit;
}
