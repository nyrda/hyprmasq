#!/usr/bin/env python3
"""Metrics of benchmark runs, and the report of a results directory.

    report.py RESULTS-DIR

computes summary.json of every finished run in it again from the run's raw files, and writes
RESULTS-DIR/report.md and RESULTS-DIR/runs.json. run.py calls metrics() for each run when it finishes.
"""

import collections
import contextlib
import glob
import json
import math
import os
import re
import statistics
import sys


def load_jsonl(path):
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return [json.loads(line) for line in f if line.strip()]


# Readable names for the Thunderbird task's events, whose runs predate the names.
PHASE_NAMES = {"first_imap_login": "account verified", "first_submission": "reply sent"}


# The fields of act's actions that take numbers, and their lists of points.
NUMBER_FIELDS = ("x", "y", "dx", "dy", "count", "repeat", "ms", "button")
POINT_FIELDS = ("points", "from", "to")


def spelled_number(value):
    """The number that a string spells, such as "412" for 412, which act takes where it takes a number (numberText in
    mcp/internal/server/actions.go), and any other value as it is."""
    if not isinstance(value, str) or not value.strip()[:1] or value.strip()[0] not in "-0123456789":
        return value
    try:
        number = json.loads(value.strip())
    except ValueError:
        return value
    if isinstance(number, (int, float)) and not isinstance(number, bool) and math.isfinite(number):
        return number
    return value


def is_number(value):
    value = spelled_number(value)
    return isinstance(value, (int, float)) and not isinstance(value, bool)


def act_numbers(action):
    """An action object with the numbers it gives as strings as numbers."""
    out = {k: spelled_number(v) if k in NUMBER_FIELDS else v for k, v in action.items()}
    for name in POINT_FIELDS:
        value = out.get(name)
        if isinstance(value, list):
            out[name] = [[spelled_number(c) for c in p] if isinstance(p, list) else spelled_number(p) for p in value]
    return out


def named_actions(arguments):
    """Read both spellings of act's actions, including its final next_page."""
    fields = {
        "click": ("x", "y", "button", "count", "modifiers"), "move": ("x", "y"),
        "drag": ("from", "to", "button", "modifiers"), "path": ("points", "curve", "button", "modifiers"),
        "look": ("dx", "dy", "button"), "scroll": ("x", "y", "dy", "unit", "dx"), "type": ("text",),
        "key": ("keys", "repeat"), "hold": ("keys", "ms"), "pause": ("ms",),
    }
    out = []
    for action in arguments.get("actions") or []:
        if isinstance(action, list) and action and is_number(action[0]):
            action = dict(zip(fields["click"], action), action="click")
        elif isinstance(action, list) and action and isinstance(action[0], str):
            action = dict(zip(fields.get(action[0], ()), action[1:]), action=action[0])
            if action["action"] in ("key", "hold") and isinstance(action.get("keys"), str):
                action["keys"] = [action["keys"]]
        if isinstance(action, dict):
            action = act_numbers(action)
            if action.get("action") == "scroll" and action.get("unit") == "notches":
                action = {**action, "unit": "notch"}
            out.append(action)
    if isinstance(arguments.get("next_page"), dict):
        next_page = arguments["next_page"]
        out.append(dict(action="scroll", x=next_page.get("x"), y=next_page.get("y"),
                        dy=-1 if next_page.get("direction") == "up" else 1, unit="page"))
    return out


# Cua Driver's tools that act on the desktop, each one action, and its batch, whose steps are the actions.
CUA_ACTIONS = {
    "click", "double_click", "right_click", "drag", "scroll", "move_cursor", "mouse_button_down", "mouse_button_up",
    "mouse_drag", "parallel_mouse_drag", "type_text", "type_text_chars", "press_key", "hotkey", "set_value",
    "invoke_menu", "launch_app", "bring_to_front", "set_window_frame", "kill_app", "browser_click", "browser_type",
    "browser_navigate", "browser_select", "browser_pointer", "browser_dialog", "browser_set_input_files",
}
# What Cua's run_script may call that only reads or waits, among the operations its result lists: the rest act. Its log
# names them in snake case, such as get_window_state, and the script's helpers in camel case, such as getState.
CUA_SCRIPT_READS = {"getApp", "launch", "listApps", "listWindows", "sleep", "getState", "query", "waitFor", "verify",
                    "screenshot", "console", "get_app", "list_apps", "list_windows", "get_window_state", "find",
                    "wait_for"}
# Its tools whose text is documentation: the codes in it are not refusals.
CUA_TEXT_TOOLS = {"get_guide", "describe"}
# Cua's packed tools, which its bare `cua-driver mcp` lists since 0.77.0 on Linux in place of the tools above: apps
# selects or launches the app that computer observes and acts on, and browser and recording run the tool that their
# action names. computer takes a batch of actions on a view, each {KIND: ARGS}: these kinds act, and expect only waits.
CUA_PACKED_ACTIONS = {"click", "double_click", "right_click", "drag", "scroll", "hover", "set", "type", "insert", "key",
                      "shortcut"}
# What computer says of a batch that did not run whole: how many of its actions returned OK and how many it never sent.
# A batch that ran whole has a line `Action N: TOOL ok` for each action and no such count.
PACKED_PROGRESS = re.compile(r"\b(\d+) of (\d+) steps returned OK, (\d+) unattempted")
# Its guard's stop before an action whose view no longer holds, as pixels that changed or a control that went: the
# packed tools' stale target, which the tools above refuse as stale_target or stale_geometry.
PACKED_STOPPED = re.compile(r"\bStopped before action \d+: ")
# The codes of Cua's refusals, from its driver and its Hyprland plugin: a route that did not deliver, as
# background_unavailable (client_not_bound) for an app that binds only the user's seat, (client_drops_background_keys)
# for Qt 6's keys, (client_xwayland) for XWayland, or, in 0.38.0, (client_not_qualified) for any app outside its two
# packages; or foreground_unavailable (primary_target_busy): foreground_grab while a popup holds the seat; and its
# browser tools'. foreground_fallback is no refusal: it is a run_steps option, which its hints name.
REFUSAL = re.compile(
    r"\b(background_unavailable|foreground_unavailable|client_not_qualified|client_not_bound"
    r"|client_drops_background_keys|client_xwayland|client_unattested|primary_target_busy|agent_target_busy"
    r"|lane_busy|lane_not_claimed|stale_target|stale_geometry|session_unavailable|unsupported_layout"
    r"|action_not_admitted|route_mismatch|foreground_(?!fallback\b)[a-z_]+|browser_requires_setup|browser_consent_required"
    r"|browser_consent_revoked|browser_input_trust_unavailable|browser_route_unavailable"
    r"|browser_wrong_target_refused|browser_endpoint_owner_mismatch|browser_action_unavailable)\b")
# What a refused call of Cua's was, by its codes: the browser tools asking for setup, a target that changed since it
# was read, and otherwise a route that does not deliver. A call that may have delivered part is partial, whatever its code.
CUA_SETUP = {"browser_requires_setup", "browser_consent_required"}
CUA_STALE = {"stale_target", "stale_geometry"}


# hypruse's tools that act, each one action, named by its action where it has one (pointer click, keyboard type, hypr
# focus_window), and its batch, sequence, whose steps are the actions; a wait_for step only waits.
HYPRUSE_ACTIONS = {"pointer", "keyboard", "click_ui", "hypr", "launch", "use_bind"}
# What hypruse refused, by kind, from its errors' text: an action its background mode cannot do (the pointer on a
# window other than the user's, a key it cannot send to one window), its authentication guard, its confinement, a layer
# that would take the input, a locked session, and a window that moved when it was focused.
HYPRUSE_REFUSALS = {
    "background": r"cannot be done in the background",
    "auth_guard": r"authentication|credential|password field",
    "confinement": r"confinement scope|HYPRUSE_CONFINE",
    "layer": r"layer surface|keyboard grab|is covered by",
    "session_locked": r"session is locked",
    "window_moved": r"the window moved when it was focused|the click would land on something else",
}
# computer-use-linux's tools that act on the desktop, each one action. Its setup tools change the desktop's settings,
# and its screenshot raises the window it captures: neither is an action on the task.
CUL_ACTIONS = {"click", "drag", "scroll", "press_key", "type_text", "perform_action", "set_value", "activate_window",
               "move_window", "resize_window"}
# What computer-use-linux did not deliver, by kind, from its results' text: input it did not send, as coordinate input
# without an accurate pointer or text its backend cannot type, a capture or an action it refused, and keyboard input
# whose target window it could not focus or verify.
CUL_REFUSALS = {
    "not_sent": r"\bwas not sent\b|\bno text was sent\b|\bwere not sent\b|\b[Nn]othing was sent\b|\bNot sent: ",
    "refused": r"\brefusing\b",
    "focus_unverified": r"could not be focused|cannot safely focus|requires the window to already be focused",
}
# The tools by which a run's server is known, and the backend it is.
SERVER_TOOLS = (("act", "hyprmasq"), ("run_steps", "cua"), ("computer", "cua"), ("click_ui", "hypruse"),
                ("get_app_state", "computer-use-linux"))


