import statistics

focus_workspace(89)
clk_user = foot("hm-ck-user")
wait_drawn(clk_user, 500)
clk_agent = Mcp("clicks")
clk_agent.initialize()


def clk_probe(command, title):
    """A probe on a hidden workspace of its own, while the user's foot keeps the focus."""
    focus_workspace(97)
    spawn(command, title)
    wait_for(title, lambda: client(title) is not None)
    address = client(title)["address"]
    wait_drawn(address, 500)
    dispatch(f'hl.dsp.window.move({{ window = "address:{address}", workspace = "name:{title}", follow = false }})')
    focus_workspace(89)
    dispatch(f'hl.dsp.focus({{ window = "address:{clk_user}" }})')
    wait_for("the user's focus", lambda: snapshot() == (89, clk_user))
    return address


def clk_at(x, y):
    return {"action": "click", "x": x, "y": y}


def clk_events(title, start):
    return [event for _, event in probe_events(title, start)]


def clk_act(window, *actions, stop=0, **options):
    """One act with the actions, whose app is stopped meanwhile until stop seconds after its start."""
    shot_id = clk_agent.call("screenshot", {"window": window}).data["shot"]["id"]
    if stop:
        pid = next(c["pid"] for c in clients() if c["address"] == window)
        machine.succeed(f"kill -STOP {pid}; (sleep {stop}; kill -CONT {pid}) > /dev/null 2>&1 &")
    return clk_agent.call("act", {"window": window, "shot": shot_id, "actions": list(actions), **options})


def clk_menu(title, window, name, opener, away, stop=0):
    """Clicks a button that opens a menu and a point outside the menu in one act. Checks that the menu is open after it,
    and returns how many of the clicks went out."""
    start = len(probe_events(title))
    acted = clk_act(window, clk_at(*opener), clk_at(*away), stop=stop)
    wait_for(f"menu {name}", lambda: f"opened {name}" in clk_events(title, start), timeout=10)
    time.sleep(0.3)
    events, done = clk_events(title, start), acted.data["actions"]["done"]
    assert f"closed {name}" not in events and len(window_state(window)["popups"]) == 1, (name, events, acted)
    assert any(e.startswith("check") for e in events) == (done == 2), (name, events, acted)
    assert (acted.data["actions"].get("held_back") is not None) == (done == 1), (name, acted)
    clk_agent.call("act", {"window": window, "actions": [{"action": "key", "keys": ["escape"]}]})
    wait_for("no menu", lambda: window_state(window)["popups"] == [], timeout=10)
    return done


clk_gtk = clk_probe("env GDK_BACKEND=wayland hyprmasq-click-probe hm-ck-gtk", "hm-ck-gtk")
clk_qt = clk_probe("env HYPRMASQ_QT_PROBE_MENUS=1 hyprmasq-qt-probe hm-ck-qt", "hm-ck-qt")

# Each probe with the names of its buttons from the top, their x, a point outside every menu, and its dropdown.
clk_probes = (
    ("hm-ck-gtk", clk_gtk, ["now", "busy", "idle", "after50", "after100", "after200", "after400", "stalls"], 100, (40, 376), (480, 147)),
    ("hm-ck-qt", clk_qt, ["now", "busy", "after0", "after50", "after100", "after200", "after400", "stalls"], 440, (40, 35), (120, 185)),
)

