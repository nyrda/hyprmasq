# The processes of a Wine prefix share one clipboard, which the prefix's desktop process reads and writes for all of them:
# on X11 as another X client than the window's, and on Wayland through data-control, as a clipboard manager does. Each
# prefix has Notepad open on a file, which saves what was pasted.


def wine(driver, command):
    display = x_env if driver == "x11" else client_env
    return f"env {display} WINEPREFIX=/tmp/hm-wine/{driver} WINEDLLOVERRIDES='mscoree,mshtml=' wine {command}"


def wine_file(driver):
    return machine.succeed(f"iconv -f cp1252 -t utf8 /tmp/hm-wine-{driver}.txt").replace("\r", "")


def wine_agent(driver, *actions):
    """The agent empties Notepad, does the actions and saves."""
    actions = [["key", "ctrl+a"], ["key", "delete"], *actions, ["key", "ctrl+s"]]
    result = wine_mcp.call("act", {"window": wine_windows[driver], "actions": actions, "capture": "none"})
    assert not result.is_error and result.data["actions"]["delivery"] == "complete", result
    assert "unread_pastes" not in result.data["actions"], result
    return result


def wine_user(driver, *keys):
    """The user focuses Notepad, empties it, presses the keys and saves, and goes back to their terminal."""
    focus_workspace(wine_workspaces[driver])
    dispatch(f'hl.dsp.focus({{ window = "address:{wine_windows[driver]}" }})')
    wait_for("Notepad focused", lambda: snapshot() == (wine_workspaces[driver], wine_windows[driver]))
    time.sleep(0.5)
    for key in ("ctrl-a", "delete", *keys, "ctrl-s"):
        send_key(key, 0.3)
    focus_workspace(4)
    dispatch(f'hl.dsp.focus({{ window = "address:{visible}" }})')
    wait_for("user's terminal focused", lambda: snapshot() == (4, visible))


wine_workspaces = {"x11": 96, "wayland": 97}
# Hyprland 0.56 sends every data-control device the primary selection, which the version that Wine binds does not have, and
# Wine's desktop process crashes on it: Wine on Wayland has no clipboard there.
if hyprland_release == "0.56":
    del wine_workspaces["wayland"]
wine_windows = {}

with subtest("the agent's paste pastes its text into Wine apps on X11 and on Wayland, and no clipboard manager gets it"):
    alice("mkdir /tmp/hm-wine")  # Wine makes a prefix only in a directory of its user's
    for driver, workspace in wine_workspaces.items():
        alice(f"timeout 180 {wine(driver, 'wineboot -i')} > /tmp/hyprmasq-wineboot.log 2>&1 || (cat /tmp/hyprmasq-wineboot.log >&2; exit 1)")
        alice(f"timeout 60 {wine(driver, '')}reg add 'HKCU\\Software\\Wine\\Drivers' /v Graphics /d {driver} /f > /dev/null 2>&1")
        alice(f"env WINEPREFIX=/tmp/hm-wine/{driver} wineserver -w; : > /tmp/hm-wine-{driver}.txt")
        focus_workspace(workspace)
        title = f"hm-wine-{driver}.txt - Notepad"
        spawn(wine(driver, f"notepad 'Z:\\tmp\\hm-wine-{driver}.txt'"), f"wine-{driver}")
        wait_for(title, lambda: client(title) is not None, timeout=120)
        assert client(title)["xwayland"] == (driver == "x11"), client(title)
        wine_windows[driver] = client(title)["address"]
        if driver == "x11":
            # Another plugin opens this window's socket, whose reply cannot wait for the lookup of the prefix's processes,
            # and act the other's. The other prefix starts later, so this lookup does not find it.
            caller = machine.succeed("cat /etc/hyprmasq-hyprctl-caller").strip()
            assert hypr(f"plugin load {caller}") == "ok"
            reply = json.loads(alice(f"{ipc} timeout 10 hyprctl -j hmcall hyprmasq eis open {wine_windows[driver]}"))
            assert reply["ok"], reply
            assert hypr(f"plugin unload {caller}") == "ok"
    focus_workspace(4)
    # The user closes an X11 app that has their focus, as a game they quit. Hyprland goes on naming its window as the
    # active one, and Wine on X11 takes keys only for a window that is named so.
    wine_closed = xterm("hm-wine-closed")
    dispatch(f'hl.dsp.focus({{ window = "address:{wine_closed}" }})')
    wait_for("the user's xterm focused", lambda: snapshot() == (4, wine_closed))
    machine.succeed(f"kill {client('hm-wine-closed')['pid']}")
    wait_for("the user's xterm closed", lambda: client("hm-wine-closed") is None)
    dispatch(f'hl.dsp.focus({{ window = "address:{visible}" }})')
    wait_for("user's terminal focused", lambda: snapshot() == (4, visible))
    wine_active = alice(f"env {x_env} xprop -root _NET_ACTIVE_WINDOW")
    assert "# 0x0" not in wine_active, wine_active
    user_copies("userclipboard", "userprimary")
    # A clipboard manager, which reads every clipboard of Hyprland's through data-control, as Wine does.
    spawn(f"env {client_env} wl-paste --watch sh -c 'cat; echo'", "wine-manager")
    machine.wait_until_succeeds("grep -q userclipboard /tmp/hyprmasq-wine-manager.log", timeout=10)
    wine_mcp = Mcp("wine")
    wine_mcp.initialize()
    for driver in wine_windows:
        for text in ("agentone", "agenttwo", "grüße\n\ttab", "".join(f"line {n} of a long text\n" for n in range(1800))):
            wine_agent(driver, ["paste", text])
            wait_for(f"the paste on {driver}", lambda: wine_file(driver) == text, timeout=15)
        # Nor does a key that pastes give it the user's clipboard.
        wine_agent(driver, ["key", "ctrl+v"])
        time.sleep(1)
        assert "userclipboard" not in wine_file(driver), wine_file(driver)
    assert user_selections() == ("userclipboard", "userprimary") and snapshot() == (4, visible)
    assert alice(f"env {x_env} xprop -root _NET_ACTIVE_WINDOW") == wine_active
    manager = machine.succeed("cat /tmp/hyprmasq-wine-manager.log")
    assert "agent" not in manager and "line 1 " not in manager, manager