def server_backend(tap):
    """The backend whose server a run's MCP log talked to, from the tools it listed: hyprmasq where none is known."""
    for entry in tap:
        names = {t.get("name") for t in ((entry.get("msg") or {}).get("result") or {}).get("tools") or []}
        if names:
            return next((backend for tool, backend in SERVER_TOOLS if tool in names), "hyprmasq")
    return "hyprmasq"


def call_actions(tool, args, backend=None, structured=None):
    """The actions of a call: act's, the steps of Cua's run_steps, hypruse's sequence or computer-use-linux's run_batch,
    the operations of Cua's run_script that its structured result lists, or the one action of Cua's, hypruse's or computer-use-linux's tools that act; none
    for a read. backend is the run's (server_backend): without it, act's and Cua's."""
    if tool == "act":
        return [a.get("action") for a in named_actions(args)]
    if backend == "hypruse":
        if tool == "sequence":
            steps = args.get("steps") if isinstance(args.get("steps"), list) else []
            return [hypruse_action(step.get("op"), step) for step in steps
                    if isinstance(step, dict) and step.get("op") in HYPRUSE_ACTIONS]
        return [hypruse_action(tool, args)] if tool in HYPRUSE_ACTIONS else []
    if backend == "computer-use-linux":
        if tool == "run_batch":
            steps = args.get("steps") if isinstance(args.get("steps"), list) else []
            return [step["tool"] for step in steps if isinstance(step, dict) and step.get("tool") in CUL_ACTIONS]
        return [tool] if tool in CUL_ACTIONS else []
    if tool == "run_steps":
        steps = args.get("steps") if isinstance(args.get("steps"), list) else []
        return [cua_step(step)[0] for step in steps]
    if tool == "computer":
        return [kind for kind in packed_actions(args) if kind in CUA_PACKED_ACTIONS]
    if tool == "browser":
        return [args["action"]] if args.get("action") in CUA_ACTIONS else []
    if tool == "apps":
        return ["launch_app"] if args.get("launch") else []
    if tool == "run_script":
        calls = (structured or {}).get("calls")
        return [c.get("op") for c in calls if isinstance(c, dict) and c.get("op") not in CUA_SCRIPT_READS] \
            if isinstance(calls, list) else []
    return [tool] if tool in CUA_ACTIONS else []


def packed_actions(args):
    """The kinds of the actions of a call of Cua's computer, in order: each action is {KIND: ARGS}."""
    actions = args.get("actions") if isinstance(args.get("actions"), list) else []
    return [next(iter(a)) for a in actions if isinstance(a, dict) and len(a) == 1]


def hypruse_action(tool, args):
    """A hypruse action's name: its tool, and the action of pointer, keyboard and hypr, such as `pointer drag`."""
    action = args.get("action") if tool in ("pointer", "keyboard", "hypr") else None
    return f"{tool} {action}" if isinstance(action, str) and action else tool


def cua_refused(tool, result, text):
    """Whether Cua's result says the call did not do what it asked, by its status and not by what its text mentions: a
    hint of a call that worked can name a route that did not. A tool's documentation refuses nothing."""
    if tool in CUA_TEXT_TOOLS:
        return False
    structured = result.get("structuredContent") or {}
    return bool(result.get("isError") or structured.get("refusal") or structured.get("effect") == "refused"
                or structured.get("failed_step") is not None or text.startswith("refused ("))


def refusal_kind(codes, structured):
    """What a refused call of Cua's was: partial delivery, a request for setup, a stale target or a closed route."""
    if structured.get("effect") == "partial":
        return "partial"
    if set(codes) & CUA_SETUP:
        return "setup"
    if set(codes) & CUA_STALE:
        return "stale"
    return "route"


def call_refusals(text, backend, failed):
    """A call's refusals, each code or kind once: Cua's codes in any result, and hypruse's kinds in its errors and
    computer-use-linux's in any result."""
    if backend == "hypruse":
        return sorted(k for k, pattern in HYPRUSE_REFUSALS.items() if failed and re.search(pattern, text))
    if backend == "computer-use-linux":
        return sorted(k for k, pattern in CUL_REFUSALS.items() if re.search(pattern, text))
    return sorted(set(REFUSAL.findall(text)))


# What says a call of Cua's did not deliver on its route without a code of its own, as its results word it.
CUA_UNCODED_ROUTE = re.compile(r"no native Wayland toplevel|Background delivery is not available|"
                               r"Foreground delivery is not available|not available on this (?:desktop|compositor)")


def cua_call_status(tool, result, text, structured):
    """What became of a call of Cua's, by its result's status and not by what its text mentions: (refused, kind, codes).
    A failed call is a refusal when its codes or its words say that a route did not deliver, and otherwise an error of
    the call, such as an element that is not there: kind error. Refusals that a script caught inside it count apart."""
    if not cua_refused(tool, result, text):
        return False, None, []
    codes = call_refusals(text + json.dumps(structured), "cua", True)
    if codes:
        return True, refusal_kind(codes, structured), codes
    if tool == "computer" and PACKED_STOPPED.search(text):
        return True, "stale", ["view_stale"]
    if CUA_UNCODED_ROUTE.search(text):
        return True, "route_uncoded", []
    return False, "error", []


def script_refusals(structured):
    """The driver calls inside a run_script that its log says were refused, also when the script caught them and went
    on: the outer call then succeeded."""
    calls = structured.get("calls") if isinstance(structured.get("calls"), list) else []
    return sum(1 for c in calls if isinstance(c, dict) and c.get("ok") is False
               and (REFUSAL.search(str(c.get("detail") or "")) or CUA_UNCODED_ROUTE.search(str(c.get("detail") or ""))))


def act_text_progress(text):
    """What a hyprmasq act result without structured content, as Claude Code gets them, says of its delivery, in the shape
    of the structured content's actions: `D/T delivered`, with the first action that failed where delivery was partial
    or uncertain, and whether it was held back. None where the text gives no delivery."""
    found = re.search(r"(\d+)/(\d+) delivered([^\n]*)", text or "")
    if not found:
        return None
    done, total, rest = int(found.group(1)), int(found.group(2)), found.group(3)
    out = {"done": done, "total": total}
    if done < total and ("held back" in rest or "delivery partial" in rest or "uncertain" in rest):
        out["failed_index"] = done
    if "held back" in rest:
        out["held_back"] = True
    return out


def call_progress(tool, args, backend, structured, actions, failed, text=""):
    """How many of a call's actions it was asked for, sent and did, pauses aside: (requested, attempted, done). act and
    run_steps say how far a batch went, a script's log says each of its operations, and a single action did or did not."""
    requested = len([a for a in actions or [] if a != "pause"])
    if not requested:
        return 0, 0, 0
    if tool == "act":
        out = structured.get("actions") if isinstance(structured.get("actions"), dict) else act_text_progress(text) or {}
        listed = [a.get("action") for a in named_actions(args)]
        done = out.get("done", 0 if failed else len(listed))
        # A failed action was attempted. An action held back, as hyprmasq says with held_back, was not sent at all.
        attempted = done + (1 if out.get("failed_index") is not None and not out.get("held_back") else 0)
        pauses_done = sum(1 for a in listed[:done] if a == "pause")
        pauses_tried = sum(1 for a in listed[:attempted] if a == "pause")
        return requested, max(0, attempted - pauses_tried), max(0, done - pauses_done)
    if tool == "run_steps":
        executed = structured.get("executed")
        failed_step = structured.get("failed_step")
        attempted = executed if isinstance(executed, int) else (failed_step + 1 if isinstance(failed_step, int) else requested)
        return requested, attempted, attempted - (1 if isinstance(failed_step, int) else 0)
    if tool == "computer":
        # Its count is of every action, an expect too: the actions that act, in the batch's order, up to it.
        kinds = packed_actions(args)
        found = PACKED_PROGRESS.search(text)
        ok, sent = (int(found.group(1)), int(found.group(2)) - int(found.group(3))) if found \
            else ((0, 0) if failed else (len(kinds), len(kinds)))
        acting = lambda count: sum(1 for kind in kinds[:count] if kind in CUA_PACKED_ACTIONS)
        return requested, acting(max(ok, sent)), acting(ok)
    if tool == "run_script":
        calls = structured.get("calls") if isinstance(structured.get("calls"), list) else []
        acting = [c for c in calls if isinstance(c, dict) and c.get("op") not in CUA_SCRIPT_READS]
        return requested, len(acting), sum(1 for c in acting if c.get("ok"))
    if tool == "run_batch":
        # Its result lists the steps it ran, up to the one that failed. One whose arguments it refused ran none.
        acting = [step for step in batch_results(text) if step.get("action") in CUL_ACTIONS]
        return requested, len(acting), sum(1 for step in acting if step.get("ok"))
    return requested, requested, 0 if failed else requested


def batch_results(text):
    """The steps that a result of computer-use-linux's run_batch lists, in the JSON of its text: none without it."""
    start = text.find('{"completed_steps"')
    if start < 0:
        return []
    try:
        results = json.JSONDecoder().raw_decode(text, start)[0].get("results")
    except ValueError:
        return []
    return [step for step in results if isinstance(step, dict)] if isinstance(results, list) else []


