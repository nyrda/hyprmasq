# Emulated input in the window that the user has in front of them, which their pointer rests on. It has the connection's
# keyboard and pointer on loan, and holds a button or a key there only while the user leaves both alone.


def aw_window(command, title, workspace, options=""):
    """A window alone and focused on workspace, in front of the user, whose pointer rests in its middle: its address, the
    socket's path, its top left corner and its size."""
    focus_workspace(workspace)
    spawn(command, title)
    wait_for(title, lambda: client(title) is not None)
    window = client(title)
    dispatch(f'hl.dsp.focus({{ window = "address:{window["address"]}" }})')
    wait_for("the window's focus", lambda: snapshot() == (workspace, window["address"]))
    path = open_socket(window["address"])
    time.sleep(0.5)
    window = client(title)
    (x, y), (width, height) = window["at"], window["size"]
    dispatch(f"hl.dsp.cursor.move({{ x = {x + width // 2}, y = {y + height // 2} }})")
    return window["address"], path, (x, y), (width, height)


def aw_rest(address):
    """Waits until the user has left the window alone for long enough."""
    wait_for("the user at rest", lambda: window_state(address)["capabilities"]["hold"], timeout=10)


def aw_user(command):
    """The user's own pointer."""
    alice(f"{client_env} wlrctl pointer {command}")


def aw_events(log, start=0):
    return [e for _, e in probe_events(log, start)]


def aw_close(title):
    dispatch(f'hl.dsp.window.close({{ window = "title:^{title}$" }})')
    wait_for(f"{title} closed", lambda: client(title) is None)


# A stroke of 4 s from 20,20 to the right, one pixel at a time.
aw_stroke = ["move", 20, 20, "down", "left"]
for aw_x in range(21, 101):
    aw_stroke += ["move", aw_x, 20, "sleep", 50]
aw_stroke += ["up", "left"]


def aw_plain(events, *leave_out):
    """The events without those that start so, and without the modifiers that come with each frame of the agent's pointer
    and go back to the user's after it."""
    return [e for e in events if not e.startswith(("modifiers ", *leave_out))]


with subtest("a path with a button draws a whole stroke in the active window while the user leaves it alone"):
    # The user's pointer rests on the window, which is no use of it.
    aw, aw_path, (aw_left, aw_top), (aw_width, aw_height) = aw_window("hyprmasq-focus-probe focus hm-aw", "hm-aw", 130)
    aw_rest(aw)
    state = window_state(aw)["capabilities"]
    assert state["hold"] and state["shared"] and state["holdBlocked"] is None and not state["lease"], state
    pointer = cursor()
    start = len(probe_events("hm-aw"))
    status, result = input_json(aw_path, "path", 2, 20, 20, 220, 120)
    assert status == 0 and result["delivery"] == "complete", result
    wait_for("the user's pointer back", lambda: aw_plain(aw_events("hm-aw", start))[-1] == "pointer enter hm-aw", timeout=10)
    events = aw_events("hm-aw", start)
    press, release = events.index("button hm-aw 1"), events.index("button hm-aw 0")
    stroke = [tuple(map(float, e.split()[2:])) for e in events[press:release] if e.startswith("motion ")]
    assert len(stroke) >= 10 and stroke == sorted(stroke) and stroke[-1] == (220, 120), events
    # The pointer stays through the stroke, and goes back to the user once it has ended.
    assert aw_plain(events[press:], "motion ") == ["button hm-aw 1", "button hm-aw 0", "pointer leave hm-aw", "pointer enter hm-aw"], events
    assert not any(e.startswith("keyboard ") for e in events), events
    assert cursor() == pointer and snapshot() == (130, aw) and window_state(aw)["lastPause"] is None
    # So does one with a modifier, and a click with one.
    for action in [("path", 2, 20, 20, 120, 20, "left", "shift"), ("move", 30, 30, "click", "left", 1, "shift")]:
        start = len(probe_events("hm-aw"))
        status, result = input_json(aw_path, *action)
        assert status == 0, result
        # The agent's Shift is held through the button's release, and its own comes after.
        wait_for("Shift up", lambda: "key hm-aw 42 0" in aw_events("hm-aw", start), timeout=10)
        time.sleep(0.5)
        events = aw_events("hm-aw", start)
        press, release = events.index("button hm-aw 1"), events.index("button hm-aw 0")
        assert [e for e in events[:press] if e.startswith("modifiers ")][-1] == "modifiers hm-aw 1", events
        assert not any(e.startswith(("modifiers ", "keyboard ", "pointer ")) for e in events[press:release]), events
        assert [e for e in events if e.startswith("modifiers ")][-1] == "modifiers hm-aw 0", events

