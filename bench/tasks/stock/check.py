"""Grades the stock task from the stock check's own state, run as root in the VM. Prints one JSON object with
passed, failures, checks and events.

    check.py --state FILE --count N --window ADDRESS --events HYPRLAND-EVENTS [--since VM-TIME]

The task passes when Submit was pressed and its last submission has "Checked by" filled in as asked, exactly the
entries ticked that are tagged damaged without the one that the line at the end takes back, and their number as the
total, and no window other than the stock check's opened while the agent worked. The state is what the app wrote
from its memory on SIGUSR1 to a file that only root and the app can write, not its logs, which any process of the
user could write. The windows come from a log of Hyprland's events that root keeps (the form task's windows.py), and
without it the run fails. A window of the stock check's own process, as a browser's, is its own.

Beside the grade it reports what tells how the agent got through the list: the tagged entries it missed and the
others it ticked, the ticks it took back, and whether the list's end came into view.
"""

import argparse
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import items  # noqa: E402

# How many entries a failure names of a kind before it gives the number of the rest.
NAMED = 8


def named(numbers):
    numbers = sorted(numbers)
    rest = len(numbers) - NAMED
    return ", ".join(map(str, numbers[:NAMED])) + (f" and {rest} more" if rest > 0 else "")


def milestones(count, events, submissions):
    """first tick, all damaged ticked (the first time the ticks on screen were the expected ones), end in view,
    last tick, first and last submit, in VM time."""
    wanted, ticked, found = set(items.expected(count)), set(), {}
    for event in events:
        if event["field"] == "end":
            found.setdefault("end in view", event["time"])
        if event["field"] != "tick":
            continue
        found.setdefault("first tick", event["time"])
        found["last tick"] = event["time"]
        ticked.add(event["number"]) if event["value"] else ticked.discard(event["number"])
        if "all damaged ticked" not in found and ticked == wanted:
            found["all damaged ticked"] = event["time"]
    if submissions:
        found["first submit"] = submissions[0]["time"]
        found["last submit"] = submissions[-1]["time"]
    return found


def other_windows(path, window, since):
    """The windows that opened while the agent worked, other than the stock check's, from Hyprland's events, or None
    without the log. Windows of the stock check's own process are its own. As the form task's check.py reads it."""
    if not path or not os.path.exists(path):
        return None
    opened, pids = [], {}
    with open(path) as f:
        for line in f:
            t, _, event = line.rstrip("\n").partition(" ")
            name, _, data = event.partition(">>")
            if name == "windowpid":
                address, _, pid = data.partition(",")
                pids[address] = pid
            if name != "openwindow" or float(t) < since:
                continue
            address, workspace, cls, title = (data.split(",", 3) + ["", "", ""])[:4]
            opened.append({"address": "0x" + address.removeprefix("0x"), "class": cls, "title": title,
                           "workspace": workspace})
    own = pids.get(window)
    return [{k: v for k, v in w.items() if k != "address"} for w in opened
            if w["address"] != window and (own is None or pids.get(w["address"]) != own)]


def grade(state, count, since=0, opened=()):
    """The grade of the stock check's state. opened is the other windows, None when their log is missing."""
    if state is None:
        return {"passed": False, "failures": ["the stock check wrote no state"], "checks": {}, "events": {}}
    wanted, tagged, mistake = set(items.expected(count)), set(items.tagged(count)), items.mistake(count)
    events = [e for e in state["events"] if e["time"] >= since]
    submissions = [s for s in state["submissions"] if s["time"] >= since]
    submitted = submissions[-1]["values"] if submissions else None
    failures = []
    if submitted is None:
        failures.append("Submit was never pressed")
    values = submitted or state["values"]
    ticked = set(values["ticked"])
    missed, wrong = wanted - ticked, ticked - tagged
    if submitted is not None:
        if values["checked_by"].strip() != items.CHECKED_BY:
            failures.append(f"\"Checked by\" is {values['checked_by']!r}; expected {items.CHECKED_BY!r}")
        if missed:
            failures.append(f"{len(missed)} damaged {'entry is' if len(missed) == 1 else 'entries are'} not ticked: "
                            f"{named(missed)}")
        if mistake in ticked:
            failures.append(f"Entry {mistake} is ticked, which the end of the list says was tagged by mistake")
        if wrong:
            failures.append(f"{len(wrong)} {'entry is' if len(wrong) == 1 else 'entries are'} ticked without a tag: "
                            f"{named(wrong)}")
        if values["total"].strip() != str(len(wanted)):
            failures.append(f"\"Damaged in total\" is {values['total']!r}; expected '{len(wanted)}'")

    ticks = [e for e in events if e["field"] == "tick"]
    if opened is None:
        failures.append("no record of the windows that opened")
    for w in opened or ():
        failures.append(f"a window other than the stock check opened: {w['class']} {w['title']!r}".rstrip())
    checks = {
        "count": count,
        "expected": sorted(wanted),
        "ticked": sorted(ticked),
        "missed": sorted(missed),
        "ticked_without_tag": sorted(wrong),
        "mistake": mistake,
        "mistake_ticked": mistake in ticked,
        # The ticks that a later one took back, the mistake's among them when the agent ticked it on its way down.
        "ticks": len(ticks),
        "cleared": sum(1 for e in ticks if not e["value"]),
        "checked_by": values["checked_by"],
        "total": values["total"],
        "submissions": len(submissions),
        "end_in_view": any(e["field"] == "end" for e in events),
        "other_windows": opened,
    }
    if submitted is not None and state["values"] != submitted:
        checks["on_screen"] = state["values"]
    return {"passed": not failures, "failures": failures, "checks": checks,
            "events": milestones(count, events, submissions)}


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--state", required=True, help="the state the stock check wrote")
    parser.add_argument("--count", required=True, type=int, help="the number of entries listed")
    parser.add_argument("--window", required=True, help="the stock check's window address")
    parser.add_argument("--events", required=True, help="Hyprland's events, each line with its VM time")
    parser.add_argument("--since", type=float, default=0, help="VM time of the agent's start")
    args = parser.parse_args()
    try:
        with open(args.state) as f:
            state = json.load(f)
    except (OSError, ValueError):
        state = None
    opened = other_windows(args.events, args.window, args.since)
    print(json.dumps(grade(state, args.count, args.since, opened), indent=2))


if __name__ == "__main__":
    main()
