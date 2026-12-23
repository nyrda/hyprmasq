# computer-use-linux, for running the benchmark tasks with it instead of hyprmasq (bench/default.nix with
# backend = "computer-use-linux"): the release's crate from crates.io, unchanged, built as `cargo install
# computer-use-linux` builds it, with its three binaries in one directory, and its agent skill as its Claude Code and
# Codex plugin ships it, from the release's tag, as the crate no longer holds the plugin.
#
# `pkgs` is the package set of the VM; by default the nixpkgs of this checkout's flake.lock.
{
  pkgs ?
    let
      lock = builtins.fromJSON (builtins.readFile ../../flake.lock);
      locked = lock.nodes.${lock.nodes.root.inputs.nixpkgs}.locked;
    in
    import (builtins.fetchTarball {
      url = "https://github.com/NixOS/nixpkgs/archive/${locked.rev}.tar.gz";
      sha256 = locked.narHash;
    }) { },
}:
let
  inherit (pkgs) lib;
  pname = "computer-use-linux";
  # The newest release, 0.7.73 (tag v0.7.73, commit e70ac35). The crate's SHA-256 on crates.io is
  # 908e7523edc16c8fcb472717e0e86210e3e2e791d0a9c10797be91a32cb06b88.
  version = "0.7.73";
  tag = "e70ac35f8e40d0aa32376ffcfe1174c9cac384a3";

  src = pkgs.fetchCrate {
    inherit pname version;
    hash = "sha256-9eBmEYdGZZ/o2CoxaQtYt0sssYEmS/OJCia4G67ck1s=";
  };

  # The release's tag, for the plugin's skill, which the crate does not hold.
  repository = pkgs.fetchFromGitHub {
    owner = "agent-sh";
    repo = pname;
    rev = tag;
    hash = "sha256-xQ5v+z4b42SkGSmXI2DRro8lgRMmCgaTjT1M6/HqATA=";
  };

  # `cargo install`: the release profile, the crate's own Cargo.lock (--locked, as its CI builds), all three binaries
  # (the server, its COSMIC helper and its indicator overlay), and no tests.
  server = pkgs.rustPlatform.buildRustPackage {
    inherit pname version src;
    cargoHash = "sha256-6+yrm4k71JBnBR+K8qEL3IBGfZMEHWTKZM3DGSHmj8A=";
    doCheck = false;

    meta = {
      description = "Native Linux desktop control for AI agents over MCP";
      homepage = "https://github.com/agent-sh/computer-use-linux";
      license = lib.licenses.mit;
      mainProgram = "computer-use-linux";
      platforms = lib.platforms.linux;
    };
  };

  # The skill its Claude Code and Codex plugin ships, plugins/computer-use-linux/skills/computer-use-linux of the
  # release's tag (the same as its skills/computer-use-linux), with its references.
  skills = pkgs.runCommand "computer-use-linux-skill-${version}" { } ''
    cp -r ${repository}/plugins/computer-use-linux/skills/computer-use-linux $out
  '';
in
{
  inherit src server skills;
}
