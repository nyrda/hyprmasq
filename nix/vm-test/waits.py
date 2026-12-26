with subtest("waiting until a window has settled"):
    focus_workspace(19)
    waited = foot("hm-wait")
    wait_drawn(waited, 1000)
    focus_workspace(4)
    before_focus = snapshot()
    path = open_socket(waited)
    # Typed keys redraw the hidden shell, often before wait is called, and wait answers once it has stopped.
    send(path, "type", "echo waited")
    reply = json.loads(hypr(f"-j hyprmasq wait {waited}"))
    assert reply["ok"] and reply["settled"] and reply["framesSinceInput"] > 0 and reply["waited"] >= 200, reply
    # An idle window settles after the quiet time, without drawing.
    time.sleep(1.5)
    reply = json.loads(hypr(f"-j hyprmasq wait {waited} 100 1000"))
    assert reply["settled"] and reply["frames"] == 0 and 100 <= reply["waited"] < 600, reply
    assert hypr(f"hyprmasq wait {waited} 50") == "settled"
    assert snapshot() == before_focus
    assert hypr(f"hyprmasq eis close {waited}") == "ok"
    # A visible window that keeps drawing never settles.
    focus_workspace(20)
    busy = foot("hm-busy", "sh -c 'while :; do date +%N; sleep 0.02; done'")
    time.sleep(0.5)
    reply = json.loads(hypr(f"-j hyprmasq wait {busy} 200 1000"))
    assert reply["ok"] and not reply["settled"] and reply["frames"] > 5 and reply["waited"] >= 1000, reply
    assert reply["framesSinceInput"] is None, reply
    assert hypr(f"hyprmasq wait {busy} 200 500") == "timeout"
    focus_workspace(4)
    for args, message in [
        (f"{busy} 0", "quiet-ms"),
        (f"{busy} 300 200", "quiet-ms"),
        (f"{busy} 200 5000", "at most 4500"),
        (f"{busy} soon", "quiet-ms"),
        ("0x1", "no mapped window"),
    ]:
        reply = json.loads(hypr(f"-j hyprmasq wait {args}"))
        assert not reply["ok"] and message in reply["error"], (args, reply)


def hypr_socket_background(request, output):
    alice(f"rm -f {output}; {ipc} nohup python3 {socket_client} {shlex.quote(request)} {output} > /dev/null 2>&1 &")


with subtest("input tool version"):
    assert alice("hyprmasq-input --version").strip() == f"hyprmasq-input {expected_version}"

with subtest("plugin version and window state"):
    assert json.loads(hypr("-j hyprmasq version")) == {"ok": True, "version": expected_version, "interface": 6}
    assert hypr("hyprmasq version") == f"hyprmasq {expected_version} interface 6"
    # The module installs the MCP server of the same version, which runs the package's own hyprmasq-input.
    package = plugin.removesuffix("/lib/hyprmasq.so")
    assert alice("hyprmasq-mcp --version").strip() == expected_version
    assert alice("readlink -f $(command -v hyprmasq-mcp)").strip() == f"{package}/bin/hyprmasq-mcp"
    assert alice("readlink -f $(command -v hyprmasq-input)").strip() == f"{package}/bin/hyprmasq-input"
    machine.succeed(f"grep -q {shlex.quote(package + '/bin')} {package}/bin/hyprmasq-mcp")
    focus_workspace(30)
    stated = foot("hm-p-state")
    wait_drawn(stated, 1000)
    focus_workspace(4)
    reply = window_state(stated)
    window = client("hm-p-state")
    assert reply["ok"] and reply["address"] == stated and reply["stableId"] == window["stableId"], (reply, window)
    assert not reply["xwayland"] and [reply["size"]["width"], reply["size"]["height"]] == window["size"], (reply, window)
    # Only windows of Hyprland's XWayland have what decides how Hyprland's close dispatcher closes them.
    assert reply["x11"] is None and "\nx11: none\n" in hypr(f"hyprmasq state {stated}"), reply
    assert reply["resizing"] is False, reply
    assert " answered=true " in hypr(f"hyprmasq state {stated}"), hypr(f"hyprmasq state {stated}")
    assert reply["scale"] == 1 and reply["socket"] is None and reply["commits"] is None and reply["lease"] is None, reply
    # A hidden window on a connection of its own, while another app has the real focus.
    assert reply["capabilities"] == {"lease": True, "hold": True, "dnd": False, "privateDnd": True, "paste": True, "keyboard": "yes", "relative": True, "holdBusy": True, "answers": True, "answered": True,
                                     "shared": False, "holdBlocked": None}, reply
    # Its app has asked for no pointer lock, and without a socket nothing counts its locks.
    assert reply["pointer"] == {"lock": None, "locks": None} and hypr(f"hyprmasq state {stated}").endswith("\npointer: lock=none locks=none"), reply
    stated_path = open_socket(stated)
    reply = window_state(stated)
    assert reply["socket"] == stated_path and isinstance(reply["commits"], int) and reply["commits"] >= 0, reply
    assert reply["drag"] == {"id": 0, "phase": "none", "private": False, "reason": None, "started": 0, "finished": 0, "cancelled": 0, "unconfirmed": 0,
                             "ended": []}, reply
    assert "\ndrag: 0 none started=0 finished=0 cancelled=0 unconfirmed=0\n" in hypr(f"hyprmasq state {stated}")
    # The focused window has the real focus on its own connection.
    focused = window_state(visible)["capabilities"]
    assert not focused["lease"] and focused["dnd"] and focused["shared"] and focused["hold"] == (focused["holdBlocked"] is None), focused

