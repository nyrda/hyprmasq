# Page movement is measured against ordinary toolkit lists and a browser page.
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


def scr_settled(positions):
    """Where the page rests once it has not moved for a second, or 0 if it never moved."""
    logged, since = len(positions()), time.monotonic()
    while time.monotonic() - since < 1:
        time.sleep(0.2)
        if len(positions()) != logged:
            logged, since = len(positions()), time.monotonic()
    return (positions() or [0])[-1]


def scr_page_window(toolkit, log):
    """The title and the command of a window with a long page of the toolkit."""
    title = "hm-x-scroll" if toolkit == "browser" else f"hm-{log}"
    if toolkit == "qt":
        return title, f"hyprmasq-qt-probe --scroll {title}"
    if toolkit == "gtk":
        return title, f"env GDK_BACKEND=wayland hyprmasq-combo-probe --scroll {title}"
    if toolkit == "gtk4":
        return title, f"env GDK_BACKEND=wayland hyprmasq-scroll-probe {title}"
    return title, (f"env {x_env} chromium --ozone-platform=x11 --user-data-dir=/tmp/hm-{log} "
                   "--no-first-run --no-default-browser-check --disable-gpu --enable-logging=stderr "
                   "--app=file:///etc/hyprmasq-test/scroll.html")


output_mode(1280, 800)
focus_workspace(99)
scr_user = foot("hm-pg-user")
wait_drawn(scr_user, 500)
scr_agent = Mcp("paging")
scr_agent.initialize()

