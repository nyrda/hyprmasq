"""The stock task's list as a Tk app: stock_tk.py STATE-DIR COUNT [STATE-FD].

The same header, entries, layout and records as stock.py, the GTK 4 app, in Tk's widgets, with the column in a
canvas that scrolls. Tk runs on X11 only. record.py keeps and writes what the agent did, and on SIGUSR1 the state
that check.py grades.
"""

import os
import signal
import sys
import tkinter as tk
from tkinter import font, ttk

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import items  # noqa: E402
from record import Record  # noqa: E402

WHEEL = ("<Button-4>", "<Button-5>", "<MouseWheel>")
PICTURE = (132, 60)
WIDTH = 760


class Stock:
    def __init__(self, root, record):
        self.record = record
        root.title("Stock check")
        root.geometry("1000x800")
        base = font.nametofont("TkDefaultFont")
        base.configure(size=11)
        font.nametofont("TkTextFont").configure(size=11)
        size = base.actual("size")
        self.fonts = {"bold": base.copy(), "title": base.copy(), "aisle": base.copy(),
                      "shelf": font.Font(family="monospace", size=size)}
        self.fonts["bold"].configure(weight="bold")
        self.fonts["title"].configure(size=round(size * 1.5), weight="bold")
        self.fonts["aisle"].configure(size=round(size * 1.3), weight="bold")
        style = ttk.Style(root)
        style.theme_use("clam")
        self.background = style.lookup("TFrame", "background")
        style.configure("Dim.TLabel", foreground="#6f6f6f")
        style.configure("Number.TLabel", foreground="#6f6f6f", font=self.fonts["bold"])
        style.configure("Shelf.TLabel", font=self.fonts["shelf"])
        style.configure("Count.TLabel", font=self.fonts["bold"])

        header = ttk.Frame(root, padding=(24, 12))
        header.pack(side="top", fill="x")
        ttk.Label(header, text="Stock check", font=self.fonts["title"]).pack(anchor="w")
        who = ttk.Frame(header)
        who.pack(fill="x", pady=(8, 0))
        ttk.Label(who, text="Checked by").pack(side="left")
        checked_by = tk.StringVar(value="")
        checked_by.trace_add("write", lambda *_: record.text("checked_by", checked_by.get()))
        ttk.Entry(who, textvariable=checked_by, width=30).pack(side="left", padx=12)
        self.count = ttk.Label(who, text=items.ticked_text(0), style="Count.TLabel")
        self.count.pack(side="right")
        ttk.Separator(root, orient="horizontal").pack(side="top", fill="x")

        # The column in a canvas, which scrolls it, centered at a fixed width.
        self.canvas = tk.Canvas(root, highlightthickness=0, background=self.background)
        self.bar = ttk.Scrollbar(root, orient="vertical", command=self.canvas.yview)
        self.canvas.configure(yscrollcommand=self.scrolled)
        self.bar.pack(side="right", fill="y")
        self.canvas.pack(side="left", fill="both", expand=True)
        column = ttk.Frame(self.canvas, width=WIDTH, padding=(0, 6, 0, 48))
        self.column = self.canvas.create_window(0, 0, window=column, anchor="n", width=WIDTH)
        column.bind("<Configure>", self.layout)
        self.canvas.bind("<Configure>", self.layout)

        row = 0
        for entry in items.entries(record.count):
            if entry["aisle"] != row:
                row = entry["aisle"]
                ttk.Label(column, text=items.heading(row), font=self.fonts["aisle"]).pack(anchor="w", pady=(18, 4))
            self.entry(column, entry).pack(fill="x")
            ttk.Separator(column, orient="horizontal").pack(fill="x")

        ttk.Label(column, text=items.mistake_text(record.count)).pack(anchor="w", pady=(24, 0))
        total = ttk.Frame(column)
        total.pack(fill="x", pady=(14, 0))
        ttk.Label(total, text="Damaged in total").pack(side="left")
        damaged = tk.StringVar(value="")
        damaged.trace_add("write", lambda *_: record.text("total", damaged.get()))
        ttk.Entry(total, textvariable=damaged, width=10).pack(side="left", padx=12)
        footer = ttk.Frame(column)
        footer.pack(fill="x", pady=(14, 0))
        ttk.Button(footer, text="Submit", command=lambda: self.status.configure(text=record.submit())).pack(side="left")
        self.status = ttk.Label(footer, text="")
        self.status.pack(side="left", padx=18)
        # Tk keeps a variable alive only while Python does.
        self.variables = [checked_by, damaged]

        # The wheel scrolls the list wherever the pointer is.
        for sequence in WHEEL:
            root.bind_all(sequence, self.scroll_page)

    def layout(self, _event):
        width, height = self.canvas.winfo_width(), self.canvas.winfo_height()
        self.canvas.coords(self.column, width / 2, 0)
        # GtkScrolledWindow's distance for one step of a wheel.
        self.canvas.configure(scrollregion=(0, 0, width, self.canvas.bbox("all")[3]),
                              yscrollincrement=round(height ** (2 / 3)))

    def scrolled(self, first, last):
        self.bar.set(first, last)
        box = self.canvas.bbox("all")
        if box:
            extent = box[3]
            self.record.view(float(first) * extent, (float(last) - float(first)) * extent, extent)

    def scroll_page(self, event):
        if event.num == 4 or event.delta > 0:
            self.canvas.yview_scroll(-1, "units")
        elif event.num == 5 or event.delta < 0:
            self.canvas.yview_scroll(1, "units")
        return "break"

    def entry(self, parent, entry):
        frame = ttk.Frame(parent, padding=(8, 6))
        line = ttk.Frame(frame)
        line.pack(fill="x")
        ttk.Label(line, text=f"Entry {entry['number']}", style="Number.TLabel", width=10).pack(side="left")
        ticked = tk.BooleanVar(value=False)
        ttk.Checkbutton(line, text="Checked", variable=ticked, command=lambda: self.count.configure(
            text=items.ticked_text(self.record.tick(entry["number"], ticked.get())))).pack(side="right")
        frame.ticked = ticked
        # A place for the tag in every row, so that the columns line up.
        place = ttk.Frame(line, width=86, height=22)
        place.pack_propagate(False)
        place.pack(side="right", padx=12)
        if entry["damaged"]:
            tk.Label(place, text=items.TAG, font=self.fonts["bold"], background="#c01c28", foreground="#ffffff",
                     padx=8, pady=1).pack(side="left")
        ttk.Label(line, text=f"Qty {entry['quantity']}", width=8).pack(side="right")
        ttk.Label(line, text=entry["shelf"], style="Shelf.TLabel", width=7).pack(side="right", padx=12)
        ttk.Label(line, text=entry["name"]).pack(side="left", fill="x", expand=True)
        if entry["picture"]:
            color, band = entry["picture"]
            picture = tk.Canvas(frame, width=PICTURE[0], height=PICTURE[1], highlightthickness=0, background=color)
            picture.create_rectangle(0, round(0.55 * PICTURE[1]), PICTURE[0], round(0.8 * PICTURE[1]), fill=band,
                                     width=0)
            picture.pack(anchor="w", padx=(98, 0), pady=(4, 0))
        if entry["note"]:
            ttk.Label(frame, text="\n".join(entry["note"]), style="Dim.TLabel").pack(anchor="w", padx=(98, 0),
                                                                                    pady=(4, 0))
        return frame


def main():
    state_dir, count = sys.argv[1], int(sys.argv[2])
    state_fd = int(sys.argv[3]) if len(sys.argv) > 3 else None
    os.makedirs(state_dir, exist_ok=True)
    record = Record(state_dir, count, state_fd)
    # The X11 class, as the GTK app's application id.
    root = tk.Tk(className="StockCheck")
    Stock(root, record)
    # Python runs signal handlers between bytecodes, and Tk's loop runs none while idle: a timer lets it.
    signal.signal(signal.SIGUSR1, lambda *_: record.dump())

    def tick():
        root.after(100, tick)

    tick()
    root.mainloop()


if __name__ == "__main__":
    main()
