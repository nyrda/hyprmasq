def look_probe(title, mode, workspace, *arguments):
    """A look-probe alone on a hidden workspace, which it fills, with its socket: the window's address, the socket's
    path and the window's centre."""
    focus_workspace(workspace)
    spawn(f"hyprmasq-look-probe {title} {mode} " + " ".join(map(str, arguments)), title)
    wait_for(title, lambda: client(title) is not None)
    focus_workspace(4)
    time.sleep(0.5)
    address = client(title)["address"]
    size = window_state(address)["size"]
    return address, open_socket(address), (size["width"] / 2, size["height"] / 2)


def look_events(title, start=0):
    return machine.succeed(f"cat /tmp/hyprmasq-{title}.log").splitlines()[start:]


def turned(events):
    """The sum of the relative motion among the events, and its steps."""
    steps = [tuple(map(float, e.split()[1:])) for e in events if e.startswith("relative ")]
    return (sum(dx for dx, _ in steps), sum(dy for _, dy in steps)), steps


def pointed(events):
    """The points of the pointer's motion among the events."""
    return [tuple(map(float, e.split()[1:])) for e in events if e.startswith("motion ")]


def without_motion(events):
    return [e for e in events if not e.startswith(("relative ", "motion "))]


with subtest("relative motion moves a pointer that is not locked and turns by its exact distance"):
    free, free_path, free_centre = look_probe("hm-look-free", "free", 112)
    free_size = window_state(free)["size"]
    expected = snapshot()
    pointer_before = cursor()
    look_state = window_state(free)
    assert look_state["capabilities"]["relative"] is True and look_state["pointer"] == {"lock": None, "locks": 0}, look_state
    assert "relative=true" in hypr(f"hyprmasq state {free}") and "pointer: lock=none locks=0" in hypr(f"hyprmasq state {free}")
    start = len(look_events("hm-look-free"))
    status, result = input_json(free_path, "move", 100, 100, "look", 60, -20)
    assert status == 0 and result["delivery"] == "complete" and result["done"] == 2, result
    events = look_events("hm-look-free", start)
    total, steps = turned(events)
    # A mouse counts whole units, and the steps of a look of a whole distance are whole too.
    assert total == (60, -20) and all(dx == int(dx) and dy == int(dy) for dx, dy in steps), events
    # As many steps as a path of that length has, of which those that turn by nothing send nothing.
    assert 15 <= len(steps) <= 21, steps
    assert pointed(events)[0] == (100, 100) and pointed(events)[-1] == (160, 80), events
    assert not any("lock" in e for e in events), events
    # A distance with a fraction comes in the 256ths that Wayland sends, and a look of a few units in as few steps.
    start = len(look_events("hm-look-free"))
    send(free_path, "look", 2.5, 0, "look", 0, 3)
    total, steps = turned(look_events("hm-look-free", start))
    assert total == (2.5, 3) and 4 <= len(steps) <= 24, steps
    # The pointer stops at the window's edge, and the relative motion goes on.
    start = len(look_events("hm-look-free"))
    send(free_path, "move", free_size["width"] - 20, 120, "look", 200, 0)
    events = look_events("hm-look-free", start)
    assert turned(events)[0] == (200, 0) and free_size["width"] - 1 < max(x for x, _ in pointed(events)) < free_size["width"], events
    # So it does at the edge of a surface that is smaller than its window.
    small, small_path, _ = look_probe("hm-look-small", "small", 113)
    assert window_state(small)["size"]["width"] > 400
    start = len(look_events("hm-look-small"))
    send(small_path, "move", 300, 120, "look", 200, 0)
    events = look_events("hm-look-small", start)
    assert turned(events)[0] == (200, 0) and 300 < max(x for x, _ in pointed(events)) < 320, events
    # A look is refused whole when it turns by nothing or too far, and with a button that is none.
    for bad in [("look", 0, 0), ("look", 100001, 0), ("look", 10, 10, "side")]:
        status, result = input_json(free_path, *bad)
        assert status == 2 and result["error"]["code"] == "invalid_arguments" and result["delivery"] == "none", result
    assert snapshot() == expected and cursor() == pointer_before

