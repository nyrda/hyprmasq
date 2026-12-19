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


def lock_events(events):
    return [e for e in events if e in ("locked", "unlocked")]


def user_motion(dx, dy, then):
    """Moves the user's pointer by dx,dy through a virtual pointer, and returns what then() returns while that pointer is
    still there: Hyprland ends the lock of the user's pointer when a pointer device goes away, as wlrctl's does."""
    alice(f"{client_env} nohup hyprmasq-user-input motion {dx} {dy} 3000 > /tmp/hyprmasq-look-motion.log 2>&1 &")
    wait_for("the user's motion", lambda: "moved" in machine.succeed("cat /tmp/hyprmasq-look-motion.log"), timeout=10)
    time.sleep(0.3)
    result = then()
    machine.wait_until_succeeds("! pgrep -f '[h]yprmasq-user-input motion'", timeout=10)
    return result


def centre(address):
    c = next(c for c in clients() if c["address"] == address)
    return c["at"][0] + c["size"][0] // 2, c["at"][1] + c["size"][1] // 2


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

with subtest("a scheduled look turns while a scheduled key is held"):
    # As to walk and turn at once: W is down from 0 to 600 ms, and the look turns for 300 ms from 100 ms on.
    start = len(look_events("hm-look-free"))
    status, result = input_json(free_path, "move", 100, 100, "at", 0, "keydown", "w", "at", 100, "look", 120, 0, 300, "at", 600, "keyup", "w")
    assert status == 0 and result["done"] == 1 and result["timeline"] == {"total": 3, "done": 3, "failedIndex": None, "swallowed": 0, "skipped": 0}, result
    events = look_events("hm-look-free", start)
    keys = [i for i, e in enumerate(events) if e.startswith("key ")]
    turns = [i for i, e in enumerate(events) if e.startswith("relative ")]
    assert [events[i] for i in keys] == ["key 17 1", "key 17 0"], events
    # 300 ms in steps 10 ms apart are 31 steps, each of whole units.
    total, steps = turned(events)
    assert total == (120, 0) and len(steps) == 31 and all(dx == int(dx) for dx, _ in steps), steps
    assert keys[0] < turns[0] and turns[-1] < keys[1], events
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

