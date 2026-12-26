def scr_covers(shot, x, y):
    """Whether a zoom of a changes shot shows the point x,y of the shot that the changes are measured from."""
    return any(r["x"] <= x < r["x"] + r["width"] and r["y"] <= y < r["y"] + r["height"] for r in shot["changes"]["regions"])


def scr_overlaps(shot, box):
    """Whether a zoom of a changes shot shows part of the box x0, y0, x1, y1 of the shot it is measured from."""
    x0, y0, x1, y1 = box
    return any(r["x"] < x1 and x0 < r["x"] + r["width"] and r["y"] < y1 and y0 < r["y"] + r["height"] for r in shot["changes"]["regions"])


def scr_answers():
    """The answers that the questionnaire logged, as (number, value) pairs."""
    lines = machine.succeed("cat /tmp/hm-sc-form/events.jsonl 2>/dev/null || true").splitlines()
    return [(event["number"], event["value"]) for event in map(json.loads, lines)]


def scr_shot_of(address):
    return scr_agent.call("screenshot", {"window": address}).data["shot"]["id"]


def scr_hidden(command, log, title, workspace):
    """Starts a window on workspace, waits until it has drawn, and gives the user's foot the focus again."""
    focus_workspace(workspace)
    spawn(command, log)
    wait_for(title, lambda: client(title) is not None, timeout=120)
    address = client(title)["address"]
    wait_drawn(address, 500)
    focus_workspace(99)
    dispatch(f'hl.dsp.focus({{ window = "address:{scr_user}" }})')
    wait_for("the user's focus", lambda: snapshot() == (99, scr_user))
    return address


# The output is as large as a laptop's, as the form task's questionnaire needs, and the user works in a foot on the
# visible workspace.
output_mode(1280, 800)
focus_workspace(99)
scr_user = foot("hm-sc-user")
wait_drawn(scr_user, 500)
scr_agent = Mcp("scrolling")
scr_agent.initialize()

with subtest("a scroll that ends a batch comes after the changes of the input before it, in a reply of two parts"):
    machine.succeed("rm -rf /tmp/hm-sc-form")
    scr_launched = scr_agent.call("launch", {"command": ["hyprmasq-bench-form", "/tmp/hm-sc-form", "25"], "workspace": "hm-sc-form"})
    assert not scr_launched.is_error, scr_launched
    scr_form, scr_shot = scr_launched.data["window"]["window"], scr_launched.data["shot"]["id"]
    # A click on the margin beside the questions gives the window the emulated focus, as in the settle area.
    scr_focused = scr_agent.call("act", {"window": scr_form, "shot": scr_shot, "actions": [{"action": "click", "x": 100, "y": 400}]})
    assert scr_focused.data["actions"]["delivery"] == "complete", scr_focused
    scr_shot = scr_focused.data["shot"]["id"]
    time.sleep(1)
    # Amber ticked, and three notches over the margin, which scroll the page.
    scr_split = scr_agent.call(
        "act",
        {
            "window": scr_form,
            "shot": scr_shot,
            "actions": [{"action": "click", "x": 288, "y": 180}, {"action": "scroll", "x": 100, "y": 400, "dy": 3, "unit": "notch"}],
        },
    )
    machine.log(f"the questionnaire after a click and a scroll: {json.dumps(scr_split.data)}, answers {scr_answers()}")
    keep(scr_split, "sc-split")
    assert scr_split.data["actions"] == {"done": 2, "total": 2, "delivery": "complete"}, scr_split
    scr_first = scr_split.data["before_scroll"]
    assert scr_first["wait"]["ended"] == "quiet" and scr_first["wait"]["redraw_observed"], scr_split
    assert scr_first["shot"]["changes"]["base"] == scr_shot and scr_covers(scr_first["shot"], 288, 180), scr_split
    assert scr_split.data["wait"]["ended"] == "quiet" and scr_split.data["wait"]["redraw_observed"], scr_split
    scr_after = scr_split.data["shot"]
    assert scr_after["full_shot"] and (scr_after["width"], scr_after["height"]) == (1280, 800), scr_split
    assert re.fullmatch(
        rf"2/2 delivered · lease \d+ s\nbefore the scroll: redraw observed · .* · shot {scr_first['shot']['id']} = {scr_shot} \+ \d+ changes?\n((zoom .*|\d+ tiny changes? left out)\n)+"
        rf"after the scroll: redraw observed · .* · shot {scr_after['id']} 1280×800 \(full shot: \d+% changed since {scr_first['shot']['id']}\)",
        scr_split.data["summary"],
    ), scr_split
    assert len(scr_split.images) == len(scr_first["shot"]["changes"]["regions"]) + 1, scr_split
    assert (1, ["Amber"]) in scr_answers(), scr_split
    assert snapshot() == (99, scr_user), snapshot()
    assert scr_agent.call("close", {"window": scr_form}).data["closed"]