with subtest("page scrolling keeps overlap on Qt, GTK and browser pages at different window heights"):
    for scr_width, scr_height in [(1280, 800), (800, 600)]:
        output_mode(scr_width, scr_height)
        for scr_toolkit in ["qt", "gtk", "gtk4", "browser"]:
            scr_log = f"page-{scr_toolkit}-{scr_height}"
            scr_title, scr_command = scr_page_window(scr_toolkit, scr_log)
            scr_address = scr_hidden(scr_command, scr_log, scr_title, 104)

            def scr_page_positions():
                if scr_toolkit == "browser":
                    lines = machine.succeed(f"cat /tmp/hyprmasq-{scr_log}.log").splitlines()
                    return [int(line.split('"probe scroll ', 1)[1].split('"', 1)[0])
                            for line in lines if '"probe scroll ' in line]
                return [int(e.split()[1]) for _, e in probe_events(scr_log) if e.startswith("scroll ")]

            scr_initial = scr_agent.call("screenshot", {"window": scr_address})
            keep(scr_initial, f"sc-{scr_log}-initial")
            scr_request = {"window": scr_address, "shot": scr_initial.data["shot"]["id"],
                           "next_page": {"x": 100, "y": scr_height // 2}}
            if scr_toolkit == "qt":
                # This check box stays above the scrolling viewport. Its new state
                # must appear before the page moves, in the same call.
                scr_request["actions"] = [{"action": "click", "x": 20, "y": 20}]
            elif scr_toolkit == "gtk4":
                scr_request["actions"] = [[20, 20], ["type", "verified edit"], ["key", "Tab"],
                                          ["move", 100, scr_height // 2]]
                del scr_request["window"]
            scr_page = scr_agent.call("act", scr_request)
            scr_edit, scr_origin = scr_page, 0
            keep(scr_page, f"sc-{scr_log}")
            if scr_toolkit == "gtk4" and scr_page.data.get("scroll", {}).get("ended") == "reference_changed":
                # Unknown redraws must stop the first request: the first two frames
                # of the scrollbar's fade are no animation yet. By the next request
                # the plugin knows the fade for one, and tells its frames from other
                # drawing.
                assert scr_page.data["scroll"]["notches"] == 1, scr_page
                assert "moved_px" not in scr_page.data["scroll"], scr_page
                scr_animation = scr_page.data["wait"].get("animated", [])
                assert scr_animation and all(box["x"] >= scr_width - 16 for box in scr_animation), scr_page
                scr_origin = scr_settled(scr_page_positions)
                scr_page = scr_agent.call("act", {"shot": scr_page.data["shot"]["id"],
                                                  "next_page": {"x": 100, "y": scr_height // 2}})
                keep(scr_page, f"sc-{scr_log}-known-animation")
            scr_true = scr_settled(scr_page_positions) - scr_origin
            machine.log(f"{scr_log}: true {scr_true}, result {json.dumps(scr_page.data)}")
            assert not scr_page.is_error and scr_page.data["scroll"]["ended"] == "page", scr_page
            scr_window_height = next(c["size"][1] for c in clients() if c["address"] == scr_address)
            assert scr_window_height * 0.5 < scr_true < scr_window_height, (scr_log, scr_true)
            assert scr_true < scr_page.data["scroll"]["viewport_px"] <= scr_window_height, scr_page
            assert abs(scr_true - scr_page.data["scroll"]["moved_px"]) <= 3, (scr_true, scr_page)
            assert "changes" not in scr_page.data["shot"], scr_page
            assert scr_page.data["wait"]["ended"] == "quiet", scr_page
            if scr_toolkit == "qt":
                scr_metrics = [e.split() for _, e in probe_events(scr_log) if e.startswith("scroll ")][-1]
                scr_viewport, scr_row_step = int(scr_metrics[2]), int(scr_metrics[4])
                # Blank space around the clipped labels need not change pixels.
                # The inferred moving band may omit up to one row of that space,
                # but must not overstate the viewport or lose the true overlap.
                scr_band = scr_page.data["scroll"]["viewport_px"]
                assert scr_viewport - scr_row_step <= scr_band <= scr_viewport + 3, (scr_metrics, scr_page)
                assert "checked 1" in [event for _, event in probe_events(scr_log)], scr_page
                assert scr_page.data["before_scroll"]["wait"]["ended"] == "quiet", scr_page
                assert len(scr_page.images) >= 2, scr_page
            elif scr_toolkit == "gtk4":
                assert "entry verified edit" in [event for _, event in probe_events(scr_log)], scr_edit
                assert scr_edit.data["before_scroll"]["wait"]["ended"] == "quiet", scr_edit
                assert len(scr_edit.images) >= 2, scr_edit
            scr_back = scr_agent.call("act", {"window": scr_address, "shot": scr_page.data["shot"]["id"],
                                               "next_page": {"x": 100, "y": scr_height // 2, "direction": "up"}})
            assert not scr_back.is_error and scr_settled(scr_page_positions) == scr_origin, scr_back
            assert abs(scr_back.data["scroll"]["moved_px"] + scr_true) <= 3, scr_back
            assert snapshot() == (99, scr_user), snapshot()
            machine.succeed(f"kill {client(scr_title)['pid']}")
            wait_for("the page probe closed", lambda: client(scr_title) is None)

with subtest("a page scroll goes on when its first view releases a frame that the hidden window held back"):
    # Some time after the input, the window gets no more frame callbacks, and what it draws then waits for the next. The
    # capture of the first view sends one. These pauses let that happen, each in its toolkit and size, in the VM and in
    # the container: without the wait before the first view, the scroll stops after one notch at reference_changed.
    for scr_toolkit, scr_width, scr_height, scr_pause in [("browser", 1280, 800, 0.5), ("gtk4", 800, 600, 3)]:
        output_mode(scr_width, scr_height)
        scr_log = f"held-{scr_toolkit}"
        scr_title, scr_command = scr_page_window(scr_toolkit, scr_log)
        scr_address = scr_hidden(scr_command, scr_log, scr_title, 104)
        scr_shot = scr_shot_of(scr_address)
        for scr_direction in ["down", "up", "down", "up"]:
            scr_page = scr_agent.call("act", {"window": scr_address, "shot": scr_shot,
                                               "next_page": {"x": 100, "y": scr_height // 2, "direction": scr_direction}})
            assert not scr_page.is_error and scr_page.data["scroll"]["ended"] == "page", (scr_log, scr_direction, scr_page)
            scr_shot = scr_page.data["shot"]["id"]
            time.sleep(scr_pause)
        machine.succeed(f"kill {client(scr_title)['pid']}")
        wait_for("the page probe closed", lambda: client(scr_title) is None)

with subtest("a page scroll stops when a control takes the wheel without claiming the page ended"):
    output_mode(1280, 800)
    scr_qt = scr_hidden("hyprmasq-qt-probe hm-page-control", "page-control", "hm-page-control", 104)
    scr_page = scr_agent.call("act", {"window": scr_qt, "shot": scr_shot_of(scr_qt),
                                       "next_page": {"x": 120, "y": 185}})
    assert not scr_page.is_error, scr_page
    assert scr_page.data["scroll"]["notches"] == 1 and scr_page.data["scroll"]["ended"] != "page", scr_page
    time.sleep(0.5)
    assert [event for _, event in probe_events("page-control") if event.startswith("choice ")] == ["choice Venus"], scr_page
    assert "at its end" not in scr_page.text, scr_page
    assert snapshot() == (99, scr_user), snapshot()
    machine.succeed(f"kill {client('hm-page-control')['pid']}")
    wait_for("the page control closed", lambda: client("hm-page-control") is None)



def scr_probe_scrolls(log):
    """The viewport positions and page sizes that a GTK 4 page probe logged."""
    return [[int(n) for n in e.split()[1:]] for _, e in probe_events(log) if e.startswith("scroll ")]


def scr_measured_page(page, log, origin):
    """Checks a page scroll of a GTK 4 page probe that ended at page against the probe's own position, from origin, and
    returns that position. An animation above the page must not make the view look taller than the page is."""
    assert not page.is_error and page.data["scroll"]["ended"] == "page", page
    position = scr_settled(lambda: [value for value, _ in scr_probe_scrolls(log)])
    moved, viewport = page.data["scroll"]["moved_px"], scr_probe_scrolls(log)[-1][1]
    assert abs(position - origin - moved) <= 3 and viewport * 0.5 < abs(moved) < viewport, (origin, position, viewport, page)
    assert abs(moved) < page.data["scroll"]["viewport_px"] <= viewport + 3, (viewport, page)
    return position


with subtest("a page scroll goes on while a caret blinks in a focused text field"):
    # The entry above the page keeps the keyboard focus, so its caret blinks, fading in and out, while the page scrolls.
    # A view of the hidden window sends it a frame callback, at which the caret draws its next step: right after the
    # view, before the input. Told from the counter alone, that stopped three of four page scrolls at reference_changed.
    # GTK stops the blinking ten seconds after the last key, so every other request types a letter before it scrolls.
    # One request may still stop: the first two frames of a fade are no animation yet, and the view that the scroll then
    # takes again shows the same only once the plugin has told the caret's box.
    output_mode(1280, 800)
    scr_caret = scr_hidden("env GDK_BACKEND=wayland hyprmasq-scroll-probe hm-page-caret", "page-caret", "hm-page-caret", 104)
    scr_page = scr_agent.call("act", {"shot": scr_shot_of(scr_caret), "actions": [[20, 20], ["type", "caret"]], "capture": "window"})
    assert not scr_page.is_error and "entry caret" in [event for _, event in probe_events("page-caret")], scr_page
    scr_origin, scr_stops = 0, 0
    for scr_step, scr_direction in enumerate(["down", "down", "up", "up", "down", "down", "up", "up"]):
        scr_request = {"shot": scr_page.data["shot"]["id"], "next_page": {"x": 100, "y": 400, "direction": scr_direction}}
        if scr_step % 2:
            scr_request["actions"] = [["type", "s"]]
        scr_page = scr_agent.call("act", scr_request)
        machine.log(f"page-caret {scr_direction}: {json.dumps(scr_page.data['scroll'])} {json.dumps(scr_page.data['wait'])}")
        if scr_page.data["scroll"]["ended"] == "reference_changed":
            assert "moved_px" not in scr_page.data["scroll"], scr_page
            scr_origin, scr_stops = scr_settled(lambda: [value for value, _ in scr_probe_scrolls("page-caret")]), scr_stops + 1
            continue
        scr_origin = scr_measured_page(scr_page, "page-caret", scr_origin)
    assert scr_stops <= 1, scr_stops
    assert snapshot() == (99, scr_user), snapshot()
    machine.succeed(f"kill {client('hm-page-caret')['pid']}")
    wait_for("the page probe closed", lambda: client("hm-page-caret") is None)

with subtest("a page scroll goes on beside a spinner, and stops when the window draws new content before its input"):
    # The page is on the user's workspace, so it draws when it wants to. A spinner beside its entry draws every frame.
    spawn("env GDK_BACKEND=wayland hyprmasq-scroll-probe hm-page-spin --spinner --second hm-page-spin-2", "page-spin")
    wait_for("the spinner page", lambda: client("hm-page-spin") is not None and client("hm-page-spin-2") is not None, timeout=120)
    scr_spin, scr_second = client("hm-page-spin")["address"], client("hm-page-spin-2")["address"]
    float_window(scr_second, 40, 40, 200, 100)
    dispatch(f'hl.dsp.focus({{ window = "address:{scr_user}" }})')
    wait_for("the user's focus", lambda: snapshot() == (99, scr_user))
    scr_view = scr_agent.call("screenshot", {"window": scr_spin}).data["shot"]
    scr_point = {"x": 100, "y": scr_view["height"] // 2}
    scr_page = scr_agent.call("act", {"window": scr_spin, "shot": scr_view["id"], "next_page": scr_point})
    machine.log(f"page-spin: {json.dumps(scr_page.data['scroll'])} {json.dumps(scr_page.data['wait'])}")
    scr_origin = scr_measured_page(scr_page, "page-spin", 0)
    assert any(box["y"] < 48 and box["width"] > 8 and box["height"] > 8 for box in scr_page.data["wait"].get("animated", [])), scr_page
    # A pause in the app's second window holds its send lock. The page scroll takes its first view and waits for the
    # lock. Meanwhile the app shows a notice above the page, which moves the page down: new content between the view
    # and the input, with the spinner turning all along.
    scr_holding = scr_agent.start("act", {"window": scr_second, "actions": [["pause", 5000]], "capture": "none"}, token="hm-pg-holding")
    wait_for("the pause", lambda: any(p.get("message") == "sending input" for p in scr_agent.progress("hm-pg-holding")), timeout=10)
    scr_queued = scr_agent.start("act", {"window": scr_spin, "shot": scr_page.data["shot"]["id"], "next_page": scr_point, "deadline_ms": 25000}, token="hm-pg-queued")
    wait_for("the page scroll waits", lambda: any(p.get("message") == "waiting for input to other windows of the same app" for p in scr_agent.progress("hm-pg-queued")), timeout=10)
    machine.succeed(f"kill -USR1 {client('hm-page-spin')['pid']}")
    wait_for("the notice", lambda: "notice" in [event for _, event in probe_events("page-spin")], timeout=10)
    scr_stopped = scr_agent.result(scr_queued)
    machine.log(f"page-spin, new content: {json.dumps(scr_stopped.data['scroll'])} {json.dumps(scr_stopped.data['wait'])}")
    assert not scr_stopped.is_error and scr_stopped.data["scroll"]["ended"] == "reference_changed", scr_stopped
    # The request before it went a whole page at the same spot, but what shows changed before the input: its first step
    # goes out as one notch, not as half a page at the distance that the request before measured.
    assert scr_stopped.data["scroll"]["notches"] == 1 and "moved_px" not in scr_stopped.data["scroll"], scr_stopped
    assert not scr_agent.result(scr_holding).is_error
    # The view that it returned shows the notice, and the next page is measured from it.
    scr_origin = scr_settled(lambda: [value for value, _ in scr_probe_scrolls("page-spin")])
    scr_page = scr_agent.call("act", {"window": scr_spin, "shot": scr_stopped.data["shot"]["id"], "next_page": scr_point})
    scr_measured_page(scr_page, "page-spin", scr_origin)
    assert snapshot() == (99, scr_user), snapshot()
    machine.succeed(f"kill {client('hm-page-spin')['pid']}")
    wait_for("the spinner page closed", lambda: client("hm-page-spin") is None and client("hm-page-spin-2") is None)

with subtest("a scroll to the end of a page returns the view at rest when the app is busy before it draws it"):
    # GTK 4 builds the first frame with the glow at a page's end for 300 to 600 ms, and the last part of the scroll shows
    # with that frame. The probe blocks for as long at its end, whatever the machine draws with.
    # At this height the last notch to the end moves the page by about half a row.
    output_mode(1280, 700)
    scr_busy = scr_hidden("env GDK_BACKEND=wayland hyprmasq-scroll-probe hm-page-busy --busy 600", "page-busy", "hm-page-busy", 104)
    scr_shot = scr_shot_of(scr_busy)
    scr_x, scr_y = 100, 500
    # The wheel goes to the end alone in its call, as notches and as a page: a click with it would get the watch for
    # windows that open, which sees a late frame.
    scr_ends = [{"actions": [{"action": "scroll", "x": scr_x, "y": scr_y, "dy": 60}] * 3}, {"next_page": {"x": scr_x, "y": scr_y}}]
    for scr_count, scr_scroll in enumerate(scr_ends, 1):
        scr_end = scr_agent.call("act", {"window": scr_busy, "shot": scr_shot, "capture": "window", **scr_scroll})
        machine.log(f"page-busy: {scr_end.text}, {scr_probe_scrolls('page-busy')[-2:]}")
        assert not scr_end.is_error and scr_end.data["wait"]["ended"] == "quiet", scr_end
        assert [event for _, event in probe_events("page-busy")].count("busy") == scr_count, probe_events("page-busy")
        # The last part of the scroll is no whole row, so a view without it shows other content at the point, and the
        # click is refused with stale_shot.
        scr_last = scr_probe_scrolls("page-busy")[-1][0] - scr_probe_scrolls("page-busy")[-2][0]
        assert 8 < scr_last % 64 < 56, scr_probe_scrolls("page-busy")[-2:]
        time.sleep(1.5)
        scr_click = scr_agent.call("act", {"window": scr_busy, "shot": scr_end.data["shot"]["id"], "wait": {"expect_change": False},
                                           "actions": [{"action": "click", "x": scr_x, "y": scr_y}]})
        assert not scr_click.is_error and scr_click.data["actions"]["delivery"] == "complete", (scr_end, scr_click)
        if scr_count < len(scr_ends):
            scr_back = scr_agent.call("act", {"window": scr_busy, "shot": scr_end.data["shot"]["id"], "capture": "window",
                                              "actions": [{"action": "scroll", "x": scr_x, "y": scr_y, "dy": -200, "unit": "px"}]})
            assert not scr_back.is_error, scr_back
            scr_shot = scr_back.data["shot"]["id"]
            time.sleep(1.5)
    assert snapshot() == (99, scr_user), snapshot()
    machine.succeed(f"kill {client('hm-page-busy')['pid']}")
    wait_for("the busy page closed", lambda: client("hm-page-busy") is None)

with subtest("next_page takes a point of the shot that it names after a click in a zoom, and refuses it without"):
    # An agent that clicks in a zoom tends to give next_page the point that it read from a full shot, as its background
    # is not in the zoom: of a zoom into the entry above the page here, which shows none of the page.
    output_mode(1280, 800)
    scr_zoomed = scr_hidden("env GDK_BACKEND=wayland hyprmasq-scroll-probe hm-page-zoom", "page-zoom", "hm-page-zoom", 104)
    scr_full = scr_agent.call("screenshot", {"window": scr_zoomed}).data["shot"]
    scr_zoom = scr_agent.call("screenshot", {"window": scr_zoomed, "region": {"shot": scr_full["id"], "x": 0, "y": 0, "width": 200, "height": 40}}).data["shot"]
    scr_point = {"x": 100, "y": scr_full["height"] // 2}
    assert scr_zoom["height"] <= scr_point["y"], (scr_zoom, scr_point)
    scr_edit = [[20 * scr_zoom["width"] // 200, 20 * scr_zoom["height"] // 40], ["type", "zoomed"]]
    scr_refused = scr_agent.call("act", {"shot": scr_zoom["id"], "actions": scr_edit, "next_page": scr_point})
    assert scr_refused.data["error"] == {
        "code": "out_of_bounds",
        "message": f"next_page: {scr_point['x']},{scr_point['y']} lies outside shot {scr_zoom['id']} ({scr_zoom['width']}×{scr_zoom['height']})",
    }, scr_refused
    assert scr_refused.data["actions"]["delivery"] == "none", scr_refused
    assert f"such as {scr_full['id']}, which {scr_zoom['id']} zooms into, give that shot's id as next_page.shot. Nothing was sent." in scr_refused.data["hint"], scr_refused
    time.sleep(0.5)
    assert not [event for _, event in probe_events("page-zoom") if event.startswith(("entry ", "scroll "))], scr_refused
    # With the shot of its point named, the click goes to the zoom's pixels and the wheel to the full shot's, in one call.
    scr_page = scr_agent.call("act", {"shot": scr_zoom["id"], "actions": scr_edit, "next_page": {**scr_point, "shot": scr_full["id"]}})
    machine.log(f"page-zoom: {json.dumps(scr_page.data['scroll'])} {json.dumps(scr_page.data['wait'])}")
    assert not scr_page.is_error and "error" not in scr_page.data and scr_page.data["actions"]["delivery"] == "complete", scr_page
    assert "entry zoomed" in [event for _, event in probe_events("page-zoom")], scr_page
    # The caret of the entry blinks now, whose first frames may stop the scroll after its first notch, see above.
    if scr_page.data["scroll"]["ended"] == "reference_changed":
        assert scr_settled(lambda: [value for value, _ in scr_probe_scrolls("page-zoom")]) > 0, scr_page
    else:
        scr_measured_page(scr_page, "page-zoom", 0)
    assert snapshot() == (99, scr_user), snapshot()
    machine.succeed(f"kill {client('hm-page-zoom')['pid']}")
    wait_for("the page probe closed", lambda: client("hm-page-zoom") is None)

assert scr_agent.stop() == 0
machine.succeed(f"kill {next(c['pid'] for c in clients() if c['address'] == scr_user)}")
wait_for("hm-pg-user closed", lambda: client("hm-pg-user") is None)
output_mode(640, 480)
focus_workspace(4)
