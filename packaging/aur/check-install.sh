#!/usr/bin/env bash
# Installs the AUR's packages as a user does, and checks that they work: check-install.sh USERLAND TOOLS, as root in an
# archlinux/archlinux container. USERLAND is arch or an Omarchy channel, as for check-userland.sh, and TOOLS is
# hyprmasq-bin, or hyprmasq, which builds from source. It installs hyprmasq-plugin-bin and then TOOLS from
# aur.archlinux.org with makepkg, which takes Hyprland and every other dependency from that userland. Then the plugin
# for the installed Hyprland must be where hyprmasq_plugin.lua looks, its hyprland-builds must name that build, the
# plugin and the programs must load their libraries, and hyprmasq-mcp and hyprmasq-input must run. It does not start
# Hyprland.
set -euo pipefail
userland=$1
tools=$2
case $userland in
  arch) mirror= ;;
  omarchy-stable) mirror=https://stable-mirror.omarchy.org ;;
  omarchy-rc) mirror=https://rc-mirror.omarchy.org ;;
  omarchy-edge) mirror=https://mirror.omarchy.org ;;
  *) echo "check-install.sh: unknown userland $userland" >&2; exit 2 ;;
esac
case $tools in
  hyprmasq | hyprmasq-bin) ;;
  *) echo "check-install.sh: TOOLS is hyprmasq or hyprmasq-bin, not $tools" >&2; exit 2 ;;
esac
# shellcheck disable=SC2016 # pacman expands $repo and $arch.
[[ -n $mirror ]] && echo "Server = $mirror/"'$repo/os/$arch' > /etc/pacman.d/mirrorlist
retry() {
  local attempt
  for attempt in 1 2 3; do
    "$@" && return 0
    [[ $attempt == 3 ]] && return 1
    sleep $((5 * attempt))
  done
}
# -yy: the databases of an image from before the snapshot are older than the channel's.
retry pacman -Syyuu --noconfirm
retry pacman -S --noconfirm --needed base-devel git sudo
# makepkg refuses to run as root.
id builder > /dev/null 2>&1 || useradd -m builder
echo 'builder ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/builder
clone() {
  rm -rf "/home/builder/$1"
  sudo -u builder git clone -q "https://aur.archlinux.org/$1.git" "/home/builder/$1"
}
for package in hyprmasq-plugin-bin "$tools"; do
  retry clone "$package"
  (cd "/home/builder/$package" && retry sudo -u builder makepkg -si --noconfirm --needed)
done

hyprland=$(pacman -Q hyprland | cut -d' ' -f2)
on="$userland (hyprland $hyprland)"
fail() {
  echo "check-install.sh: $* on $on" >&2
  exit 1
}
plugin=/usr/lib/hyprmasq/${hyprland%-*}/hyprmasq.so
[[ -f $plugin ]] || fail "hyprmasq-plugin-bin has no $plugin, where hyprmasq_plugin.lua looks"
awk -v build="$hyprland" '$1 !~ /^#/ && $3 == build' "$(dirname "$plugin")/hyprland-builds" | grep -q . ||
  fail "the hyprland-builds of $(readlink -f "$(dirname "$plugin")") does not name hyprland $hyprland"
for file in "$plugin" /usr/bin/hyprmasq-input /usr/bin/hyprmasq-mcp /usr/lib/hyprmasq/hyprmasq-reaper; do
  out=$(/usr/lib/ld-linux-x86-64.so.2 --list "$file" 2>&1) || true
  if grep -E 'not found|error' <<<"$out"; then
    fail "$file does not load its libraries"
  fi
done
hyprmasq-mcp --version || fail "hyprmasq-mcp --version fails"
hyprmasq-input --version || fail "hyprmasq-input --version fails"
echo "check-install.sh: hyprmasq-plugin-bin and $tools install from the AUR and load their libraries on $on"
