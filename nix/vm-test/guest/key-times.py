"""Logs what a program in a terminal reads, and when: [MS, characters] a line, to /tmp/hyprmasq-key-times.log."""

import json
import os
import time
import tty

tty.setraw(0)
with open("/tmp/hyprmasq-key-times.log", "w", buffering=1) as log:
    while data := os.read(0, 4096):
        print(json.dumps([time.monotonic() * 1000, data.decode()]), file=log)