with subtest("a scroll after input that drew nothing or opened a window is held back"):
    # focus-probe draws nothing in answer to a click, and logs the scrolls it gets.
    scr_probe = scr_hidden("hyprmasq-focus-probe focus hm-sc-probe", "sc-probe", "hm-sc-probe", 100)
    scr_start = len(probe_events("sc-probe"))
    scr_held = scr_agent.call("act", {"window": scr_probe, "shot": scr_shot_of(scr_probe), "actions": [{"action": "click", "x": 50, "y": 50}, {"action": "scroll", "x": 50, "y": 50, "dy": 2}]})
    scr_reason = "the actions before it drew nothing, so they may have missed"
    assert scr_held.data["actions"] == {"done": 1, "total": 2, "delivery": "partial", "failed_index": 1, "held_back": scr_reason}, scr_held
    assert scr_held.data["summary"].startswith("1/2 delivered, scroll held back · no redraw"), scr_held
    assert scr_held.data["hint"].startswith(f"The scroll was not sent: {scr_reason}. The page has not moved"), scr_held
    assert "before_scroll" not in scr_held.data, scr_held
    time.sleep(0.5)
    scr_got = [e.split()[0] for _, e in probe_events("sc-probe", scr_start)]
    assert "button" in scr_got and "axis" not in scr_got, probe_events("sc-probe", scr_start)
    # The opener mode answers a right click with a dialog, and redraws in another color.
    scr_opener = scr_hidden("hyprmasq-focus-probe opener hm-sc-opener", "sc-opener", "hm-sc-opener", 101)
    scr_start = len(probe_events("sc-opener"))
    scr_opened = scr_agent.call(
        "act", {"window": scr_opener, "shot": scr_shot_of(scr_opener), "actions": [{"action": "click", "x": 50, "y": 50, "button": "right"}, {"action": "scroll", "x": 50, "y": 50, "dy": 2}]}
    )
    scr_dialog = scr_opened.data["new_windows"][0]["window"]
    assert scr_opened.data["actions"]["held_back"] == f"the actions before it opened window {scr_dialog}", scr_opened
    assert scr_opened.data["actions"]["done"] == 1 and scr_opened.data["actions"]["delivery"] == "partial", scr_opened
    time.sleep(0.5)
    assert "axis" not in [e.split()[0] for _, e in probe_events("sc-opener", scr_start)], probe_events("sc-opener", scr_start)
    assert snapshot() == (99, scr_user), snapshot()
    machine.succeed("pkill -f '^hyprmasq-focus-probe (focus|opener) hm-sc-'")
    wait_for("the probes closed", lambda: not any(c["title"].startswith(("hm-sc-probe", "hm-sc-opener")) for c in clients()))

