#!/usr/bin/env python3
"""The test gate for PRs, which ./dev.sh gate runs: the areas of nix/vm-test that a change can affect.

    ./dev.sh gate [--since COMMIT | --all | AREA...] [--list] [-- NIX OPTIONS]

Without arguments, it runs the areas that the changes since the merge base with origin/main can affect, uncommitted
ones included, and nothing when they can affect none. --since counts the changes from another commit, one that the gate
has passed on: the two runs then cover the change together. AREA... runs those areas, for a change whose reach you know
better than the paths of its files tell, and --all runs them all. Areas run with the areas they require. --list only
tells what would run.

It runs the container test on a machine with a render node and the Nix settings of docs/vm-test.md, and otherwise the
VM test. Its last line says what passed on which commit, for the test gate section of the PR.

--hyprland main runs the test on Hyprland main instead of the pinned release, with all areas: the areas of a part of
the test build against the pinned Hyprland alone, and a move of hyprland-main changes flake.lock, which can affect them
all anyway.

The areas follow from the paths that changed, see affected(), and from the areas' own code: which of them start
hyprmasq-mcp or use an app. A path that no rule knows can affect them all.
"""

import argparse
import ast
import fnmatch
import glob
import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
AREAS = ROOT / "nix/vm-test"
sys.dont_write_bytecode = True
sys.path.insert(0, str(AREAS))
import check  # noqa: E402

# Paths that change nothing of what the test runs. bench/tasks/form is an app that some areas drive. CI runs the Go
# tests and check.py.
UNTESTED = ("*.md", "docs/*", ".github/*", "packaging/*", "bench/*", "LICENSE", "PKGBUILD", "hyprpm.toml", ".clang-format",
            ".gitignore", ".gitleaks.toml", "dev.sh", "nix/gate.py", "nix/gate_test.py", "nix/ci-checks.nix", "nix/module-test.nix",
            "nix/vm-test/check.py", "mcp/*_test.go", "mcp/*/testdata/*")
SERVER = "Mcp"  # the class of common.py that starts hyprmasq-mcp


class Areas:
    """The areas of the test, in order, with what their code tells."""

    def __init__(self, directory=AREAS):
        listed = json.loads((directory / "areas.json").read_text())
        self.names = [area["name"] for area in listed]
        self.requires = {area["name"]: set(area["requires"]) for area in listed}
        self.source = {name: (directory / f"{name}.py").read_text() for name in self.names}
        self.reads = {name: check.names(source, name)[1] for name, source in self.source.items()}
        # The strings of the code, without its comments, which may name what the area does not use.
        self.strings = {name: [node.value for node in ast.walk(ast.parse(source)) if isinstance(node, ast.Constant) and isinstance(node.value, str)]
                        for name, source in self.source.items()}
        self.common = (directory / "common.py").read_text()

    def with_dependents(self, areas):
        """The areas and those that require one of them, whose state and names they use."""
        areas = set(areas)
        while more := {name for name in self.names if name not in areas and self.requires[name] & areas}:
            areas |= more
        return areas

    def helpers_of(self, name):
        """What common.py defines at its top level that is or uses name, also through other helpers."""
        uses = {}
        for node in ast.parse(self.common).body:
            if isinstance(node, (ast.FunctionDef, ast.ClassDef)):
                uses[node.name] = {child.id for child in ast.walk(node) if isinstance(child, ast.Name)}
        assert name in uses, f"common.py defines no {name}"
        found = {name}
        while more := {helper for helper, used in uses.items() if helper not in found and used & found}:
            found |= more
        return found

    def with_server(self):
        """The areas that start hyprmasq-mcp or look at it, and those that use the server of an area they require."""
        helpers = self.helpers_of(SERVER)
        return self.with_dependents(name for name in self.names if self.reads[name] & helpers) | self.that_mention("hyprmasq-mcp")

    def that_mention(self, text):
        """The areas whose strings hold the text, such as the name of a program."""
        return self.with_dependents(name for name in self.names if any(text in string for string in self.strings[name]))

    def that_record(self):
        """The areas that give act its record argument."""
        return self.with_dependents(name for name in self.names if "record" in self.strings[name])


