# The steer task's hooks for bench/vm.py, which runs this file in its own namespace before it starts Hyprland.
#
# Mara's browser, Firefox, shows the game: a ferry at a jetty, a river and a berth. It is started like a user would,
# on the visible workspace, and moved to the hidden workspace `web`, not with hyprmasq's launch. The user stays on
# workspace 1 with the terminal. With HYPRMASQ_BENCH_WAYLAND_DEBUG set in the driver's environment, the browser logs
# its Wayland protocol (WAYLAND_DEBUG=1) to vm-firefox.log, for checks by hand.

HYPRLAND_ENV = "MOZ_ENABLE_WAYLAND=1"

ETC = "/etc/hyprmasq-bench/steer"
STATE = "/var/lib/hyprmasq-bench-ferry"
PROFILE = "/home/alice/.mozilla/firefox/mara"
URL = "http://games.example.test/ferry"


def page_laid_out():
    return machine.execute(f"grep -q '\"type\": \"layout\"' {STATE}/events.jsonl")[0] == 0


def prepare():
    machine.wait_for_unit("hyprmasq-bench-ferry.service")
    machine.wait_for_open_port(80)
    browser = start_browser([URL], PROFILE, f"{ETC}/user.js", HYPRLAND_ENV)
    wait_for("the game to load", page_laid_out, timeout=120)
    move(browser, "web")

    terminal = window(lambda c: c["title"] == "user-terminal")["address"]
    hypr("dispatch " + shlex.quote(f'hl.dsp.focus({{ window = "address:{terminal}" }})'))

    settle("the windows to settle", initial_delay=5, interval=5,
           fields=("address", "title", "workspace", "size"))
    return browser


def collect():
    time.sleep(2)  # the page saves a change within 250 ms, or within a second where the browser slows its timers
    check = json.loads(machine.succeed(f"python3 {ETC}/check.py --state {STATE} --since {vm_time}"))
    for path, name in [
        (f"{STATE}/state.json", "vm-steer-state.json"),
        (f"{STATE}/saves.jsonl", "vm-steer-saves.jsonl"),
        (f"{STATE}/events.jsonl", "vm-steer-events.jsonl"),
        (f"/tmp/hyprmasq-bench-{BROWSER}.log", f"vm-{BROWSER}.log"),
    ]:
        fetch(path, name)
    events = check.pop("events")
    return {"check": check, "events": events}