def call_window(args, tool=None, text=""):
    """The window a call is about, as its arguments name it, for comparing its screenshots: Cua's window_id or pid,
    hyprmasq's window. Cua's computer names none: its result says which window its view is of."""
    for key in ("window_id", "window", "pid"):
        if args.get(key) is not None:
            return str(args[key])
    view = re.search(r"\bCurrent view \d+ · window (\d+)", text) if tool == "computer" else None
    return view.group(1) if view else None


def desktop_input(tool, args):
    """Whether a call asks for input to the desktop rather than to a window: Cua's tools with a desktop target or scope,
    or a run_steps with such a step. Such input goes wherever the user's focus is."""
    return tool in CUA_ACTIONS and is_desktop(args) or tool == "run_steps" and any(
        is_desktop(step_args) and name in CUA_ACTIONS for name, step_args in (cua_step(s) for s in args.get("steps") or []))


def is_desktop(args):
    target = args.get("target") if isinstance(args.get("target"), dict) else {}
    return target.get("kind") == "desktop" or args.get("scope") == "desktop"


# The VM's compositor binds (omarchy-desktop.lua): a desktop hotkey that matches one is a shortcut to the compositor, as
# a workspace switch, and reaches no app. Keys as sets of lowercase names; the workspace binds' key codes are 1 to 0.
KEY_NAMES = {"meta": "super", "win": "super", "cmd": "super", "logo": "super", "control": "ctrl", "return": "enter"}


def key_set(keys):
    """A key combination as a set of names, from a list of keys or a text such as super+2."""
    if isinstance(keys, str):
        keys = keys.replace(" ", "").split("+")
    return frozenset(KEY_NAMES.get(k.strip().lower(), k.strip().lower()) for k in keys or [] if str(k).strip())


def compositor_binds(path=os.path.join(os.path.dirname(os.path.abspath(__file__)), "omarchy-desktop.lua")):
    binds = set()
    with contextlib.suppress(OSError), open(path) as f:
        for combo in re.findall(r'hl\.bind\("([^"]+)"', f.read()):
            if "mouse" not in combo:
                binds.add(key_set(combo))
    for workspace in range(1, 11):
        key = str(workspace % 10)
        binds.update(key_set(c) for c in (f"super+{key}", f"super+shift+{key}", f"super+shift+alt+{key}"))
    return binds


COMPOSITOR_BINDS = compositor_binds()


def desktop_steps(tool, args, structured, text, failed):
    """The desktop inputs a call of Cua's delivered, each as (tool, kind): a shortcut where it is a hotkey that matches a
    compositor bind, and otherwise input, which goes to the focused window. Only what the tool says it ran and did not
    fail counts: not a batch rejected before it ran anything, nor a step that failed, such as a drag whose points could
    not be mapped, nor the steps after it. A run_script's operations name no target and are not counted."""
    def kind(name, a):
        keys = a.get("keys") if name == "hotkey" else a.get("key") if name == "press_key" else None
        return "shortcut" if keys is not None and key_set(keys) in COMPOSITOR_BINDS else "input"
    if tool == "run_steps":
        steps = [cua_step(s) for s in args.get("steps") or []]
        executed = structured.get("executed")
        if not isinstance(executed, int) or "rejected before running anything" in text:
            return []
        failed_step = structured.get("failed_step")
        return [(name, kind(name, a)) for i, (name, a) in enumerate(steps[:executed])
                if name in CUA_ACTIONS and is_desktop(a) and i != failed_step]
    if tool in CUA_ACTIONS and is_desktop(args) and not failed:
        return [(tool, kind(tool, args))]
    return []


def cua_step(step):
    """A step of Cua's run_steps as (tool, args): {tool, args} or {<tool>: args}."""
    if not isinstance(step, dict):
        return None, {}
    if "tool" in step:
        return step.get("tool"), step.get("args") if isinstance(step.get("args"), dict) else {}
    tool = next((k for k in step if k not in ("wait_for", "expect", "timeout_ms")), None)
    return tool, step.get(tool) if isinstance(step.get(tool), dict) else {}


# How Cua's reads say how long their walk took, and why a walk stopped before the whole tree: its time budget ran out,
# its budget of elements did, or a container had more children than it lists, as a spreadsheet's grid. Only the first
# is a walk that the machine's speed cut.
WALK_MS = re.compile(r"\bwalk_ms=(\d+)")
PARTIAL_TREE = "PARTIAL TREE"
PARTIAL_KINDS = {"budget": "timeout_ms budget ran out", "elements": "max_elements node budget ran out",
                 "container": "container with more children than can be enumerated"}
# run_script's own timeout_ms bounds the script, not a walk: a budget for a read inside it is in its source.
SCRIPT_READ_BUDGET = re.compile(r"\btimeout_?[mM]s\b\s*[:=]\s*\d")


def names_walk_budget(args, tool=None):
    """Whether a call of Cua's names a budget for its walk, timeout_ms, itself or in its observation, in place of the
    driver's default of 2 s for a first read and 1 s after: what an agent chooses, not what the machine does. A script
    names one only in its source, for the reads in it."""
    if tool == "run_script":
        return bool(SCRIPT_READ_BUDGET.search(json.dumps({k: v for k, v in args.items() if k != "timeout_ms"})))
    observe = args.get("observe") if isinstance(args.get("observe"), dict) else {}
    return bool(args.get("timeout_ms") or observe.get("timeout_ms"))


def call_walks(tool, text, structured):
    """The walks of a call of Cua's in ms. A script's are in the log of its driver calls, once each: its text can hold
    them again in what the script returned."""
    if tool == "run_script" and isinstance(structured.get("calls"), list):
        return [int(ms) for c in structured["calls"] if isinstance(c, dict)
                for ms in WALK_MS.findall(str(c.get("detail") or ""))]
    return [int(ms) for ms in WALK_MS.findall(text)]


def partial_kinds(text):
    """How many walks in a call's text stopped before the whole tree, by why: each PARTIAL TREE says."""
    found = {kind: 0 for kind in PARTIAL_KINDS}
    for line in text.split(PARTIAL_TREE)[1:]:
        kind = next((k for k, said in PARTIAL_KINDS.items() if said in line[:200]), "budget")
        found[kind] += 1
    return found


def walk_split(calls):
    """The time of a run's calls that Cua's accessibility walks took, the part of its time in tools that the VM makes
    slower than a desktop: its seconds, how many walks, how many stopped at the budget, how many had a budget the agent
    named, the length of the first, whether it stopped at the budget, and their median in ms. None for a run without walks,
    as the other backends' have. A walk cut at its budget costs less and shows less, and an agent that names a longer
    budget after a cut read pays for the whole tree on each read from there on: so these say how much of a difference in
    time is the agent's reaction to where a machine's walk ends against the default budget."""
    walking = [c for c in calls if c.get("walk_ms")]
    if not walking:
        return None
    walks = [ms for c in walking for ms in c["walk_ms"]]
    cut = {kind: sum((c.get("partial_kinds") or {}).get(kind, 0) for c in calls) for kind in PARTIAL_KINDS}
    return {"seconds": round(sum(walks) / 1000, 1), "count": len(walks),
            # Walks that the time budget cut, which a machine's speed decides; the others stopped at a budget of
            # elements or at a container too large to list, as a spreadsheet's grid, which no machine changes.
            "partial": cut["budget"], "partial_elements": cut["elements"], "partial_container": cut["container"],
            "median_ms": round(statistics.median(walks)),
            "budget_named": sum(len(c["walk_ms"]) for c in walking if c.get("walk_budget_named")),
            "first_ms": walks[0], "first_partial": bool((walking[0].get("partial_kinds") or {}).get("budget"))}


# What says a run ended for the infrastructure and not for the agent, by kind, in the last of its stream and stderr: a
# subscription's or provider's limit, a login that ended, the provider's own failure. The agent's own errors, and a
# tool's, do not match: they are in its tool results, which this does not read.
INFRASTRUCTURE = {
    "rate_limit": r"usage_limit_reached|hit your (?:usage |session |weekly |[0-9a-z-]+ )?limit|usage limit|rate_limit_exceeded"
                  r"|too many requests|rate limit reached|out of extra usage|limit will reset|quota exceeded"
                  r"|resource_exhausted|credits balance is too low",
    "auth": r"please run /login|invalid_grant|refresh token|authentication_failed|failed to authenticate"
            r"|oauth session expired|not logged in|oauth token has expired"
            r"|401 unauthorized|token_expired|sign in again|authentication required|not logged into antigravity",
    "provider": r"overloaded_error|api_error_status\W+5\d\d|internal server error|stream disconnected|bad gateway"
                r"|service unavailable|connection error|econnreset",
}