with subtest("text and shortcuts in the active window come without a leave or enter of its keyboard"):
    # The window has the keyboard focus already. Apps take an enter for the window becoming active again: a field that
    # selects its text on focus, as LibreOffice Calc's Name Box, then replaced each typed character with the next.
    start = len(probe_events("hm-aw"))
    status, result = input_json(aw_path, "text", "aBc", "keys", "ctrl+a", "sleep", 500, "text", "d")
    assert status == 0 and result["delivery"] == "complete", result
    typed_keys = [letter_codes["a"], 42, letter_codes["b"], letter_codes["c"], 29, letter_codes["a"], letter_codes["d"]]
    wait_for("the agent's keys", lambda: keys_of(probe_events("hm-aw", start), "hm-aw") == typed_keys, timeout=10)
    # The user's key right after reaches the window without the agent's modifiers.
    sendkey("x")
    wait_for("the user's key", lambda: "key hm-aw 45 0" in aw_events("hm-aw", start), timeout=10)
    time.sleep(0.5)
    events = aw_events("hm-aw", start)
    assert not any(e.startswith("keyboard ") for e in events), events
    assert [e for e in events[: events.index("key hm-aw 45 1")] if e.startswith("modifiers ")][-1] == "modifiers hm-aw 0", events
    assert keys_of(probe_events("hm-aw", start), "hm-aw") == [*typed_keys, 45], events

with subtest("the user's motion, click, scroll or key in the middle of a stroke ends it first and arrives whole"):
    # What the user does reaches the window after the release of the agent's button, and the sender learns that its
    # stroke ended early.
    for what, arrived, lets_go in [
        (lambda: aw_user("move 30 20"), f"motion hm-aw {aw_width // 2 + 30} {aw_height // 2 + 20}", False),
        (lambda: aw_user("click left"), "button hm-aw 1", True),
        (lambda: aw_user("scroll 15 0"), "axis hm-aw", False),
        (lambda: sendkey("x"), f"key hm-aw {letter_codes['x']} 1", False),
        (lambda: sendkey("shift-x"), "modifiers hm-aw 1", False),
    ]:
        dispatch(f"hl.dsp.cursor.move({{ x = {pointer[0]}, y = {pointer[1]} }})")
        aw_rest(aw)
        start = len(probe_events("hm-aw"))
        run_input_background("hm-aw-stroke", aw_path, *aw_stroke)
        wait_for("the stroke", lambda: "motion hm-aw 35 20" in aw_events("hm-aw", start), timeout=10)
        what()
        status, result = input_result("hm-aw-stroke")
        assert status == 1 and result["error"]["code"] == "input_paused" and result["delivery"] == "partial", (arrived, result)
        assert window_state(aw)["lastPause"] == "user_input"
        time.sleep(0.5)
        events = aw_events("hm-aw", start)
        press, release = events.index("button hm-aw 1"), events.index("button hm-aw 0")
        after = events[release + 1 :]
        # The agent's pointer leaves, the user's comes back, and only then their input, of which nothing is lost. The
        # stroke does not go on.
        assert aw_plain(after)[:2] == ["pointer leave hm-aw", "pointer enter hm-aw"] and any(e.startswith(arrived) for e in after), (arrived, events)
        assert not any(e.startswith((arrived, "axis ", "key ")) for e in events[press:release] if not arrived.startswith("button")), (arrived, events)
        assert not any(e.startswith("motion hm-aw ") and e.endswith(" 20") for e in after), (arrived, events)
        if lets_go:
            assert after.count("button hm-aw 1") == 1 and after.count("button hm-aw 0") == 1, events
        if arrived.startswith(("key", "modifiers")):
            assert keys_of(probe_events("hm-aw", start), "hm-aw")[-1] == letter_codes["x"], events
        capabilities = window_state(aw)["capabilities"]
        assert snapshot() == (130, aw), (arrived, capabilities)

