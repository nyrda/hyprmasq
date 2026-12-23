def qpp_events(log, start):
    """The events that a Qt probe logged from entry start of its log on."""
    return [event for _, event in probe_events(log, start)]


def qpp_probe(title, env):
    """A Qt probe with the environment env on a hidden workspace of its own, while the user's foot keeps the focus."""
    focus_workspace(97)
    spawn(f"env {env} hyprmasq-qt-probe {title}", title)
    wait_for(title, lambda: client(title) is not None)
    address = client(title)["address"]
    wait_drawn(address, 500)
    dispatch(f'hl.dsp.window.move({{ window = "address:{address}", workspace = "name:{title}", follow = false }})')
    focus_workspace(89)
    dispatch(f'hl.dsp.focus({{ window = "address:{qpp_user}" }})')
    wait_for("the user's focus", lambda: snapshot() == (89, qpp_user))
    return address


# The form task's Qt questionnaire, driven on a laptop, lost the click that followed the Enter that picked an item of a
# dropdown, while act reported it delivered. With the platform theme of GTK, Qt takes Enter for a key that presses a
# button: the dropdown's list closes on Enter, and the press of the same key opens it again on the dropdown. A click
# outside the list only closes it, as it does for the user's own click. The probe's dropdown is at 20,170 200×30 and
# its check box at 20,20 160×30, above the list, which opens below the dropdown.
qpp_before = snapshot()
focus_workspace(89)
qpp_user = foot("hm-qp-user")
wait_drawn(qpp_user, 500)
qpp_agent = Mcp("qt-popups")
qpp_agent.initialize()
qpp_batch = [{"action": "click", "x": 120, "y": 185}, {"action": "key", "keys": ["down"]}, {"action": "key", "keys": ["enter"]}, {"action": "click", "x": 40, "y": 35}]

with subtest("a click after the Enter that closed a Qt dropdown's list reaches the window"):
    qpp_plain = qpp_probe("hm-qp-plain", "")
    qpp_shot = qpp_agent.call("screenshot", {"window": qpp_plain})
    qpp_acted = qpp_agent.call("act", {"window": qpp_plain, "shot": qpp_shot.data["shot"]["id"], "actions": qpp_batch})
    assert qpp_acted.data["actions"] == {"done": 4, "total": 4, "delivery": "complete"}, qpp_acted
    wait_for("the probe's choice and check", lambda: {"choice Venus", "checked 1"} <= set(qpp_events("hm-qp-plain", 0)), timeout=10)
    assert window_state(qpp_plain)["popups"] == [], window_state(qpp_plain)
    assert snapshot() == (89, qpp_user), snapshot()

with subtest("a click after the Enter that opened a Qt dropdown's list again is held back, and lands once the list is closed"):
    qpp_gtk = qpp_probe("hm-qp-gtk", "QT_QPA_PLATFORMTHEME=gtk3")
    qpp_shot = qpp_agent.call("screenshot", {"window": qpp_gtk})
    qpp_acted = qpp_agent.call("act", {"window": qpp_gtk, "shot": qpp_shot.data["shot"]["id"], "actions": qpp_batch, "capture": "window"})
    qpp_held = "the window had a popup open, such as a menu or a dropdown's list, and the press lay outside it, where it would only close the popup"
    assert qpp_acted.data["actions"] == {"done": 3, "total": 4, "delivery": "partial", "failed_index": 3, "held_back": qpp_held}, qpp_acted
    assert qpp_acted.data["summary"].startswith("3/4 delivered, actions[3] (click) and after held back: popup open · "), qpp_acted
    assert qpp_acted.data["hint"].startswith("actions[3] (click) and the actions after it were not sent: "), qpp_acted
    wait_for("the probe's choice", lambda: "choice Venus" in qpp_events("hm-qp-gtk", 0), timeout=10)
    # The list that Enter opened again is open, as the plugin reports it, and the shot shows it below the dropdown.
    qpp_popups = window_state(qpp_gtk)["popups"]
    assert len(qpp_popups) == 1 and qpp_popups[0]["grab"] and qpp_popups[0]["y"] >= 170, qpp_popups
    assert qpp_acted.data["shot"]["height"] > 480 or changed_pixels(qpp_shot.images[0], qpp_acted.images[0], (20, 200, 220, 300)) > 0, qpp_acted
    assert not any(e.startswith("checked") for e in qpp_events("hm-qp-gtk", 0)), qpp_events("hm-qp-gtk", 0)
    # Escape closes the list, and the click goes out and lands.
    qpp_acted = qpp_agent.call("act", {"window": qpp_gtk, "shot": qpp_acted.data["shot"]["id"], "actions": [{"action": "key", "keys": ["escape"]}, {"action": "click", "x": 40, "y": 35}]})
    assert qpp_acted.data["actions"] == {"done": 2, "total": 2, "delivery": "complete"}, qpp_acted
    wait_for("the probe's check", lambda: "checked 1" in qpp_events("hm-qp-gtk", 0), timeout=10)
    assert window_state(qpp_gtk)["popups"] == [], window_state(qpp_gtk)
    assert snapshot() == (89, qpp_user), snapshot()