with subtest("a click after one that opens a menu in a GTK 4 and a Qt app never closes the menu"):
    # Also with a menu that comes later, from an idle callback or a timer, or once a busy or stopped app goes on. A menu
    # that opens after the next click does not mind it.
    for clk_title, clk_window, clk_names, clk_x, clk_away, clk_list in clk_probes:
        clk_done = {name: {clk_menu(clk_title, clk_window, name, (clk_x, 35 + 40 * number), clk_away) for _ in range(3)} for number, name in enumerate(clk_names)}
        clk_done["stopped"] = {clk_menu(clk_title, clk_window, "now", (clk_x, 35), clk_away, stop=0.6)}
        machine.log(f"{clk_title}: clicks sent {clk_done}")
        assert all(sent == {1} for name, sent in clk_done.items() if name not in ("after200", "after400")), clk_done
        clk_start = len(probe_events(clk_title))
        clk_acted = clk_act(clk_window, clk_at(*clk_list), {"action": "key", "keys": ["down"]}, {"action": "key", "keys": ["enter"]}, clk_at(*clk_away))
        assert clk_acted.data["actions"] == {"done": 4, "total": 4, "delivery": "complete"}, clk_acted
        wait_for("the choice and the check", lambda: [e.split()[0][:5] for e in clk_events(clk_title, clk_start) if e.startswith(("choice", "check"))] == ["choic", "check"], timeout=10)
    assert snapshot() == (89, clk_user), snapshot()

with subtest("a click after one that keeps the app busy waits for its menu also when the app stalled as its socket opened"):
    # The plugin learns how fast the app answers when it first looks at a window of the app, so nothing waits for the window
    # before. One slow answer does not make a slow app, which a wait would not hold for: the second click would go out in
    # the middle of the 300 ms, and close the menu.
    focus_workspace(97)
    spawn("env GDK_BACKEND=wayland hyprmasq-click-probe hm-ck-stalled", "hm-ck-stalled")
    wait_for("hm-ck-stalled", lambda: client("hm-ck-stalled") is not None)
    clk_stalled, clk_pid = client("hm-ck-stalled")["address"], client("hm-ck-stalled")["pid"]
    dispatch(f'hl.dsp.window.move({{ window = "address:{clk_stalled}", workspace = "name:hm-ck-stalled", follow = false }})')
    focus_workspace(89)
    dispatch(f'hl.dsp.focus({{ window = "address:{clk_user}" }})')
    wait_for("the user's focus", lambda: snapshot() == (89, clk_user))
    time.sleep(1)
    machine.succeed(f"kill -STOP {clk_pid}")
    open_socket(clk_stalled)
    time.sleep(0.25)
    machine.succeed(f"kill -CONT {clk_pid}")
    time.sleep(0.5)
    assert clk_menu("hm-ck-stalled", clk_stalled, "busy", (100, 75), (40, 376)) == 1
    dispatch(f'hl.dsp.window.close({{ window = "address:{clk_stalled}" }})')
    assert snapshot() == (89, clk_user), snapshot()

with subtest("a click below a row that the click before opened lands in the layout at rest"):
    # Before the row is open, the lower check box of each column is at the point, and the upper one once it is, also when
    # the row starts to slide only 80 ms after the click, while the pointer is on its way to the next one.
    clk_start = len(probe_events("hm-ck-gtk"))
    clk_act(clk_gtk, clk_at(212, 200), clk_at(212, 340), clk_at(412, 270), clk_at(412, 410))
    wait_for("the check boxes below", lambda: [e.split()[1] for e in clk_events("hm-ck-gtk", clk_start) if e.startswith("check")] == ["insert1", "slide1", "later1", "works1"], timeout=10)
    for clk_title, clk_window, clk_name, clk_button, clk_below in (
        ("hm-ck-gtk", clk_gtk, "insert", (280, 136), (212, 200)),
        ("hm-ck-gtk", clk_gtk, "slide", (280, 276), (212, 340)),
        ("hm-ck-gtk", clk_gtk, "later", (480, 206), (412, 270)),
        ("hm-ck-gtk", clk_gtk, "works", (480, 346), (412, 410)),
        ("hm-ck-qt", clk_qt, "later", (100, 235), (40, 305)),
    ):
        for _ in range(3):
            clk_start = len(probe_events(clk_title))
            clk_act(clk_window, clk_at(*clk_button), clk_at(*clk_below))
            wait_for("the check", lambda: any(e.startswith("check ") for e in clk_events(clk_title, clk_start)), timeout=10)
            clk_seen = [e.split()[1] for e in clk_events(clk_title, clk_start) if e.startswith("check ")]
            assert clk_seen == [f"{clk_name}0"], (clk_title, clk_seen)
            clk_act(clk_window, clk_at(*clk_button))