def affected(path, areas):
    """The areas that a change of the file at path can affect, and why."""
    everything = set(areas.names)
    if path.startswith("bench/tasks/form/") and not path.endswith((".md", "_test.py")):
        # Its module configures the test's machine.
        if path.endswith("/vm.nix"):
            return everything, "configures the test's machine"
        return areas.that_mention("hyprmasq-bench-form"), "is of the form that these areas drive"
    if any(fnmatch.fnmatchcase(path, pattern) for pattern in UNTESTED):
        return set(), "is not tested here"
    # The recordings of act, which nothing else uses.
    if path.startswith("mcp/internal/record/"):
        return areas.that_record(), "makes the recordings of act"
    if path.startswith("mcp/"):
        return areas.with_server(), "is of hyprmasq-mcp"
    name = path.removeprefix("nix/vm-test/").removesuffix(".py")
    if path == f"nix/vm-test/{name}.py" and name in everything:
        return areas.with_dependents([name]), "is an area"
    return everything, "can affect every area"


def git(*args):
    return subprocess.run(["git", *args], cwd=ROOT, check=True, capture_output=True, text=True).stdout.strip()


def changed(base):
    """The paths that differ between the commit and the files that Git tracks here, which are those Nix sees."""
    return [path for path in git("diff", "--name-only", "--no-renames", "-z", base, "--").split("\0") if path]


def runs_containers():
    """Whether this machine has what the container test needs."""
    features = subprocess.run(["nix", "config", "show", "system-features"], check=True, capture_output=True, text=True).stdout.split()
    return {"uid-range", "gpu"} <= set(features) and bool(glob.glob("/dev/dri/renderD*"))


def command(container, areas, everything, hyprland="0.57"):
    test = "container-test" if container else "vm-test"
    if hyprland == "main":
        return ["nix", "build", f".#checks.x86_64-linux.{test}-hyprland-main", "-L"]
    if everything:
        return ["nix", "build", f".#checks.x86_64-linux.{test}", "-L"]
    file = "nix/container-test.nix" if container else "nix/hyprmasq-vm-test.nix"
    return ["nix", "build", "-L", "-f", file, "--argstr", "areas", " ".join(areas)]


def main(argv):
    argv, nix_options = (argv[: argv.index("--")], argv[argv.index("--") + 1 :]) if "--" in argv else (argv, [])
    parser = argparse.ArgumentParser(prog="./dev.sh gate", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("areas", nargs="*", metavar="AREA")
    parser.add_argument("--since", metavar="COMMIT")
    parser.add_argument("--all", action="store_true")
    parser.add_argument("--list", action="store_true")
    parser.add_argument("--hyprland", choices=["0.57", "main"], default="0.57")
    args = parser.parse_args(argv)
    if bool(args.areas) + bool(args.since) + args.all > 1:
        parser.error("give areas, --since or --all, not more than one of them")
    areas = Areas()
    if unknown := [name for name in args.areas if name not in areas.names]:
        parser.error(f"no area {', '.join(unknown)}; the areas are {' '.join(areas.names)}")

    def say(text):
        print(f"gate: {text}", file=sys.stderr, flush=True)

    if args.all or args.areas:
        chosen, reason = set(args.areas or areas.names), "as asked"
    else:
        try:
            base = git("rev-parse", "--verify", f"{args.since}^{{commit}}") if args.since else git("merge-base", "HEAD", "origin/main")
        except subprocess.CalledProcessError as error:
            parser.error(f"no commit to compare with, give --since COMMIT: {error.stderr.strip()}")
        chosen, reason = set(), f"for the changes since {base[:8]}"
        for path in changed(base):
            found, why = affected(path, areas)
            chosen |= found
            say(f"{path} {why}" + (f": {' '.join(n for n in areas.names if n in found)}" if found and found != set(areas.names) else ""))
    commit = git("rev-parse", "HEAD") + (" with uncommitted changes" if git("status", "--porcelain", "--untracked-files=no") else "")
    if not chosen:
        say(f"nothing to run on {commit}, {reason}")
        return 0
    if args.hyprland == "main":
        chosen, reason = set(areas.names), "on Hyprland main"
    names = [name for name in areas.names if name in chosen]
    everything = len(names) == len(areas.names)
    container = runs_containers()
    what = f"the {'container' if container else 'VM'} test, {'all areas' if everything else 'areas ' + ' '.join(names)}, {reason}"
    if args.list:
        say(f"would run {what}")
        return 0
    say(f"running {what}")
    status = subprocess.run(command(container, names, everything, args.hyprland) + nix_options, cwd=ROOT).returncode
    say(f"{'passed' if status == 0 else 'FAILED'} on {commit}: {what}")
    return status


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
