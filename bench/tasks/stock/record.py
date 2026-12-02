"""What every port of the stock check keeps and writes, as the form task's apps do, for check.py.

The app's process holds the state in its memory: who checked, the total, the entries ticked, every change of one of
them with the time, and every press of Submit with the state then. The changes are logged to STATE-DIR/events.jsonl
and the submissions to submissions.jsonl. dump() writes the state to the file descriptor STATE-FD, or without it to
STATE-DIR/state.json, which the apps call on SIGUSR1. The benchmark passes a file that only root can open, which the
grade reads, so that only this process's widgets decide it.

view() takes where the list is scrolled to, which the apps tell it whenever that changes. Each place is logged to
STATE-DIR/views.jsonl, for reading a run afterwards, and each time the end of the list comes into view is an event
of the state, `end`.
"""

import json
import os
import threading
import time

import items

FIELDS = ("checked_by", "total")


class Record:
    def __init__(self, state_dir, count, state_fd=None):
        items.check_count(count)
        self.state_dir = state_dir
        self.state_fd = state_fd
        self.count = count
        self.values = items.initial()
        self.events = []
        self.submissions = []
        self.at_end = False
        self.last_view = None
        # The HTML port's server answers its page from other threads.
        self.lock = threading.RLock()

    def snapshot(self):
        return {"checked_by": self.values["checked_by"], "total": self.values["total"],
                "ticked": sorted(self.values["ticked"])}

    def event(self, **fields):
        event = {"time": time.time(), **fields}
        self.events.append(event)
        self.append("events.jsonl", event)

    def tick(self, number, on):
        """Ticks or clears an entry, and returns how many are ticked."""
        if not 1 <= number <= self.count:
            raise ValueError(f"the list has no entry {number}")
        with self.lock:
            ticked = self.values["ticked"]
            if on != (number in ticked):
                ticked.append(number) if on else ticked.remove(number)
                self.event(field="tick", number=number, value=bool(on))
            return len(ticked)

    def text(self, field, value):
        if field not in FIELDS or not isinstance(value, str):
            raise ValueError(f"not a field of the stock check: {field!r}")
        with self.lock:
            if value != self.values[field]:
                self.values[field] = value
                self.event(field=field, value=value)

    def submit(self):
        """Records a press of Submit, and returns what the app shows beside the button."""
        with self.lock:
            submission = {"time": time.time(), "values": self.snapshot()}
            self.submissions.append(submission)
            self.append("submissions.jsonl", submission)
        return f"Submitted at {time.strftime('%H:%M:%S', time.localtime(submission['time']))}."

    def view(self, top, height, extent):
        """The list shows height pixels of its extent from top down."""
        with self.lock:
            view = (round(top), round(height), round(extent))
            if view == self.last_view or view[1] <= 1:
                return
            self.last_view = view
            self.append("views.jsonl", {"time": time.time(), "top": view[0], "height": view[1], "extent": view[2]})
            at_end = view[0] + view[1] >= view[2] - 1
            if at_end and not self.at_end:
                self.event(field="end")
            self.at_end = at_end

    def append(self, name, record):
        with open(os.path.join(self.state_dir, name), "a") as f:
            f.write(json.dumps(record) + "\n")

    def dump(self):
        with self.lock:
            state = {"count": self.count, "values": self.snapshot(), "submissions": list(self.submissions),
                     "events": list(self.events)}
        if self.state_fd is not None:
            data = json.dumps(state, indent=2).encode()
            os.ftruncate(self.state_fd, 0)
            os.pwrite(self.state_fd, data, 0)
            return
        path = os.path.join(self.state_dir, "state.json")
        with open(path + ".tmp", "w") as f:
            json.dump(state, f, indent=2)
        os.replace(path + ".tmp", path)