with subtest("errors carry stable codes"):
    green = windows[1][1]
    for command, code in [
        ("state 0x1", "window_gone"),
        ("screenshot 0x1 /tmp/hm-p-none.png", "window_gone"),
        ("wait 0x1 since 0", "window_gone"),
        ("eis open 0x1", "window_gone"),
        ("state", "invalid_arguments"),
        ("version now", "invalid_arguments"),
        ("cancel", "invalid_arguments"),
        ("frobnicate", "invalid_arguments"),
        (f"screenshot {green} relative.png", "invalid_arguments"),
        (f"screenshot {green} /tmp/hm-p-none.png 640 0 10 10", "invalid_arguments"),
        (f"wait {stated} since x1", "invalid_arguments"),
        (f"wait {stated} since 0 deadline 60001", "invalid_arguments"),
        (f"wait {stated} since 0 expect 0", "invalid_arguments"),
        (f"wait {stated} since 0 quiet", "invalid_arguments"),
        (f"wait {stated} since 0 answers 0", "invalid_arguments"),
        (f"wait {stated} since 0 answers 1 answered 50", "invalid_arguments"),
        (f"wait {stated} since 0 since 0", "invalid_arguments"),
        (f"wait {stated} since 0 later 5", "invalid_arguments"),
        (f"wait {stated} since 0 ignore spinners", "invalid_arguments"),
        (f"wait {stated} since 0 answered 0", "invalid_arguments"),
        (f"wait {stated} since 0 answered 50 at 1", "invalid_arguments"),
        (f"wait {stated} since 0 answered 50 at nan,1", "invalid_arguments"),
        (f"wait {stated} since 0 answered 50 pointer 1,inf", "invalid_arguments"),
        # The counter never falls, so a baseline above it is from another counter.
        (f"wait {stated} since 1000000000", "invalid_arguments"),
        (f"wait {green} since 0", "no_socket"),
        (f"eis close {green}", "no_socket"),
    ]:
        reply = json.loads(hypr(f"-j hyprmasq {command}"))
        assert not reply["ok"] and reply["error"] and reply["code"] == code, (command, reply)
    machine.succeed("test ! -e /tmp/hm-p-none.png")
    status, output = machine.execute("su - alice -c " + shlex.quote(f"{ipc} hyprctl hyprmasq state 0x1"))
    assert output.startswith("error: no mapped window"), (status, output)

with subtest("the commit counter rises on redraw, never falls, and sees popups open"):
    before = window_state(stated)["commits"]
    send(stated_path, "type", "echo counted<enter>")
    wait_for("commits after typing", lambda: window_state(stated)["commits"] > before, timeout=10)
    readings = []
    for _ in range(5):
        readings.append(window_state(stated)["commits"])
        time.sleep(0.2)
    shot_reply = json.loads(hypr(f"-j hyprmasq screenshot {stated} /tmp/hyprmasq-p-counted.png"))
    after = window_state(stated)["commits"]
    assert readings == sorted(readings) and readings[-1] <= shot_reply["commits"] <= after, (before, readings, shot_reply, after)
    assert json.loads(hypr(f"-j hyprmasq screenshot {windows[1][1]} /tmp/hm-p-green.png"))["commits"] is None
    # A popup that opens and closes without any input counts. Nothing reads the counter in between, so the popup
    # has to be watched as it appears.
    focus_workspace(31)
    spawn("hyprmasq-focus-probe popup hm-p-popup", "p-popup")
    wait_for("popup probe", lambda: client("hm-p-popup") is not None)
    focus_workspace(4)
    popup_owner = client("hm-p-popup")["address"]
    open_socket(popup_owner)
    time.sleep(0.5)
    before = window_state(popup_owner)["commits"]
    # The brackets keep the pattern from matching the shell that runs pkill.
    machine.succeed("pkill -USR1 -f 'hyprmasq-focus-probe [p]opup'")
    machine.wait_until_succeeds("grep -q 'configured popup' /tmp/hyprmasq-p-popup.log", timeout=10)
    time.sleep(0.5)
    # Its appearance and its first buffer: a scan only when the counter is read would miss the buffer.
    opened = window_state(popup_owner)["commits"]
    assert opened >= before + 2, (before, opened)
    machine.succeed("pkill -USR1 -f 'hyprmasq-focus-probe [p]opup'")
    machine.wait_until_succeeds("grep -q 'popup closed' /tmp/hyprmasq-p-popup.log", timeout=10)
    wait_for("popup gone", lambda: window_state(popup_owner)["commits"] > opened, timeout=10)

with subtest("every socket has its own id, which the replies with its counter carry"):
    first = window_state(stated)["socketId"]
    assert first and eis_entry(stated)["socketId"] == first, first
    assert re.search(rf"^socketId: {re.escape(first)}$", hypr(f"hyprmasq state {stated}"), re.M)
    shot_reply = json.loads(hypr(f"-j hyprmasq screenshot {stated} /tmp/hyprmasq-p-socket-id.png"))
    assert shot_reply["socketId"] == first, shot_reply
    reply = json.loads(hypr(f"-j hyprmasq wait {stated} since {shot_reply['commits']} quiet 50 deadline 1000"))
    assert reply["socketId"] == first, reply
    assert json.loads(hypr(f"-j hyprmasq screenshot {windows[1][1]} /tmp/hm-p-green.png"))["socketId"] is None
    assert window_state(windows[1][1])["socketId"] is None
    # Opened again, the socket has another id, and its counter starts again.
    assert hypr(f"hyprmasq eis close {stated}") == "ok"
    reopened = json.loads(hypr(f"-j hyprmasq eis open {stated}"))
    assert reopened["path"] == stated_path and reopened["socketId"] not in (None, first), reopened
    state = window_state(stated)
    assert state["socketId"] == reopened["socketId"] and state["commits"] < shot_reply["commits"], (state, shot_reply)