with subtest("a dropdown under the pointer that takes the wheel shows as a change after the scroll"):
    # The Qt probe's dropdown, which a notch moves from Mercury to Venus.
    scr_qt = scr_hidden("hyprmasq-qt-probe hm-sc-qt", "sc-qt", "hm-sc-qt", 102)
    scr_shot = scr_shot_of(scr_qt)
    scr_start = len(probe_events("sc-qt"))
    scr_wheel = scr_agent.call(
        "act",
        {
            "window": scr_qt,
            "shot": scr_shot,
            "actions": [{"action": "click", "x": 40, "y": 35}, {"action": "scroll", "x": 120, "y": 185, "dy": 1, "unit": "notch"}],
        },
    )
    machine.log(f"the Qt probe after a click and a scroll over its dropdown: {scr_wheel.text}")
    assert scr_wheel.data["actions"]["delivery"] == "complete", scr_wheel
    wait_for("the box ticked and Venus chosen", lambda: {"checked 1", "choice Venus"} <= {e for _, e in probe_events("sc-qt", scr_start)}, timeout=5)
    scr_first = scr_wheel.data["before_scroll"]["shot"]
    # The boxes of the check box and the dropdown, in the probe's logical pixels.
    assert scr_overlaps(scr_first, (20, 20, 180, 50)) and not scr_overlaps(scr_first, (20, 170, 220, 200)), scr_wheel
    scr_after = scr_wheel.data["shot"]
    assert "full_shot" not in scr_after and scr_after["changes"]["base"] == scr_first["id"] and scr_overlaps(scr_after, (20, 170, 220, 200)), scr_wheel
    assert "a control under the pointer, such as a dropdown, took the wheel" in scr_wheel.data["hint"], scr_wheel
    machine.succeed(f"kill {client('hm-sc-qt')['pid']}")
    wait_for("the Qt probe closed", lambda: client("hm-sc-qt") is None)

with subtest("scrolls on X11 move GTK 3 and Chromium by every notch, and px scrolls move them"):

    def scr_gtk_positions():
        return [int(e.split()[1]) for _, e in probe_events("sc-gtk") if e.startswith("scroll ")]

    def scr_chromium_positions():
        lines = machine.succeed("cat /tmp/hyprmasq-sc-chromium.log").splitlines()
        return [int(line.split('"probe scroll ', 1)[1].split('"', 1)[0]) for line in lines if '"probe scroll ' in line]

    def scr_settled(positions):
        """Where the page rests once it has not moved for a second, or 0 if it never moved."""
        logged, since = len(positions()), time.monotonic()
        while time.monotonic() - since < 1:
            time.sleep(0.2)
            if len(positions()) != logged:
                logged, since = len(positions()), time.monotonic()
        return (positions() or [0])[-1]

    # One at a time: XWayland stacks the windows of all workspaces in one tree, and an X11 window over the point of the
    # scroll, which the restacking for each frame moves, starts every scroll anew.
    scr_probes = [
        (f"env {x_env} GDK_BACKEND=x11 hyprmasq-combo-probe --scroll hm-sc-gtk", "sc-gtk", "hm-sc-gtk", scr_gtk_positions,
         "pkill -f '[h]yprmasq-combo-probe.py --scroll hm-sc-gtk'"),
        (f"env {x_env} chromium --ozone-platform=x11 --user-data-dir=/tmp/hm-sc-chromium --no-first-run --no-default-browser-check "
         "--disable-gpu --enable-logging=stderr --app=file:///etc/hyprmasq-test/scroll.html", "sc-chromium", "hm-x-scroll", scr_chromium_positions,
         "pkill -f '[u]ser-data-dir=/tmp/hm-sc-chromium'"),
    ]
    # A notch moves GTK 3 by a step that its page's height gives, and Chromium by 120 pixels: the first scroll measures
    # it. Each scroll comes after motion, and one after a click, after which XWayland sends the scroll from another
    # device than the motion: GTK 3 and Chromium took the first notch of each such scroll for where to count from, and
    # a px scroll, a single event, moved nothing.
    for scr_command, scr_log, scr_title, scr_positions, scr_kill in scr_probes:
        scr_window = scr_hidden(scr_command, scr_log, scr_title, 103)
        if scr_log == "sc-chromium":
            machine.wait_until_succeeds("grep -q '\"probe ready\"' /tmp/hyprmasq-sc-chromium.log", timeout=60)
        scr_path = open_socket(scr_window)
        scr_total, scr_notch = 0, None
        for scr_actions, scr_notches in [
            (["move", 300, 400, "wheel", 0, 1], 1),
            (["move", 300, 400, "wheel", 0, 3], 3),
            (["move", 300, 400, "click", "wheel", 0, 2], 2),
        ]:
            send(scr_path, *scr_actions)
            scr_total += scr_notches
            scr_at = scr_settled(scr_positions)
            scr_notch = scr_notch or scr_at
            assert scr_notch > 0 and abs(scr_at - round(scr_total * scr_notch)) <= 3, (scr_title, scr_actions, scr_total, scr_notch, scr_positions())
        send(scr_path, "move", 300, 400, "scroll", 0, 50)
        assert scr_settled(scr_positions) > scr_at, (scr_title, scr_positions())
        assert snapshot() == (99, scr_user), snapshot()
        machine.succeed(scr_kill)
        wait_for(f"{scr_title} closed", lambda: client(scr_title) is None)

