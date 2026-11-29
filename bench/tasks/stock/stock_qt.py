"""The stock task's list as a Qt app: stock_qt.py STATE-DIR COUNT [STATE-FD].

The same header, entries, layout and records as stock.py, the GTK 4 app, in Qt's widgets (PySide6). record.py keeps
and writes what the agent did, and on SIGUSR1 the state that check.py grades.
"""

import os
import signal
import sys

from PySide6.QtCore import Qt, QTimer
from PySide6.QtGui import QColor, QPainter
from PySide6.QtWidgets import (QApplication, QCheckBox, QFrame, QHBoxLayout, QLabel, QLineEdit, QMainWindow,
                               QPushButton, QScrollArea, QVBoxLayout, QWidget)

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import items  # noqa: E402
from record import Record  # noqa: E402

STYLE = """
#column, #page { background: palette(base); }
#header { border-bottom: 1px solid palette(mid); }
QLabel[class="title"] { font-size: 20px; font-weight: bold; }
QLabel[class="aisle"] { font-size: 17px; font-weight: bold; }
QFrame[class="entry"] { border: none; border-bottom: 1px solid palette(midlight); }
QLabel[class="number"] { font-weight: bold; color: palette(placeholder-text); }
QLabel[class="shelf"] { font-family: monospace; }
QLabel[class="note"] { color: palette(placeholder-text); }
QLabel[class="tag"] { background: #c01c28; color: #ffffff; font-weight: bold; padding: 1px 8px; border-radius: 4px; }
QLabel[class="count"] { font-weight: bold; }
"""
PICTURE = (132, 60)


def label(text, cls=None, width=None):
    widget = QLabel(text)
    if cls:
        widget.setProperty("class", cls)
    if width:
        widget.setFixedWidth(width)
    return widget


class Picture(QWidget):
    def __init__(self, color, band):
        super().__init__()
        self.colors = (QColor(color), QColor(band))
        self.setFixedSize(*PICTURE)

    def paintEvent(self, _event):
        painter = QPainter(self)
        painter.fillRect(self.rect(), self.colors[0])
        painter.fillRect(0, round(0.55 * self.height()), self.width(), round(0.25 * self.height()), self.colors[1])