with subtest("waiting for a change since a commit count"):
    def wait_since(address, arguments):
        return json.loads(hypr(f"-j hyprmasq wait {address} {arguments}"))

    # Typing redraws the hidden shell, also before the wait starts.
    base = window_state(stated)["commits"]
    send(stated_path, "type", "echo changed<enter>")
    reply = wait_since(stated, f"since {base} expect 2000")
    assert reply["ok"] and reply["ended"] == "quiet" and reply["redrawObserved"], reply
    assert reply["commitsSince"] == reply["commits"] - base > 0 and reply["quietMs"] >= 200, reply
    # An idle window does not change within expect.
    time.sleep(1.5)
    base = window_state(stated)["commits"]
    reply = wait_since(stated, f"since {base} expect 300")
    assert reply["ended"] == "no_redraw" and not reply["redrawObserved"] and reply["commitsSince"] == 0, reply
    assert 300 <= reply["elapsedMs"] < 1000 and reply["commits"] == base, reply
    # A change before the wait ends the change phase at once.
    reply = wait_since(stated, f"since {base - 1} expect 4000 quiet 100")
    assert reply["ended"] == "quiet" and reply["redrawObserved"] and reply["commitsSince"] >= 1, reply
    assert reply["elapsedMs"] < 1000, reply
    # So it does when the wait ignores animations, since the shell's redraw was none.
    reply = wait_since(stated, f"since {base - 1} expect 4000 quiet 100 ignore animations")
    assert reply["ended"] == "quiet" and reply["redrawObserved"] and reply["elapsedMs"] < 1000, reply
    # A hidden window that keeps drawing gets frame callbacks during the wait, and never goes quiet.
    focus_workspace(32)
    drawing = foot("hm-p-drawing", "sh -c 'while :; do date +%N; sleep 0.02; done'")
    focus_workspace(4)
    open_socket(drawing)
    base = window_state(drawing)["commits"]
    reply = wait_since(drawing, f"since {base} quiet 200 deadline 1000")
    assert reply["ended"] == "timeout" and reply["redrawObserved"] and reply["commitsSince"] > 10, reply
    assert 1000 <= reply["elapsedMs"] < 1500 and reply["quietMs"] < 200, reply
    dispatch('hl.dsp.window.close({ window = "address:' + drawing + '" })')

    # cancel ends a pending wait by its id, once.
    base = window_state(stated)["commits"]
    hypr_background(f"-j hyprmasq wait {stated} since {base} expect 4000 id hm-p-cancel", "/tmp/hm-p-cancel")
    wait_for("cancel", lambda: json.loads(hypr("-j hyprmasq cancel hm-p-cancel"))["cancelled"], timeout=3)
    reply = background_reply("/tmp/hm-p-cancel", timeout=10)
    assert reply["ok"] and reply["ended"] == "cancelled" and reply["elapsedMs"] < 4000, reply
    assert json.loads(hypr("-j hyprmasq cancel hm-p-cancel")) == {"ok": True, "cancelled": False}
    assert hypr("hyprmasq cancel hm-p-cancel") == "no pending wait"

    base = window_state(stated)["commits"]
    batched = "--batch " + shlex.quote(f"hyprmasq wait {stated} since {base} expect 4000 id hm-p-batched; plugin load {plugin}")
    # A wait in a batch answers in its place once it ends, also next to a command that answers later itself, such as
    # plugin load. Hyprland keeps running while the wait runs.
    hypr_background(batched, "/tmp/hm-p-batched")
    wait_for("batched wait", lambda: json.loads(hypr("-j hyprmasq cancel hm-p-batched"))["cancelled"], timeout=3)
    machine.wait_until_succeeds("test -s /tmp/hm-p-batched", timeout=10)
    parts = [part.strip() for part in machine.succeed("cat /tmp/hm-p-batched").split("\n\n\n")]
    assert parts[0] == "cancelled" and "twice" in parts[1], parts

    # A window that closes during the wait ends it.
    focus_workspace(33)
    closing = foot("hm-p-closing")
    focus_workspace(4)
    open_socket(closing)
    base = window_state(closing)["commits"]
    hypr_background(f"-j hyprmasq wait {closing} since {base} expect 4000", "/tmp/hm-p-closed")
    time.sleep(1)
    dispatch('hl.dsp.window.close({ window = "address:' + closing + '" })')
    reply = background_reply("/tmp/hm-p-closed", timeout=10)
    assert reply["ok"] and reply["ended"] == "window_closed" and reply["elapsedMs"] < 4000, reply

with subtest("a wait that a busy app holds goes on until the app answers a ping"):
    # The shell's line comes while its foot is stopped, as an app that is busy, and foot draws it once it goes on. It
    # answers the ping first, since it draws output only 16 ms after it came.
    machine.succeed("rm -f /tmp/hm-p-busy-line")
    focus_workspace(33)
    stalling = foot("hm-p-stalling", "sh -c 'until [ -e /tmp/hm-p-busy-line ]; do sleep 0.05; done; echo line; sleep infinity'",
                    options="-o tweak.delayed-render-lower=16000000 -o tweak.delayed-render-upper=16000000")
    wait_drawn(stalling, 500)
    focus_workspace(4)
    open_socket(stalling)
    stalling_pid = client("hm-p-stalling")["pid"]
    base = window_state(stalling)["commits"]
    # An app that is not busy answers before the quiet time is over.
    reply = wait_since(stalling, f"since {base} hold busy")
    assert reply["ended"] == "quiet" and 200 <= reply["elapsedMs"] < 300 and reply["heldMs"] < 100 and not reply["redrawObserved"], reply
    machine.succeed(f"kill -STOP {stalling_pid} && touch /tmp/hm-p-busy-line")
    base = window_state(stalling)["commits"]
    reply = wait_since(stalling, f"since {base}")
    assert reply["ended"] == "quiet" and reply["elapsedMs"] < 300 and reply["heldMs"] == 0, reply
    hypr_background(f"-j hyprmasq wait {stalling} since {base} hold busy", "/tmp/hm-p-stalled")
    time.sleep(0.8)
    machine.succeed(f"kill -CONT {stalling_pid}")
    reply = background_reply("/tmp/hm-p-stalled", timeout=10)
    assert reply["ended"] == "quiet" and reply["redrawObserved"] and 800 <= reply["elapsedMs"] < 2000 and reply["quietMs"] >= 200, reply
    assert abs(reply["elapsedMs"] - 200 - reply["heldMs"]) < 50, reply
    # One that is still busy at the deadline has not settled.
    machine.succeed(f"kill -STOP {stalling_pid}")
    base = window_state(stalling)["commits"]
    reply = wait_since(stalling, f"since {base} deadline 600 hold busy")
    assert reply["ended"] == "timeout" and 600 <= reply["elapsedMs"] < 1000, reply
    # One that never answers holds up a wait for 2 seconds in all, and the next one no more until it has answered.
    reply = wait_since(stalling, f"since {base} hold busy")
    assert reply["ended"] == "quiet" and 1000 <= reply["elapsedMs"] < 2100, reply
    reply = wait_since(stalling, f"since {base} hold busy")
    assert reply["ended"] == "quiet" and 200 <= reply["elapsedMs"] < 300, reply
    machine.succeed(f"kill -CONT {stalling_pid}")
    time.sleep(0.5)
    machine.succeed(f"kill -STOP {stalling_pid}")
    base = window_state(stalling)["commits"]
    reply = wait_since(stalling, f"since {base} deadline 600 hold busy")
    assert reply["ended"] == "timeout", reply
    machine.succeed(f"kill -CONT {stalling_pid}")
    assert json.loads(hypr(f"-j hyprmasq wait {stalling} since {base} hold still"))["code"] == "invalid_arguments"
    dispatch('hl.dsp.window.close({ window = "address:' + stalling + '" })')