with subtest("clicks and text on several controls of a GTK 4 app follow each other without waiting for their transitions"):
    clk_fields = [(550, 37), (550, 87)]
    for clk_round in range(10):
        clk_texts = [chr(97 + (8 * clk_round + part) % 26) + chr(97 + (clk_round + 3 * part) % 26) for part in range(8)]
        clk_start = len(probe_events("hm-ck-gtk"))
        clk_acted = clk_act(clk_gtk, *[a for part, typed in enumerate(clk_texts) for a in (clk_at(*clk_fields[part % 2]), {"action": "type", "text": typed})])
        assert clk_acted.data["actions"]["delivery"] == "complete", clk_acted
        clk_wanted = {f"text 0 {''.join(clk_texts[::2])}", f"text 1 {''.join(clk_texts[1::2])}"}
        wait_for(str(clk_wanted), lambda: clk_wanted <= set(clk_events("hm-ck-gtk", clk_start)), timeout=10)
        for clk_field in clk_fields:
            clk_act(clk_gtk, clk_at(*clk_field), {"action": "key", "keys": ["ctrl", "a"]}, {"action": "key", "keys": ["delete"]})
    clk_start = len(probe_events("hm-ck-gtk"))
    clk_act(clk_gtk, *[clk_at(*p) for p in [(212, 168), (212, 200), (40, 376), (480, 37), (480, 87)] * 3])
    wait_for("the presses", lambda: clk_events("hm-ck-gtk", clk_start).count("press") == 15, timeout=10)
    clk_times = [t for t, e in probe_events("hm-ck-gtk", clk_start) if e == "press"]
    clk_gaps = [b - a for a, b in zip(clk_times, clk_times[1:])]
    machine.log(f"from press to press: {clk_gaps} ms")
    # 50 ms of hold, 50 ms after the click and 60 ms from the motion to the press, at least. With their transitions
    # waited for, the clicks were 410 ms apart.
    assert statistics.median(clk_gaps) < 300, clk_gaps
    assert snapshot() == (89, clk_user), snapshot()

with subtest("the shot after clicks that follow each other shows the window at rest"):
    for _ in range(5):
        clk_acted = clk_act(clk_gtk, *[clk_at(*p) for p in [(480, 37), (212, 168), (212, 200), (40, 376)]], capture="window")
        assert clk_acted.data["actions"]["delivery"] == "complete", clk_acted
        time.sleep(1)
        clk_later = clk_agent.call("screenshot", {"window": clk_gtk})
        clk_box = (0, 0, clk_later.data["shot"]["width"], clk_later.data["shot"]["height"])
        assert changed_pixels(clk_acted.images[0], clk_later.images[0], clk_box) == 0, clk_acted
    assert snapshot() == (89, clk_user), snapshot()

with subtest("the shot after a click shows a menu that an idle GTK 4 or Qt app opens 400 ms later"):
    # Nothing tells that an idle app has a timer running, or waits for a server or another process.
    for clk_title, clk_window, clk_names, clk_x, _, _ in clk_probes:
        for _ in range(3):
            clk_start = len(probe_events(clk_title))
            clk_acted = clk_act(clk_window, clk_at(clk_x, 35 + 40 * clk_names.index("after400")), capture="window")
            assert "opened after400" in clk_events(clk_title, clk_start), (clk_title, clk_acted)
            time.sleep(1)
            clk_later = clk_agent.call("screenshot", {"window": clk_window})
            clk_box = (0, 0, clk_later.data["shot"]["width"], clk_later.data["shot"]["height"])
            assert changed_pixels(clk_acted.images[0], clk_later.images[0], clk_box) == 0, (clk_title, clk_acted)
            clk_agent.call("act", {"window": clk_window, "actions": [{"action": "key", "keys": ["escape"]}]})
            wait_for("no menu", lambda: window_state(clk_window)["popups"] == [], timeout=10)
    assert snapshot() == (89, clk_user), snapshot()