def infrastructure_failure(run_dir, stream, run):
    """Why a run ended for the infrastructure, as {"kind", "detail"}, or None: Claude Code's rate limit event with
    status rejected, Codex's and Claude Code's error events and results, and the harness's stderr. It looks only where
    the harness reports its own failures, as a task's text could name any of these words."""
    for entry in reversed(stream):
        line = entry.get("line") or {}
        info = line.get("rate_limit_info") if line.get("type") == "rate_limit_event" else None
        if info and info.get("status") == "rejected":
            return {"kind": "rate_limit", "detail": f"{info.get('rateLimitType')} until {info.get('resetsAt')}",
                    "resets_at": info.get("resetsAt")}
    texts = []
    for entry in stream[-20:]:
        line = entry.get("line") or {}
        if line.get("type") in ("error", "turn.failed") or (line.get("type") == "result" and line.get("is_error")) or (
                line.get("event") == "result" and (line.get("result") or {}).get("status") not in (None, "SUCCESS")):
            texts.append(json.dumps(line)[:2000])
    with contextlib.suppress(OSError), open(os.path.join(run_dir, "agent.stderr"), errors="replace") as f:
        if run.get("agent_exit"):
            texts.append(f.read()[-4000:])
    for kind, pattern in INFRASTRUCTURE.items():
        for text in texts:
            found = re.search(pattern, text, re.IGNORECASE)
            if found:
                return {"kind": kind, "detail": text[max(0, found.start() - 150):found.end() + 150]}
    return None


def hyprmasq_whole_frame(text):
    """Whether a hyprmasq call's image is the whole window: a shot of its own size, and not a zoom of a shot or act's crops
    of what changed, which its text gives as `shot sN = sM + K changes`."""
    return bool(re.search(r"\bshot s\d+ \d+×\d+", text)) and "zoom of" not in text and not re.search(r"\bshot s\d+ = s\d+ \+", text)


def hyprmasq_failed(text, structured):
    """Whether a hyprmasq result reports an error without MCP's isError. An act that fell short and comes with a shot of
    the window, as one whose coordinates it refused does, is no tool error to its client, which would show only the
    error's text and no shot. Its structured content has the error, and its text starts with it, which is all that a
    client without structured content gets."""
    return isinstance(structured.get("error"), dict) or bool(re.match(r"error [a-z_]+: ", text))


def tool_calls(tap):
    """The tools/call requests in the MCP log with their responses."""
    pending, calls = {}, []
    backend = server_backend(tap)
    for entry in tap:
        msg = entry.get("msg") or {}
        if entry["dir"] == "request" and msg.get("method") == "tools/call":
            pending[msg.get("id")] = (entry["t"], msg["params"])
        elif entry["dir"] == "response" and msg.get("id") in pending:
            start, params = pending.pop(msg["id"])
            result = msg.get("result") or {}
            content = result.get("content") or []
            text = "\n".join(c.get("text", "") for c in content if c.get("type") == "text")
            images = [c for c in content if c.get("type") == "image"]
            args = params.get("arguments") or {}
            structured = result.get("structuredContent") or {}
            # The backend's refusals in the result, each once (call_refusals). One call can name several codes, of one
            # refusal: refused says whether it was one, and is what to sum. Cua's are by its result's status.
            failed = (bool(result.get("isError")) or "error" in msg
                      or backend == "hyprmasq" and hyprmasq_failed(text, structured))
            tool = params.get("name")
            if backend == "cua":
                refused, kind, refusals = cua_call_status(tool, result, text, structured)
            else:
                refusals = call_refusals(text, backend, failed)
                refused, kind = bool(refusals), None
            actions = call_actions(tool, args, backend, structured)
            requested, attempted, done = call_progress(tool, args, backend, structured, actions, failed or refused, text)
            calls.append({
                "tool": tool,
                "start": start,
                "end": entry["t"],
                "seconds": entry["t"] - start,
                "actions": actions,
                "requested": requested,
                "attempted": attempted,
                "done": done,
                "error": failed,
                "refusals": refusals,
                "refused": refused,
                "refusal_kind": kind,
                "script_refusals": script_refusals(structured) if backend == "cua" and tool == "run_script" else 0,
                "desktop_input": backend == "cua" and desktop_input(tool, args),
                "desktop_steps": desktop_steps(tool, args, structured, text, failed or refused) if backend == "cua" else [],
                "window": call_window(args, tool if backend == "cua" else None, text),
                "whole_frame": backend != "hyprmasq" or hyprmasq_whole_frame(text),
                "image_hashes": [i.get("sha256") for i in images if i.get("sha256")],
                # Cua's walks of the accessibility tree in this call, with why each that stopped early stopped.
                "walk_ms": call_walks(tool, text, structured) if backend == "cua" else [],
                "partial_kinds": partial_kinds(text) if backend == "cua" else {},
                "walk_budget_named": backend == "cua" and names_walk_budget(args, tool),
                "summary": text.split("\n", 1)[0][:300],
                "hint": "\n".join(text.split("\n")[1:])[:600],
                "images": len(images),
                "image_bytes": sum(i.get("bytes", 0) for i in images),
                "no_change": "no change" in text.split("\n", 1)[0],
                "no_redraw": "no redraw within" in text,
            })
    for start, params in pending.values():
        calls.append({"tool": params.get("name"), "start": start, "end": None, "seconds": None, "unanswered": True})
    return calls


def distinct(values):
    return list(dict.fromkeys(v for v in values if v))


def codex_efforts(tap):
    """The reasoning efforts Codex names in the metadata of its tool calls in the MCP log, in order."""
    return distinct(
        ((((entry.get("msg") or {}).get("params") or {}).get("_meta") or {}).get("x-codex-turn-metadata") or {})
        .get("reasoning_effort")
        for entry in tap if entry.get("dir") == "request" and (entry.get("msg") or {}).get("method") == "tools/call"
    )


def claude_efforts(transcript):
    """The efforts of the requests that Claude Code's transcript logs, in order."""
    return distinct(
        ((e.get("params") or {}).get("output_config") or {}).get("effort")
        for e in transcript if e.get("type") == "api-request"
    )


# Where each harness says the effort it ran at.
REPORTED_BY = {
    "codex": "x-codex-turn-metadata of the tool calls in mcp.jsonl",
    "claude": "output_config of the requests in Claude Code's transcript",
    "pi": "thinking_level_change in pi's session",
    "agy": "the model variant in the requests of agy's conversation database",
}


AGY_EFFORTS = ("low", "medium", "high", "xhigh", "max")


def quota_spent(before, after):
    """The fraction of each bucket spent between two readings of run.py's agy_quota, None for a bucket that reset between
    them, whose reset time moved."""
    if not before or not after:
        return None
    return {bucket: (round(was["remaining"] - after[bucket]["remaining"], 4)
                     if after[bucket]["reset"] == was["reset"] else None)
            for bucket, was in before.items()
            if bucket in after and was.get("remaining") is not None and after[bucket].get("remaining") is not None}


def agy_efforts(path, model):
    """The efforts of the model's variants that agy's conversation database names, such as gemini-4-neon-low, in
    order. agy keeps each request's model in its gen_metadata, among other models' names, in an SQLite file that the
    machines' Python may lack the module for; the variants of the run's own model are read from its bytes."""
    try:
        with open(path, "rb") as f:
            data = f.read()
    except OSError:
        return []
    levels = "|".join(AGY_EFFORTS)
    base = re.sub(rf"-(?:{levels})$", "", model or "")
    if not base:
        return []
    pattern = rb"(?<![\w.-])" + re.escape(base.encode()) + rb"-(" + levels.encode() + rb")(?![\w.-])"
    return distinct(m.decode() for m in re.findall(pattern, data))


def run_effort(run, run_dir, tap):
    """The effort a run asked for, None for the harness's default, the one the harness said it ran at, and where it
    said so. For runs from before run.json recorded it: pi's thinking level, and what Codex's MCP log or Claude Code's
    transcript says."""
    if "effort" in run:
        return {k: run["effort"].get(k) for k in ("requested", "ran_at", "reported_by")}
    family = "claude" if run["harness"] == "claude-api" else run["harness"]
    ran_at = run.get("thinking")
    if family == "codex":
        ran_at = "/".join(codex_efforts(tap)) or None
    elif family == "claude" and run.get("session"):
        transcript = load_jsonl(os.path.join(run_dir, f"transcript-{run['session']}.jsonl"))
        ran_at = "/".join(claude_efforts(transcript)) or None
    return {"requested": None, "ran_at": ran_at, "reported_by": REPORTED_BY.get(family) if ran_at else None}


def effort_text(efforts):
    """An effort for the report: the level asked for, or default, and what the harness ran at where that differs."""
    asked = distinct(e.get("requested") for e in efforts) or ["default"]
    ran = distinct(e.get("ran_at") for e in efforts)
    text = "/".join(asked)
    return text + (f", ran {'/'.join(ran)}" if ran and ran != asked else "")


def union_seconds(intervals):
    total, last_end = 0.0, None
    for start, end in sorted(intervals):
        if last_end is None or start > last_end:
            total += end - start
            last_end = end
        elif end > last_end:
            total += end - last_end
            last_end = end
    return total


def pi_text(message):
    return "".join(c.get("text", "") for c in message.get("content") or [] if c.get("type") == "text") or None


