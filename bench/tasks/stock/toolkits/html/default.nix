# What the toolkits of the HTML stock check share: stock_html.py, which serves stock.html on localhost and starts a
# browser on it as its child, and the browsers. Each toolkit file picks one. See vm.nix for what every toolkit's app
# does.
{
  pkgs,
  task,
  launcher,
  ...
}:
let
  # The browser's command, which gets the page's URL as its argument: command is a shell line with "$url" in it.
  browser =
    name: command:
    pkgs.writeShellScript "hyprmasq-bench-stock-${name}-browser" ''
      url=$1
      ${command}
    '';

  electronApp = pkgs.runCommand "hyprmasq-bench-stock-electron-app" { } ''
    mkdir -p $out
    cp ${./main.js} $out/main.js
    echo '{ "name": "stock-check", "main": "main.js" }' > $out/package.json
  '';
in
{
  # The app of a toolkit: its name and the browser's command.
  app =
    name: command:
    pkgs.runCommand "hyprmasq-bench-stock-${name}" { } ''
      mkdir -p $out/bin
      ${launcher "${pkgs.python3}/bin/python3 ${task}/stock_html.py --browser ${browser name command}"}
    '';

  # Electron on Wayland, with the page in its one window.
  electron = "exec ${pkgs.electron}/bin/electron --ozone-platform=wayland ${electronApp} \"$url\"";

  # The user's Firefox, which vm.nix configures, with a profile of Mara's and its prefs, as vm.py's start_browser
  # starts it for the tasks with a browser.
  firefox = ''
    profile=$HOME/.mozilla/firefox/mara
    mkdir -p "$profile" && install -m 0644 ${./user.js} "$profile/user.js"
    MOZ_ENABLE_WAYLAND=1 exec firefox --profile "$profile" "$url"
  '';

  # The user's Chromium, which vm.nix configures, on Wayland with a profile of its own and vm.py's options.
  chromium = ''
    exec chromium --user-data-dir="$HOME/.config/chromium-mara" --no-first-run --no-default-browser-check \
      --password-store=basic --disable-search-engine-choice-screen --ozone-platform=wayland "$url"
  '';
}
