"""VM fixture: a GTK 4 app whose buttons open a menu at once or later, and move what lies below them.

    hyprmasq-click-probe TITLE [--second TITLE] [--slow-keys MS] [--turn MS]

Its window TITLE has these widgets at fixed places, in window-local logical pixels:

- a column of buttons, each 160×32, at 20,20 + 40 N, that open a menu, a popover to their right: "now" while the app
  handles the click, "busy" after it did nothing else for 300 ms, "idle" from an idle callback, and "after50",
  "after100", "after200" and "after400" that many milliseconds later from a timer, and "stalls" from a timer after
  100 ms, once the app did nothing else for 200 ms
- a check button "last" at 20,360 160×32, which no menu covers
- two columns of 32 pixels a row, at 200,120 and 200,260: a button, a row that the button shows or hides, at once in the
  first and sliding for 250 ms in the second, and two check buttons, which move down for the row
- a third such column at 400,190, whose row starts to slide 80 ms after the click, and a fourth at 400,330, whose row
  does once the app did nothing else for 300 ms
- two entries, at 400,20 and 400,70 160×34, and a dropdown of the planets at 400,130 160×34

With --second, the app has a second window of that title with the same widgets. With --slow-keys, each key that the first
window gets keeps the app busy for that long, and has it flush its requests and read its events in the middle of that,
as creating a surface does. With --turn, the app is busy for that long in every turn of its loop that has nothing more urgent
to do, as one is that draws a heavy scene all the time, so it answers everything only after that.

It logs to stdout after a CLOCK_MONOTONIC timestamp in milliseconds: "press" for each press that the window gets,
"clicked NAME", "opened NAME" and "closed NAME" for the buttons and their menus, "check NAME 0|1", "text N T" and
"choice C". The names of the second window start with "second-".
"""

import sys
import time

import gi

gi.require_version("Gtk", "4.0")
from gi.repository import Gio, GLib, Gtk

PLANETS = ["Mercury", "Venus", "Earth", "Mars", "Jupiter", "Saturn", "Uranus", "Neptune"]
OPENS = ["now", "busy", "idle", "after50", "after100", "after200", "after400", "stalls"]


def say(*parts):
    print(int(time.monotonic() * 1000), *parts, flush=True)


def opener(name, prefix):
    button = Gtk.Button(label=name)
    button.set_size_request(160, 32)
    menu = Gtk.Popover(position=Gtk.PositionType.RIGHT)
    menu.set_child(Gtk.Label(label=f"menu {name}"))
    menu.set_parent(button)
    menu.connect("map", lambda _: say("opened", prefix + name))
    menu.connect("closed", lambda _: say("closed", prefix + name))

    def show():
        menu.popup()
        return GLib.SOURCE_REMOVE

    def stall():
        time.sleep(0.2)
        return show()

    def clicked(_button):
        say("clicked", prefix + name)
        if name == "stalls":
            GLib.timeout_add(100, stall)
        elif name.startswith("after"):
            GLib.timeout_add(int(name.removeprefix("after")), show)
        elif name == "idle":
            GLib.idle_add(show)
        else:
            if name == "busy":
                time.sleep(0.3)
            show()

    button.connect("clicked", clicked)
    return button


def check(name):
    button = Gtk.CheckButton(label=name)
    button.set_size_request(160, 32)
    button.connect("toggled", lambda b: say("check", name, int(b.get_active())))
    return button


def column(name, transition, prefix, delay=0, busy=0):
    box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL)
    button = Gtk.Button(label=name)
    button.set_size_request(160, 32)
    row = Gtk.Label(label=f"row of {name}")
    row.set_size_request(-1, 32)
    revealer = Gtk.Revealer(child=row, transition_type=transition, transition_duration=250)

    # A revealer without a transition takes the row's room also while it hides the row.
    if transition == Gtk.RevealerTransitionType.NONE:
        revealer.set_reveal_child(True)
        revealer.set_visible(False)

    def toggle():
        if transition == Gtk.RevealerTransitionType.NONE:
            revealer.set_visible(not revealer.get_visible())
        else:
            revealer.set_reveal_child(not revealer.get_reveal_child())
        return GLib.SOURCE_REMOVE

    def clicked(_button):
        say("clicked", prefix + name)
        time.sleep(busy / 1000)
        if delay:
            GLib.timeout_add(delay, toggle)
        else:
            toggle()

    button.connect("clicked", clicked)
    for widget in [button, revealer, check(f"{prefix}{name}0"), check(f"{prefix}{name}1")]:
        box.append(widget)
    return box


def open_window(app, title, prefix="", slow_keys=0):
    window = Gtk.ApplicationWindow(application=app, title=title)
    window.set_default_size(600, 420)
    page = Gtk.Fixed()
    for number, name in enumerate(OPENS):
        page.put(opener(name, prefix), 20, 20 + 40 * number)
    page.put(check(f"{prefix}last"), 20, 360)
    slide = Gtk.RevealerTransitionType.SLIDE_DOWN
    page.put(column("insert", Gtk.RevealerTransitionType.NONE, prefix), 200, 120)
    page.put(column("slide", slide, prefix), 200, 260)
    page.put(column("later", slide, prefix, delay=80), 400, 190)
    page.put(column("works", slide, prefix, busy=300), 400, 330)
    for number in range(2):
        entry = Gtk.Entry()
        entry.set_size_request(160, 34)
        entry.connect("changed", lambda e, n=number: say("text", f"{prefix}{n}", e.get_text()))
        page.put(entry, 400, 20 + 50 * number)
    dropdown = Gtk.DropDown.new_from_strings(PLANETS)
    dropdown.set_size_request(160, 34)
    dropdown.connect("notify::selected", lambda d, _: say("choice", PLANETS[d.get_selected()]))
    page.put(dropdown, 400, 130)
    presses = Gtk.GestureClick(button=0, propagation_phase=Gtk.PropagationPhase.CAPTURE)
    presses.connect("pressed", lambda *_: say("press"))
    window.add_controller(presses)
    if slow_keys:

        def slow(*_):
            time.sleep(slow_keys / 2000)
            window.get_display().sync()
            time.sleep(slow_keys / 2000)
            say("slow key")
            return False

        keys = Gtk.EventControllerKey(propagation_phase=Gtk.PropagationPhase.CAPTURE)
        keys.connect("key-pressed", slow)
        window.add_controller(keys)
    window.set_child(page)
    window.present()


def activate(app):
    options = sys.argv[2:]
    if "--second" in options:
        open_window(app, options[options.index("--second") + 1], "second-")
    if "--turn" in options:
        turn = int(options[options.index("--turn") + 1]) / 1000
        GLib.idle_add(lambda: time.sleep(turn) or GLib.SOURCE_CONTINUE)
    open_window(app, sys.argv[1], slow_keys=int(options[options.index("--slow-keys") + 1]) if "--slow-keys" in options else 0)


application = Gtk.Application(application_id="org.example.ClickProbe", flags=Gio.ApplicationFlags.NON_UNIQUE)
application.connect("activate", activate)
application.run([sys.argv[0]])