with subtest("a lock that an app holds while a button is down gets relative motion alone"):
    held, held_path, held_centre = look_probe("hm-look-hold", "hold", 114, 273)
    expected = snapshot()
    pointer_before = cursor()
    start = len(look_events("hm-look-hold"))
    status, result = input_json(held_path, "move", 160, 120, "look", 300, -40, "right")
    assert status == 0 and result["delivery"] == "complete", result
    events = look_events("hm-look-hold", start)
    # The lock comes before the first step, 50 ms after the press, so that no step moves the pointer.
    assert [e for e in events if not e.startswith("relative ")] == ["pointer enter", "motion 160 120", "button 273 1", "lock requested", "locked", "button 273 0",
                                                                    "lock destroyed", "pointer leave"], events
    assert turned(events)[0] == (300, -40), events
    assert window_state(held)["pointer"] == {"lock": None, "locks": 1}
    # Another button locks nothing, so the look is a drag, and auto is the left button.
    start = len(look_events("hm-look-hold"))
    send(held_path, "move", 160, 120, "look", 50, 0, "auto")
    events = look_events("hm-look-hold", start)
    assert without_motion(events) == ["pointer enter", "button 272 1", "button 272 0", "pointer leave"], events
    assert turned(events)[0] == (50, 0) and pointed(events)[0] == (160, 120) and pointed(events)[-1] == (210, 120), events
    assert window_state(held)["pointer"]["locks"] == 1
    assert snapshot() == expected and cursor() == pointer_before

with subtest("a one-shot lock that a click asks for lasts as long as the lease, and the user's pointer stays free"):
    locked, locked_path, locked_centre = look_probe("hm-look-click", "click", 115)
    expected = snapshot()
    reply = lease(locked, 20000, "hm-look-owner")
    assert reply["ok"] and reply["held"], reply
    start = len(look_events("hm-look-click"))
    send(locked_path, "move", 160, 120, "click")
    wait_for("the lock", lambda: "locked" in look_events("hm-look-click", start), timeout=10)
    events = look_events("hm-look-click", start)
    assert events.index("lock requested") < events.index("locked") and "unlocked" not in events, events
    assert window_state(locked)["pointer"] == {"lock": "locked", "locks": 1}
    assert "pointer: lock=locked locks=1" in hypr(f"hyprmasq state {locked}")
    # The sender has gone, and the lease keeps the pointer on the window and the lock with it.
    time.sleep(2)
    assert "unlocked" not in look_events("hm-look-click", start)
    # A locked pointer does not move: motion to a point is dropped, a click presses where the pointer is, and a look
    # turns by its distance.
    start = len(look_events("hm-look-click"))
    send(locked_path, "move", 20, 30, "look", 250, 100, "move", 40, 50, "click", "look", -30, 0, "none")
    events = look_events("hm-look-click", start)
    assert turned(events)[0] == (220, 100) and without_motion(events) == ["button 272 1", "button 272 0"], events
    assert pointed(events) == [], events
    # The user's pointer is not locked, and moves.
    user_pointer = cursor()
    alice(f"{client_env} wlrctl pointer move 30 20")
    wait_for("the user's pointer", lambda: cursor() != user_pointer, timeout=10)
    alice(f"{client_env} wlrctl pointer move -30 -20")
    assert "unlocked" not in look_events("hm-look-click", start) and snapshot() == expected
    # The lock ends with the lease, as the pointer leaves, and a one-shot lock is over then.
    start = len(look_events("hm-look-click"))
    assert json.loads(hypr(f"-j hyprmasq lease {locked} release"))["released"]
    wait_for("the lock's end", lambda: "lock destroyed" in look_events("hm-look-click", start), timeout=10)
    events = look_events("hm-look-click", start)
    assert events.index("unlocked") < events.index("pointer leave"), events
    assert window_state(locked)["pointer"] == {"lock": None, "locks": 1}
    # Escape ends a lock from the app's side, and the pointer moves again.
    lease(locked, 20000, "hm-look-owner")
    start = len(look_events("hm-look-click"))
    send(locked_path, "move", 160, 120, "click")
    wait_for("the second lock", lambda: "locked" in look_events("hm-look-click", start), timeout=10)
    assert window_state(locked)["pointer"] == {"lock": "locked", "locks": 2}
    send(locked_path, "keys", "esc")
    wait_for("its end", lambda: "lock destroyed" in look_events("hm-look-click", start), timeout=10)
    start = len(look_events("hm-look-click"))
    send(locked_path, "move", 50, 60, "look", 10, 0)
    events = look_events("hm-look-click", start)
    assert pointed(events)[0] == (50, 60) and pointed(events)[-1] == (60, 60), events
    assert window_state(locked)["pointer"] == {"lock": None, "locks": 2}
    assert json.loads(hypr(f"-j hyprmasq lease {locked} release"))["released"]