# OpenAI's API list prices in USD per million tokens, from https://developers.openai.com/api/docs/pricing on
# 2026-10-26, for the gpt-6.2 models on 2026-11-18 and for gpt-6.3-astra on 2026-12-13: input, cached input, cache writes and output, and the prices for a request whose prompt is over
# LONG_PROMPT tokens. Codex runs on a ChatGPT login report no cost, so a run's cost is what its requests would cost
# on the API.
OPENAI_PRICES = {
    "gpt-6.3-astra": ((8.00, 0.40, 10.00, 40.00), (16.00, 0.80, 20.00, 60.00)),
    "gpt-6.2-astra": ((8.00, 0.40, 10.00, 40.00), (16.00, 0.80, 20.00, 60.00)),
    "gpt-6.2-sol": ((2.00, 0.10, 2.50, 10.00), (4.00, 0.20, 5.00, 15.00)),
    "gpt-6-astra": ((10.00, 1.00, 12.50, 50.00), (20.00, 2.00, 25.00, 75.00)),
    "gpt-6.1-sol": ((2.00, 0.10, 2.50, 10.00), (4.00, 0.20, 5.00, 15.00)),
    "gpt-6.1-terra": ((1.00, 0.05, 1.25, 5.00), (2.00, 0.10, 2.50, 7.50)),
    "gpt-6-sol": ((2.00, 0.20, 2.50, 10.00), (4.00, 0.40, 5.00, 15.00)),
    "gpt-6-luna": ((0.10, 0.01, 0.125, 0.50), (0.20, 0.02, 0.25, 0.75)),
}
LONG_PROMPT = 272_000
# Google's Gemini API list prices in USD per million tokens, from https://aistudio.google.com/docs/pricing on
# 2026-11-20, Standard tier: input, cached input and output, thinking included, the same for any length of prompt. agy
# runs on a Google login and reports no cost, so a run's cost is what its requests would cost on the API.
GEMINI_PRICES = {"gemini-4-neon": (3.00, 0.15, 15.00)}


# Codex's counters of a request's usage, and the names agent_usage() gives them.
CODEX_COUNTERS = {"input_tokens": "input_tokens", "cached_input_tokens": "cache_read_tokens",
                  "cache_write_input_tokens": "cache_write_tokens", "output_tokens": "output_tokens"}


def codex_request_entries(transcript, total):
    """The index in Codex's transcript and the usage of each request of the run: the requests until their sum reaches
    the run's total, since the debrief resumes the session and adds its own requests to the same transcript. None
    when they do not add up to it."""
    requests, seen = [], None
    summed = lambda key: sum(u.get(key, 0) for _, u in requests)
    for index, entry in enumerate(transcript):
        payload = entry.get("payload") or {}
        info = payload.get("info") or {}
        if payload.get("type") != "token_count" or not info:
            continue
        if requests and all(summed(key) == total.get(key) for key in total):
            break
        # Codex sends the totals again without a new request, when the rate limits change and after a compaction.
        if info.get("total_token_usage") == seen:
            continue
        seen = info.get("total_token_usage")
        requests.append((index, info.get("last_token_usage") or {}))
    if not requests or any(summed(key) != total.get(key) for key in total):
        return None
    return requests


def codex_requests(transcript, total):
    """The usage of each request of the run in Codex's transcript, as codex_request_entries() finds them."""
    requests = codex_request_entries(transcript, total)
    return [u for _, u in requests] if requests else None


def request_context(source, sizes, compactions):
    """How large the agent's context got: the prompt tokens of each of the run's requests, cache reads and writes
    included, in order, and the compactions of its history. None without the size of every request."""
    if not sizes or None in sizes:
        return None
    return {"source": source, "request_count": len(sizes), "first_input_tokens": sizes[0],
            "peak_input_tokens": max(sizes), "last_input_tokens": sizes[-1],
            "growth_input_tokens": sizes[-1] - sizes[0], "compactions": compactions}


def codex_context(usage, transcript):
    """The context of a Codex run: its requests in the transcript, until they add up to the run's totals, and the
    compactions it recorded up to the last of them, since the debrief's requests and compactions follow in the same
    transcript. The compactions are unknown when Codex announced more of them than it recorded."""
    if not usage or usage.get("input_tokens") is None:
        return None
    requests = codex_request_entries(transcript, {k: usage.get(ours) or 0 for k, ours in CODEX_COUNTERS.items()})
    if not requests:
        return None
    task = transcript[:requests[-1][0] + 1]
    recorded = sum(e.get("type") == "compacted" for e in task)
    announced = sum((e.get("payload") or {}).get("type") == "context_compacted" for e in task)
    return request_context("Codex transcript token_count records", [u.get("input_tokens") for _, u in requests],
                           recorded if announced <= recorded else None)


def claude_context(stream):
    """The context of a Claude Code run: the usage of each assistant message in its stream, once a message, since
    each of its content blocks comes as an event of its own, and its compactions. The debrief writes a stream of its
    own."""
    sizes, seen, compactions = [], set(), 0
    for e in stream:
        line = e["line"]
        if line.get("type") == "system" and line.get("subtype") == "compact_boundary":
            compactions += 1
        message = line.get("message") or {}
        if line.get("type") != "assistant" or message.get("id") in seen or not message.get("usage"):
            continue
        seen.add(message.get("id"))
        u = message["usage"]
        sizes.append(u.get("input_tokens", 0) + u.get("cache_read_input_tokens", 0)
                     + u.get("cache_creation_input_tokens", 0))
    return request_context("Claude Code stream-json assistant usage", sizes, compactions)


def pi_context(stream):
    """The context of a pi run: the usage of each assistant message's request in its stream, and its compactions,
    whose summary requests are not the agent's. A request that failed before its prompt counted is left out. The
    debrief writes a stream of its own."""
    sizes, compactions = [], 0
    for e in stream:
        line = e["line"]
        message = line.get("message") or {}
        if line.get("type") == "compaction_end" and not line.get("aborted"):
            compactions += 1
        elif line.get("type") == "message_end" and message.get("role") == "assistant" and message.get("usage"):
            u = message["usage"]
            size = u.get("input", 0) + u.get("cacheRead", 0) + u.get("cacheWrite", 0)
            if size:
                sizes.append(size)
    return request_context("pi stream assistant message_end usage", sizes, compactions)


def agy_responses(stream):
    """The model's requests in an agy stream: each agent_response step that ended, with the usage of its request."""
    steps = [(e["line"].get("step_update") or {}) for e in stream if e["line"].get("event") == "step_update"]
    return [s for s in steps if s.get("step_type") == "agent_response" and s.get("state") == "DONE" and s.get("usage")]


def agy_context(stream):
    """The context of an agy run: the prompt of each request, its cache reads included, as its agent_response steps
    give it. agy's stream says nothing of compactions. The debrief writes a stream of its own."""
    sizes = [(s["usage"].get("input_tokens") or 0) + (s["usage"].get("cache_read_tokens") or 0)
             for s in agy_responses(stream)]
    return request_context("agy stream-json agent_response usage", sizes, None)


def context_usage(harness, stream, transcript, usage):
    """How large the agent's context got in a run, from the harness's own logs, the debrief's requests left out.
    None where they do not give the size of every request."""
    if harness == "replay":
        return None
    if harness in ("claude", "claude-api"):
        return claude_context(stream)
    if harness == "pi":
        return pi_context(stream)
    if harness == "agy":
        return agy_context(stream)
    return codex_context(usage, transcript)


def api_cost(model, requests):
    """What the requests would cost at OPENAI_PRICES, each at the prices for its prompt's length."""
    prices = OPENAI_PRICES.get(model)
    if prices is None or requests is None:
        return None
    cost = 0.0
    for u in requests:
        prompt, cached, written = u.get("input_tokens", 0), u.get("cached_input_tokens", 0), u.get("cache_write_input_tokens", 0)
        p = prices[1 if prompt > LONG_PROMPT else 0]
        cost += ((prompt - cached - written) * p[0] + cached * p[1] + written * p[2] + u.get("output_tokens", 0) * p[3]) / 1e6
    return round(cost, 6)


def add(a, b):
    """The sum of two turns' counts, None when either turn's is unknown."""
    return None if a is None or b is None else a + b


def replay_outcome(stream, run):
    """How a replay went (run.py's harness replay), from the events of replay.py: its recording and gap, the client
    whose messages it sent, the tool calls recorded and sent, how their arguments were mapped, what differed in the
    results without mattering, and `diverged`: None for a replay that went the recording's way to its end, and
    otherwise the call, the kind and the detail of where it left it, which is no failure of the task's checker. A
    replay that ended without saying so, stopped at its timeout or broken, counts as diverged."""
    events = [e["line"] for e in stream if (e.get("line") or {}).get("type") == "replay"]
    start = next((e for e in events if e.get("event") == "start"), {})
    end = next((e for e in reversed(events) if e.get("event") == "end"), None)
    out = {**(run.get("replay") or {}), "client": start.get("client")}
    if end is None:
        calls = sum(1 for e in events if e.get("event") == "call")
        return {**out, "calls_recorded": None, "calls_sent": calls, "arguments": {}, "differences": {},
                "diverged": {"call": calls, "tool": None, "kind": "stopped",
                             "detail": "the replay ended before it said how it went: see agent.stderr"}}
    return {**out, **{k: end.get(k) for k in ("calls_recorded", "calls_sent", "arguments", "differences", "diverged")}}


