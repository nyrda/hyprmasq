# hyprmasq

hyprmasq is a Hyprland plugin that lets AI agents and scripts see, click and
type in individual windows, even on hidden workspaces. Your pointer, keyboard
focus and active workspace stay where they are.

https://github.com/user-attachments/assets/5e0b7789-3a4a-4e3b-b8c7-dffae121fdf0

*Six agents on one desktop, each with its own blue pointer. Shown at 2× speed.*

The plugin gives each window its own [libei](https://gitlab.freedesktop.org/libinput/libei)
input socket and captures the window offscreen, including menus and popups.
Both happen inside Hyprland, so there's no per-app setup.

The MCP tool `act` can [record a hidden window as an MP4](docs/mcp.md#recording-a-demo).
Set `"record":"video"` to capture motion during input and waits, skipping
gaps between calls. `"record":"stop"` saves the file and returns its path.

[Install](#install) · [MCP setup](#with-an-agent) · [Shell example](#in-a-script) · [How it works](#how-it-works) · [Benchmarks](#benchmarks)

## Install

Run `hyprctl version` to check your build. hyprmasq supports Hyprland
**0.57.2** on x86_64 Linux, and a branch Hyprland `main`, see
[Hyprland main](docs/installation.md#hyprland-main). For an older Hyprland, see
[Older Hyprland releases](docs/installation.md#older-hyprland-releases).

### Arch and Omarchy

The AUR package includes a prebuilt plugin. Use `hyprmasq-bin` to get
the tools and MCP server prebuilt too.

```sh
yay -S hyprmasq
```

Add this line to `~/.config/hypr/hyprland.lua` and restart Hyprland.

```lua
pcall(dofile, "/etc/xdg/hypr/hyprmasq_plugin.lua")
```

See [Arch and Omarchy](docs/installation.md#arch-and-omarchy) for
updates and builds from a clone.

### NixOS

Add `inputs.hyprmasq.url = "github:nyrda/hyprmasq";` to your flake, pass
`inputs` through `specialArgs` and enable the module in your system configuration.
It installs Hyprland and the matching plugin together.

```nix
{ inputs, ... }: {
  imports = [ inputs.hyprmasq.nixosModules.default ];
  programs.hyprmasq.enable = true;
}
```

To fetch Hyprland prebuilt, [enable the Hyprland cache](docs/installation.md#nixos-module)
before rebuilding. After the rebuild, add this line to
`~/.config/hypr/hyprland.lua` and restart Hyprland.

```lua
dofile("/etc/xdg/hypr/hyprmasq_plugin.lua")
```

### Other setups

[Nix without the module](docs/installation.md#nix-packages-without-the-module) ·
[Manual build](docs/installation.md#manual-build) ·
[`hyprpm` (plugin only)](docs/installation.md#hyprpm)

## Use

Run `hyprmasq-mcp --check` inside Hyprland. It checks the plugin, its hooks
and the command-line tools. See [troubleshooting](docs/installation.md#troubleshooting)
if anything is missing.

### With an agent

An agent with `hyprmasq-mcp` can control any window in your session,
including your terminal. Only give it to agents you
[trust with your shell](docs/automation.md#security-model).

**Claude Code**

```sh
claude mcp add --scope user hyprmasq -- hyprmasq-mcp
```

**Codex** needs both session variables in `~/.codex/config.toml` to discover the tools.

```toml
[mcp_servers.hyprmasq]
command = "hyprmasq-mcp"
env_vars = ["XDG_RUNTIME_DIR", "HYPRLAND_INSTANCE_SIGNATURE"]
```

[Other MCP clients](docs/installation.md#mcp-server)

Try asking your agent to [record a demo](docs/mcp.md#recording-a-demo) for a pull request.

> Run this project on a hidden workspace. Reproduce the bug from the issue,
> then record the same steps after the fix.

### In a script

This example opens a hidden `foot` terminal, types `uname` and captures the
result before closing the terminal. It needs `foot` and `jq` on your `PATH`.

```sh
shot=$(mktemp --suffix=.png)
addr=$(hyprmasq-launch -- foot sh)
socket=$(hyprctl hyprmasq eis open "$addr")
hyprmasq-input --socket "$socket" type 'uname<enter>'
hyprctl hyprmasq wait "$addr"
hyprctl hyprmasq screenshot "$addr" "$shot"
hyprmasq-input --socket "$socket" keys ctrl+d
echo "$shot"
```

Open the PNG at the printed path. You should see `Linux` under the command.
Closing the window removes its socket. To leave the terminal running, use
`hyprctl hyprmasq eis close "$addr"` instead of sending Ctrl+D.
See [automation](docs/automation.md) for mouse input, dragging and screenshots
of existing windows.

## How it works

Hyprland normally sends a click to the window under your pointer.
hyprmasq binds a [libei](https://gitlab.freedesktop.org/libinput/libei)
socket to one window. The socket determines **which window** gets the
click, and the coordinates determine **where inside it**.

Codex solved this 16×16 GNOME Mines board on a hidden workspace in
**11 [`act` calls](docs/mcp.md#act)**. After the opening screenshot,
Codex saw only the changed regions until the win screen. On turn five,
it queued 23 clicks in one call.

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/act-crops.png">
  <img src="docs/act-crops.webp" alt="Codex flags all 40 mines and wins in 2 minutes 8 seconds. On turn five, 23 clicks return five crops covering 22.6% of the window.">
</picture>

*129 clicks in 2 minutes 8 seconds. The replay shows the clicks on the left
and the MCP replies on the right, then overlays each crop on the board.*

The [MCP server](docs/mcp.md) checks the targets against the screenshot
and passes the batch to `hyprmasq-input`. The plugin delivers the events
directly to the app over Wayland and supplies the [frame callbacks](docs/automation.md#input-delivery)
that let hidden windows redraw.

**Limits.** The plugin hooks Hyprland internals, so a bug can crash your
session. [XWayland](docs/automation.md#x11-windows) has restrictions on
focus, menus and [clipboard isolation](docs/automation.md#clipboard-and-selections).

## Benchmarks

### CuaDriverBench on Omarchy

In local runs with hyprmasq's virtual cursor disabled, Claude Sonnet 5.5
and GPT-6.2 Sol each passed **60/60** standard trials. That includes all
**25 background trials** per model, where a simulated user kept typing
in another window without interruption.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/comparison-cua-driver-bench/scorecard-dark.svg">
  <img src="docs/comparison-cua-driver-bench/scorecard.svg" alt="Standard Omarchy trials passed with Sonnet 5.5 and GPT-6.2 Sol, respectively. hyprmasq passed 60 and 60 out of 60. Cua Driver passed 45 and 48. The chart shows extended background trials separately.">
</picture>

[Results and setup](docs/comparison-cua-driver-bench.md) · [Reproduce the runs](bench/cua-driver-bench/README.md#reproducing-the-runs) · [Raw data](bench/cua-driver-bench/data)

### Other benchmarks

| Results | What was tested |
| --- | --- |
| [Linux comparison](docs/comparison.md) | Success rates, time and cost across 16 desktop tasks with hyprmasq, Cua Driver, computer-use-linux and hypruse |
| [Model benchmarks](docs/benchmarks.md) | How different models handle ten desktop tasks |
| [macOS comparison](docs/comparison-macos.md) | OpenAI's and Claude's computer use and Cua Driver on macOS |

## Development

[Build and test](docs/development.md) · [VM tests](docs/vm-test.md) · [Contribute](CONTRIBUTING.md) · [Report a vulnerability](SECURITY.md)

## License

[MIT](LICENSE). The photos in [trace](bench/README.md#trace) and
[pano](bench/README.md#pano) have their own licences. See also the
[CuaDriverBench attribution](bench/cua-driver-bench/README.md#license-and-attribution).