with subtest("a lock that an app asks for as it starts takes hold where the first click points"):
    booted, booted_path, _ = look_probe("hm-look-boot", "boot", 119)
    expected = snapshot()
    pointer_before = cursor()
    # The probe opens on the focused workspace, where Hyprland locks the user's pointer until the workspace changes.
    # The lock of the persistent lifetime is still asked for.
    assert look_events("hm-look-boot")[0] == "lock requested" and "lock destroyed" not in look_events("hm-look-boot")
    assert window_state(booted)["pointer"]["lock"] == "locked"
    start = len(look_events("hm-look-boot"))
    send(booted_path, "move", 100, 80, "click")
    events = look_events("hm-look-boot", start)
    # The pointer enters at the click's point, where the lock then holds it, so the press lands there. The app ends
    # its lock with the click, as a game does in its menu.
    assert events == ["pointer enter 100 80", "locked", "button 272 1", "button 272 0", "lock destroyed", "pointer leave"], events
    assert window_state(booted)["pointer"] == {"lock": None, "locks": 1}
    assert snapshot() == expected and cursor() == pointer_before

with subtest("act's look holds the left button from the window's centre, or the button it names"):
    looker = Mcp("look")
    looker.initialize()
    # The probe draws nothing for its input, so the calls wait for no redraw.
    still = {"expect_change": False}
    drag, drag_path, (cx, cy) = look_probe("hm-look-left", "hold", 116)
    expected = snapshot()
    start = len(look_events("hm-look-left"))
    result = looker.call("act", {"window": drag, "actions": [["look", 200, -40]], "wait": still})
    assert not result.is_error and result.data["actions"]["look"] == {"pointer": "held", "button": "left"} and "pointer" not in result.data, result
    assert " · pointer locked during the look" in result.data["summary"] and "pointer" not in result.data.get("hint", ""), result
    events = look_events("hm-look-left", start)
    assert [e for e in events if not e.startswith("relative ")][:6] == ["pointer enter", f"motion {cx:g} {cy:g}", "button 272 1", "lock requested", "locked", "button 272 0"], events
    assert turned(events)[0] == (200, -40), events
    # The app turns on the left button alone, so a look with the right one is a drag, and the hint says what to try.
    start = len(look_events("hm-look-left"))
    result = looker.call("act", {"window": drag, "actions": [["look", 100, 0, "right"]], "wait": still})
    assert not result.is_error and result.data["actions"]["look"] == {"pointer": "free", "button": "right"}, result
    assert " · look without a pointer lock" in result.data["summary"] and "a drag from the window's centre with the right button held" in result.data["hint"], result
    events = look_events("hm-look-left", start)
    assert without_motion(events) == ["button 273 1", "button 273 0"] and turned(events)[0] == (100, 0), events
    assert pointed(events)[0] == (cx, cy) and pointed(events)[-1] == (cx + 100, cy), events
    # Without a button the look moves the pointer alone.
    start = len(look_events("hm-look-left"))
    result = looker.call("act", {"window": drag, "actions": [["look", 0, 30, "none"]], "wait": still})
    assert not result.is_error and result.data["actions"]["look"] == {"pointer": "free", "button": "none"}, result
    events = look_events("hm-look-left", start)
    assert without_motion(events) == [] and turned(events)[0] == (0, 30), events
    assert looker.call("release", {"window": drag}).data["released"]
    assert snapshot() == expected

