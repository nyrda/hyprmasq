"""The stock task's list, a GTK 4 app: stock.py STATE-DIR COUNT [STATE-FD].

A header that stays, with who checked and how many entries are ticked, and under it the first COUNT entries of
items.py in a scrolled column, aisle by aisle, with the line that takes one tag back, the total and Submit at the
end. Plain widgets in a scrolled window, no list view that makes its rows as they come into view. record.py keeps
and writes what the agent did, and on SIGUSR1 the state that check.py grades.
"""

import os
import signal
import sys

import gi

gi.require_version("Gtk", "4.0")
from gi.repository import Gio, GLib, Gtk  # noqa: E402

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import items  # noqa: E402
from record import Record  # noqa: E402

CSS = """
.header { padding: 12px 24px; border-bottom: 1px solid alpha(currentColor, 0.2); }
.aisle { font-size: 1.3em; font-weight: bold; margin-top: 18px; margin-bottom: 4px; }
.entry { border-bottom: 1px solid alpha(currentColor, 0.12); padding: 6px 8px; }
.number { font-weight: bold; opacity: 0.6; }
.shelf { font-family: monospace; }
.note { opacity: 0.7; }
.tag { background: #c01c28; color: #ffffff; font-weight: bold; padding: 1px 8px; border-radius: 4px; }
.count { font-weight: bold; }
"""
PICTURE = (132, 60)


class Stock:
    def __init__(self, app, record):
        self.record = record
        provider = Gtk.CssProvider()
        provider.load_from_string(CSS)

        self.window = Gtk.ApplicationWindow(application=app, title="Stock check")
        self.window.set_default_size(1000, 800)
        Gtk.StyleContext.add_provider_for_display(self.window.get_display(), provider,
                                                  Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
        root = Gtk.Box(orientation=Gtk.Orientation.VERTICAL)
        self.window.set_child(root)

        header = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8, css_classes=["header"])
        header.append(Gtk.Label(label="Stock check", xalign=0, css_classes=["title-2"]))
        who = Gtk.Box(spacing=12)
        who.append(Gtk.Label(label="Checked by"))
        checked_by = Gtk.Entry(width_chars=28)
        checked_by.connect("changed", lambda e: record.text("checked_by", e.get_text()))
        who.append(checked_by)
        self.count = Gtk.Label(label=items.ticked_text(0), xalign=1, hexpand=True, css_classes=["count"])
        who.append(self.count)
        header.append(who)
        root.append(header)

        self.scroller = Gtk.ScrolledWindow(hscrollbar_policy=Gtk.PolicyType.NEVER, vexpand=True)
        root.append(self.scroller)
        column = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, halign=Gtk.Align.CENTER, margin_top=6,
                         margin_bottom=48, margin_start=24, margin_end=24, width_request=760)
        self.scroller.set_child(column)
        row = 0
        for entry in items.entries(record.count):
            if entry["aisle"] != row:
                row = entry["aisle"]
                column.append(Gtk.Label(label=items.heading(row), xalign=0, css_classes=["aisle"]))
            column.append(self.entry(entry))

        column.append(Gtk.Label(label=items.mistake_text(record.count), xalign=0, margin_top=24))
        total = Gtk.Box(spacing=12, margin_top=14)
        total.append(Gtk.Label(label="Damaged in total"))
        field = Gtk.Entry(width_chars=8)
        field.connect("changed", lambda e: record.text("total", e.get_text()))
        total.append(field)
        column.append(total)
        footer = Gtk.Box(spacing=18, margin_top=14)
        submit = Gtk.Button(label="Submit", css_classes=["suggested-action", "pill"])
        submit.connect("clicked", lambda _b: self.status.set_label(record.submit()))
        self.status = Gtk.Label(xalign=0, label="")
        footer.append(submit)
        footer.append(self.status)
        column.append(footer)

        adjustment = self.scroller.get_vadjustment()
        for name in ("value-changed", "changed"):
            adjustment.connect(name, lambda a: record.view(a.get_value(), a.get_page_size(), a.get_upper()))
        GLib.unix_signal_add(GLib.PRIORITY_DEFAULT, signal.SIGUSR1, self.dump)
        self.window.present()

    def entry(self, entry):
        box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4, css_classes=["entry"])
        line = Gtk.Box(spacing=12)
        line.append(Gtk.Label(label=f"Entry {entry['number']}", xalign=0, width_chars=9, css_classes=["number"]))
        line.append(Gtk.Label(label=entry["name"], xalign=0, hexpand=True))
        line.append(Gtk.Label(label=entry["shelf"], xalign=0, width_chars=6, css_classes=["shelf"]))
        line.append(Gtk.Label(label=f"Qty {entry['quantity']}", xalign=0, width_chars=7))
        # A place for the tag in every row, so that the columns line up.
        place = Gtk.Box(width_request=86)
        if entry["damaged"]:
            place.append(Gtk.Label(label=items.TAG, css_classes=["tag"], valign=Gtk.Align.CENTER))
        line.append(place)
        check = Gtk.CheckButton(label="Checked")
        check.connect("toggled", lambda b: self.count.set_label(
            items.ticked_text(self.record.tick(entry["number"], b.get_active()))))
        line.append(check)
        box.append(line)
        if entry["picture"]:
            box.append(self.picture(*entry["picture"]))
        if entry["note"]:
            box.append(Gtk.Label(label="\n".join(entry["note"]), xalign=0, margin_start=98, css_classes=["note"]))
        return box

    def picture(self, color, band):
        area = Gtk.DrawingArea(content_width=PICTURE[0], content_height=PICTURE[1], halign=Gtk.Align.START,
                               margin_start=98)

        def draw(_area, cr, width, height):
            for paint, top, part in ((color, 0, 1), (band, 0.55, 0.25)):
                cr.set_source_rgb(*(int(paint[i:i + 2], 16) / 255 for i in (1, 3, 5)))
                cr.rectangle(0, top * height, width, part * height)
                cr.fill()

        area.set_draw_func(draw)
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