with subtest("the user's typing in the middle of a stroke with a modifier comes without it, and none of it is lost"):
    aw_rest(aw)
    start = len(probe_events("hm-aw"))
    run_input_background("hm-aw-stroke", aw_path, "keydown", "ctrl", *aw_stroke)
    wait_for("the stroke", lambda: "motion hm-aw 35 20" in aw_events("hm-aw", start), timeout=10)
    user_text = "asdfghjkl"
    send_chars(user_text, delay=0.04)
    status, result = input_result("hm-aw-stroke")
    assert status == 1 and result["error"]["code"] == "input_paused", result
    codes = [letter_codes[c] for c in user_text]
    wait_for("the user's keys", lambda: [k for k in keys_of(probe_events("hm-aw", start), "hm-aw") if k != 29] == codes, timeout=10)
    events = aw_events("hm-aw", start)
    first = events.index(f"key hm-aw {codes[0]} 1")
    assert events.index("button hm-aw 0") < first, events
    assert [e for e in events[:first] if e.startswith("modifiers ")][-1] == "modifiers hm-aw 0", events
    assert not any(e == "modifiers hm-aw 4" for e in events[first:]), events

with subtest("a key that is held in the active window lasts its time, and the user's typing ends it"):
    aw_rest(aw)
    start = len(probe_events("hm-aw"))
    status, result = input_json(aw_path, "hold", "right", 600)
    assert status == 0, result
    stamped = probe_events("hm-aw", start)
    down, up = (next(t for t, e in stamped if e == f"key hm-aw 106 {n}") for n in (1, 0))
    assert 580 <= up - down <= 700, stamped
    aw_rest(aw)
    start = len(probe_events("hm-aw"))
    run_input_background("hm-aw-hold", aw_path, "hold", "right", 4000, "hold", "left", 1000)
    wait_for("the held key", lambda: "key hm-aw 106 1" in aw_events("hm-aw", start), timeout=10)
    time.sleep(0.5)
    sendkey("x")
    status, result = input_result("hm-aw-hold")
    assert status == 1 and result["error"]["code"] == "input_paused" and result["done"] == 0 and result["delivery"] == "partial", result
    wait_for("the user's key", lambda: "key hm-aw 45 0" in aw_events("hm-aw", start), timeout=10)
    # The keyboard leaves and enters for the user, which lets the held key go.
    events = aw_events("hm-aw", start)
    held = events[events.index("key hm-aw 106 1") :]
    assert held.index("keyboard leave hm-aw") < held.index("key hm-aw 45 1") and "key hm-aw 105 1" not in held, events