class Stock(QMainWindow):
    def __init__(self, record):
        super().__init__()
        self.record = record
        self.setWindowTitle("Stock check")
        self.resize(1000, 800)
        root = QWidget()
        outer = QVBoxLayout(root)
        outer.setContentsMargins(0, 0, 0, 0)
        outer.setSpacing(0)
        self.setCentralWidget(root)

        header = QFrame()
        header.setObjectName("header")
        top = QVBoxLayout(header)
        top.setContentsMargins(24, 12, 24, 12)
        top.setSpacing(8)
        top.addWidget(label("Stock check", "title"))
        who = QHBoxLayout()
        who.setSpacing(12)
        who.addWidget(QLabel("Checked by"))
        checked_by = QLineEdit()
        checked_by.setFixedWidth(checked_by.fontMetrics().averageCharWidth() * 30)
        checked_by.setAccessibleName("Checked by")
        checked_by.textChanged.connect(lambda text: record.text("checked_by", text))
        who.addWidget(checked_by)
        who.addStretch()
        self.count = label(items.ticked_text(0), "count")
        who.addWidget(self.count)
        top.addLayout(who)
        outer.addWidget(header)

        self.scroller = QScrollArea()
        self.scroller.setWidgetResizable(True)
        self.scroller.setFrameShape(QFrame.Shape.NoFrame)
        self.scroller.setHorizontalScrollBarPolicy(Qt.ScrollBarPolicy.ScrollBarAlwaysOff)
        outer.addWidget(self.scroller, 1)
        page = QWidget()
        page.setObjectName("page")
        across = QHBoxLayout(page)
        column_widget = QWidget()
        column_widget.setObjectName("column")
        column_widget.setFixedWidth(760)
        column = QVBoxLayout(column_widget)
        column.setSpacing(0)
        column.setContentsMargins(0, 6, 0, 48)
        across.addStretch()
        across.addWidget(column_widget)
        across.addStretch()
        self.scroller.setWidget(page)

        row = 0
        for entry in items.entries(record.count):
            if entry["aisle"] != row:
                row = entry["aisle"]
                column.addSpacing(18)
                column.addWidget(label(items.heading(row), "aisle"))
                column.addSpacing(4)
            column.addWidget(self.entry(entry))

        column.addSpacing(24)
        column.addWidget(QLabel(items.mistake_text(record.count)))
        column.addSpacing(14)
        total = QHBoxLayout()
        total.setSpacing(12)
        total.addWidget(QLabel("Damaged in total"))
        field = QLineEdit()
        field.setFixedWidth(field.fontMetrics().averageCharWidth() * 10)
        field.setAccessibleName("Damaged in total")
        field.textChanged.connect(lambda text: record.text("total", text))
        total.addWidget(field)
        total.addStretch()
        column.addLayout(total)
        column.addSpacing(14)
        footer = QHBoxLayout()
        submit = QPushButton("Submit")
        self.status = QLabel("")
        submit.clicked.connect(lambda: self.status.setText(record.submit()))
        footer.addWidget(submit)
        footer.addSpacing(18)
        footer.addWidget(self.status)
        footer.addStretch()
        column.addLayout(footer)
        column.addStretch()

        bar = self.scroller.verticalScrollBar()
        bar.valueChanged.connect(lambda _value: self.viewed())
        bar.rangeChanged.connect(lambda _low, _high: self.viewed())

    def viewed(self):
        bar = self.scroller.verticalScrollBar()
        self.record.view(bar.value(), bar.pageStep(), bar.maximum() + bar.pageStep())

    def entry(self, entry):
        frame = QFrame()
        frame.setProperty("class", "entry")
        box = QVBoxLayout(frame)
        box.setContentsMargins(8, 6, 8, 6)
        box.setSpacing(4)
        line = QHBoxLayout()
        line.setSpacing(12)
        line.addWidget(label(f"Entry {entry['number']}", "number", 84))
        line.addWidget(label(entry["name"]), 1)
        line.addWidget(label(entry["shelf"], "shelf", 62))
        line.addWidget(label(f"Qty {entry['quantity']}", width=64))
        # A place for the tag in every row, so that the columns line up.
        place = QWidget()
        place.setFixedWidth(86)
        slot = QHBoxLayout(place)
        slot.setContentsMargins(0, 0, 0, 0)
        if entry["damaged"]:
            slot.addWidget(label(items.TAG, "tag"))
        slot.addStretch()
        line.addWidget(place)
        check = QCheckBox("Checked")
        check.setAccessibleName(f"Entry {entry['number']} checked")
        check.toggled.connect(lambda on: self.count.setText(
            items.ticked_text(self.record.tick(entry["number"], on))))
        line.addWidget(check)
        box.addLayout(line)
        for widget in ([Picture(*entry["picture"])] if entry["picture"] else []) + (
                [label("\n".join(entry["note"]), "note")] if entry["note"] else []):
            under = QHBoxLayout()
            under.setContentsMargins(98, 0, 0, 0)
            under.addWidget(widget)
            under.addStretch()
            box.addLayout(under)
        return frame


def main():
    state_dir, count = sys.argv[1], int(sys.argv[2])
    state_fd = int(sys.argv[3]) if len(sys.argv) > 3 else None
    os.makedirs(state_dir, exist_ok=True)
    record = Record(state_dir, count, state_fd)
    app = QApplication([sys.argv[0]])
    # The Wayland app id, as the GTK app's application id.
    app.setDesktopFileName("org.example.StockCheck")
    app.setApplicationName("Stock check")
    app.setStyleSheet(STYLE)
    stock = Stock(record)
    # Python runs signal handlers between bytecodes, and Qt's loop runs none while idle: a timer lets it.
    signal.signal(signal.SIGUSR1, lambda *_: record.dump())
    tick = QTimer()
    tick.start(100)
    tick.timeout.connect(lambda: None)
    stock.show()
    sys.exit(app.exec())


if __name__ == "__main__":
    main()
