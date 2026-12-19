# The steer task's machine: a small browser game, Ferry, on games.example.test, which resolves to localhost, and
# Firefox with Mara's profile.
{ pkgs, ... }:
let
  python = pkgs.python3;
  # The task's files without Python's caches, which a run of the checker on the host may leave.
  task = builtins.path {
    path = ./.;
    name = "hyprmasq-bench-steer";
    filter = path: _: baseNameOf path != "__pycache__";
  };
in
{
  networking.hosts."127.0.0.1" = [ "games.example.test" ];

  environment.systemPackages = [ python ];

  systemd.services.hyprmasq-bench-ferry = {
    description = "Ferry, a browser game";
    wantedBy = [ "multi-user.target" ];
    serviceConfig = {
      StateDirectory = "hyprmasq-bench-ferry";
      ExecStart = "${python}/bin/python3 ${task}/ferry.py /var/lib/hyprmasq-bench-ferry";
    };
  };

  # The user's browser: no first-run pages, onboarding, telemetry, updates or captive portal checks. user.js in
  # the profile has the rest.
  programs.firefox = {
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

  environment.etc."hyprmasq-bench/steer".source = task;
}