with subtest("clicks and text in a GTK 4 app whose loop is always slow come no later for it, and none is lost"):
    # An app that needs 20 or 70 ms for each answer owes one at any time. The waits held out for it until their deadline,
    # up to a second for each click. Before act asked for answers, five acts took 14.5 s and 9.3 s from the first press to
    # the last, and with these waits 40 s. A turn of about 60 ms would draw just when the 60 ms of quiet are over.
    for clk_turn, clk_most in ((20, 16000), (70, 13000)):
        clk_title = f"hm-ck-turn{clk_turn}"
        clk_slow = clk_probe(f"env GDK_BACKEND=wayland hyprmasq-click-probe {clk_title} --turn {clk_turn}", clk_title)
        time.sleep(1)
        clk_took = 0
        for _ in range(5):
            clk_start = len(probe_events(clk_title))
            clk_acted = clk_act(clk_slow, *[clk_at(*p) for p in [(212, 168), (212, 200), (40, 376), (480, 37), (480, 87)] * 2])
            assert clk_acted.data["actions"]["delivery"] == "complete", clk_acted
            wait_for("the checks", lambda: sum(e.startswith("check") for e in clk_events(clk_title, clk_start)) == 6, timeout=10)
            clk_times = [t for t, e in probe_events(clk_title, clk_start) if e == "press"]
            assert len(clk_times) == 10, clk_times
            clk_took += clk_times[-1] - clk_times[0]
        machine.log(f"with turns of {clk_turn} ms, five acts took {clk_took} ms from the first press to the last")
        assert clk_took <= clk_most, clk_took
        clk_start = len(probe_events(clk_title))
        clk_acted = clk_act(clk_slow, *[a for part, typed in enumerate(("ab", "cd", "ef", "gh")) for a in (clk_at(550, 37 + 50 * (part % 2)), {"action": "type", "text": typed})])
        assert clk_acted.data["actions"]["delivery"] == "complete", clk_acted
        wait_for("the text", lambda: {"text 0 abef", "text 1 cdgh"} <= set(clk_events(clk_title, clk_start)), timeout=10)
        dispatch(f'hl.dsp.window.close({{ window = "address:{clk_slow}" }})')
    assert snapshot() == (89, clk_user), snapshot()

# Two windows of one GTK 4 process, which have one queue of input events. The first one is slow with each key. Its
# Wayland log counts the pings.
clk_command = "env GDK_BACKEND=wayland WAYLAND_DEBUG=client hyprmasq-click-probe hm-ck-two --second hm-ck-two-b --slow-keys 20 2> /tmp/hm-ck-wire.log"
clk_two = clk_probe(f"sh -c {shlex.quote(clk_command)}", "hm-ck-two")
clk_other = client("hm-ck-two-b")["address"]
dispatch(f'hl.dsp.window.move({{ window = "address:{clk_other}", workspace = "name:hm-ck-two-b", follow = false }})')
clk_two_path, clk_other_path = open_socket(clk_two), open_socket(clk_other)
time.sleep(1.5)


def clk_pings():
    return int(machine.succeed("grep -c 'xdg_wm_base.*[.]ping(' /tmp/hm-ck-wire.log || true").strip())


def clk_ended(x, y):
    """How a wait on the second window that may end early ended, after a motion to x,y."""
    since = window_state(clk_other)["commits"]
    send(clk_other_path, "move", x, y)
    return json.loads(hypr(f"-j hyprmasq wait {clk_other} since {since} expect 150 quiet 60 deadline 1000 answered 50"))["ended"]


def clk_wait(options, before=":"):
    """Runs before in the shell, with hyprctl for this session, and right after it a wait on the second window, from the
    counter that it finds then, and returns the reply."""
    script = f"{before}\nS=$(hyprctl -j hyprmasq state {clk_other} | jq .commits)\nhyprctl -j hyprmasq wait {clk_other} since $S {options}"
    return json.loads(alice(f"env {ipc} sh -c {shlex.quote(script)}").strip().splitlines()[-1])