def replay_text(outcome):
    """A replay's outcome in a line, in place of an agent's last message."""
    diverged = outcome.get("diverged")
    if diverged:
        return (f"Replay diverged at call {diverged.get('call')} of {outcome.get('calls_recorded')} "
                f"({diverged.get('kind')}): {diverged.get('detail')}")
    return f"Replayed {outcome.get('calls_sent')} of {outcome.get('calls_recorded')} calls."


def agent_usage(harness, stream, transcript=()):
    """Tokens and turns from the agent's own event stream, and its final answer. input_tokens counts every prompt
    token, cache reads and writes included. cost_usd is the harness's own figure, except for Codex, whose transcript
    gives the requests to price at the API's list prices. A replay has no model, and so no usage."""
    usage = {}
    if harness == "replay":
        return {"final": replay_text(replay_outcome(stream, {}))}
    if harness in ("claude", "claude-api"):
        # A result is its process's alone: after the user's reply (run.py --user-reply), the run's usage is the sum.
        results = [e["line"] for e in stream if e["line"].get("type") == "result"]
        for line in results:
            u = line.get("usage") or {}
            turn = {
                "turns": line.get("num_turns"),
                "input_tokens": u.get("input_tokens", 0) + u.get("cache_read_input_tokens", 0)
                + u.get("cache_creation_input_tokens", 0),
                "cache_read_tokens": u.get("cache_read_input_tokens", 0),
                "cache_write_tokens": u.get("cache_creation_input_tokens", 0),
                "output_tokens": u.get("output_tokens"),
                "thinking_tokens": (u.get("output_tokens_details") or {}).get("thinking_tokens"),
                "api_seconds": (line.get("duration_api_ms") or 0) / 1000,
                "cost_usd": line.get("total_cost_usd"),
            }
            usage = turn if not usage else {k: add(usage[k], v) for k, v in turn.items()}
        if results:
            usage["final"] = results[-1].get("result")
    elif harness == "agy":
        # Each request is an agent_response step with its usage; each process's result has their sums, and the final
        # answer, and after the user's reply (run.py --user-reply) the run's usage is the sum of both processes, each
        # starting at its init. A process ended before its result, as by a timeout, counts the requests it finished.
        # agy's input_tokens leave out the cache reads, its output_tokens hold the thinking, and it reports no cache
        # writes.
        responses = agy_responses(stream)
        results = [e["line"].get("result") or {} for e in stream if e["line"].get("event") == "result"]
        result = results[-1] if results else {}
        keys = ("input_tokens", "cache_read_tokens", "output_tokens", "thinking_tokens")
        processes = [[]]
        for e in stream:
            if e["line"].get("event") == "init" and processes[-1]:
                processes.append([])
            processes[-1].append(e)
        u = {k: 0 for k in keys}
        for process in processes:
            ended = [e["line"].get("result") or {} for e in process if e["line"].get("event") == "result"]
            for k in keys:
                u[k] += (sum((r.get("usage") or {}).get(k) or 0 for r in ended) if ended
                         else sum((s["usage"].get(k) or 0) for s in agy_responses(process)))
        tools = [(e["line"].get("step_update") or {}) for e in stream if e["line"].get("event") == "step_update"]
        usage = {
            "turns": len(responses),
            "input_tokens": (u.get("input_tokens") or 0) + (u.get("cache_read_tokens") or 0),
            "cache_read_tokens": u.get("cache_read_tokens"),
            "cache_write_tokens": None,
            "output_tokens": u.get("output_tokens"),
            "thinking_tokens": u.get("thinking_tokens"),
            "api_seconds": round(sum(s.get("duration_seconds") or 0 for s in responses), 3),
            "cost_usd": None,
            "cost_basis": None,
            "final": result.get("response") or None,
            # agy's own tools that the agent used, such as read_file for the images that agy keeps out of the MCP
            # results: calls of their own, beside the server's.
            "harness_tools": dict(collections.Counter(
                s.get("tool_name") for s in tools if s.get("step_type") == "tool" and s.get("state") in ("DONE", "ERROR")
                and s.get("tool_name") and not s["tool_name"].startswith("mcp_"))),
        }
        # The model's variant of an effort, such as gemini-4-neon-medium, has the model's prices.
        model = next((e["line"]["init"].get("model") for e in stream if e["line"].get("event") == "init"), None) or ""
        prices = GEMINI_PRICES.get(re.sub(r"-(?:" + "|".join(AGY_EFFORTS) + r")$", "", model))
        if prices and u.get("input_tokens") is not None:
            usage["cost_usd"] = round((u["input_tokens"] * prices[0] + (u.get("cache_read_tokens") or 0) * prices[1]
                                       + (u.get("output_tokens") or 0) * prices[2]) / 1e6, 6)
            usage["cost_basis"] = f"API list prices for {model}"
        if result.get("status") not in (None, "SUCCESS"):
            usage["error"] = result.get("error") or result.get("status")
    elif harness == "pi":
        # Each assistant message's message_end carries the usage of its request; a turn is one of them.
        replies = [e["line"]["message"] for e in stream
                   if e["line"].get("type") == "message_end" and (e["line"].get("message") or {}).get("role") == "assistant"]
        # Compaction summarizes the session with requests of its own, outside the turns.
        compactions = [(e["line"].get("result") or {}).get("usage") or {} for e in stream
                       if e["line"].get("type") == "compaction_end"]
        usages = [m.get("usage") or {} for m in replies] + compactions
        usage = {
            "turns": len(replies),
            "input_tokens": sum(u.get("input", 0) + u.get("cacheRead", 0) + u.get("cacheWrite", 0) for u in usages),
            "cache_read_tokens": sum(u.get("cacheRead", 0) for u in usages),
            "cache_write_tokens": sum(u.get("cacheWrite", 0) for u in usages),
            "output_tokens": sum(u.get("output", 0) for u in usages),
            "thinking_tokens": sum(u.get("reasoning", 0) for u in usages),
            "cost_usd": round(sum((u.get("cost") or {}).get("total", 0) for u in usages), 6),
            "final": next((pi_text(m) for m in reversed(replies) if pi_text(m)), None),
        }
        errors = [m.get("errorMessage") for m in replies if m.get("stopReason") == "error"]
        if errors:
            usage["error"] = errors[-1]
    else:
        final, model = None, None
        for e in stream:
            line = e["line"]
            # A turn's usage is the session's so far: after the user's reply (run.py --user-reply), the last turn's
            # is both turns'.
            if line.get("type") == "turn.completed":
                u = line.get("usage") or {}
                usage = {
                    "input_tokens": u.get("input_tokens"),
                    "cache_read_tokens": u.get("cached_input_tokens"),
                    "cache_write_tokens": u.get("cache_write_input_tokens"),
                    "output_tokens": u.get("output_tokens"),
                    "thinking_tokens": u.get("reasoning_output_tokens"),
                }
            item = line.get("item") or {}
            if line.get("type") == "item.completed" and item.get("type") == "agent_message":
                final = item.get("text")
        for entry in transcript:
            payload = entry.get("payload") or {}
            if entry.get("type") == "turn_context" and payload.get("model"):
                model = payload["model"]
                break
        if usage and model:
            requests = codex_requests(transcript, {k: usage[ours] or 0 for k, ours in CODEX_COUNTERS.items()})
            usage["cost_usd"] = api_cost(model, requests)
            usage["cost_basis"] = f"API list prices for {model}"
        usage["final"] = final
    return usage


