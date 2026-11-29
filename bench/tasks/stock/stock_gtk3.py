"""The stock task's list as a GTK 3 app: stock_gtk3.py STATE-DIR COUNT [STATE-FD].

The same header, entries, layout and records as stock.py, the GTK 4 app, in GTK 3's widgets. record.py keeps and
writes what the agent did, and on SIGUSR1 the state that check.py grades.
"""

import os
import signal
import sys

import gi

gi.require_version("Gdk", "3.0")
gi.require_version("Gtk", "3.0")
from gi.repository import Gdk, GLib  # noqa: E402

# The Wayland app id and the X11 class, as the GTK 4 app's application id. GTK 3 takes the application id for them
# only on a session bus, and otherwise the program's name, which it reads when Gtk is imported.
GLib.set_prgname("org.example.StockCheck")
from gi.repository import Gio, Gtk  # noqa: E402

Gdk.set_program_class("org.example.StockCheck")

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import items  # noqa: E402
from record import Record  # noqa: E402

CSS = b"""
.header { padding: 12px 24px; border-bottom: 1px solid alpha(currentColor, 0.2); }
.title { font-size: 1.5em; font-weight: 800; }
.aisle { font-size: 1.3em; font-weight: bold; }
.entry { border-bottom: 1px solid alpha(currentColor, 0.12); padding: 6px 8px; }
.number { font-weight: bold; opacity: 0.6; }
.shelf { font-family: monospace; }
.note { opacity: 0.7; }
.tag { background: #c01c28; color: #ffffff; font-weight: bold; padding: 1px 8px; border-radius: 4px; }
.count { font-weight: bold; }
"""
PICTURE = (132, 60)


def label(text, cls=None, **properties):
    widget = Gtk.Label(label=text, xalign=0, **properties)
    if cls:
        widget.get_style_context().add_class(cls)
    return widget


def box(cls=None, **properties):
    widget = Gtk.Box(**properties)
    if cls:
        widget.get_style_context().add_class(cls)
    return widget


class Stock:
    def __init__(self, app, record):
        self.record = record
        provider = Gtk.CssProvider()
        provider.load_from_data(CSS)
        Gtk.StyleContext.add_provider_for_screen(Gdk.Screen.get_default(), provider,
                                                 Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)

        self.window = Gtk.ApplicationWindow(application=app, title="Stock check")
        self.window.set_default_size(1000, 800)
        root = Gtk.Box(orientation=Gtk.Orientation.VERTICAL)
        self.window.add(root)

        header = box("header", orientation=Gtk.Orientation.VERTICAL, spacing=8)
        header.pack_start(label("Stock check", "title"), False, False, 0)
        who = Gtk.Box(spacing=12)
        who.pack_start(label("Checked by"), False, False, 0)
        checked_by = Gtk.Entry(width_chars=28)
        checked_by.connect("changed", lambda e: record.text("checked_by", e.get_text()))
        who.pack_start(checked_by, False, False, 0)
        self.count = label(items.ticked_text(0), "count")
        who.pack_end(self.count, False, False, 0)
        header.pack_start(who, False, False, 0)
        root.pack_start(header, False, False, 0)

        self.scroller = Gtk.ScrolledWindow(hscrollbar_policy=Gtk.PolicyType.NEVER)
        root.pack_start(self.scroller, True, True, 0)
        column = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, halign=Gtk.Align.CENTER, margin_top=6,
                         margin_bottom=48, margin_start=24, margin_end=24, width_request=760)
        self.scroller.add(column)
        row = 0
        for entry in items.entries(record.count):
            if entry["aisle"] != row:
                row = entry["aisle"]
                column.pack_start(label(items.heading(row), "aisle", margin_top=18, margin_bottom=4), False, False, 0)
            column.pack_start(self.entry(entry), False, False, 0)

        column.pack_start(label(items.mistake_text(record.count), margin_top=24), False, False, 0)
        total = Gtk.Box(spacing=12, margin_top=14)
        total.pack_start(label("Damaged in total"), False, False, 0)
        field = Gtk.Entry(width_chars=8)
        field.connect("changed", lambda e: record.text("total", e.get_text()))
        total.pack_start(field, False, False, 0)
        column.pack_start(total, False, False, 0)
        footer = Gtk.Box(spacing=18, margin_top=14)
        submit = Gtk.Button(label="Submit")
        submit.get_style_context().add_class("suggested-action")
        submit.connect("clicked", lambda _b: self.status.set_label(record.submit()))
        self.status = label("")
        footer.pack_start(submit, False, False, 0)
        footer.pack_start(self.status, False, False, 0)
        column.pack_start(footer, False, False, 0)

        adjustment = self.scroller.get_vadjustment()
        for name in ("value-changed", "changed"):
            adjustment.connect(name, lambda a: record.view(a.get_value(), a.get_page_size(), a.get_upper()))
        GLib.unix_signal_add(GLib.PRIORITY_DEFAULT, signal.SIGUSR1, self.dump)
        self.window.show_all()

    def entry(self, entry):
        # A GTK 3 box draws its CSS border only when it has a CSS node with a background to draw, which a box has.
        row = box("entry", orientation=Gtk.Orientation.VERTICAL, spacing=4)
        line = Gtk.Box(spacing=12)
        line.pack_start(label(f"Entry {entry['number']}", "number", width_chars=9), False, False, 0)
        line.pack_start(label(entry["name"]), True, True, 0)
        line.pack_start(label(entry["shelf"], "shelf", width_chars=6), False, False, 0)
        line.pack_start(label(f"Qty {entry['quantity']}", width_chars=7), False, False, 0)
        # A place for the tag in every row, so that the columns line up.
        place = Gtk.Box(width_request=86)
        if entry["damaged"]:
            place.pack_start(label(items.TAG, "tag", valign=Gtk.Align.CENTER), False, False, 0)
        line.pack_start(place, False, False, 0)
        check = Gtk.CheckButton(label="Checked")
        check.connect("toggled", lambda b: self.count.set_label(
            items.ticked_text(self.record.tick(entry["number"], b.get_active()))))
        line.pack_start(check, False, False, 0)
        row.pack_start(line, False, False, 0)
        if entry["picture"]:
            row.pack_start(self.picture(*entry["picture"]), False, False, 0)
        if entry["note"]:
            row.pack_start(label("\n".join(entry["note"]), "note", margin_start=98), False, False, 0)
        return row

    def picture(self, color, band):
        area = Gtk.DrawingArea(halign=Gtk.Align.START, margin_start=98)
        area.set_size_request(*PICTURE)

        def draw(widget, cr):
            width, height = widget.get_allocated_width(), widget.get_allocated_height()
            for paint, top, part in ((color, 0, 1), (band, 0.55, 0.25)):
                cr.set_source_rgb(*(int(paint[i:i + 2], 16) / 255 for i in (1, 3, 5)))
                cr.rectangle(0, top * height, width, part * height)
                cr.fill()

        area.connect("draw", draw)
        return area

    def dump(self):
        self.record.dump()
        return GLib.SOURCE_CONTINUE


def main():
    state_dir, count = sys.argv[1], int(sys.argv[2])
    state_fd = int(sys.argv[3]) if len(sys.argv) > 3 else None
    os.makedirs(state_dir, exist_ok=True)
    record = Record(state_dir, count, state_fd)
    app = Gtk.Application(application_id="org.example.StockCheck", flags=Gio.ApplicationFlags.NON_UNIQUE)
    windows = []
    app.connect("activate", lambda a: windows.append(Stock(a, record)))
    sys.exit(app.run([sys.argv[0]]))


if __name__ == "__main__":
    main()