with subtest("ending an X11 wheel action or smooth scroll keeps its last scroll"):
    scr_window = scr_hidden(scr_probes[1][0], "sc-chromium", "hm-x-scroll", 103)
    machine.wait_until_succeeds("grep -q '\"probe ready\"' /tmp/hyprmasq-sc-chromium.log", timeout=60)
    scr_path = open_socket(scr_window)
    scr_at = 0
    # Sender exit leaves the pointer. XWayland can process that leave before the final queued scroll, routing
    # the last notch to the root window. Repeated short senders exercise that race, away from either page end.
    for scr_trial in range(48):
        scr_n = (1 if scr_trial % 2 else 7) * (1 if scr_at < 1000 else -1)
        send(scr_path, "move", 96, 400, "wheel", 0, scr_n)
        scr_after = scr_settled(scr_chromium_positions)
        assert scr_after == scr_at + 120 * scr_n, (scr_trial, scr_at, scr_n, scr_after)
        scr_at = scr_after
    # A smooth scroll is a single event at the end of its sender, which the leave can overtake as it can a last notch.
    for scr_trial in range(24):
        scr_down = scr_at < 3000
        send(scr_path, "move", 96, 400, "scroll", 0, 50 if scr_down else -50)
        scr_after = scr_settled(scr_chromium_positions)
        assert scr_after > scr_at if scr_down else scr_after < scr_at, (scr_trial, scr_at, scr_after)
        scr_at = scr_after
    assert snapshot() == (99, scr_user), snapshot()
    machine.succeed(scr_probes[1][4])
    wait_for("the repeated-scroll Chromium closed", lambda: client("hm-x-scroll") is None)

# The user's pointer focus follows their cursor alone, and their keyboard focus stays in the foot.
hypr("eval " + shlex.quote("hl.config({ input = { follow_mouse = 2 } })"))

