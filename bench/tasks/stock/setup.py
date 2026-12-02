# The stock task's hooks for bench/vm.py, which runs this file in its own namespace before it starts Hyprland.
#
# The stock check, in the toolkit of the variant (vm.nix), is started like a user would, on the visible workspace,
# and moved to the hidden workspace `stock`, not with hyprmasq's launch. The user stays on workspace 1 with the
# terminal. collect() asks the app for its state (SIGUSR1 to the process its launcher recorded in app.pid) and
# grades it, with the windows that opened from root's own log of Hyprland's events (the form task's windows.py).
#
# The app writes its state to a file that only root can open, which root opens and passes to the app as its file
# descriptor 3: no other process of the user's, such as one the agent started, can write it.

ETC = "/etc/hyprmasq-bench/stock"
STATE = "/tmp/hyprmasq-bench-stock"
# Hyprland's events, with the process of each window that opens, kept by root where the user's programs, which the
# agent can start, cannot change them.
WINDOWS = "/var/log/hyprmasq-bench-stock-windows.log"
SNAPSHOT = "/var/log/hyprmasq-bench-stock-state.json"
TITLE = "Stock check"
stock_count = stock_window = stock_pid = None


def snapshot_written():
    status, data = machine.execute(f"cat {SNAPSHOT}")
    try:
        return status == 0 and json.loads(data) is not None
    except ValueError:
        return False


def stock_shown():
    # A browser shows the page's title with its own name after it, and its window before the page has one.
    return window(lambda c: c["title"] == TITLE or c["title"].startswith(TITLE + " "))


def prepare():
    global stock_count, stock_window, stock_pid
    # The variant, from vm.nix.
    stock_count = int(machine.succeed("cat /etc/hyprmasq-bench/stock-count"))
    machine.succeed(
        f"nohup python3 /etc/hyprmasq-bench/stock-windows.py {RUNTIME}/hypr/{instance}/.socket2.sock {WINDOWS} "
        "> /tmp/hyprmasq-bench-stock-windows.log 2>&1 &"
    )
    alice(f"mkdir -p {STATE}")
    machine.succeed(f"install -m 600 /dev/null {SNAPSHOT}")
    command = f"{client_env} exec hyprmasq-bench-stock {STATE} {stock_count} 3"
    machine.succeed(
        f"nohup su - alice -c {shlex.quote(command)} 3>{SNAPSHOT} > /tmp/hyprmasq-bench-stock.log 2>&1 &"
    )
    wait_for("the stock check", lambda: stock_shown() is not None, timeout=180)
    # The app's process, which its launcher recorded: the window's own process can be a child of it, as a
    # browser's is.
    stock_window = stock_shown()["address"]
    stock_pid = int(machine.succeed(f"cat {STATE}/app.pid").strip())
    # The list is laid out once the app has told where it is scrolled to.
    wait_for("the list to be laid out", lambda: machine.execute(f"test -s {STATE}/views.jsonl")[0] == 0,
             timeout=120)
    move(stock_window, "stock")

    terminal = window(lambda c: c["title"] == "user-terminal")["address"]
    hypr("dispatch " + shlex.quote(f'hl.dsp.focus({{ window = "address:{terminal}" }})'))

    settle("the windows to settle", initial_delay=3, interval=3,
           fields=("address", "title", "workspace", "size"))
    return stock_window


def collect():
    # The app's own process, if it still runs: an app that quit wrote no state, and the run fails.
    if machine.execute(f"kill -0 {stock_pid}")[0] == 0:
        machine.succeed(f"kill -USR1 {stock_pid}")
        try:
            wait_for("the stock check's state", snapshot_written, timeout=30)
        except AssertionError:
            machine.log("the stock check wrote no state")
    check = json.loads(machine.succeed(
        f"python3 {ETC}/check.py --state {SNAPSHOT} --count {stock_count} --window {stock_window} "
        f"--events {WINDOWS} --since {vm_time}"
    ))
    for path, name in [
        (SNAPSHOT, "vm-stock-state.json"),
        (f"{STATE}/events.jsonl", "vm-stock-events.jsonl"),
        (f"{STATE}/submissions.jsonl", "vm-stock-submissions.jsonl"),
        (f"{STATE}/views.jsonl", "vm-stock-views.jsonl"),
        ("/tmp/hyprmasq-bench-stock.log", "vm-stock.log"),
        (WINDOWS, "vm-stock-windows.log"),
    ]:
        fetch(path, name)
    events = check.pop("events")
    return {"check": check, "events": events}