with subtest("the user's switch to a window whose lock hyprmasq granted gives them the lock at their cursor"):
    owner, owner_path, _ = look_probe("hm-look-owner", "twins", 120)
    owner_twin = client("hm-look-owner-twin")["address"]
    dispatch(f'hl.dsp.window.move({{ window = "address:{owner_twin}", workspace = "121", follow = false }})')
    time.sleep(0.5)
    expected = snapshot()
    assert lease(owner, 30000, "hm-look-owner")["held"]
    start = len(look_events("hm-look-owner"))
    send(owner_path, "move", 100, 80, "look", 10, 0)
    events = look_events("hm-look-owner", start)
    assert without_motion(events)[:2] == ["pointer enter 100 80", "locked"] and turned(events)[0] == (10, 0), events
    # The user's cursor moves on after the grant, to where the window shows once they switch to it.
    (x, y), (width, height) = client("hm-look-owner")["at"], client("hm-look-owner")["size"]
    point = (x + width // 3, y + height // 3)
    dispatch(f"hl.dsp.cursor.move({{ x = {point[0]}, y = {point[1]} }})")
    wait_for("the user's cursor", lambda: cursor() == point, timeout=10)
    start = len(look_events("hm-look-owner"))
    focus_workspace(120)
    wait_for("the user's focus", lambda: snapshot() == (120, owner), timeout=10)
    # The app's pointers get a leave and the user's pointer an enter, which ends hyprmasq's lock, and Hyprland grants the
    # lock to the user's pointer, which holds still where it came. Away from the window, Hyprland ends it. Were Hyprland
    # to take hyprmasq's lock over while it is active instead, it would hold the pointer where the user's was when
    # hyprmasq granted it, which is elsewhere.

    def switch_away():
        held, events = cursor(), look_events("hm-look-owner", start)
        focus_workspace(4)
        wait_for("the lock's end", lambda: lock_events(look_events("hm-look-owner", start))[-1:] == ["unlocked"], timeout=10)
        return held, events

    held, events = user_motion(30, 20, switch_away)
    assert held == point and lock_events(events)[-1:] == ["locked"], (held, point, events)
    # The user's pointer moves.
    pointer_before = cursor()
    alice(f"{client_env} wlrctl pointer move 30 20")
    wait_for("the user's pointer", lambda: cursor() != pointer_before, timeout=10)
    alice(f"{client_env} wlrctl pointer move -30 -20")
    # The user's focus on the window ended its lease. A new one grants the lock again with the next input, and the
    # user's pointer stays free.
    assert window_state(owner)["lease"] is None and lease(owner, 30000, "hm-look-owner")["held"]
    start = len(look_events("hm-look-owner"))
    send(owner_path, "look", 5, 0)
    assert lock_events(look_events("hm-look-owner", start)) == ["locked"], look_events("hm-look-owner", start)
    pointer_before = cursor()
    alice(f"{client_env} wlrctl pointer move 30 20")
    wait_for("the user's pointer", lambda: cursor() != pointer_before, timeout=10)
    alice(f"{client_env} wlrctl pointer move -30 -20")
    assert snapshot() == expected

with subtest("the user's focus onto a window beside theirs whose lock hyprmasq granted gives them the lock where their cursor goes"):
    beside, beside_path, _ = look_probe("hm-look-beside", "boot", 124)
    expected = snapshot()
    user_window = expected[1]
    dispatch(f'hl.dsp.window.move({{ window = "address:{beside}", workspace = "4", follow = false }})')
    time.sleep(0.5)
    home = centre(user_window)
    dispatch(f"hl.dsp.cursor.move({{ x = {home[0]}, y = {home[1]} }})")
    wait_for("the user's cursor", lambda: cursor() == home, timeout=10)
    assert lease(beside, 30000, "hm-look-owner")["held"]
    start = len(look_events("hm-look-beside"))
    send(beside_path, "move", 40, 40, "look", 10, 0)
    assert without_motion(look_events("hm-look-beside", start))[:2] == ["pointer enter 40 40", "locked"], look_events("hm-look-beside", start)
    # A focus dispatch, as a keybind sends, gives the window the keyboard and warps the cursor onto it, where the lock
    # holds the user's pointer, not where it was when hyprmasq granted the lock, on the user's window.
    start = len(look_events("hm-look-beside"))
    dispatch(f'hl.dsp.focus({{ window = "address:{beside}" }})')
    wait_for("the user's focus", lambda: snapshot() == (4, beside), timeout=10)
    time.sleep(0.5)
    warped = cursor()
    assert warped != home, warped

    def focus_back():
        held, events = cursor(), look_events("hm-look-beside", start)
        dispatch(f'hl.dsp.focus({{ window = "address:{user_window}" }})')
        wait_for("the user's focus", lambda: snapshot() == expected, timeout=10)
        wait_for("the lock's end", lambda: lock_events(look_events("hm-look-beside", start))[-1:] == ["unlocked"], timeout=10)
        return held, events

    held, events = user_motion(30, 20, focus_back)
    assert held == warped and lock_events(events)[-1:] == ["locked"], (held, warped, events)
    # Back on the user's window, the user's pointer moves.
    pointer_before = cursor()
    alice(f"{client_env} wlrctl pointer move 30 20")
    wait_for("the user's pointer", lambda: cursor() != pointer_before, timeout=10)
    alice(f"{client_env} wlrctl pointer move -30 -20")
    assert json.loads(hypr(f"-j hyprmasq lease {beside} release"))["released"] in (True, False)
    dispatch(f'hl.dsp.window.move({{ window = "address:{beside}", workspace = "124", follow = false }})')
    focus_workspace(4)
    assert snapshot() == expected

with subtest("the user's focus on another window of the connection ends a lock that hyprmasq granted"):
    start = len(look_events("hm-look-owner"))
    focus_workspace(121)
    wait_for("the user's focus", lambda: snapshot() == (121, owner_twin), timeout=10)
    wait_for("the lock's end", lambda: "unlocked" in look_events("hm-look-owner", start), timeout=10)
    pointer_before = cursor()
    alice(f"{client_env} wlrctl pointer move 30 20")
    wait_for("the user's pointer", lambda: cursor() != pointer_before, timeout=10)
    alice(f"{client_env} wlrctl pointer move -30 -20")
    # While the user is on the connection, the lock is not granted again, and the focus has ended the lease.
    time.sleep(0.5)
    events = look_events("hm-look-owner", start)
    assert "locked" not in events[events.index("unlocked"):], events
    assert window_state(owner)["lease"] is None and window_state(owner)["pointer"]["lock"] == "locked"
    focus_workspace(4)

with subtest("a window whose connection has the user's pointer gets no lock, and its pointer holds still for a look"):
    shared, shared_path, _ = look_probe("hm-look-shared", "twins", 122)
    shared_twin = client("hm-look-shared-twin")["address"]
    expected = snapshot()
    # The twin is the user's, beside their window, with their pointer but not their keyboard, as the pointer focus
    # follows the cursor alone with follow_mouse = 2.
    dispatch(f'hl.dsp.window.move({{ window = "address:{shared_twin}", workspace = "4", follow = false }})')
    hypr("eval " + shlex.quote("hl.config({ input = { follow_mouse = 2 } })"))
    start = len(look_events("hm-look-shared"))
    (x, y), (width, height) = client("hm-look-shared-twin")["at"], client("hm-look-shared-twin")["size"]
    dispatch(f"hl.dsp.cursor.move({{ x = {x + width // 2}, y = {y + height // 2} }})")
    wait_for("the user's pointer on the twin", lambda: "pointer enter twin" in look_events("hm-look-shared", start), timeout=10)
    time.sleep(0.5)
    pointer_before = cursor()
    shared_state = window_state(shared)
    assert not shared_state["capabilities"]["hold"] and shared_state["pointer"]["lock"] == "locked", shared_state
    start = len(look_events("hm-look-shared"))
    send(shared_path, "move", 50, 60, "look", 30, 0, "none")
    events = look_events("hm-look-shared", start)
    # The lock that the app asked for holds the window's pointer still without being granted: the move goes nowhere,
    # the look arrives as relative motion alone, and the pointer goes back to the twin.
    assert "locked" not in events and "pointer enter 50 60" not in events and pointed(events) == [], events
    assert turned(events)[0] == (30, 0) and events[-1] == "pointer enter twin", events
    assert cursor() == pointer_before and snapshot() == expected
    hypr("eval " + shlex.quote("hl.config({ input = { follow_mouse = 0 } })"))
    dispatch(f'hl.dsp.window.move({{ window = "address:{shared_twin}", workspace = "123", follow = false }})')
    focus_workspace(4)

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

with subtest("act gives a game that keeps drawing a short time to answer, and its menu the usual wait"):
    # look-probe's game mode has the pointer locked from its start and draws all of itself anew at every frame callback,
    # as a game does. The plugin takes such frames for an animation only once a second has passed since the input, so
    # the first wait takes that long, and tells the server that the window redraws whole.
    game, game_path, _ = look_probe("hm-look-game", "game", 125)
    expected = snapshot()
    first = looker.call("act", {"window": game, "actions": [["key", "w"]]})
    machine.log(f"look: the first key in a game: {first}")
    assert not first.is_error and first.data["pointer"] == "locked" and first.data["wait"]["ended"] == "quiet" and first.data["wait"]["elapsed_ms"] >= 1000, first
    assert [(a["x"], a["y"], a["width"], a["height"]) for a in first.data["wait"]["animated"]] == [(0, 0, first.data["shot"]["width"], first.data["shot"]["height"])], first
    # From then on input gets 150 ms, in which the window has to draw at least 3 frames. A loaded machine can leave it
    # fewer, which gets the usual wait, so one of three steps has to take the short one.
    for attempt in range(3):
        step = looker.call("act", {"window": game, "actions": [["key", "w"]]})
        machine.log(f"look: a step in a game: {step}")
        assert not step.is_error and step.data["pointer"] == "locked" and step.data["actions"]["delivery"] == "complete", step
        if step.data["wait"]["ended"] == "steady":
            break
    assert step.data["wait"]["ended"] == "steady" and step.data["wait"]["summary"] == "drawing" and 140 <= step.data["wait"]["elapsed_ms"] < 500, step
    assert step.data["wait"]["commits"] >= 3 and " · keeps drawing · " in step.text, step
    assert re.fullmatch(r"\d+% of the window keeps changing", step.data["shot"]["full_shot"]) and len(step.images) == 1, step
    assert look_events("hm-look-game")[-2:] == ["key 17 1", "key 17 0"], look_events("hm-look-game")
    # Escape makes the game let the pointer go, as for its menu, which gets the usual wait to draw.
    menu = looker.call("act", {"window": game, "actions": [["key", "esc"]]})
    machine.log(f"look: escape in a game: {menu}")
    assert not menu.is_error and "pointer" not in menu.data and menu.data["wait"]["ended"] == "quiet", menu
    assert "lock destroyed" in look_events("hm-look-game"), look_events("hm-look-game")
    assert looker.call("release", {"window": game}).data["released"]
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