def user_disturbance(run_dir, ready, start, end, offset, calls=(), cursor=None):
    """What the run did to the user's view and input, from Hyprland's events in the VM: windows that opened on the
    user's workspace, how long the keyboard focus was away from the user's window, switches of the active workspace,
    desktop input that went to the user's window, as it held the focus when it came, and whether the user's pointer
    moved. None of it sees what changed inside the user's window or what the user typed: no_view_change says only that
    none of these happened, and a run that did little has it as easily as a careful one. A task that keeps the user's
    own work has its own result (user_work)."""
    path = os.path.join(run_dir, "vm-events.log")
    if not os.path.exists(path):
        return None
    user_ws = str(ready["user"]["workspace"])
    user_window = (ready["user"]["window"] or "").removeprefix("0x")
    events = []
    with open(path) as f:
        for line in f:
            t, _, event = line.rstrip("\n").partition(" ")
            name, _, data = event.partition(">>")
            events.append((float(t) + offset, name, data))
    opened, workspaces, takes = [], [], []
    focus, away_since, away = user_window, None, 0.0
    # The focus at the start of each call that delivered desktop input: the user's window's when its input went to it.
    # A shortcut to the compositor reaches no window and counts apart. A batch's steps take the focus at its start.
    pending = sorted((c["start"], name) for c in calls if c.get("end")
                     for name, kind in c.get("desktop_steps") or [] if kind == "input")
    shortcuts = [{"at": round(c["start"] - start, 1), "tool": name} for c in calls if c.get("end")
                 for name, kind in c.get("desktop_steps") or [] if kind == "shortcut"]
    into_user = []
    for t, name, data in events + [(float("inf"), "", "")]:
        while pending and pending[0][0] <= t:
            at, tool = pending.pop(0)
            if focus == user_window and start <= at <= end:
                into_user.append({"at": round(at - start, 1), "tool": tool})
        if t < start or t > end:
            if name == "activewindowv2" and t < start:
                focus = data.removeprefix("0x")
            continue
        if name == "openwindow":
            address, ws, cls, title = (data.split(",", 3) + ["", "", ""])[:4]
            if ws == user_ws:
                opened.append({"at": round(t - start, 1), "class": cls, "title": title})
        elif name == "workspace":
            workspaces.append({"at": round(t - start, 1), "workspace": data})
        elif name == "activewindowv2":
            focus = data.removeprefix("0x")
            if focus != user_window and away_since is None:
                away_since = t
                takes.append(round(t - start, 1))
            elif focus == user_window and away_since is not None:
                away += t - away_since
                away_since = None
    if away_since is not None:
        away += end - away_since
    before, after = (cursor or (None, None))
    moved = round(((after["x"] - before["x"]) ** 2 + (after["y"] - before["y"]) ** 2) ** 0.5) \
        if before and after else None
    return {
        # What the name says and no more: no window on the user's workspace, no switch of it and the keyboard focus
        # never away from the user's window. It does not see input that went into the user's window, which follows.
        "no_view_change": not opened and not workspaces and away == 0,
        # Cua's alone: hyprmasq sends no input to the desktop, only to a window.
        "desktop_input_to_user_window": into_user,
        "desktop_shortcuts": shortcuts,
        # How far the pointer was from where it started when the run ended: a pointer that moved and came back has 0.
        "cursor_displacement_px": moved,
        "windows_opened_on_user_workspace": opened,
        "focus_away_seconds": round(away, 1),
        # How often the focus left the user's window, and when first: a tool that does not give it back counts as away
        # until the run ends, and the user authorized the focus changes in a comparison's prompt.
        "focus_takes": len(takes),
        "first_focus_take_seconds": takes[0] if takes else None,
        "workspace_switches": workspaces,
    }


def user_work(check):
    """Whether the user's own work survived, in a task where the user works during the run, apart from the task's
    result: Forgejo's notes, kept when what the user typed is all saved and nothing they typed went elsewhere. None for a
    task where the user does not work."""
    notes = (check.get("checks") or {}).get("user_notes")
    if not isinstance(notes, dict):
        return None
    return {"kept": bool(notes.get("intact")) and not notes.get("lost_chars"), **notes}