# Arch's Hyprland, built with LTO, drops its reference to a popup after xdg_popup.grab through the pointer it held
# before the call, as a build may for a function that it knows leaves its argument alone. A hook that moved out of the
# argument released that reference a second time: Hyprland freed the popup at its grab, and the app's destroy of it, as
# the list closed, was a protocol error that ended GTK 4 and Qt 6 apps. The VM's Hyprland reads the argument again
# after the call, so a test plugin calls two hooked functions as Arch's does and says what the hook left in it.
with subtest("hooks leave the arguments that Hyprland passes them by value as they came, and the list closes"):
    qpp_call_probe = machine.succeed("cat /etc/hyprmasq-call-probe").strip()
    assert hypr(f"plugin load {qpp_call_probe}") == "ok"
    qpp_args = qpp_probe("hm-qp-args", "")
    qpp_shot = qpp_agent.call("screenshot", {"window": qpp_args})
    qpp_acted = qpp_agent.call("act", {"window": qpp_args, "shot": qpp_shot.data["shot"]["id"], "actions": qpp_batch[:1]})
    assert qpp_acted.data["actions"] == {"done": 1, "total": 1, "delivery": "complete"}, qpp_acted
    wait_for("the probe's list", lambda: len(window_state(qpp_args)["popups"]) == 1, timeout=10)
    assert window_state(qpp_args)["popups"][0]["grab"], window_state(qpp_args)
    # The act's lease holds the input hooks: the calls reach them. hyprmasq refuses the grab of a hidden driven
    # window's popup, and the keyboard focus is the user's foot already, so neither call changes anything.
    qpp_groups = {g["name"]: g for g in json.loads(hypr("-j hyprmasq hooks"))["groups"]}
    assert qpp_groups["input"]["installed"], qpp_groups
    qpp_kept = (hypr(f"hmprobe grab {qpp_args}"), hypr("hmprobe focus"))
    assert qpp_kept == ("kept", "kept"), qpp_kept
    assert snapshot() == (89, qpp_user), snapshot()
    # The list closes on Enter after the choice, and the probe goes on.
    qpp_acted = qpp_agent.call("act", {"window": qpp_args, "actions": qpp_batch[1:3]})
    assert qpp_acted.data["actions"] == {"done": 2, "total": 2, "delivery": "complete"}, qpp_acted
    wait_for("the probe's choice", lambda: "choice Venus" in qpp_events("hm-qp-args", 0), timeout=10)
    assert window_state(qpp_args)["popups"] == [], window_state(qpp_args)
    time.sleep(1)
    assert client("hm-qp-args") is not None
    assert snapshot() == (89, qpp_user), snapshot()
    assert hypr(f"plugin unload {qpp_call_probe}") == "ok"


def qpp_typed_after(title, start):
    """The ms from the line edit's focus to the first text in it, from entry start of the probe's log on."""
    events = probe_events(title, start)
    focused = next(t for t, e in events if e == "focused line")
    return next(t for t, e in events if e.startswith("text ") and t >= focused) - focused


# A click on the line edit and text for it. The slider in between takes the focus back.
qpp_type = lambda text: [{"action": "click", "x": 100, "y": 85}, {"action": "click", "x": 100, "y": 135}, {"action": "type", "text": text}]