with subtest("the user's motion ends a held key too, and a hold that is cut right after it began is told"):
    # With Ctrl held around a stroke, the keyboard is back with the user's modifiers before their motion arrives.
    aw_rest(aw)
    start = len(probe_events("hm-aw"))
    run_input_background("hm-aw-stroke", aw_path, "keydown", "ctrl", *aw_stroke)
    wait_for("the stroke", lambda: "motion hm-aw 35 20" in aw_events("hm-aw", start), timeout=10)
    aw_user("move 7 7")
    status, result = input_result("hm-aw-stroke")
    assert status == 1 and result["error"]["code"] == "input_paused", result
    events = aw_events("hm-aw", start)
    after = events[events.index("button hm-aw 0") + 1 :]
    moved = next(i for i, e in enumerate(after) if e.startswith("motion "))
    assert "keyboard enter hm-aw" in after[:moved] and [e for e in after[:moved] if e.startswith("modifiers ")][-1] == "modifiers hm-aw 0", events
    # Without a button.
    aw_rest(aw)
    start = len(probe_events("hm-aw"))
    run_input_background("hm-aw-hold", aw_path, "hold", "right", 4000)
    wait_for("the held key", lambda: "key hm-aw 106 1" in aw_events("hm-aw", start), timeout=10)
    time.sleep(0.3)
    aw_user("move -7 -7")
    status, result = input_result("hm-aw-hold")
    assert status == 1 and result["error"]["code"] == "input_paused" and window_state(aw)["lastPause"] == "user_input", result
    events = aw_events("hm-aw", start)
    held = events[events.index("key hm-aw 106 1") :]
    assert held.index("keyboard leave hm-aw") < next(i for i, e in enumerate(held) if e.startswith("motion ")), events
    # A Shift that is held as long as a click may need it says nothing yet, and stops its sender once it lasts longer.
    aw_rest(aw)
    start = len(probe_events("hm-aw"))
    run_input_background("hm-aw-hold", aw_path, "hold", "shift", 800)
    wait_for("the held Shift", lambda: "key hm-aw 42 1" in aw_events("hm-aw", start), timeout=10)
    sendkey("x")
    status, result = input_result("hm-aw-hold")
    assert status == 1 and result["error"]["code"] == "input_paused", (result, probe_events("hm-aw", start))

with subtest("a stroke is refused while the user is at work in the window, and state says why and when it goes again"):
    aw_rest(aw)
    sendkey("x")
    state = window_state(aw)["capabilities"]
    assert not state["hold"] and state["shared"] and state["holdBlocked"] == "user_input", state
    assert "hold=false" in hypr(f"hyprmasq state {aw}") and "shared=true hold_blocked=user_input" in hypr(f"hyprmasq state {aw}")
    # A sender that does not ask gets its press as a click, and is stopped at the first motion.
    start = len(probe_events("hm-aw"))
    aw_user("move 5 0")
    status, result = input_json(aw_path, "path", 2, 20, 20, 220, 120)
    assert status == 1 and result["error"]["code"] == "input_paused", result
    events = aw_events("hm-aw", start)
    assert events.count("button hm-aw 1") == events.count("button hm-aw 0") == 1 and "motion hm-aw 220 120" not in events, events
    # A click goes through as before.
    aw_user("move -5 0")
    time.sleep(0.6)
    status, result = input_json(aw_path, "move", 30, 30, "click")
    assert status == 0, result
    aw_rest(aw)
    # The option sets the time, and -1 keeps emulated input from holding anything there.
    hypr("eval " + shlex.quote("hl.config({ plugin = { hyprmasq = { hold_after_idle = -1 } } })"))
    assert window_state(aw)["capabilities"]["holdBlocked"] == "disabled"
    status, result = input_json(aw_path, "hold", "right", 1000)
    assert status == 1 and result["error"]["code"] == "input_paused" and window_state(aw)["lastPause"] == "hold_disabled", result
    time.sleep(0.6)
    status, result = input_json(aw_path, "keys", "ctrl+l", "text", "abc")
    assert status == 0, result
    hypr("eval " + shlex.quote("hl.config({ plugin = { hyprmasq = { hold_after_idle = 0 } } })"))
    sendkey("x")
    time.sleep(0.2)
    assert window_state(aw)["capabilities"]["hold"]
    hypr("eval " + shlex.quote("hl.config({ plugin = { hyprmasq = { hold_after_idle = 500 } } })"))

with subtest("a window that opens beside a stroke does not pull it to the user's pointer"):
    # Hyprland looks for what is under the pointer then, and sends the window motion to where the user's pointer is.
    aw_rest(aw)
    float_window(aw, 20, 20, 300, 250)
    centre = (170, 145)
    dispatch(f"hl.dsp.cursor.move({{ x = {centre[0]}, y = {centre[1]} }})")
    aw_rest(aw)
    start = len(probe_events("hm-aw"))
    run_input_background("hm-aw-stroke", aw_path, *aw_stroke)
    wait_for("the stroke", lambda: "motion hm-aw 30 20" in aw_events("hm-aw", start), timeout=10)
    beside = foot("hm-aw-beside", options="-W 20x5")
    dispatch('hl.dsp.window.close({ window = "title:^hm-aw-beside$" })')
    wait_for("the other window closed", lambda: client("hm-aw-beside") is None)
    status, result = input_result("hm-aw-stroke")
    events = aw_events("hm-aw", start)
    stroke = events[events.index("button hm-aw 1") : events.index("button hm-aw 0")]
    assert not any(e.startswith("motion ") and not e.endswith(" 20") for e in stroke), events
    machine.log(f"active-window: a stroke beside a window that opens: {status} {result}")
    aw_close("hm-aw")

