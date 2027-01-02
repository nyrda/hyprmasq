# Programs that read which keys are down once a frame, as games do, natively and in Wine on X11, each alone on a hidden
# workspace. They also count the presses that came as events, so a press that a frame missed shows as the difference.
gk_agent = Mcp("game-keys")
gk_agent.initialize()
gk_wine = f"{x_env} WINEPREFIX=/tmp/hm-games/x11 WINEDLLOVERRIDES='mscoree,mshtml=' WINEDEBUG=-all"
alice("mkdir /tmp/hm-games")  # Wine makes a prefix only in a directory of its user's
alice(f"timeout 180 env {gk_wine} wineboot -i > /tmp/hyprmasq-games-wineboot.log 2>&1")
alice(f"timeout 60 env {gk_wine} wine reg add 'HKCU\\Software\\Wine\\Drivers' /v Graphics /d x11 /f > /dev/null 2>&1")
alice("env WINEPREFIX=/tmp/hm-games/x11 wineserver -w")


def gk_open(name, command):
    title = f"hm-gk-{name}"
    focus_workspace(95)
    spawn(command.format(title), title)
    wait_for(title, lambda: client(title) is not None, timeout=120)
    time.sleep(1)
    focus_workspace(4)
    dispatch(f'hl.dsp.focus({{ window = "address:{visible}" }})')
    wait_for("foot focus", lambda: snapshot() == (4, visible))
    return title, client(title)["address"]


def gk_close(title, window):
    dispatch(f'hl.dsp.window.close({{ window = "address:{window}" }})')
    wait_for(f"{title} closed", lambda: client(title) is None)


def gk_act(window, actions, **args):
    result = gk_agent.call("act", {"window": window, "actions": actions, "capture": "none", **args})
    assert not result.is_error and result.data["actions"]["delivery"] == "complete", result
    return result


def gk_seen(title, code, window, actions, **args):
    """How many presses of the key came as events from the actions, and how many the program saw in a frame."""
    def counts():
        found = re.findall(rf"(?m)^{code} events (\d+) polled (\d+)", machine.succeed(f"cat /tmp/hyprmasq-{title}.log").replace("\r", ""))
        return tuple(map(int, found[-1])) if found else (0, 0)
    before = counts()
    gk_act(window, actions, **args)
    time.sleep(0.5)
    return tuple(a - b for a, b in zip(counts(), before))


# 20 presses whose times move through the frames.
gk_keys = [a for i in range(20) for a in (["key", "a"], ["pause", 7 * i % 33])]
gk_chords = [a for i in range(20) for a in (["key", ["ctrl", "a"]], ["pause", 7 * i % 33])]

with subtest("act holds keys over a frame in games, which miss the short presses of other apps"):
    for name, command, code, game in [
        ("plain", "hyprmasq-game-probe {} 30", 30, False),
        ("content", "hyprmasq-game-probe {} 30 game", 30, True),
        ("steam", "env SteamAppId=480 hyprmasq-game-probe {} 30", 30, True),
        ("locked", "hyprmasq-game-probe {} 30 lock", 30, True),
        ("vsync", "hyprmasq-game-probe {} 60 vsync game", 30, True),
        ("wine", f"env SteamAppId=480 {gk_wine} wine /etc/hyprmasq-game-probe.exe {{}} 30", 65, True),
    ]:
        title, window = gk_open(name, command)
        # The first key after the focus is none of those that count. Escape ends the lock, as for a game's menu.
        gk_act(window, [["key", "esc"], ["pause", 300]])
        if name == "locked":
            assert window_state(window)["pointer"]["lock"] is None, window_state(window)
        for actions in (gk_keys, [["key", "a", 20]], gk_chords):
            came, seen = gk_seen(title, code, window, actions)
            # A loaded machine can leave a frame out.
            assert came == 20 and (seen >= 19 if game else seen <= 17), (name, actions[0], came, seen)
        assert snapshot() == (4, visible), snapshot()
        gk_close(title, window)

with subtest("key_ms sets the pace of an agent's keys and text in its window until it changes it"):
    title, window = gk_open("pace", "hyprmasq-game-probe {} 30")
    gk_act(window, [["key", "b"], ["pause", 300]])
    for actions, args, whole in [
        ([["type", "ab" * 20]], {}, False),
        ([["type", "ab" * 20]], {"key_ms": 50}, True),
        ([["key", "a", 20]], {}, True),
        ([["key", "a", 20]], {"key_ms": 0}, False),
    ]:
        came, seen = gk_seen(title, 30, window, actions, **args)
        assert came == 20 and (seen >= 19 if whole else seen <= 17), (actions, args, came, seen)
    # 400 characters take 6 s at the usual pace, and 0.8 s at 1 ms.
    started = time.monotonic()
    came, _ = gk_seen(title, 30, window, [["type", "ab" * 200]], key_ms=1)
    assert came == 200 and time.monotonic() - started < 5, (came, time.monotonic() - started)
    assert snapshot() == (4, visible), snapshot()
    gk_close(title, window)
assert gk_agent.stop() == 0