with subtest("keys follow a click in a Qt app at once, until the app loads a browser engine"):
    # Scuffle, a chat client in PySide6, loads Qt WebEngine only once it shows a page, as the probe does on the check.
    qpp_engine = qpp_probe("hm-qp-engine", "HYPRMASQ_QT_PROBE_ENGINE=1")
    qpp_gaps = []
    for qpp_first, qpp_text, qpp_line in ([], "ab", "text ab"), (qpp_batch[3:], "cd", "text abcd"), ([], "ef", "text abcdef"):
        qpp_start = len(probe_events("hm-qp-engine"))
        qpp_shot = qpp_agent.call("screenshot", {"window": qpp_engine})
        qpp_acted = qpp_agent.call("act", {"window": qpp_engine, "shot": qpp_shot.data["shot"]["id"], "actions": [*qpp_first, *qpp_type(qpp_text)]})
        assert qpp_acted.data["actions"]["delivery"] == "complete", qpp_acted
        wait_for(qpp_line, lambda: qpp_line in qpp_events("hm-qp-engine", qpp_start), timeout=20)
        qpp_gaps.append(qpp_typed_after("hm-qp-engine", qpp_start))
    machine.log(f"from the focus to the first text: {qpp_gaps} ms, the engine loaded with the second act")
    assert "engine" in qpp_events("hm-qp-engine", 0), qpp_events("hm-qp-engine", 0)
    assert qpp_gaps[0] < 250 and qpp_gaps[2] >= 250, qpp_gaps
    assert snapshot() == (89, qpp_user), snapshot()

with subtest("keys that follow a click at once reach what it focused in a Qt and a GTK app that is busy meanwhile"):
    focus_workspace(97)
    spawn("env GDK_BACKEND=wayland hyprmasq-scroll-probe hm-qp-gtk4", "hm-qp-gtk4")
    wait_for("hm-qp-gtk4", lambda: client("hm-qp-gtk4") is not None)
    qpp_gtk4 = client("hm-qp-gtk4")["address"]
    wait_drawn(qpp_gtk4, 500)
    dispatch(f'hl.dsp.window.move({{ window = "address:{qpp_gtk4}", workspace = "name:hm-qp-gtk4", follow = false }})')
    focus_workspace(89)
    dispatch(f'hl.dsp.focus({{ window = "address:{qpp_user}" }})')
    wait_for("the user's focus", lambda: snapshot() == (89, qpp_user))
    # The Qt app's focus is on another widget, and the GTK app's on its page, so keys that overtook the click would go
    # there. The apps are stopped until 2 seconds after the act began, long after its last key.
    for qpp_title, qpp_window, qpp_actions, qpp_wanted in (
        ("hm-qp-plain", qpp_plain, [{"action": "click", "x": 100, "y": 85}, {"action": "key", "keys": ["home"]}, {"action": "key", "keys": ["right"], "repeat": 7}, *qpp_type("busy")[1:]], ["slider 7", "text busy"]),
        ("hm-qp-gtk4", qpp_gtk4, [{"action": "click", "x": 100, "y": 24}, {"action": "type", "text": "busy"}], ["entry busy"]),
    ):
        qpp_shot = qpp_agent.call("screenshot", {"window": qpp_window})
        qpp_start = len(probe_events(qpp_title))
        qpp_pid = next(c["pid"] for c in clients() if c["address"] == qpp_window)
        machine.succeed(f"kill -STOP {qpp_pid}; (sleep 2; kill -CONT {qpp_pid}) > /dev/null 2>&1 &")
        qpp_acted = qpp_agent.call("act", {"window": qpp_window, "shot": qpp_shot.data["shot"]["id"], "actions": qpp_actions, "wait": {"expect_ms": 3000}})
        assert qpp_acted.data["actions"]["delivery"] == "complete", qpp_acted
        wait_for(str(qpp_wanted), lambda: set(qpp_wanted) <= set(qpp_events(qpp_title, qpp_start)), timeout=20)
        qpp_got = qpp_events(qpp_title, qpp_start)
        assert [e for e in qpp_got if e.startswith(("slider", "text", "entry"))][-1] == qpp_wanted[-1], qpp_got
    assert snapshot() == (89, qpp_user), snapshot()

for qpp_window in [qpp_plain, qpp_gtk, qpp_args, qpp_engine, qpp_gtk4]:
    dispatch(f'hl.dsp.window.close({{ window = "address:{qpp_window}" }})')