# The user leaves the app's window for their own, in the shell.
clk_leave = "; ".join(f"hyprctl dispatch {shlex.quote(what)} > /dev/null" for what in ('hl.dsp.focus({ workspace = "89" })', f'hl.dsp.focus({{ window = "address:{clk_user}" }})'))


def clk_visit():
    """The user's focus goes to the first window of the app, on workspace 97."""
    focus_workspace(97)
    dispatch(f'hl.dsp.focus({{ window = "address:{clk_two}" }})')
    wait_for("the user in the app", lambda: snapshot() == (97, clk_two))


with subtest("a click waits for the input that another window of the app has yet to handle"):
    for _ in range(3):
        clk_start = len(probe_events("hm-ck-two"))
        clk_shot = clk_agent.call("screenshot", {"window": clk_other}).data["shot"]["id"]
        send(clk_two_path, "--no-pace", "keys", "a", 30)
        clk_acted = clk_agent.call("act", {"window": clk_other, "shot": clk_shot, "actions": [clk_at(100, 35), clk_at(40, 376)]})
        wait_for("the menu", lambda: "opened second-now" in clk_events("hm-ck-two", clk_start), timeout=10)
        time.sleep(0.3)
        clk_seen = clk_events("hm-ck-two", clk_start)
        assert clk_acted.data["actions"]["done"] == 1 and "closed second-now" not in clk_seen, (clk_acted, clk_seen)
        assert clk_seen.count("slow key") == 30 and clk_seen.index("opened second-now") > 30, clk_seen
        clk_agent.call("act", {"window": clk_other, "actions": [{"action": "key", "keys": ["escape"]}]})
        wait_for("no menu", lambda: window_state(clk_other)["popups"] == [], timeout=10)

with subtest("a long path or thousands of keys bring no storm of pings, and nothing is asked after a wait"):
    clk_points = [str(v) for n in range(3000) for v in (300 + n % 50, 20 + n % 60)]
    for clk_what, clk_input, clk_most in (
        ("a path of 3000 points", ["path", 3000, *clk_points, "none", "-"], 100),
        ("800 keys", ["keys", "a", 100] * 8, 450),
    ):
        clk_shot = clk_agent.call("screenshot", {"window": clk_other}).data["shot"]["id"]
        send(clk_other_path, "--no-pace", *clk_input)
        time.sleep(1)
        clk_count = clk_pings()
        clk_acted = clk_agent.call("act", {"window": clk_other, "shot": clk_shot, "actions": [clk_at(412, 238), clk_at(40, 376)]})
        assert clk_acted.data["actions"]["done"] == 2, clk_acted
        clk_asked = clk_pings()
        time.sleep(1)
        clk_after = clk_pings()
        machine.log(f"after {clk_what}: {clk_asked - clk_count} pings during the act, {clk_after - clk_asked} in the second after it")
        # Hyprland asks each app every 1.5 seconds itself.
        assert clk_asked - clk_count <= clk_most and clk_after - clk_asked <= 2, (clk_what, clk_count, clk_asked, clk_after)
    # The app has handled the keys long since. Each wait proves at most 198 of their events, and the last one ends early
    # again.
    clk_rounds = [clk_ended(300 + n, 50) for n in range(10)]
    machine.log(f"the waits after the keys ended {clk_rounds}")
    assert clk_rounds[0] != "answered" and clk_rounds[-1] == "answered", clk_rounds
    # A wait keeps to that however long it goes on.
    send(clk_other_path, "--no-pace", "keys", "shift", 110)
    assert clk_wait("quiet 1500 deadline 3000 answered 50")["ended"] == "quiet"
    assert clk_ended(310, 50) == "answered"
    # A wait for answers, as act takes after a block of long text, proves as much for the click that follows.
    send(clk_other_path, "--no-pace", "keys", "shift", 200)
    assert clk_wait("answers 405 deadline 3000")["ended"] == "answered"
    assert clk_ended(320, 50) == "answered"
    # GTK may hold back the last motion or smooth scroll, which keeps no wait from ending early, nor the one after a click.
    for clk_last in (["path", 3000, *clk_points, "none", "-"], ["scroll", 0, 20], ["move", 320, 50]):
        send(clk_other_path, "--no-pace", *clk_last)
        assert clk_wait("quiet 1500 deadline 3000 answered 50")["ended"] == "answered", clk_last[0]
        send(clk_other_path, "move", 330, 50, "click")
        assert clk_wait("quiet 1500 deadline 3000 answered 50")["ended"] == "answered", clk_last[0]