with subtest("act's look turns without a button once a click of the same batch has locked the pointer"):
    page, page_path, (cx, cy) = look_probe("hm-look-page", "click", 117)
    expected = snapshot()
    shown = looker.call("screenshot", {"window": page})
    entry, line = listed(looker, page)
    assert "pointer" not in entry and "pointer locked" not in line, line
    start = len(look_events("hm-look-page"))
    result = looker.call("act", {"shot": shown.data["shot"]["id"], "actions": [[shown.data["shot"]["width"] // 2, shown.data["shot"]["height"] // 2], ["look", 250, 100]], "wait": still})
    assert not result.is_error and result.data["actions"]["delivery"] == "complete", result
    assert result.data["actions"]["look"] == {"pointer": "locked", "button": "none"} and result.data["pointer"] == "locked", result
    assert " · pointer locked" in result.data["summary"] and "The app has locked the pointer" in result.data["hint"], result
    events = look_events("hm-look-page", start)
    # The click's release asks for the lock, and the look holds no button.
    assert without_motion(events) == ["pointer enter", "button 272 1", "button 272 0", "lock requested", "locked"], events
    assert turned(events)[0] == (250, 100), events
    entry, line = listed(looker, page)
    assert entry["pointer"] == "locked" and " · pointer locked" in line, line
    # The next calls say that the pointer is locked, without explaining it again. A click presses in place, also where
    # the window has changed since the shot, and a look turns.
    start = len(look_events("hm-look-page"))
    result = looker.call("act", {"shot": shown.data["shot"]["id"], "actions": [[10, 10], ["look", -50, 0]], "wait": still})
    assert not result.is_error and result.data["pointer"] == "locked" and result.data["actions"]["look"] == {"pointer": "locked", "button": "none"}, result
    assert "The app has locked the pointer" not in result.data.get("hint", ""), result
    events = look_events("hm-look-page", start)
    assert without_motion(events) == ["button 272 1", "button 272 0"] and pointed(events) == [] and turned(events)[0] == (-50, 0), events
    # The app lets the pointer go on Escape.
    start = len(look_events("hm-look-page"))
    result = looker.call("act", {"window": page, "actions": [["key", "esc"]], "wait": still})
    assert not result.is_error and "pointer" not in result.data and "pointer locked" not in result.data["summary"], result
    assert "lock destroyed" in look_events("hm-look-page", start)
    assert looker.call("release", {"window": page}).data["released"]
    assert snapshot() == expected
    assert looker.stop() == 0
    machine.succeed("pkill -f '^hyprmasq-look-probe '")

with subtest("relative motion reaches an X11 app as raw motion"):
    focus_workspace(118)
    raw = xterm("hm-look-x11", "sleep 900")
    focus_workspace(4)
    time.sleep(0.5)
    raw_path = open_socket(raw)
    relative_device = alice(f"env {x_env} xinput list --name-only | grep relative-pointer").strip()
    relative_id = alice(f"env {x_env} xinput list --id-only {shlex.quote(relative_device)}").strip()
    alice(f"env {x_env} nohup stdbuf -oL xinput test-xi2 --root > /tmp/hyprmasq-look-raw.log 2>&1 &")
    time.sleep(1)
    send(raw_path, "move", 50, 50, "look", 60, -20)
    time.sleep(1)
    machine.succeed("pkill -f 'xinput test-xi2'")
    # The raw motion that the master pointer has from XWayland's relative pointer, its source: "device: 2 (7)", and
    # "0: 3.00 (3.00)" for each axis that moved.
    raw_events = [e for e in machine.succeed("cat /tmp/hyprmasq-look-raw.log").split("EVENT type ") if e.startswith("17 (RawMotion)") and re.search(rf"device: \d+ \({relative_id}\)", e)]
    raw_total = [sum(float(v) for v in re.findall(rf"^\s+{axis}: (-?[\d.]+)", "\n".join(raw_events), re.M)) for axis in (0, 1)]
    assert raw_total == [60, -20], (raw_total, raw_events)
    machine.succeed("pkill -f 'xterm -T hm-look-x11'")