with subtest("a scroll reaches a GTK window whose app has the user's pointer, at rest or in motion"):
    # The connection's pointer then enters the window for each notch and goes back. GDK hands on one thing of a wl_pointer
    # frame: a wheel in the frame of the enter was kept, and the page stood still while hyprmasq-input told of a delivery.

    def scr_wander():
        """The user's pointer in motion from now on, until scr_wandered."""
        machine.succeed("rm -f /tmp/hyprmasq-sc-wander.log")
        alice(f"{client_env} nohup hyprmasq-user-input wander 120000 > /tmp/hyprmasq-sc-wander.log 2>&1 &")
        machine.wait_until_succeeds("grep -q moved /tmp/hyprmasq-sc-wander.log", timeout=10)

    def scr_wandered():
        """Ends scr_wander, and returns how many motions the user made."""
        machine.succeed("pkill -TERM -f '^hyprmasq-user-input wander '")
        machine.wait_until_succeeds("grep -q moves /tmp/hyprmasq-sc-wander.log", timeout=30)
        return int(machine.succeed("grep moves /tmp/hyprmasq-sc-wander.log").split()[1])

    def scr_point_at(address):
        """The user's pointer rests in the middle of a window on the visible workspace, which it enters by a motion."""
        window = next(c for c in clients() if c["address"] == address)
        dispatch(f"hl.dsp.cursor.move({{ x = {window['at'][0] + window['size'][0] // 2}, y = {window['at'][1] + window['size'][1] // 2} }})")
        alice(f"{client_env} hyprmasq-user-input motion 1 0 200")
        time.sleep(0.5)

    def scr_moves(path, log, *scroll):
        """How far a scroll moves the probe's page."""
        positions = lambda: [int(e.split()[1]) for _, e in probe_events(log) if e.startswith("scroll ")]  # noqa: E731
        before = scr_settled(positions)
        send(path, "move", 150, 200, *scroll)
        return scr_settled(positions) - before

    # Smooth scrolls of one event each, which GTK lets glide on when their stop comes later than they do.
    scr_wheel, scr_smooth = ["wheel", 0, 3], ["scroll", 0, 20] * 3

    # In GTK 4, the user is in the app's other window.
    focus_workspace(103)
    spawn("env GDK_BACKEND=wayland hyprmasq-scroll-probe hm-sc-gtk4 --second hm-sc-gtk4-user", "sc-gtk4")
    wait_for("the GTK 4 probe", lambda: client("hm-sc-gtk4") and client("hm-sc-gtk4-user"), timeout=60)
    scr_window, scr_beside = client("hm-sc-gtk4")["address"], client("hm-sc-gtk4-user")["address"]
    dispatch(f'hl.dsp.window.move({{ window = "address:{scr_beside}", workspace = "99", follow = false }})')
    # It has the workspace to itself now, so its page has its height for good.
    wait_drawn(scr_window, 500)
    focus_workspace(99)
    wait_drawn(scr_beside, 500)
    dispatch(f'hl.dsp.focus({{ window = "address:{scr_user}" }})')
    scr_point_at(scr_user)
    assert not window_state(scr_window)["capabilities"]["shared"], window_state(scr_window)
    scr_path = open_socket(scr_window)
    scr_apart = [scr_moves(scr_path, "sc-gtk4", *scroll) for scroll in (scr_wheel, scr_smooth)]
    assert min(scr_apart) > 0, scr_apart
    scr_point_at(scr_beside)
    assert window_state(scr_window)["capabilities"]["shared"], window_state(scr_window)
    scr_rest = [scr_moves(scr_path, "sc-gtk4", *scroll) for scroll in (scr_wheel, scr_smooth)]
    scr_wander()
    scr_motion = [scr_moves(scr_path, "sc-gtk4", *scroll) for scroll in (scr_wheel, scr_smooth)]
    scr_wandered()
    machine.log(f"notches and smooth scrolls in GTK 4: {scr_apart} px with the user's pointer in another app, {scr_rest} beside it at rest, {scr_motion} in motion")
    # The probes log whole pixels of a position that has fractions.
    assert all(abs(a - b) <= 3 for got in (scr_rest, scr_motion) for a, b in zip(got, scr_apart)), (scr_apart, scr_rest, scr_motion)
    machine.succeed(f"kill {client('hm-sc-gtk4')['pid']}")
    wait_for("the GTK 4 probe closed", lambda: client("hm-sc-gtk4") is None)

    # In GTK 3, the user's pointer rests on the page itself.
    spawn("env GDK_BACKEND=wayland hyprmasq-combo-probe --scroll hm-sc-gtk3", "sc-gtk3")
    wait_for("the GTK 3 probe", lambda: client("hm-sc-gtk3") is not None, timeout=60)
    scr_window = client("hm-sc-gtk3")["address"]
    wait_drawn(scr_window, 500)
    scr_path = open_socket(scr_window)
    dispatch(f'hl.dsp.focus({{ window = "address:{scr_user}" }})')
    scr_point_at(scr_user)
    assert not window_state(scr_window)["capabilities"]["shared"], window_state(scr_window)
    scr_apart = [scr_moves(scr_path, "sc-gtk3", *scroll) for scroll in (scr_wheel, scr_smooth)]
    assert min(scr_apart) > 0, scr_apart
    scr_point_at(scr_window)
    assert window_state(scr_window)["capabilities"]["shared"], window_state(scr_window)
    scr_rest = [scr_moves(scr_path, "sc-gtk3", *scroll) for scroll in (scr_wheel, scr_smooth)]
    machine.log(f"notches and smooth scrolls in GTK 3: {scr_apart} px with the user's pointer in another app, {scr_rest} with it on the page")
    assert all(abs(a - b) <= 3 for a, b in zip(scr_rest, scr_apart)), (scr_apart, scr_rest)
    machine.succeed(f"kill {client('hm-sc-gtk3')['pid']}")
    wait_for("the GTK 3 probe closed", lambda: client("hm-sc-gtk3") is None)

