#!/usr/bin/env python3
"""Tests of the areas that the test gate picks, against the areas as they are."""

import re
import sys
import unittest

sys.dont_write_bytecode = True
import gate  # noqa: E402

AREAS = gate.Areas()
ALL = set(AREAS.names)


def picks(path):
    return gate.affected(path, AREAS)[0]


class Affected(unittest.TestCase):
    def test_a_path_that_no_rule_knows_runs_everything(self):
        for path in ("src/Wait.cpp", "tools/hyprmasq-input.c", "tools/hyprmasq-launch", "flake.lock", "HYPRLAND_VERSION", "VERSION", "Makefile",
                     "nix/hyprmasq-vm-test.nix", "nix/container-test.nix", "nix/module.nix", "nix/focus-probe.c", "nix/vm-test/common.py",
                     "nix/vm-test/areas.json", "nix/vm-test/guest/mcp-bridge.py", "nix/vm-test/gone.py", "nix/vm-test/core.py",
                     "bench/tasks/form/vm.nix", "something-new"):
            with self.subTest(path):
                self.assertEqual(picks(path), ALL)

    def test_docs_go_tests_and_the_bench_run_nothing(self):
        for path in ("README.md", "docs/vm-test.md", "docs/benchmarks/data/opus-5.6.json", ".github/workflows/ci.yml", "bench/run.py",
                     "bench/tasks/calc/vm.nix", "bench/tasks/form/check_test.py", "mcp/internal/server/act_test.go",
                     "mcp/cmd/hyprmasq-mcp/main_test.go", "packaging/aur/build-tools.sh", "dev.sh", "nix/gate.py"):
            with self.subTest(path):
                self.assertEqual(picks(path), set())

    def test_a_change_of_the_server_runs_every_area_that_starts_one(self):
        found = picks("mcp/internal/server/act.go")
        self.assertEqual(found, picks("mcp/go.sum"))
        starting = {name for name in AREAS.names if re.search(r"\bMcp\(", AREAS.source[name])}
        self.assertGreater(len(starting), 10)
        self.assertLessEqual(starting, found)
        # Those that take the server of an area they require, and one that looks at the package.
        self.assertLessEqual({"mcp-shots", "waits"}, found)
        self.assertFalse(found & {"core", "typing", "drag", "leases"}, found)
        # Its comments name hyprmasq-mcp, its code does not.
        self.assertIn("hyprmasq-mcp", AREAS.source["shots"])
        self.assertNotIn("shots", found)

    def test_an_area_runs_with_those_that_require_it(self):
        self.assertEqual(picks("nix/vm-test/typing.py"), {"typing"})
        self.assertEqual(picks("nix/vm-test/input.py"), {"input", "paging"})
        self.assertEqual(picks("nix/vm-test/drag.py"), {"drag", "compositor-log"})

    def test_what_few_areas_use_runs_those(self):
        self.assertLessEqual({"anr", "settle", "scrolling"}, picks("bench/tasks/form/form.py"))
        self.assertIn("recording", picks("mcp/internal/record/ffmpeg.go"))
        self.assertLess(picks("mcp/internal/record/ffmpeg.go"), picks("mcp/internal/server/act.go"))

    def test_helpers_that_start_a_server_count(self):
        areas = gate.Areas()
        areas.common = "class Mcp:\n    pass\ndef start():\n    return Mcp()\ndef twice():\n    return start(), start()\ndef other():\n    pass\n"
        self.assertEqual(areas.helpers_of("Mcp"), {"Mcp", "start", "twice"})

    def test_the_whole_test_is_the_flakes_check(self):
        self.assertIn(".#checks.x86_64-linux.vm-test", gate.command(False, AREAS.names, True))
        self.assertEqual(gate.command(True, ["core", "mcp"], False)[-3:], ["--argstr", "areas", "core mcp"])


if __name__ == "__main__":
    unittest.main()
