# The HTML stock check (stock.html, stock_html.py) in the user's Chromium, on Wayland. See vm.nix for what every toolkit's app does.
args:
let
  html = import ./html args;
in
{
  app = html.app "chromium" html.chromium;
}
