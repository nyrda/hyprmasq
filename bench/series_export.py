#!/usr/bin/env python3
"""The published datasets of a tool in a comparison series, from the results of the series that ran it.

    series_export.py --setup NAME --out docs/comparison/data/v3-NAME --tree TREE [--rules RULES] SERIES[:TOOL]...

Each SERIES is a key of the rules' series and TOOL one of its tools, by default its only one. The runs of every
SERIES go into two datasets, as the pages read them: OUT.json, the apps and the tasks in Firefox, and OUT-chromium.json,
the tasks in Chromium. A dataset joins one export of each series, as export.py writes it with --registered, since the
series of a tool differ in a setting that export.py keeps apart in one dataset, as Sol's and Opus's in tool_search.
Each run is named by its series, such as cua-0.79-sol--calc/codex-gpt-6.2-sol-medium-1.

TREE gets the same runs as links, TREE/NAME/SET/SERIES--TASK, where SET is the set of the tool that holds the task in
the rules, apps, firefox or chromium: the tree that review_failures.py bundle takes. Runs that series.py excluded lie
outside the results directories and are in neither.

A series whose results lie in another checkout is found through bench/machines.local.json, as series.py finds it.
"""

import argparse
import os
import sys

import export
import run
import series as series_rules


def published_set(rules, tool, task, browser):
    """The set of a tool, as the rules give the tool its sets, that holds a task in a browser: a series can split a set,
    as a Forgejo set with a reply of its own, and the published runs keep the tool's."""
    for name, spec in rules["tools"][tool]["sets"].items():
        if task in spec["tasks"] and spec.get("browser", "firefox") == browser:
            return name
    raise ValueError(f"{tool} has no set with {task} in {browser}")


def results_dirs(rules, name, tool):
    """The results directories of a series' tool: (set, browser, SERIES--TASK, directory), in the rules' order."""
    series = rules["series"][name]
    found = []
    for _, set_name, spec in series_rules.sets_of(rules, series, [tool]):
        browser = spec.get("browser", "firefox")
        for task in spec["tasks"]:
            task_dir = run.results_name(*series_rules.task_spec(task))
            found.append((published_set(rules, tool, task, browser), browser, f"{name}--{task_dir}",
                          os.path.join(series_rules.out_of(series, tool, set_name), task_dir)))
    return found


def link_tree(tree, setup, dirs):
    """Links each results directory as TREE/SETUP/SET/SERIES--TASK, and returns the links by browser."""
    by_browser = {}
    for set_name, browser, linked, directory in dirs:
        if not os.path.isdir(directory):
            raise ValueError(f"{directory} is missing")
        parent = os.path.join(tree, setup, set_name)
        os.makedirs(parent, exist_ok=True)
        link = os.path.join(parent, linked)
        if os.path.lexists(link):
            os.unlink(link)
        os.symlink(os.path.abspath(directory), link)
        by_browser.setdefault(browser, []).append(link)
    return by_browser


def joined(exports, rules_path):
    """One dataset of several exports, each a series: their sources and their runs, in the order given."""
    return {"analysis": {"rules": rules_path, "min_passes": 3, "interval": "wilson-95"},
            "sources": [s for data in exports for s in data["sources"]],
            "runs": [r for data in exports for r in data["runs"]]}


def main(argv):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--setup", required=True, help="the tool's name on the pages, as cua in v3-cua.json")
    parser.add_argument("--out", required=True, help="the datasets' path without .json and -chromium.json")
    parser.add_argument("--tree", required=True, help="the directory that gets the published runs as links")
    parser.add_argument("--rules", default=series_rules.DEFAULT_RULES)
    parser.add_argument("series", nargs="+", metavar="SERIES[:TOOL]")
    args = parser.parse_args(argv)
    rules = series_rules.with_local(series_rules.load(args.rules))
    exports = {}
    for item in args.series:
        name, _, tool = item.partition(":")
        if name not in rules["series"]:
            parser.error(f"no series {name} in the rules")
        tools = rules["series"][name]["tools"]
        if not tool and len(tools) > 1:
            parser.error(f"{name} ran {', '.join(tools)}: name one, as {name}:{tools[0]}")
        tool = tool or tools[0]
        if tool not in tools:
            parser.error(f"no tool {tool} in series {name}: {', '.join(tools)}")
        try:
            linked = link_tree(args.tree, args.setup, results_dirs(rules, name, tool))
        except ValueError as e:
            parser.error(str(e))
        for browser, dirs in linked.items():
            exports.setdefault(browser, []).append(export.export(dirs, {}))
    rules_path = os.path.relpath(args.rules, os.path.dirname(series_rules.BENCH))
    for browser, suffix in (("firefox", ""), ("chromium", "-chromium")):
        if browser in exports:
            data = joined(exports[browser], rules_path)
            path = f"{args.out}{suffix}.json"
            with open(path, "w", encoding="utf-8", newline="") as f:
                f.write(export.dumps(data))
            print(f"{path}: {len(data['runs'])} runs")


if __name__ == "__main__":
    main(sys.argv[1:])