with subtest("a wait for answers ends once the app has answered that many pings"):
    focus_workspace(33)
    answering = foot("hm-p-answering")
    wait_drawn(answering, 500)
    focus_workspace(4)
    open_socket(answering)
    reply = wait_since(answering, "since 0 answers 100 deadline 2000")
    assert reply["ended"] == "answered" and reply["elapsedMs"] < 500, reply
    # The answer itself ends the wait, not the plugin's next look 16 ms later. The best of ten leaves a slow machine room.
    quickest = min(wait_since(answering, "since 0 answers 1 deadline 2000")["elapsedMs"] for _ in range(10))
    assert quickest < 10, quickest
    answering_pid = client("hm-p-answering")["pid"]
    machine.succeed(f"kill -STOP {answering_pid}")
    reply = wait_since(answering, "since 0 answers 1 deadline 400")
    machine.succeed(f"kill -CONT {answering_pid}")
    assert reply["ended"] == "timeout" and reply["elapsedMs"] >= 400, reply
    reply = wait_since(answering, "since 0 answers 100 deadline 2000")
    assert reply["ended"] == "answered", reply
    dispatch('hl.dsp.window.close({ window = "address:' + answering + '" })')

with subtest("a wait for a change without a deadline answers before hyprctl gives up"):
    # hyprctl stops reading after 5 seconds, so the default deadline is 4500 ms.
    time.sleep(1.5)
    base = window_state(stated)["commits"]
    started = time.monotonic()
    reply = json.loads(hypr(f"-j hyprmasq wait {stated} since {base} expect 10000"))
    took = time.monotonic() - started
    assert reply["ok"] and reply["ended"] == "timeout" and not reply["redrawObserved"], reply
    assert 4500 <= reply["elapsedMs"] < 4900 and took < 5, (reply, took)

with subtest("a hidden window keeps drawing during a long wait"):
    # The shell prints for 3 seconds after the last key. Input alone gives a hidden window frame callbacks for a
    # second; the wait keeps them coming, past hyprctl's 5 seconds.
    base = window_state(stated)["commits"]
    send(stated_path, "type", "for i in $(seq 30); do echo line $i; sleep 0.1; done<enter>")
    hypr_socket_background(f"j/hyprmasq wait {stated} since {base} expect 2000 quiet 2000 deadline 15000", "/tmp/hm-p-long")
    time.sleep(2)
    middle = window_state(stated)["commits"]
    reply = background_reply("/tmp/hm-p-long")
    assert reply["ok"] and reply["ended"] == "quiet" and reply["commits"] > middle, (middle, reply)
    assert 4500 <= reply["elapsedMs"] < 15000 and reply["quietMs"] >= 2000, reply
    machine.copy_from_machine(screenshot(stated, "p-long"))


def commits_over(address, seconds):
    before = window_state(address)["commits"]
    time.sleep(seconds)
    return window_state(address)["commits"] - before


with subtest("a hidden window keeps drawing while a sender pauses between inputs"):
    # The shell keeps printing, which foot draws only with frame callbacks. Input gives them for a second; a sender
    # that is still connected keeps them coming, and they stop once the plugin finds it gone: at once when libeis
    # reports the disconnect, and otherwise at the next ping, which an idle sender gets every second.
    focus_workspace(21)
    painter = foot("hm-p-painter", "sh -c 'while :; do date +%N; sleep 0.02; done'")
    focus_workspace(4)
    painter_path = open_socket(painter)
    alice(f"nohup sh -c {shlex.quote(f'hyprmasq-input --socket {painter_path} move 10 10 sleep 3000; echo $? > /tmp/hm-p-paused.status')} > /dev/null 2>&1 &")
    time.sleep(1.5)
    assert commits_over(painter, 1) > 10
    machine.wait_until_succeeds("test -s /tmp/hm-p-paused.status", timeout=10)
    time.sleep(1.5)
    assert commits_over(painter, 1) <= 3

with subtest("a wait keeps a window drawing that is hidden while it runs"):
    # Visible at the start of the wait, the window gets its frame callbacks from Hyprland. Once it is hidden, only
    # the wait sends them. Its quiet is longer than its deadline: the shell's output becomes an animation after 2
    # seconds, after which the window would count as quiet.
    focus_workspace(21)
    time.sleep(0.5)
    base = window_state(painter)["commits"]
    hypr_background(f"-j hyprmasq wait {painter} since {base} quiet 5000 deadline 4000", "/tmp/hm-p-hidden-wait")
    time.sleep(0.3)
    focus_workspace(4)
    time.sleep(0.3)
    assert commits_over(painter, 1) > 10
    reply = background_reply("/tmp/hm-p-hidden-wait")
    assert reply["ended"] == "timeout" and reply["redrawObserved"], reply
    dispatch(f'hl.dsp.window.close({{ window = "address:{painter}" }})')


def draws_for_sleeping_sender(name, address):
    """A hidden window whose shell keeps printing stands still, and draws for a sender that has its devices and has sent
    nothing. The window holds no lease, whose start would feed it as well."""
    path = open_socket(address)
    time.sleep(1)
    assert commits_over(address, 2) <= 5, window_state(address)
    focus, base = snapshot(), window_state(address)["commits"]
    run_input_background(name, path, "sleep", 60000)
    # XWayland commits once a second without frame callbacks, so 40 commits take them, and leave a slow machine room.
    wait_for(f"{name} drawing for the sleeping sender", lambda: window_state(address)["commits"] >= base + 40, timeout=20)
    machine.fail(f"test -s /tmp/{name}.status")
    assert snapshot() == focus, snapshot()
    assert hypr(f"hyprmasq eis close {address}") == "ok"
    input_result(name)
    dispatch(f'hl.dsp.window.close({{ window = "address:{address}" }})')
    wait_for(f"{name} closed", lambda: all(c["address"] != address for c in clients()))


