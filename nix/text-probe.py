"""VM fixture: a text field with the keyboard focus, in GTK 3, GTK 4, Qt 6 or Tk, that logs how its text grows.

    hyprmasq-text-probe gtk3|gtk4|qt|tk TITLE [--sleep MS | --spin MS] [--silent | --late] [--second TITLE]

Its window is TITLE. GTK and Qt run on Wayland, Tk on X11. With --sleep or --spin, each character keeps the app's event
loop from going on for that long, asleep or at work. With --silent, the window takes the characters and draws nothing,
and with --late it draws them once none has come for 100 ms. --second opens another window of the app. It logs to stdout,
one event per line after a CLOCK_MONOTONIC timestamp in milliseconds: "ready", "length N" at each character, and "text
JSON" once the text has not changed for 300 ms.
"""

import json
import sys
import time

kit, title, *options = sys.argv[1:]


def option(name, default=0):
    return options[options.index(name) + 1] if name in options else default


def say(*parts):
    print(int(time.monotonic() * 1000), *parts, flush=True)


def work():
    if "--sleep" in options:
        time.sleep(float(option("--sleep")) / 1000)
    end = time.perf_counter() + float(option("--spin")) / 1000
    while time.perf_counter() < end:
        pass


keys = "--silent" in options or "--late" in options


class Log:
    """The text of a field, whose toolkit gives a timer: restart(name, ms, function) starts it anew."""

    def __init__(self, restart, draw=None):
        self.restart, self.draw, self.text = restart, draw, ""

    def changed(self, text):
        work()
        self.text = text
        say("length", len(text))
        self.restart("idle", 300, lambda: say("text", json.dumps(self.text)))
        if self.draw and "--late" in options:
            self.restart("draw", 100, lambda: self.draw(self.text))

    def typed(self, character):
        if character:
            self.changed(self.text + character)


def gtk(version):
    import gi

    gi.require_version("Gtk", version)
    gi.require_version("Gdk", version)
    from gi.repository import Gdk, GLib, Gtk

    timers = {}

    def restart(name, ms, function):
        def fire():
            del timers[name]
            function()

        if name in timers:
            GLib.source_remove(timers[name])
        timers[name] = GLib.timeout_add(ms, fire)

    if version == "4.0":
        Gtk.init()

    def window(name):
        win = Gtk.Window(title=name)
        win.set_default_size(600, 400)
        field = Gtk.Label(label="keys") if keys else Gtk.TextView()
        log = Log(restart, field.set_text if keys else None)
        if keys:
            character = lambda keyval: log.typed(chr(Gdk.keyval_to_unicode(keyval)) if Gdk.keyval_to_unicode(keyval) else "")
            if version == "4.0":
                controller = Gtk.EventControllerKey()
                controller.connect("key-pressed", lambda c, keyval, code, state: character(keyval))
                win.add_controller(controller)
            else:
                win.connect("key-press-event", lambda w, event: character(event.keyval))
        else:
            field.set_wrap_mode(Gtk.WrapMode.CHAR)
            field.get_buffer().connect("changed", lambda b: log.changed(b.get_text(b.get_start_iter(), b.get_end_iter(), True)))
        if version == "4.0":
            win.set_child(field)
            win.present()
        else:
            win.add(field)
            win.show_all()
        field.grab_focus()

    if option("--second"):
        window(option("--second"))
    window(title)
    GLib.idle_add(lambda: say("ready"))
    GLib.MainLoop().run()


def qt():
    from PySide6.QtCore import QTimer
    from PySide6.QtWidgets import QApplication, QLabel, QTextEdit

    app = QApplication([sys.argv[0], "-platform", "wayland"])
    timers = {}

    def restart(name, ms, function):
        if name in timers:
            timers[name].stop()
        timers[name] = QTimer(singleShot=True, interval=ms)
        timers[name].timeout.connect(function)
        timers[name].start()

    class Keys(QLabel):
        def keyPressEvent(self, event):
            log.typed(event.text())

    windows = []
    for name in [option("--second"), title]:
        if not name:
            continue
        field = Keys("keys") if keys else QTextEdit()
        log = Log(restart, field.setText if keys else None)
        if not keys:
            field.textChanged.connect(lambda field=field, log=log: log.changed(field.toPlainText()))
        field.setWindowTitle(name)
        field.resize(600, 400)
        field.show()
        field.setFocus()
        windows.append(field)
    QTimer.singleShot(0, lambda: say("ready"))
    sys.exit(app.exec())


def tk():
    import tkinter

    root = tkinter.Tk()
    root.title(title)
    root.geometry("600x400")
    timers = {}

    def restart(name, ms, function):
        if name in timers:
            root.after_cancel(timers[name])
        timers[name] = root.after(ms, function)

    field, log = tkinter.Text(root), Log(restart)

    def modified(_):
        if field.edit_modified():
            field.edit_modified(False)
            log.changed(field.get("1.0", "end-1c"))

    field.bind("<<Modified>>", modified)
    field.pack(fill="both", expand=True)
    field.focus_set()
    root.after_idle(lambda: say("ready"))
    root.mainloop()


{"gtk3": lambda: gtk("3.0"), "gtk4": lambda: gtk("4.0"), "qt": qt, "tk": tk}[kit]()