with subtest("a drag-and-drop that a stroke starts in the active window runs privately, and the user's motion cancels it"):
    # Hyprland would run it with the user's pointer, which it then keeps until they click.
    for take in [False, True]:
        dnd, dnd_path, _, _ = aw_window("hyprmasq-dnd-probe hm-aw-dnd", "hm-aw-dnd", 131)
        aw_rest(dnd)
        assert window_state(dnd)["capabilities"]["privateDnd"]
        pointer = cursor()
        start = len(probe_events("hm-aw-dnd"))
        run_input_background("hm-aw-drag", dnd_path, *dnd_steps(dnd, "move", 50, 100, "down", "left", "move", 90, 100, "move", 150, 100, "move", 250, 100,
                                                                "move", 300, 100, "sleep", 1500, "move", 310, 100, "up", "left"))
        wait_for("the drag", lambda: "drag enter sub" in " ".join(aw_events("hm-aw-dnd", start)), timeout=20)
        if take:
            aw_user("move 7 0")
        status, result = input_result("hm-aw-drag")
        drag = window_state(dnd)["drag"]
        events = aw_events("hm-aw-dnd", start)
        if take:
            assert status == 1 and result["error"]["code"] == "input_paused", (result, events)
            assert drag["phase"] == "cancelled" and drag["reason"] == "user_input" and "source cancelled" in events and "drag drop" not in events, (drag, events)
            assert "pointer enter hm-aw-dnd" in " ".join(events[events.index("source cancelled") :]), events
        else:
            assert status == 0, (result, events)
            wait_for("the drop's data", lambda: "source finished" in aw_events("hm-aw-dnd", start), timeout=10)
            assert window_state(dnd)["drag"]["phase"] == "finished" and cursor() == pointer, window_state(dnd)["drag"]
        # The user's pointer has no drag on it: their click reaches the window.
        start = len(probe_events("hm-aw-dnd"))
        aw_user("click right")
        wait_for("the user's click", lambda: "button 273 0" in aw_events("hm-aw-dnd", start), timeout=10)
        close_probe(dnd)