with subtest("a redraw that a busy app begins late is waited out"):
    # The button's app does nothing for 300 ms, longer than the wait's time for a redraw, and then slides a row in. With
    # software drawing, the second frame of the slide may come so late that the wait has ended after the first one, which
    # moves nothing at the point yet. The slide takes 250 ms, and 60 ms of quiet follow. The time counts from before the
    # click, since the app is busy already when the wait starts, for longer on a slow machine.
    for _ in range(3):
        clk_from = time.monotonic()
        clk_reply = clk_wait("expect 150 quiet 60 deadline 3000 answered 50 at 412,410", f"hyprmasq-input --socket {clk_other_path} move 480 346 click")
        clk_took = round((time.monotonic() - clk_from) * 1000)
        machine.log(f"the wait on the slide ended {clk_reply['ended']} after {clk_reply['elapsedMs']} ms, {clk_took} ms with the click")
        clk_slid = clk_reply["ended"] == "quiet" and clk_took >= 590
        clk_began = clk_reply["ended"] == "answered" and clk_reply["redrawObserved"] and clk_took >= 300
        assert clk_slid or clk_began and not in_container, (clk_reply, clk_took)

with subtest("no wait ends early while the user's focus is on a window of the same app"):
    dispatch(f'hl.dsp.window.move({{ window = "address:{clk_two}", workspace = "97", follow = false }})')
    time.sleep(1.2)
    assert clk_ended(300, 60) == "answered"
    clk_visit()
    assert window_state(clk_other)["capabilities"]["shared"], window_state(clk_other)
    assert clk_ended(310, 60) in ("quiet", "no_redraw")
    clk_early = "expect 150 quiet 60 deadline 1000 answered 50"
    assert clk_wait(clk_early, clk_leave)["ended"] in ("quiet", "no_redraw")
    wait_for("the user's focus", lambda: snapshot() == (89, clk_user))
    time.sleep(1.2)
    assert clk_ended(330, 60) == "answered"
    # Also when no window of the app had a socket while the user was there.
    for clk_window in (clk_two, clk_other):
        assert hypr(f"hyprmasq eis close {clk_window}") == "ok"
    clk_visit()
    time.sleep(1.2)
    assert clk_wait(clk_early, f"{clk_leave}; hyprctl hyprmasq eis open {clk_other} > /dev/null")["ended"] in ("quiet", "no_redraw")
    time.sleep(1.2)
    assert clk_ended(340, 60) == "answered"

with subtest("an app that stops answering while a wait goes on does not end it early"):
    # The app has proven that it handled everything, and is stopped before the user has been gone for a second.
    clk_visit()
    time.sleep(1.2)
    clk_pid = next(c["pid"] for c in clients() if c["address"] == clk_two)
    clk_stop = f"(sleep 0.4; kill -STOP {clk_pid}; sleep 4; kill -CONT {clk_pid}) > /dev/null 2>&1 &"
    clk_reply = clk_wait("quiet 4000 deadline 3500 answered 50", f"{clk_leave}; {clk_stop}")
    assert clk_reply["ended"] == "timeout", clk_reply
    wait_for("the app to go on", lambda: clk_ended(350, 60) == "answered", timeout=20)

for clk_window in [clk_gtk, clk_qt, clk_two, clk_other]:
    dispatch(f'hl.dsp.window.close({{ window = "address:{clk_window}" }})')