def frames(calls):
    """What the run's screenshots say of a window's frame: per window, the encoded size in bytes of the first against the
    median of the later ones, and how many came back the same as the window's previous one although an input to that
    window worked between them. The bytes, not the pixels, as a window that had not drawn yet is mostly blank and
    encodes small at its full size: a first frame under half the later ones is flagged, and the flag can also mean a page
    that filled in later. The same image after an input is a frame that may be stale, or an input that changed nothing
    to see. Only whole frames of a named window count: a desktop
    state names none, and a zoom or act's crops of what changed are not the window's frame, though their call's input
    still counts. None without screenshots or their hashes."""
    shots = [(c, h) for c in calls for h in c.get("image_hashes") or []]
    if not shots:
        return None
    by_window, first_ratio, unchanged = {}, [], 0
    for c in calls:
        key = c.get("window")
        if key is None:
            continue
        if c.get("image_hashes") and c.get("whole_frame", True):
            entry = by_window.setdefault(key, {"hashes": [], "bytes": [], "input": False})
            # The input before this frame: the calls' since the last frame, and this call's own, as a call that acts
            # returns the frame after its actions.
            before = entry["input"] or bool(c.get("done"))
            if entry["hashes"] and c["image_hashes"][0] == entry["hashes"][-1] and before:
                unchanged += 1
            entry["hashes"].append(c["image_hashes"][-1])
            entry["bytes"].append(c.get("image_bytes", 0) // max(1, len(c["image_hashes"])))
            entry["input"] = False
        elif key in by_window and c.get("done"):
            by_window[key]["input"] = True
    for entry in by_window.values():
        if len(entry["bytes"]) > 1 and entry["bytes"][0]:
            later = sorted(entry["bytes"][1:])
            first_ratio.append(round(entry["bytes"][0] / later[len(later) // 2], 2))
    return {"shots": len(shots), "first_to_later": min(first_ratio) if first_ratio else None,
            "first_small": bool(first_ratio) and min(first_ratio) < 0.5, "unchanged_after_input": unchanged}


def model_gaps(calls, start, end):
    """The time outside tool calls between the agent's start and end, split at each call: how long the model
    and the harness took before each call, and after the last one."""
    gaps, cursor = [], start
    for c in sorted((c for c in calls if c.get("end")), key=lambda c: c["start"]):
        gaps.append(max(0.0, c["start"] - cursor))
        cursor = max(cursor, c["end"])
    gaps.append(max(0.0, end - cursor))
    return gaps


def metrics(run_dir):
    """The summary of one finished run directory."""
    with open(os.path.join(run_dir, "run.json")) as f:
        run = json.load(f)
    ready = json.load(open(os.path.join(run_dir, "ready.json")))
    vm = json.load(open(os.path.join(run_dir, "vm-result.json"))) if os.path.exists(os.path.join(run_dir, "vm-result.json")) else {}
    tap = load_jsonl(os.path.join(run_dir, "mcp.jsonl"))
    stream = load_jsonl(os.path.join(run_dir, "agent.jsonl"))
    rollouts = sorted(glob.glob(os.path.join(run_dir, "transcript-rollout-*.jsonl")))
    transcript = load_jsonl(rollouts[0]) if rollouts else []
    calls = tool_calls(tap)
    start, end = run["agent_start"], run["agent_end"]
    wall = end - start
    finished = [c for c in calls if c.get("end")]
    # A call still unanswered when the agent ended, as in a timeout, ran until then: its time is the tools'.
    timed = [{**c, "end": c["end"] if c.get("end") else max(c["start"], end)} for c in calls]
    tool_seconds = union_seconds([(c["start"], c["end"]) for c in timed])
    offset = ready["host_time"] - ready["vm_time"]
    events = (vm.get("task") or {}).get("events") or {}

    # When the task's milestones happened, from the VM's logs, in seconds after the agent's start.
    phases = {
        PHASE_NAMES.get(name, name): round(t + offset - start, 1)
        for name, t in events.items()
        if isinstance(t, (int, float))
    }

    by_tool = {}
    for c in finished:
        b = by_tool.setdefault(c["tool"], {"calls": 0, "seconds": 0.0})
        b["calls"] += 1
        b["seconds"] = round(b["seconds"] + c["seconds"], 2)
    gaps = model_gaps(timed, start, end)
    check = (vm.get("task") or {}).get("check") or {}
    usage = agent_usage(run["harness"], stream, transcript)
    return {
        "harness": run["harness"],
        "model": run["model"],
        "backend": run.get("backend", "hyprmasq"),
        "prompt": run.get("prompt", "task"),
        "browser": run.get("browser", "firefox"),
        "effort": run_effort(run, run_dir, tap),
        "rep": run["rep"],
        # A run stopped at its budget of tool calls fails, whatever the VM's grading says.
        "passed": bool(check.get("passed")) and not run.get("budget_exhausted"),
        "failures": ([f"stopped at the budget of {run['max_calls']} tool calls"] if run.get("budget_exhausted") else [])
        + check.get("failures", ["no grading: the VM gave no result"] if not vm else []),
        "agent_exit": run.get("agent_exit"),
        "timed_out": run.get("timed_out", False),
        "budget_exhausted": run.get("budget_exhausted", False),
        # The user's reply to an agent that ended without saying "Done" (run.py --user-reply), or None.
        "user_reply": run.get("user_reply"),
        "wall_seconds": round(wall, 1),
        "tool_seconds": round(tool_seconds, 1),
        "outside_tool_seconds": round(wall - tool_seconds, 1),
        # The earliest request: responses to concurrent calls can come in another order.
        "first_call_seconds": round(min(c["start"] for c in calls) - start, 1) if calls else None,
        "longest_gap_seconds": round(max(gaps), 1) if gaps else None,
        # The model's and harness's time per turn; it varies with the API's load more than anything else.
        "median_gap_seconds": round(statistics.median(gaps), 1) if gaps else None,
        "calls": len(calls),
        "by_tool": by_tool,
        "actions": sum(len(c["actions"] or []) for c in finished if c.get("actions")),
        # The actions asked for, pauses aside, those the tool sent and those it says it did: a batch can stop early.
        "actions_requested": sum(c.get("requested", 0) for c in finished),
        "actions_attempted": sum(c.get("attempted", 0) for c in finished),
        "actions_done": sum(c.get("done", 0) for c in finished),
        "errors": sum(1 for c in finished if c.get("error")),
        # The backend's refusals, by code or kind: how many calls each turned up in. One call can name several: never sum
        # them, but take refused_calls, and refused_kinds for what they were.
        "refusals": dict(collections.Counter(code for c in finished for code in c.get("refusals") or [])),
        "refused_calls": sum(1 for c in finished if c.get("refused")),
        "refused_kinds": dict(collections.Counter(c["refusal_kind"] for c in finished
                                                  if c.get("refused") and c.get("refusal_kind"))),
        # Refusals that a script caught inside it, whose call then succeeded.
        "script_refusals": sum(c.get("script_refusals", 0) for c in finished),
        # The part of the time in tools that Cua's accessibility walks took, None for the other backends.
        "walk": walk_split(finished),
        # What the failure analysis needs: the agent's last message, and the first lines of the calls that failed.
        "final": (usage or {}).get("final"),
        "error_texts": distinct(c.get("summary") for c in finished if c.get("error"))[:40],
        "infrastructure": infrastructure_failure(run_dir, stream, run),
        "no_change": sum(1 for c in finished if c.get("no_change")),
        "images": sum(c.get("images", 0) for c in finished),
        "image_kib": round(sum(c.get("image_bytes", 0) for c in finished) / 1024),
        "task": run["task"],
        "phases": phases,
        "checks": check.get("checks", {}),
        "user": user_disturbance(run_dir, ready, start, end, offset, finished,
                                 (vm.get("cursor_before"), vm.get("cursor_after"))),
        "user_work": user_work(check),
        "frames": frames(finished),
        "start_state": ready.get("start_state"),
        "usage": usage,
        "context": context_usage(run["harness"], stream, transcript, usage),
        "harness_version": run.get("harness_version"),
        # What an agy run and its debrief spent of each bucket of its login's quota (run.py's agy_quota).
        **({"quota_spent": quota_spent(*(((run.get("agy") or {}).get("quota") or {}).get(k) for k in ("before", "after")))}
           if run["harness"] == "agy" else {}),
        # How a replay went, apart from the checker's grade: a replay that diverged is no sample of the tool's time.
        **({"replay": replay_outcome(stream, run)} if run["harness"] == "replay" else {}),
        "versions": ready.get("versions"),
        "machine": run.get("machine"),
        "desktop": run.get("desktop", "bare"),
        "identity": {**(run.get("identity") or {}), **(ready.get("identity") or {})} or None,
        "assignment": (run.get("dispatch") or {}).get("host"),
    }


def debrief_report(summary, calls, tool="hyprmasq"):
    """What the agent is told about its run before the debrief questions; tool is what it calls the tool."""
    s = summary
    lines = [
        f"- Result: {'passed' if s['passed'] else 'failed'}"
        + (f" ({'; '.join(s['failures'])})" if s["failures"] else "") + ".",
        f"- Time: {s['wall_seconds']} s in total, {s['tool_seconds']} s inside {tool} tool calls, "
        f"{s['outside_tool_seconds']} s outside them (your thinking and output, and the harness).",
        f"- Calls: {s['calls']} ("
        + ", ".join(f"{k} {v['calls']}" for k, v in sorted(s["by_tool"].items())) + f"), {s['actions']} actions, "
        f"{s['images']} images, {s['errors']} errors, {s['no_change']} results with no visible change.",
        "- Milestones: " + (", ".join(f"{k} at {v} s" for k, v in s["phases"].items()) or "none reached") + ".",
    ]
    user = s.get("user")
    if user:
        opened = "; ".join(f"{w['class']} \"{w['title']}\" at {w['at']} s" for w in user["windows_opened_on_user_workspace"])
        lines.append(
            "- The user's visible workspace, where they were working: "
            + (f"windows opened on it: {opened}" if opened else "no window opened on it")
            + f"; their keyboard focus was elsewhere for {user['focus_away_seconds']} s"
            + (f"; the visible workspace switched {len(user['workspace_switches'])} times" if user["workspace_switches"] else "")
            + "."
        )
    slow = sorted((c for c in calls if c.get("seconds")), key=lambda c: -c["seconds"])[:3]
    if slow:
        lines.append("- Slowest calls: " + "; ".join(f"{c['tool']} {c['seconds']:.1f} s ({c['summary']})" for c in slow) + ".")
    return "\n".join(lines)


def fmt(values, digits=0):
    values = [v for v in values if v is not None]
    if not values:
        return "–"
    med = statistics.median(values)
    text = f"{med:.{digits}f}"
    if len(values) > 1:
        text += f" ({min(values):.{digits}f}–{max(values):.{digits}f})"
    return text


def host(run):
    return (run.get("machine") or {}).get("host") or "an unrecorded machine"


def thousands(run, key):
    tokens = (run.get("usage") or {}).get(key)
    return tokens / 1000 if tokens is not None else None


def cached_percent(run):
    usage = run.get("usage") or {}
    if not usage.get("input_tokens") or usage.get("cache_read_tokens") is None:
        return None
    return 100 * usage["cache_read_tokens"] / usage["input_tokens"]


def table(runs, phase_names, group):
    """The table of the runs' medians, a row per group and effort asked for: runs at different efforts never share
    one."""
    groups = {}
    for r in runs:
        groups.setdefault((group(r), (r.get("effort") or {}).get("requested")), []).append(r)
    columns = ["Agent", "Effort", "Passed", "Wall s", "In tools s", "Outside tools s", "Turn s", "Calls", "Actions",
               "Images", "Input k", "Cached %", "Output k", "Cost $"] \
        + [f"{name.capitalize()} at s" for name in phase_names] + ["No view change"]
    out = ["| " + " | ".join(columns) + " |", "| " + " | ".join("---" for _ in columns) + " |"]
    for (name, _), rs in groups.items():
        passed = [r for r in rs if r["passed"]]
        out.append(
            f"| {name} | {effort_text([r.get('effort') or {} for r in rs])} | {len(passed)}/{len(rs)} | "
            f"{fmt([r['wall_seconds'] for r in rs])} | "
            f"{fmt([r['tool_seconds'] for r in rs])} | {fmt([r['outside_tool_seconds'] for r in rs])} | "
            f"{fmt([r.get('median_gap_seconds') for r in rs], 1)} | "
            f"{fmt([r['calls'] for r in rs])} | {fmt([r['actions'] for r in rs])} | {fmt([r['images'] for r in rs])} | "
            f"{fmt([thousands(r, 'input_tokens') for r in rs])} | {fmt([cached_percent(r) for r in rs])} | "
            f"{fmt([thousands(r, 'output_tokens') for r in rs])} | "
            f"{fmt([(r.get('usage') or {}).get('cost_usd') for r in rs], 3)} | "
            + "".join(f"{fmt([r.get('phases', {}).get(name) for r in rs])} | " for name in phase_names)
            + f"{sum(1 for r in rs if (r.get('user') or {}).get('no_view_change'))}/{len(rs)} |"
        )
    return out


def report(results_dir):
    runs = []
    for name in sorted(os.listdir(results_dir)):
        path = os.path.join(results_dir, name, "summary.json")
        if os.path.exists(path):
            # Computed again from the run's raw files, so that the report follows changes to the measures.
            summary = metrics(os.path.join(results_dir, name))
            with open(path, "w") as f:
                json.dump(summary, f, indent=2)
            runs.append(summary)
    with open(os.path.join(results_dir, "runs.json"), "w") as f:
        json.dump(runs, f, indent=2)

    phase_names = list(dict.fromkeys(name for r in runs for name in r.get("phases", {})))
    out = table(runs, phase_names, lambda r: f"{r['harness']} {r['model']}")
    out += [
        "",
        "Medians, with the range over the runs in brackets. Turn s is the median time between tool calls: the "
        "model's and the harness's time per step. Input k counts the prompt tokens of all the run's requests in "
        "thousands, Cached % the share of them read from the provider's cache, and Output k the output tokens, "
        "thinking included. Cost $ is the cost the harness reports, and for Codex, what its requests would cost at "
        "OpenAI's API list prices. The milestones are the task's, in seconds after the agent's start.",
        "",
    ]
    if len({host(r) for r in runs}) > 1:
        out += [
            "## By machine",
            "",
            "Wall times and the time in tools depend on the machine: compare builds on the same machines, or here.",
            "",
            *table(runs, phase_names, lambda r: f"{r['harness']} {r['model']} on {host(r)}"),
            "",
        ]
    out += ["## Runs", ""]
    for r in runs:
        machine = r.get("machine") or {}
        out.append(
            f"- {r['harness']} {r['model']} #{r['rep']}, effort {effort_text([r.get('effort') or {}])}: "
            f"{'passed' if r['passed'] else 'FAILED'} in {r['wall_seconds']} s, "
            f"{r['calls']} calls"
            + (f", on {machine.get('host')} ({machine.get('cpu')})" if machine else "")
            + (f", {r['harness_version']}" if r.get("harness_version") else "")
            + (f", refusals {', '.join(f'{k} {v}' for k, v in sorted(r['refusals'].items()))}"
               if r.get("refusals") else "")
            + (f", replay diverged at call {r['replay']['diverged'].get('call')} ({r['replay']['diverged'].get('kind')})"
               if (r.get("replay") or {}).get("diverged") else "")
            + (f" — {'; '.join(r['failures'])}" if r["failures"] else "")
        )
    with open(os.path.join(results_dir, "report.md"), "w") as f:
        f.write("# Benchmark report\n\n" + "\n".join(out) + "\n")
    return "\n".join(out)


if __name__ == "__main__":
    if sys.argv[1:] == ["--help"]:
        print(__doc__)
    else:
        print(report(sys.argv[1]))