with subtest("a slider is dragged in the active window in Qt 6, GTK 3 and Tk on X11"):
    for kit, env in [("qt", client_env), ("gtk", f"{client_env} GDK_BACKEND=wayland"), ("tk", x_env)]:
        title = f"hm-aw-{kit}"
        slider, slider_path, _, (width, height) = aw_window(f"env {env} hyprmasq-slider-probe {kit} {title}", title, 132)
        machine.wait_until_succeeds(f"grep -q ready /tmp/hyprmasq-{title}.log", timeout=30)
        aw_rest(slider)
        shot(slider, title)
        # The handle is at the left end: about halfway down, below its value in GTK, and at the top in Tk.
        for y in [31] if kit == "tk" else [height // 2 + offset for offset in (0, 10, 20, 30)]:
            start = len(probe_events(title))
            status, result = input_json(slider_path, "path", 2, 14, y, width - 60, y)
            assert status == 0, (kit, result)
            time.sleep(0.3)
            values = [int(e.split()[1]) for e in aw_events(title, start) if e.startswith("slider ")]
            if len(values) >= 5:
                break
        assert len(values) >= 5 and values == sorted(values) and values[-1] > 600, (kit, values)
        # The user's motion in the middle of a drag leaves the slider where it was.
        aw_rest(slider)
        start = len(probe_events(title))
        steps = [word for x in range(width - 60, 60, -4) for word in ("move", x, y, "sleep", 40)]
        run_input_background("hm-aw-slider", slider_path, "move", width - 60, y, "down", "left", *steps, "up", "left")
        wait_for("the slider's motion", lambda: len(aw_events(title, start)) >= 5, timeout=10)
        aw_user("move 3 3")
        status, result = input_result("hm-aw-slider")
        assert status == 1 and result["error"]["code"] == "input_paused", (kit, result)
        time.sleep(0.3)
        left_at = aw_events(title)[-1]
        aw_user("move 40 0")
        time.sleep(0.3)
        assert aw_events(title)[-1] == left_at and int(left_at.split()[1]) > 100, (kit, aw_events(title, start))
        # A held key steps the slider once, and then at the rate at which the toolkit, or the X server for Tk, repeats it.
        aw_rest(slider)
        start = len(probe_events(title))
        status, result = input_json(slider_path, "hold", "left", 1500)
        assert status == 0, (kit, result)
        time.sleep(0.5)
        steps = [int(e.split()[1]) for e in aw_events(title, start) if e.startswith("slider ")]
        assert 10 <= len(steps) <= 40 and steps == sorted(steps, reverse=True), (kit, steps)
        aw_close(title)

with subtest("text is selected with the pointer in the active window"):
    foot_command = "foot -T hm-aw-text -o colors-dark.selection-background=ff0000 -o colors-dark.selection-foreground=ff0000 sh -c 'yes hyprmasq | head -60; sleep 600'"
    text, text_path, _, (width, height) = aw_window(foot_command, "hm-aw-text", 133)
    aw_rest(text)
    status, result = input_json(text_path, "path", 2, 20, 100, width - 20, 200)
    assert status == 0, result
    time.sleep(0.5)
    image, _ = shot(text, "aw-text")
    red = count_pixels(image, (0, 90, 200, 210), "r > 200 and g < 60 and b < 60")
    assert red > 200, red
    aw_close("hm-aw-text")

with subtest("a stroke beside the user's window of the same app ends with their typing, and with the window it is in"):
    mine, _, _, _ = aw_window("hyprmasq-focus-probe focus hm-aw-mine hm-aw-agents", "hm-aw-mine", 135)
    wait_for("the agent's window", lambda: client("hm-aw-agents") is not None)
    dispatch('hl.dsp.window.move({ window = "title:^hm-aw-agents$", workspace = "136", follow = false })')
    dispatch(f'hl.dsp.focus({{ window = "address:{mine}" }})')
    wait_for("the user's window", lambda: snapshot() == (135, mine) and client("hm-aw-mine")["size"][0] > 600)
    dispatch("hl.dsp.cursor.move({ x = 300, y = 200 })")
    agents = client("hm-aw-agents")["address"]
    agents_path = open_socket(agents)
    aw_rest(agents)
    assert window_state(agents)["capabilities"]["shared"]
    start = len(probe_events("hm-aw-mine"))
    run_input_background("hm-aw-stroke", agents_path, *aw_stroke)
    wait_for("the stroke", lambda: "motion hm-aw-agents 35 20" in aw_events("hm-aw-mine", start), timeout=10)
    sendkey("x")
    status, result = input_result("hm-aw-stroke")
    assert status == 1 and result["error"]["code"] == "input_paused", result
    wait_for("the user's key", lambda: "key hm-aw-mine 45 0" in aw_events("hm-aw-mine", start), timeout=10)
    events = aw_events("hm-aw-mine", start)
    after = aw_plain(events[events.index("button hm-aw-agents 0") + 1 :])
    assert after == ["pointer leave hm-aw-agents", "pointer enter hm-aw-mine", "key hm-aw-mine 45 1", "key hm-aw-mine 45 0"], events
    assert keys_of(probe_events("hm-aw-mine", start), "hm-aw-agents") == [], events
    aw_close("hm-aw-mine")
    # The agent's window closes with the connection's pointer on it, which goes back to the user's. The opener mode opens
    # a window that can close alone.
    mine, _, _, _ = aw_window("hyprmasq-focus-probe opener hm-aw-opener", "hm-aw-opener", 135)
    sendkey("n")
    wait_for("the opened window", lambda: len([c for c in clients() if c["title"].startswith("hm-aw-opener-")]) == 1, timeout=10)
    opened = next(c for c in clients() if c["title"].startswith("hm-aw-opener-"))
    agents, name = opened["address"], opened["title"]
    dispatch(f'hl.dsp.window.move({{ window = "address:{agents}", workspace = "136", follow = false }})')
    dispatch(f'hl.dsp.focus({{ window = "address:{mine}" }})')
    wait_for("the user's window", lambda: snapshot() == (135, mine))
    aw_user("move 1 1")
    agents_path = open_socket(agents)
    aw_rest(agents)
    assert window_state(agents)["capabilities"]["shared"]
    start = len(probe_events("hm-aw-opener"))
    run_input_background("hm-aw-stroke", agents_path, *aw_stroke)
    wait_for("the stroke", lambda: f"motion {name} 35 20" in aw_events("hm-aw-opener", start), timeout=10)
    dispatch(f'hl.dsp.window.close({{ window = "address:{agents}" }})')
    wait_for("the agent's window closed", lambda: client(name) is None)
    input_result("hm-aw-stroke")
    start = len(probe_events("hm-aw-opener"))
    aw_user("move 10 10")
    time.sleep(0.5)
    events = aw_events("hm-aw-opener")
    assert any(e.startswith("motion hm-aw-opener ") for e in events[start:]), events[-30:]
    aw_close("hm-aw-opener")

with subtest("the user's pointer on another app does not disturb a stroke in the active window"):
    aw, aw_path, _, _ = aw_window("hyprmasq-focus-probe focus hm-aw", "hm-aw", 137)
    float_window(aw, 10, 10, 300, 250)
    other = foot("hm-aw-other")
    float_window(other, 340, 10, 250, 200)
    dispatch(f'hl.dsp.focus({{ window = "address:{aw}" }})')
    wait_for("the probe's focus", lambda: snapshot() == (137, aw))
    # The test's Hyprland leaves the pointer focus with the active window, unless it follows the cursor alone.
    hypr("eval " + shlex.quote("hl.config({ input = { follow_mouse = 2 } })"))
    aw_user("move 1 0")
    dispatch("hl.dsp.cursor.move({ x = 450, y = 100 })")
    aw_user("move 1 0")
    aw_rest(aw)
    start = len(probe_events("hm-aw"))
    run_input_background("hm-aw-stroke", aw_path, *aw_stroke)
    wait_for("the stroke", lambda: "motion hm-aw 35 20" in aw_events("hm-aw", start), timeout=10)
    aw_user("move 0 300")
    aw_user("move 0 -300")
    status, result = input_result("hm-aw-stroke")
    events = aw_events("hm-aw", start)
    assert status == 0, (result, events)
    stroke = events[events.index("button hm-aw 1") : events.index("button hm-aw 0")]
    assert "motion hm-aw 100 20" in stroke and not any(e.startswith("pointer ") for e in stroke), events
    # Nothing is held there with the option at -1 either, where only the keyboard is shared.
    hypr("eval " + shlex.quote("hl.config({ plugin = { hyprmasq = { hold_after_idle = -1 } } })"))
    status, result = input_json(aw_path, *aw_stroke)
    assert status == 1 and result["error"]["code"] == "input_paused" and window_state(aw)["lastPause"] == "hold_disabled", result
    hypr("eval " + shlex.quote("hl.config({ plugin = { hyprmasq = { hold_after_idle = 500 } } })"))
    # The other way round, with the user's keyboard in the foot and their pointer on the probe: their scroll comes
    # without the Ctrl that the agent holds.
    dispatch(f'hl.dsp.focus({{ window = "address:{other}" }})')
    wait_for("the foot's focus", lambda: snapshot() == (137, other))
    dispatch("hl.dsp.cursor.move({ x = 150, y = 100 })")
    aw_user("move 1 0")
    aw_rest(aw)
    assert window_state(aw)["capabilities"]["shared"]
    start = len(probe_events("hm-aw"))
    run_input_background("hm-aw-hold", aw_path, "hold", "ctrl", 4000)
    wait_for("the held Ctrl", lambda: "modifiers hm-aw 4" in aw_events("hm-aw", start), timeout=10)
    time.sleep(0.3)
    aw_user("scroll 15 0")
    status, result = input_result("hm-aw-hold")
    assert status == 1 and result["error"]["code"] == "input_paused", result
    events = aw_events("hm-aw", start)
    scrolled = next(i for i, e in enumerate(events) if e.startswith("axis "))
    assert "key hm-aw 29 0" in events[:scrolled] or "keyboard leave hm-aw" in events[:scrolled], events
    hypr("eval " + shlex.quote("hl.config({ input = { follow_mouse = 0 } })"))
    aw_close("hm-aw-other")
    aw_close("hm-aw")

with subtest("act draws a stroke in the active window, waits for the user to pause, and says when they ended it"):
    painter = Mcp("aw")
    painter.initialize()
    # The probe draws nothing for its input, so the calls wait for no redraw.
    aw_still = {"expect_change": False}
    aw, aw_path, _, _ = aw_window("hyprmasq-focus-probe focus hm-aw", "hm-aw", 134)
    aw_shot = painter.call("screenshot", {"window": aw}).data["shot"]["id"]
    aw_rest(aw)
    # The user stops typing as the call begins. It waits half a second for them, and then draws.
    start = len(probe_events("hm-aw"))
    sendkey("x")
    wait_for("the user's key", lambda: "key hm-aw 45 0" in aw_events("hm-aw", start), timeout=10)
    drawn = painter.call("act", {"window": aw, "shot": aw_shot, "actions": [["path", [[20, 20], [220, 20], [220, 120]]]], "wait": aw_still})
    assert not drawn.is_error and drawn.data["actions"]["delivery"] == "complete", drawn
    events = aw_events("hm-aw", start)
    press, release = events.index("button hm-aw 1"), events.index("button hm-aw 0")
    assert "motion hm-aw 220 20" in events[press:release] and "motion hm-aw 220 120" in events[press:release], events
    # They move their mouse in the middle of the next.
    start = len(probe_events("hm-aw"))
    zigzag = [[20 + 200 * (n % 2), 20 + 5 * n] for n in range(24)]
    call = painter.start("act", {"window": aw, "shot": aw_shot, "actions": [["path", zigzag], [30, 30]], "wait": aw_still})
    wait_for("the stroke", lambda: aw_events("hm-aw", start).count("button hm-aw 1") == 1 and len(aw_events("hm-aw", start)) > 40, timeout=10)
    aw_user("move 5 5")
    ended = painter.result(call)
    failure(ended, "input_paused")
    actions = ended.data["actions"]
    assert actions["delivery"] == "partial" and actions["done"] == 0 and actions["failed_index"] == 0, ended
    assert "the user moved the pointer, clicked, scrolled, touched or typed in this window or another of its app" in ended.text, ended
    assert "a stroke ends where it was" in ended.data["hint"], ended
    # One who goes on working keeps the call from sending anything, while a click still goes through.
    start = len(probe_events("hm-aw"))
    sendkey("x")
    call = painter.start("act", {"window": aw, "shot": aw_shot, "actions": [["path", [[20, 20], [220, 20]]]], "wait": aw_still})
    for _ in range(20):
        sendkey("x")
        time.sleep(0.2)
    refused_act = painter.result(call)
    refused(refused_act, "unsupported")
    assert refused_act.data["hint"].startswith("The user is using this window, or another window of its app"), refused_act
    sendkey("x")
    assert "in use by the user" in listed(painter, aw)[1], listed(painter, aw)
    clicked = painter.call("act", {"window": aw, "shot": aw_shot, "actions": [[30, 30]], "wait": aw_still})
    assert not clicked.is_error and aw_events("hm-aw", start).count("button hm-aw 1") == 1, clicked
    painter.stop()
    aw_close("hm-aw")
    focus_workspace(4)