printing = "sh -c 'while :; do date +%N; sleep 0.02; done'"

with subtest("a hidden app that waits for each of its frames to be presented draws while it is driven, on a still screen"):
    # Nothing on the user's workspace draws, so the monitor presents nothing, and only hyprmasq lets the probe go on, which
    # draws with both barriers of wp_fifo_v1 as Vulkan apps do. The colors of its frames, by their number.
    swap_colors = [(0x22, 0x66, 0xCC), (0xCC, 0x66, 0x22), (0x22, 0xAA, 0x44), (0xAA, 0x22, 0x88), (0x88, 0x88, 0x22)]

    def swap_frames():
        return int(machine.succeed("grep -c ' frame ' /tmp/hyprmasq-p-fifo.log"))

    def swap_shown(name):
        # A point of the probe's 320×240 surface in its 640×480 window both where the release draws it, at the top left,
        # and where Hyprland main does, centered.
        path, reply = shot(swapper, name)
        return pixels(path, (240, 180))[0], reply

    swap_command = "exec hyprmasq-swapchain-probe hm-p-fifo fifo > /tmp/hyprmasq-p-fifo.log 2>&1"
    swapper = alice(f"{ipc} hyprmasq-launch --workspace hm-p-fifo -- sh -c {shlex.quote(swap_command)}").strip()
    machine.wait_until_succeeds("grep -q ' ready$' /tmp/hyprmasq-p-fifo.log", timeout=20)
    # Frames that it draws before it has a socket wait too, and the first wait shows them and counts that as a redraw.
    machine.succeed("pkill -USR1 -f '^hyprmasq-swapchain-probe hm-p-fifo '")
    wait_for("the probe held back without a socket", lambda: window_state(swapper)["starved"], timeout=10)
    swap_path = open_socket(swapper)
    reply = json.loads(hypr(f"-j hyprmasq wait {swapper} since 0 expect 1000 quiet 200 deadline 4000"))
    assert reply["ended"] == "quiet" and swap_frames() == 13 and not window_state(swapper)["starved"], (reply, machine.succeed("cat /tmp/hyprmasq-p-fifo.log"))
    for swap_round in range(3):
        base = window_state(swapper)["commits"]
        send(swap_path, "keys", "space")
        reply = json.loads(hypr(f"-j hyprmasq wait {swapper} since {base} expect 1000 quiet 200 deadline 4000"))
        swap_log = machine.succeed("cat /tmp/hyprmasq-p-fifo.log")
        assert reply["ended"] == "quiet" and reply["commitsSince"] == 4 and reply["elapsedMs"] < 1000, (reply, swap_log)
        swap_drawn = 13 + 4 * (swap_round + 1)
        assert swap_frames() == swap_drawn, (swap_drawn, swap_log)
        pixel, reply = swap_shown(f"fifo-{swap_round}")
        assert near(pixel, swap_colors[(swap_drawn - 1) % 5]) and not reply["starved"] and not reply["outdated"], (pixel, swap_drawn, reply)
    # Once nothing drives it, it is held back again: the first of the frames that it draws on its own shows, and two more
    # wait with the other buffers. The state says so, and a capture shows the last of them and lets it draw a few more.
    time.sleep(1.5)
    machine.succeed("pkill -USR1 -f '^hyprmasq-swapchain-probe hm-p-fifo '")
    wait_for("the probe held back", lambda: window_state(swapper)["outdated"], timeout=10)
    time.sleep(1)
    held = swap_frames()
    assert swap_drawn < held <= swap_drawn + 3, (swap_drawn, machine.succeed("cat /tmp/hyprmasq-p-fifo.log"))
    pixel, reply = swap_shown("fifo-held")
    assert near(pixel, swap_colors[(held - 1) % 5]) and reply["outdated"], (pixel, held, reply)
    time.sleep(1)
    assert held < swap_frames() <= held + 3, (held, machine.succeed("cat /tmp/hyprmasq-p-fifo.log"))
    reply = json.loads(hypr(f"-j hyprmasq wait {swapper} since {window_state(swapper)['commits']} expect 1000 quiet 200 deadline 4000"))
    assert reply["ended"] == "quiet" and swap_frames() == swap_drawn + 12, (reply, machine.succeed("cat /tmp/hyprmasq-p-fifo.log"))
    pixel, reply = swap_shown("fifo-end")
    assert near(pixel, swap_colors[(swap_drawn + 12 - 1) % 5]) and not reply["outdated"], (pixel, reply)
    # A capture, not a wait, shows the frames that waited as this socket opens. The counter then has each later frame once.
    assert hypr(f"hyprmasq eis close {swapper}") == "ok"
    machine.succeed("pkill -USR1 -f '^hyprmasq-swapchain-probe hm-p-fifo '")
    wait_for("the probe held back without a socket again", lambda: window_state(swapper)["starved"], timeout=10)
    time.sleep(1)
    open_socket(swapper)
    swap_opened = swap_frames()
    swap_shown("fifo-reopened")
    time.sleep(1)
    assert swap_opened < swap_frames() <= swap_opened + 3, (swap_opened, machine.succeed("cat /tmp/hyprmasq-p-fifo.log"))
    reply = json.loads(hypr(f"-j hyprmasq wait {swapper} since {window_state(swapper)['commits']} expect 1000 quiet 200 deadline 4000"))
    assert reply["ended"] == "quiet" and swap_frames() == swap_drawn + 24, (reply, machine.succeed("cat /tmp/hyprmasq-p-fifo.log"))
    assert window_state(swapper)["commits"] == swap_frames() - swap_opened, (window_state(swapper), swap_opened, machine.succeed("cat /tmp/hyprmasq-p-fifo.log"))
    # A wait that finds a single frame, which nothing held back, stands for its present all the same. So what the probe
    # draws on its own afterwards makes it outdated, not starved.
    assert hypr(f"hyprmasq eis close {swapper}") == "ok"
    machine.succeed("pkill -USR2 -f '^hyprmasq-swapchain-probe hm-p-fifo '")
    wait_for("one more frame", lambda: swap_frames() == swap_drawn + 25, timeout=10)
    open_socket(swapper)
    hypr(f"-j hyprmasq wait {swapper} since 0 expect 100 quiet 100 deadline 1000")
    machine.succeed("pkill -USR1 -f '^hyprmasq-swapchain-probe hm-p-fifo '")
    wait_for("the probe held back after a single frame", lambda: window_state(swapper)["outdated"] or window_state(swapper)["starved"], timeout=10)
    assert not window_state(swapper)["starved"], window_state(swapper)
    dispatch(f'hl.dsp.window.close({{ window = "address:{swapper}" }})')
    wait_for("hm-p-fifo closed", lambda: client("hm-p-fifo") is None)

