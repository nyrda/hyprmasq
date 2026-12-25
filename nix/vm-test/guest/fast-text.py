"""Types TEXT through hyprmasq-input --fast-text as its caller: fast-text.py SOCKET ANSWER EVENTS TEXT [ARGUMENT...].

It answers ANSWER, ahead or behind, or nothing for none, to each question, with garbled first some lines that are no
answers to it and then ahead, and with EVENTS above 0 it stops the sender
with SIGTERM once a block takes the key events, also those of Shift, to that many or more. The arguments, options and
then actions, come before the text, and a sync among them gets no answer. It prints the blocks and the outcome as JSON."""

import json
import signal
import subprocess
import sys
import time

socket, answer, events, text = sys.argv[1], sys.argv[2], int(sys.argv[3]), sys.argv[4]
sender = subprocess.Popen(["hyprmasq-input", "--socket", socket, "--json", "--fast-text", *sys.argv[5:], "text", text],
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
blocks = []
for line in sender.stdout:
    reply = json.loads(line)
    if "sync" in reply:
        continue
    if "typed" not in reply:
        break
    blocks.append(reply)
    if answer == "garbled":
        for line in (f"typed {reply['typed'] + 50} ahead", f"typed {reply['typed'] - 1} behind", f"typed {reply['typed']}x ahead", f"typed {reply['typed']} aheads", "typed ahead"):
            print(line, file=sender.stdin, flush=True)
        time.sleep(0.005)
        print(f"typed {reply['typed']} ahead", file=sender.stdin, flush=True)
    elif answer != "none":
        print(f"typed {reply['typed']} {answer}", file=sender.stdin, flush=True)
    if events and sum(b["events"] for b in blocks) >= events:
        sender.send_signal(signal.SIGTERM)
        events = 0
print(json.dumps({"blocks": blocks, "outcome": reply, "status": sender.wait()}))