with subtest("the user's paste in a Wine app pastes the user's clipboard, also once the agent has gone"):
    for driver in wine_windows:
        wine_agent(driver, ["paste", "agenttext"])
        wine_user(driver, "ctrl-v")
        wait_for(f"the user's paste on {driver}", lambda: wine_file(driver) == "userclipboard", timeout=10)
        # Wine asks for the clipboard whenever it changes, and gets none while no X11 window has the user's focus. The end
        # of the loan of an X11 window is such a change.
        wine_agent(driver, ["paste", "agenttext"])
        hypr(f"hyprmasq eis close {wine_windows[driver]}")
        wait_for("the loan ended", lambda: not hooks_installed("x11-paste"), timeout=10)
        wine_user(driver, "ctrl-v")
        wait_for(f"the user's paste on {driver} after the agent", lambda: wine_file(driver) == "userclipboard", timeout=10)
    assert user_selections() == ("userclipboard", "userprimary")

with subtest("a copy in a Wine app stays with whoever made it"):
    if "wayland" in wine_windows:
        # The agent's copy on Wayland goes to the agent clipboard, and act returns it.
        result = wine_agent("wayland", ["type", "agentcopy"], ["key", "ctrl+a"], ["key", "ctrl+c"], ["pause", 300])
        assert result.data["actions"]["copied"]["text"] == "agentcopy", result
        assert user_selections() == ("userclipboard", "userprimary")
        # The user's stays theirs: a paste of the agent's would replace the prefix's clipboard, so act types the text.
        wine_user("wayland", "u", "v", "ctrl-a", "ctrl-c")
        wait_for("the user's copy", lambda: user_selections()[0] == "uv", timeout=10)
        assert not window_state(wine_windows["wayland"])["capabilities"]["paste"]
        result = wine_agent("wayland", ["paste", "typedtext"])
        assert "types the text of the paste" in result.text, result
        wait_for("the typed text", lambda: wine_file("wayland") == "typedtext", timeout=15)
        assert user_selections()[0] == "uv" and snapshot() == (4, visible)
    assert wine_mcp.stop() == 0
    machine.succeed("pkill -f '[w]l-paste --watch'")
    for driver in wine_windows:
        alice(f"env WINEPREFIX=/tmp/hm-wine/{driver} wineserver -k")
    wait_for("Notepad closed", lambda: all(client(f"hm-wine-{driver}.txt - Notepad") is None for driver in wine_windows))