with subtest("a covered app whose frames Hyprland holds back is not let go, and draws once it is shown"):
    def swap_under_frames():
        return int(machine.succeed("grep -c ' frame ' /tmp/hyprmasq-p-fifo-under.log"))

    focus_workspace(23)
    spawn("hyprmasq-swapchain-probe hm-p-fifo-under fifo", "p-fifo-under")
    wait_for("hm-p-fifo-under", lambda: client("hm-p-fifo-under") is not None)
    machine.wait_until_succeeds("grep -q ' ready$' /tmp/hyprmasq-p-fifo-under.log", timeout=20)
    swap_under = client("hm-p-fifo-under")["address"]
    open_socket(swap_under)
    swap_over = cover(swap_under, "hm-p-fifo-over", "tab")
    # The probe is the tab that shows as its workspace goes, so Hyprland holds its frames back until a monitor presents.
    dispatch(f'hl.dsp.focus({{ window = "address:{swap_under}" }})')
    wait_for("the probe's tab", lambda: client("hm-p-fifo-under")["visible"])
    focus_workspace(4)
    machine.succeed("pkill -USR1 -f '^hyprmasq-swapchain-probe hm-p-fifo-under '")
    wait_for("the probe held back", lambda: window_state(swap_under)["starved"], timeout=10)
    # Its workspace shows again with the other tab, and no present reaches the window under it.
    dispatch(f'hl.dsp.focus({{ window = "address:{swap_over}" }})')
    wait_for("the other tab", lambda: snapshot() == (23, swap_over) and not client("hm-p-fifo-under")["visible"])
    time.sleep(1)
    assert swap_under_frames() < 13, machine.succeed("cat /tmp/hyprmasq-p-fifo-under.log")
    # Neither a wait nor a shot applies one, there and on a hidden workspace: Hyprland would hold back none of those after it.
    swap_held = swap_under_frames()
    for swap_workspace in (23, 4):
        focus_workspace(swap_workspace)
        hypr(f"-j hyprmasq wait {swap_under} since {window_state(swap_under)['commits']} expect 500 quiet 200 deadline 2000")
        path, reply = shot(swap_under, f"fifo-covered-{swap_workspace}")
        time.sleep(1)
        assert swap_under_frames() == swap_held and not reply["starved"], (swap_workspace, swap_held, reply, machine.succeed("cat /tmp/hyprmasq-p-fifo-under.log"))
    dispatch(f'hl.dsp.focus({{ window = "address:{swap_under}" }})')
    wait_for("the rest of its frames", lambda: swap_under_frames() == 13, timeout=10)
    for address in (swap_under, swap_over):
        dispatch(f'hl.dsp.window.close({{ window = "address:{address}" }})')
    wait_for("both windows closed", lambda: all(c["address"] not in (swap_under, swap_over) for c in clients()))
    focus_workspace(4)

with subtest("a hidden window beside the user's focused one of its connection draws while a sender only sleeps"):
    # Such a window can hold no lease, and an act of only a pause sends it no input either.
    spawn("foot --server=/tmp/hyprmasq-p-pause.sock", "p-pause-server")
    machine.wait_until_succeeds("test -S /tmp/hyprmasq-p-pause.sock")
    focus_workspace(21)
    pause_hidden = foot("hm-p-pause-hidden", printing, executable="footclient -s /tmp/hyprmasq-p-pause.sock")
    focus_workspace(22)
    pause_focused = foot("hm-p-pause-focused", "sleep 600", executable="footclient -s /tmp/hyprmasq-p-pause.sock")
    wait_for("the focused footclient", lambda: snapshot() == (22, pause_focused))
    state = window_state(pause_hidden)
    assert state["capabilities"]["shared"] and not state["capabilities"]["lease"], state
    draws_for_sleeping_sender("hm-p-pause-hidden", pause_hidden)
    dispatch(f'hl.dsp.window.close({{ window = "address:{pause_focused}" }})')
    focus_workspace(4)

with subtest("a hidden X11 window draws while a sender only sleeps"):
    focus_workspace(21)
    pause_x11 = xterm("hm-p-pause-x11", printing)
    focus_workspace(4)
    state = window_state(pause_x11)
    assert state["xwayland"] and not state["capabilities"]["lease"], state
    draws_for_sleeping_sender("hm-p-pause-x11", pause_x11)

