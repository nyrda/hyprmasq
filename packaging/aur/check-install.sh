#!/usr/bin/env bash
# check-install.sh USERLAND TOOLS [--smoke], as root in a disposable Arch container. Install from the AUR
# or, on a PR, from the two packages the packages job built. Leave Arch snapshot checks independent of
# Omarchy's own packages, whose pkgrel need not exist in the Arch archive. Exits 75 when the channel cannot
# install its own Hyprland, which says nothing about hyprmasq.
set -euo pipefail
userland=$1
tools=$2
case ${userland%-pkgs} in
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
  local delay
  for delay in 5 15 30 60 0; do
    "$@" && return 0
    [[ $delay == 0 ]] && return 1
    sleep "$delay"
  done
}
if [[ $userland == omarchy-*-pkgs ]]; then
  # The same WKD lookup as omarchy-update-keyring. Sign only the pinned package signing keys.
  keys=(40DFB630FF42BCFFB047046CF0134EE680CAC571 0C370F6E842C95CE724A651F8421F6BC798B6132)
  pacman-key --init
  retry gpg --batch --auto-key-locate clear,nodefault,wkd --locate-external-keys pkgs@omarchy.org
  gpg --batch --export "${keys[@]}" | pacman-key --add -
  pacman-key --lsign-key "${keys[@]}"
  channel=${userland#omarchy-}
  sed -i "/^\[core\]/i [omarchy]\nServer = https://pkgs.omarchy.org/${channel%-pkgs}/\$arch\n" /etc/pacman.conf
fi
# -yy: the databases of an image from before the snapshot are older than the channel's.
retry pacman -Syyuu --noconfirm
retry pacman -S --noconfirm --needed base-devel git sudo python
if [[ $userland == omarchy-*-pkgs ]]; then
  # An explicit repository prevents a missing package from silently falling back to extra.
  targets=(omarchy/hyprland omarchy/aquamarine)
  # The mirror can serve a library's new soname before Omarchy rebuilds its packages against it.
  if ! out=$(LC_ALL=C pacman -Sp --noconfirm "${targets[@]}" 2>&1) &&
    grep -q 'could not satisfy dependencies' <<<"$out"; then
    echo "$out" >&2
    echo "check-install.sh: $userland cannot install its own Hyprland, so hyprmasq was not checked" >&2
    exit 75
  fi
  retry pacman -S --noconfirm "${targets[@]}"
fi
# makepkg refuses to run as root.
id builder > /dev/null 2>&1 || useradd -m builder
echo 'builder ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/builder
clone() {
  rm -rf "/home/builder/$1"
  sudo -u builder git clone -q "https://aur.archlinux.org/$1.git" "/home/builder/$1"
}
if [[ -n ${PR_PACKAGES:-} ]]; then
  retry pacman -U --noconfirm "$PR_PACKAGES"/*/*.pkg.tar.zst
else
  for package in hyprmasq-plugin-bin "$tools"; do
    retry clone "$package"
    (cd "/home/builder/$package" && retry sudo -u builder makepkg -si --noconfirm --needed)
  done
fi
pacman -Q hyprland aquamarine hyprmasq-plugin-bin "$tools"

hyprland=$(pacman -Q hyprland | cut -d' ' -f2)
on="$userland (hyprland $hyprland)"
fail() {
  echo "check-install.sh: $* on $on" >&2
  exit 1
}
plugin=/usr/lib/hyprmasq/${hyprland%-*}/hyprmasq.so
[[ -f $plugin ]] || fail "hyprmasq-plugin-bin has no $plugin, where hyprmasq_plugin.lua looks"
if [[ $userland != omarchy-*-pkgs ]]; then
  awk -v build="$hyprland" '$1 !~ /^#/ && $3 == build' "$(dirname "$plugin")/hyprland-builds" | grep -q . ||
    fail "the hyprland-builds of $(readlink -f "$(dirname "$plugin")") does not name hyprland $hyprland"
fi
python3 "$(dirname "$0")/builds.py" installed "$plugin"
for file in "$plugin" /usr/bin/hyprmasq-input /usr/bin/hyprmasq-mcp /usr/lib/hyprmasq/hyprmasq-reaper; do
  out=$(/usr/lib/ld-linux-x86-64.so.2 --list "$file" 2>&1) || true
  if grep -E 'not found|error' <<<"$out"; then
    fail "$file does not load its libraries"
  fi
done
hyprmasq-mcp --version || fail "hyprmasq-mcp --version fails"
hyprmasq-input --version || fail "hyprmasq-input --version fails"
echo "check-install.sh: hyprmasq-plugin-bin and $tools install and load their libraries on $on"

if [[ ${3:-} == --smoke ]]; then
  # No host GPU or desktop. virtme boots the installed kernel with the container as a read-only root.
  # virtme generates its own initramfs. The regular kernel hook would probe the container's host.
  install -d /etc/pacman.d/hooks
  ln -sf /dev/null /etc/pacman.d/hooks/90-mkinitcpio-install.hook
  retry pacman -S --noconfirm --needed linux virtme-ng qemu-hw-display-virtio-gpu qemu-hw-display-virtio-gpu-pci seatd foot ttf-dejavu
  install -m755 "$(dirname "$0")/smoke.sh" /usr/local/bin/hyprmasq-smoke
  timeout -k 10 180 virtme-run --kimg /usr/lib/modules/*/vmlinuz --mods=auto --force-9p --disable-microvm \
    --memory 2G --cpus 2 --show-boot-console --script-sh /usr/local/bin/hyprmasq-smoke \
    --qemu-opts -device virtio-gpu-pci </dev/null
fi