with subtest("a scroll beside the user's moving pointer takes none of their motions"):
    focus_workspace(103)
    spawn("hyprmasq-focus-probe focus hm-sc-mine hm-sc-theirs", "sc-both")
    wait_for("both windows", lambda: client("hm-sc-mine") and client("hm-sc-theirs"))
    scr_window, scr_beside = client("hm-sc-mine")["address"], client("hm-sc-theirs")["address"]
    dispatch(f'hl.dsp.window.move({{ window = "address:{scr_beside}", workspace = "99", follow = false }})')
    focus_workspace(99)
    dispatch(f'hl.dsp.focus({{ window = "address:{scr_user}" }})')
    scr_point_at(scr_beside)
    scr_path = open_socket(scr_window)
    scr_start = len(probe_events("sc-both"))
    scr_wander()
    send(scr_path, "move", 50, 50, "wheel", 0, 20)
    scr_made = scr_wandered()
    scr_got = []

    def scr_logged():
        """True once the probe has logged all of both, and the pointer's return to the user's window after them."""
        scr_got[:] = [e for _, e in probe_events("sc-both", scr_start)]
        count = lambda start: sum(e.startswith(start) for e in scr_got)  # noqa: E731
        return count("motion hm-sc-theirs ") >= scr_made and count("axis hm-sc-mine 0 ") >= 20 and [e for e in scr_got if e.startswith("pointer ")][-1] == "pointer enter hm-sc-theirs"

    wait_for("the motions and notches in the probe's log", scr_logged)
    assert sum(e.startswith("motion hm-sc-theirs ") for e in scr_got) == scr_made, (scr_made, scr_got)
    assert sum(e.startswith("axis hm-sc-mine 0 ") for e in scr_got) == 20 and not any(e.startswith("axis hm-sc-theirs ") for e in scr_got), scr_got
    assert [e for e in scr_got if e.startswith("pointer ")][-1] == "pointer enter hm-sc-theirs", scr_got
    machine.succeed("pkill -f '[h]yprmasq-focus-probe focus hm-sc-mine'")
    wait_for("both windows closed", lambda: client("hm-sc-mine") is None and client("hm-sc-theirs") is None)
    assert snapshot() == (99, scr_user), snapshot()

hypr("eval " + shlex.quote("hl.config({ input = { follow_mouse = 0 } })"))
assert scr_agent.stop() == 0
machine.succeed(f"kill {next(c['pid'] for c in clients() if c['address'] == scr_user)}")
wait_for("hm-sc-user closed", lambda: client("hm-sc-user") is None)
output_mode(640, 480)
focus_workspace(4)