with subtest("a window that a tab or a full-screen window covers on the visible workspace draws while it is driven, and only then"):
    for how in ("tab", "fullscreen"):
        focus_workspace(23)
        # focus-probe's video mode draws at every frame callback that it gets.
        spawn(f"hyprmasq-focus-probe video hm-p-under-{how}", f"p-under-{how}")
        wait_for(f"hm-p-under-{how}", lambda: client(f"hm-p-under-{how}") is not None)
        under = client(f"hm-p-under-{how}")["address"]
        under_path = open_socket(under)
        covering = cover(under, f"hm-p-over-{how}", how)
        under_focus = snapshot()
        # On the workspace that the user looks at, and Hyprland sends it no frame callbacks.
        assert client(f"hm-p-under-{how}")["workspace"]["id"] == 23 and commits_over(under, 1) <= 3, client(f"hm-p-under-{how}")
        under_base = window_state(under)["commits"]
        run_input_background(f"hm-p-under-{how}", under_path, "sleep", 60000)
        wait_for(f"hm-p-under-{how} drawing for the sleeping sender", lambda: window_state(under)["commits"] >= under_base + 40, timeout=20)
        alice("pkill hyprmasq-input")
        time.sleep(2)
        assert commits_over(under, 1) <= 3
        # Input that changes the window gets its redraw, and the shot shows it.
        under_base = window_state(under)["commits"]
        send(under_path, "move", 300, 200, "click")
        reply = json.loads(hypr(f"-j hyprmasq wait {under} since {under_base} expect 1000 quiet 100 deadline 4000"))
        assert reply["redrawObserved"] and "content" in [event for _, event in probe_events(f"p-under-{how}")], reply
        path, reply = shot(under, f"under-{how}")
        assert near(pixels(path, (60, reply["height"] - 60))[0], (0xEE, 0xEE, 0xEE)), reply
        assert snapshot() == under_focus, snapshot()
        for address in (under, covering):
            dispatch(f'hl.dsp.window.close({{ window = "address:{address}" }})')
        wait_for("both windows closed", lambda: all(c["address"] not in (under, covering) for c in clients()))

with subtest("a driven window that Hyprland draws gets no more frame callbacks than the monitor has frames"):
    # A window over a full-screen one, which the test above would take for covered if it went by the full-screen window.
    focus_workspace(24)
    beneath = foot("hm-p-beneath", "sleep 600")
    spawn("hyprmasq-focus-probe video hm-p-above", "p-above")
    wait_for("hm-p-above", lambda: client("hm-p-above") is not None)
    above = client("hm-p-above")["address"]
    float_window(above, 100, 100, 300, 300)
    for address in (beneath, above):
        dispatch(f'hl.dsp.focus({{ window = "address:{address}" }})')
        if address == beneath:
            dispatch('hl.dsp.window.fullscreen({ mode = "fullscreen" })')
    wait_for("the video over the full-screen window", lambda: client("hm-p-above")["visible"] and client("hm-p-beneath")["fullscreen"] == 2)
    run_input_background("hm-p-above", open_socket(above), "sleep", 60000)
    time.sleep(1)
    started, base = time.monotonic(), window_state(above)["commits"]
    time.sleep(3)
    drawn = window_state(above)["commits"] - base
    machine.log(f"a driven window over a full-screen one: {drawn} frames in {time.monotonic() - started:.2f} s")
    assert 10 < drawn <= 75 * (time.monotonic() - started), drawn
    alice("pkill hyprmasq-input")
    for address in (above, beneath):
        dispatch(f'hl.dsp.window.close({{ window = "address:{address}" }})')
    wait_for("both windows closed", lambda: all(c["address"] not in (above, beneath) for c in clients()))
    focus_workspace(4)

with subtest("a wait does not wait for most of a window that draws without a pause, as a video does"):
    # focus-probe's video mode redraws most of its window at every frame callback, as a video or a 3D view. A box of
    # that size can be the window's answer to input, so it is an animation only once it has been drawn without a pause
    # for 2 seconds. Visible, the window draws on its own.
    focus_workspace(25)
    spawn("hyprmasq-focus-probe video hm-p-video", "p-video")
    wait_for("the video probe", lambda: client("hm-p-video") is not None)
    video = client("hm-p-video")["address"]
    video_path = open_socket(video)
    time.sleep(2.5)

    def video_wait():
        reply = wait_since(video, f"since {window_state(video)['commits']} quiet 200 deadline 6000")
        machine.log(f"a wait for a window with a video: {reply}")
        assert reply["ok"] and reply["ended"] == "quiet" and len(reply["animated"]) == 1, reply
        assert reply["animated"][0]["width"] >= 500 and reply["animated"][0]["height"] >= 250, reply
        return reply["elapsedMs"]

    # It has drawn for longer than that by now, so the wait ends as soon as nothing but the video has drawn. drawn never
    # takes so large a box for an animation, since what the window draws within it cannot be told from the video.
    base = window_state(video)["commits"]
    assert video_wait() < 1000
    assert hypr(f"hyprmasq drawn {video} since {base}") == "changes"
    # After input the window gets a second to answer, in which what it draws there is no animation.
    send(video_path, "move", 10, 10)
    assert 500 <= video_wait() < 2000
    # A click draws a block under the video, and the wait ends as after other input.
    send(video_path, "move", 300, 200, "click")
    assert video_wait() < 2000 and "content" in [event for _, event in probe_events("p-video")]
    # Hidden, the window draws only while a wait sends it frame callbacks, so its drawing starts over with each wait.
    focus_workspace(4)
    time.sleep(0.5)
    assert 1800 <= video_wait() < 4000
    dispatch(f'hl.dsp.window.close({{ window = "address:{video}" }})')
    # A shell that prints without a pause scrolls its whole window, which is such a box too.
    stream = foot("hm-p-stream", "sh -c 'while :; do date +%N; sleep 0.02; done'")
    open_socket(stream)
    reply = wait_since(stream, f"since {window_state(stream)['commits']} quiet 200 deadline 6000")
    assert reply["ended"] == "quiet" and reply["elapsedMs"] < 4000 and any(box["height"] >= 300 for box in reply["animated"]), reply
    dispatch(f'hl.dsp.window.close({{ window = "address:{stream}" }})')

