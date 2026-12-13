#!/usr/bin/env bash
# Inside virtme's throwaway VM. Use its virtual GPU and seat, with the container's installed packages.
set -euo pipefail
export XDG_RUNTIME_DIR=/run/aur-test
if (( EUID == 0 )); then
  grep -q "virtme_root_user=1" /proc/cmdline || { echo "Run inside the test VM" >&2; exit 1; }
  mount -t tmpfs tmpfs /tmp
  install -d -m700 -o builder "$XDG_RUNTIME_DIR"
  SEATD_VTBOUND=0 seatd -u builder &
  for _ in {1..100}; do
    [[ -S /run/seatd.sock ]] && break
    sleep .1
  done
  [[ -S /run/seatd.sock ]]
  exec runuser -G video -G render -u builder -- dbus-run-session -- bash "$0"
fi

export HOME=$XDG_RUNTIME_DIR LIBSEAT_BACKEND=seatd
cd "$HOME"
cat > hyprland.lua <<'LUA'
dofile("/etc/xdg/hypr/hyprmasq_plugin.lua")
hl.config({ debug = { enable_stdout_logs = true }, animations = { enabled = false }, misc = { disable_hyprland_logo = true } })
LUA
Hyprland --config "$HOME/hyprland.lua" >hyprland.log 2>&1 &
pid=$!
trap 'if (( $? )); then tail -100 hyprland.log; fi; kill "$pid" 2>/dev/null || true' EXIT
for _ in {1..300}; do
  kill -0 "$pid"
  locks=(hypr/*/hyprland.lock)
  if [[ -s ${locks[0]} ]]; then
    HYPRLAND_INSTANCE_SIGNATURE=$(basename "$(dirname "${locks[0]}")")
    export HYPRLAND_INSTANCE_SIGNATURE
    if hyprctl -j monitors 2>/dev/null | jq -e 'length > 0' >/dev/null; then break; fi
  fi
  sleep .1
done
if ! hyprctl hyprmasq version | grep '^hyprmasq '; then
  echo "Hyprland did not load the packaged plugin" >&2
  exit 1
fi
hooks=$(hyprctl hyprmasq hooks check)
echo "$hooks"
[[ -n $hooks && $hooks != *refused* ]]
workspace=$(hyprctl -j activeworkspace | jq -er .id)
# shellcheck disable=SC2016 # The shell in foot expands $line and $1.
addr=$(hyprmasq-launch --workspace smoke --timeout 15 -- foot sh -c '
  echo ready
  read -r line
  echo "received $line"
  printf %s "$line" > "$1"
  sleep 30
' sh "$HOME/received")
hyprctl -j clients | jq -e --arg addr "$addr" 'any(.[]; .address == $addr and .workspace.name == "smoke")'
socket=$(hyprctl hyprmasq eis open "$addr")
hyprctl hyprmasq wait "$addr"
hyprctl hyprmasq screenshot "$addr" "$HOME/before.png"
hyprmasq-input --socket "$socket" type 'hyprmasq<enter>'
for _ in {1..100}; do
  [[ -s received ]] && break
  sleep .1
done
if [[ $(cat received) != hyprmasq ]]; then
  echo "The terminal did not receive the expected input" >&2
  exit 1
fi
hyprctl hyprmasq wait "$addr"
hyprctl hyprmasq screenshot "$addr" "$HOME/after.png"
for shot in before.png after.png; do
  ffmpeg -v error -xerror -i "$shot" -f hash - > "$shot.hash"
done
if cmp -s before.png.hash after.png.hash; then
  echo "The screenshot did not change after typing" >&2
  exit 1
fi
[[ $(hyprctl -j activeworkspace | jq -er .id) == "$workspace" ]]
hyprctl hyprmasq eis close "$addr"
echo "Hidden launch, input and screenshots passed"
