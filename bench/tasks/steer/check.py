#!/usr/bin/env python3
"""Grades the steer task from the game's saved state: check.py --state DIR [--since VM-TIME]

The task passes when the ferry is moored at the berth. The page saves the game on its server, so the grade comes
from there and not from the screen. A mooring counts only if the game could have reached it: the mast in the berth,
and the approach it ended no shorter than the fastest way to the berth. It also reports how the approaches went:
how many left the jetty, how many the current swept back, how many ran aground on the weir and how many a line
that fell short ended, the lines that fell short, how long the last approach took and how long the ferry had been in the berth when the line was thrown. Its
milestones are `first approach` and `moored`.
"""

import argparse
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ferry  # noqa: E402

# How much sooner than the fastest way a mooring may come: the page rounds its times.
SLACK = 0.5


def grade(state):
    # The state lists its last approaches, and counts the ones before them.
    approaches, moored, earlier = state["approaches"], state["moored"], state["earlier"]
    ended = [a["outcome"] for a in approaches]
    checks = {
        "approaches": len(approaches) + earlier["approaches"],
        "swept": ended.count("swept") + earlier["swept"],
        "aground": ended.count("aground") + earlier["aground"],
        "fouled": ended.count("fouled") + earlier["fouled"],
        "missed_lines": state["missed"],
        "farthest": max([a["reached"] for a in approaches] + [earlier["farthest"]]),
    }
    failures = []
    if moored is None:
        how = "it never left the jetty" if not checks["approaches"] else (
            f"{checks['approaches']} approach{'es' if checks['approaches'] != 1 else ''}: {checks['swept']} swept back, "
            f"{checks['aground']} aground, {checks['fouled']} fouled, the farthest to {checks['farthest']:.0f} of {ferry.BERTH[0]}")
        failures.append(f"the ferry is not moored at the berth; {how}")
        return {"passed": False, "failures": failures, "checks": checks}
    last = next((a for a in approaches if a["n"] == moored["approach"]), None)
    took = moored["t"] - last["start"] if last else None
    checks["moored_at"] = moored["x"]
    checks["approach_seconds"] = round(took, 1) if took is not None else None
    entered = (last or {}).get("entered")
    checks["berth_seconds"] = round(moored["t"] - entered, 1) if entered is not None else None
    checks["engine_running"] = moored["engine"]
    if not ferry.BERTH[0] <= moored["x"] <= ferry.BERTH[1]:
        failures.append(f"the mooring is at {moored['x']}, outside the berth")
    if last is None or last["outcome"] != "moored":
        failures.append("the mooring ends none of the approaches")
    elif took < ferry.APPROACH[0] - SLACK:
        failures.append(f"the mooring came {took:.1f} s after the ferry left the jetty, sooner than the river allows")
    return {"passed": not failures, "failures": failures, "checks": checks}


def events(saves, since=0):
    """The milestones, in VM time: the first approach leaving the jetty, and the mooring."""
    first = moored = None
    for save in saves:
        if save["time"] < since:
            continue
        if first is None and save["approaches"]:
            first = save["time"]
        if moored is None and save["moored"]:
            moored = save["time"]
    return {name: t for name, t in (("first approach", first), ("moored", moored)) if t is not None}


def load_jsonl(path):
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return [json.loads(line) for line in f if line.strip()]


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--state", required=True, help="the game's state directory")
    parser.add_argument("--since", type=float, default=0, help="VM time of the agent's start")
    args = parser.parse_args()
    path = os.path.join(args.state, "state.json")
    state = json.load(open(path)) if os.path.exists(path) else ferry.new_state()
    result = grade(state)
    result["events"] = events(load_jsonl(os.path.join(args.state, "saves.jsonl")), args.since)
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