with subtest("drawn tells the frames of an animation since a counter value from other drawing"):
    # A digit at the top left of a hidden foot window counts ten times a second, a small box that keeps redrawing: the
    # plugin takes it for an animation once it has redrawn for a second. A line that the script prints further down
    # once a file is there is a change. Once another file is there, it prints the digit's whole line, a box around the
    # digit's, which the plugin's waits take for the animation and drawn does not. Waits give the window its frame
    # callbacks.
    machine.succeed("printf '%s\\n' 'printf \"\\033[?25l\"; i=0' 'while :; do printf \"\\033[1;1H%d\" $((i % 10)); i=$((i + 1)); if [ -e /tmp/hm-p-line ]; then rm -f /tmp/hm-p-line; printf \"\\033[9;1Hline\"; fi; if [ -e /tmp/hm-p-wide ]; then rm -f /tmp/hm-p-wide; printf \"\\033[1;1H%d and the rest of its line\" $((i % 10)); fi; sleep 0.1; done' > /tmp/hm-p-tick.sh")
    focus_workspace(21)
    ticking = foot("hm-p-ticking", "sh /tmp/hm-p-tick.sh")
    focus_workspace(4)
    assert json.loads(hypr(f"-j hyprmasq drawn {ticking} since 0"))["code"] == "no_socket"
    open_socket(ticking)

    def drawn_since(commits):
        return json.loads(hypr(f"-j hyprmasq drawn {ticking} since {commits}"))

    def feed(commits, arguments):
        return json.loads(hypr(f"-j hyprmasq wait {ticking} since {commits} {arguments} ignore animations"))

    # The window settles once the digit has become an animation, and then draws nothing else for a second.
    settled = feed(window_state(ticking)["commits"], "expect 3000 quiet 300 deadline 4000")
    assert settled["ok"] and settled["ended"] == "quiet" and settled["animated"], settled
    base = settled["commits"]
    assert feed(base, "expect 1000 quiet 100 deadline 3000")["ended"] == "no_redraw"
    # The wait's last frame callback is still to be answered: the window draws once more, with the digit's next count, up to
    # 0.1 s after the wait. That frame has to come before the counter is read, or it comes between the two replies below.

    def rests():
        commits = window_state(ticking)["commits"]
        time.sleep(0.5)
        return window_state(ticking)["commits"] == commits

    wait_for("the last frame of the ticking window", rests)
    animation = drawn_since(base)
    assert animation["ok"] and animation["onlyAnimation"] and animation["commitsSince"] == animation["commits"] - base >= 3, animation
    assert animation["animated"] and all(box["x"] <= 2 and box["y"] <= 2 and box["height"] < 60 for box in animation["animated"]), animation
    assert hypr(f"hyprmasq drawn {ticking} since {base}") == "animation"
    # Without frame callbacks the hidden window draws nothing, so nothing came after the counter of that reply.
    nothing = drawn_since(animation["commits"])
    assert nothing["onlyAnimation"] and nothing["commitsSince"] == 0 and nothing["animated"] == [], nothing
    assert hypr(f"hyprmasq drawn {ticking} since {animation['commits']}") == "nothing"
    # The line is a frame that is no animation, while the digit goes on counting.
    alice("touch /tmp/hm-p-line")
    lined = feed(animation["commits"], "expect 2000 quiet 300 deadline 4000")
    assert lined["ended"] == "quiet" and lined["redrawObserved"], lined
    machine.succeed("test ! -e /tmp/hm-p-line")
    changed = drawn_since(base)
    assert changed["ok"] and not changed["onlyAnimation"] and changed["animated"] == [] and changed["commitsSince"] > animation["commitsSince"], changed
    assert hypr(f"hyprmasq drawn {ticking} since {base}") == "changes"
    # What came after the line is the digit alone again.
    assert feed(lined["commits"], "expect 1000 quiet 100 deadline 3000")["ended"] == "no_redraw"
    after = drawn_since(lined["commits"])
    assert after["onlyAnimation"] and after["commitsSince"] >= 3 and after["animated"], after
    # The digit's line, drawn whole in one frame, is new content around the animation.
    alice("touch /tmp/hm-p-wide")
    wide = feed(after["commits"], "expect 1000 quiet 100 deadline 3000")
    machine.succeed("test ! -e /tmp/hm-p-wide")
    assert wide["ended"] == "no_redraw" and any(box["width"] > 100 for box in wide["animated"]), wide
    around = drawn_since(after["commits"])
    assert around["ok"] and not around["onlyAnimation"] and around["animated"] == [], around
    above = drawn_since(after["commits"] + 1000)
    assert not above["ok"] and above["code"] == "invalid_arguments", above
    assert json.loads(hypr(f"-j hyprmasq drawn {ticking} until 3"))["code"] == "invalid_arguments"
    dispatch(f'hl.dsp.window.close({{ window = "address:{ticking}" }})')

with subtest("unloading answers pending waits with code unloaded"):
    base = window_state(stated)["commits"]
    hypr_background(f"-j hyprmasq wait {stated} since {base} expect 4000", "/tmp/hm-p-unload")
    time.sleep(1)
    assert hypr(f"plugin unload {plugin}") == "ok"
    reply = background_reply("/tmp/hm-p-unload", timeout=10)
    assert not reply["ok"] and reply["code"] == "unloaded" and "unloaded" in reply["error"], reply
    assert hypr(f"plugin load {plugin}") == "ok"
    assert json.loads(hypr("-j hyprmasq eis list")) == {"ok": True, "sockets": []}
    assert window_state(stated)["commits"] is None

with subtest("unloading removes the socket directories that the plugin made, while nothing else is in them"):
    root = f"{runtime}/hyprmasq"
    # Another instance's directory keeps the shared one.
    path = open_socket(stated)
    alice(f"mkdir -p -m 700 {root}/hm-other-instance")
    assert hypr(f"plugin unload {plugin}") == "ok"
    machine.succeed(f"test ! -e {path} && test ! -e {path}.lock && test ! -e {instance_dir} && test -d {root}/hm-other-instance")
    assert hypr(f"plugin load {plugin}") == "ok"
    # Another program's file, as hyprmasq-mcp's locks, keeps the instance's directory, and the plugin's go.
    path = open_socket(stated)
    alice(f"touch {instance_dir}/hm-keep.lock")
    assert hypr(f"plugin unload {plugin}") == "ok"
    assert machine.succeed(f"ls -A {instance_dir}").split() == ["hm-keep.lock"]
    assert hypr(f"plugin load {plugin}") == "ok"
    # Made by the plugin and left empty, both go.
    alice(f"rm {instance_dir}/hm-keep.lock && rmdir {instance_dir} {root}/hm-other-instance {root}")
    path = open_socket(stated)
    assert hypr(f"plugin unload {plugin}") == "ok"
    machine.succeed(f"test ! -e {root}")
    assert hypr(f"plugin load {plugin}") == "ok"
    assert json.loads(hypr("-j hyprmasq eis list")) == {"ok": True, "sockets": []}
