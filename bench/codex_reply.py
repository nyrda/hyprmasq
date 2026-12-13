"""The user's reply to a Codex agent that asks in the middle of its turn, for run.py --user-reply.

Codex gives the model request_user_input_async, which asks the user and returns at once: the answer arrives as a new
user message in the running turn, and the model's clock.sleep ends early when it does. `codex exec` has no way to send
one, so an agent that asked slept until it gave up. With --user-reply, a Codex run's `codex exec` therefore attaches
to an app-server of the run's own (`codex app-server --listen unix://SOCK`, `codex exec --remote unix://SOCK`), and
Replier watches the session's rollout in the run's CODEX_HOME for the question and sends the user's reply into the
running turn through the server's turn/steer, as a second client of the server. The agent goes on in the same turn,
with the same tools and the same hyprmasq session.

The server speaks JSON-RPC over WebSocket on its Unix socket. WebSocket is the client half of RFC 6455 that this
needs: text frames, masked, and pings answered.
"""

import base64
import glob
import json
import os
import socket
import struct
import threading
import time

QUESTION_TOOL = "request_user_input_async"


class Rollouts:
    """The sessions' rollouts under a CODEX_HOME, read as they grow: each look reads only what was added since the
    last, as a rollout holds every screenshot and grows to megabytes."""

    def __init__(self, codex_home):
        self.codex_home = codex_home
        self.files = {}  # path: [offset, thread, turn]

    def question(self):
        """The first question an agent asked with QUESTION_TOOL: {"thread", "turn", "text"}, the turn it asked in and
        the questions with their options, or None."""
        for path in sorted(glob.glob(os.path.join(self.codex_home, "sessions", "*", "*", "*", "rollout-*.jsonl"))):
            state = self.files.setdefault(path, [0, None, None])
            with open(path, "rb") as f:
                f.seek(state[0])
                for raw in f:
                    if not raw.endswith(b"\n"):  # the line the harness is still writing
                        break
                    state[0] += len(raw)
                    try:
                        entry = json.loads(raw)
                    except ValueError:
                        continue
                    payload = entry.get("payload") or {}
                    if entry.get("type") == "session_meta":
                        state[1] = payload.get("id")
                    elif entry.get("type") == "turn_context":
                        state[2] = payload.get("turn_id")
                    elif (payload.get("type") == "function_call" and payload.get("name") == QUESTION_TOOL
                          and state[1] and state[2]):
                        return {"thread": state[1], "turn": state[2], "text": question_text(payload.get("arguments"))}
        return None


def question(codex_home):
    """The first question asked in a session under codex_home, as Rollouts.question finds it."""
    return Rollouts(codex_home).question()


def question_text(arguments):
    """The questions of a QUESTION_TOOL call, each with its options, as the user would read them."""
    try:
        questions = json.loads(arguments or "{}").get("questions") or []
    except (ValueError, AttributeError):
        return arguments
    return "\n".join(q.get("title", "") + "".join(f"\n- {o}" for o in q.get("options") or []) for q in questions)


class WebSocket:
    """A WebSocket client on a Unix socket."""

    def __init__(self, path, timeout=30):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(timeout)
        # Codex links a socket path too long for AF_UNIX to one of its own; the link's target is short.
        self.sock.connect(os.path.realpath(path))
        key = base64.b64encode(os.urandom(16)).decode()
        self.sock.sendall(f"GET / HTTP/1.1\r\nHost: localhost\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
                          f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n".encode())
        head = b""
        while b"\r\n\r\n" not in head:
            chunk = self.sock.recv(1)
            if not chunk:
                raise OSError("the app-server closed the connection during the handshake")
            head += chunk
        if b" 101 " not in head.split(b"\r\n", 1)[0]:
            raise OSError(f"the app-server refused the WebSocket: {head.decode(errors='replace').strip()}")
        self.buffer = head.split(b"\r\n\r\n", 1)[1]

    def _read(self, n):
        while len(self.buffer) < n:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise EOFError("the app-server closed the connection")
            self.buffer += chunk
        data, self.buffer = self.buffer[:n], self.buffer[n:]
        return data

    def send(self, data, opcode=1):
        data = data.encode() if isinstance(data, str) else data
        n = len(data)
        if n < 126:
            head = bytes([0x80 | opcode, 0x80 | n])
        elif n < 1 << 16:
            head = bytes([0x80 | opcode, 0x80 | 126]) + struct.pack(">H", n)
        else:
            head = bytes([0x80 | opcode, 0x80 | 127]) + struct.pack(">Q", n)
        mask = os.urandom(4)
        self.sock.sendall(head + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(data)))

    def recv(self):
        message = b""
        while True:
            first, second = self._read(2)
            n = second & 0x7F
            if n == 126:
                n = struct.unpack(">H", self._read(2))[0]
            elif n == 127:
                n = struct.unpack(">Q", self._read(8))[0]
            data = self._read(n)
            opcode = first & 0x0F
            if opcode == 8:
                raise EOFError("the app-server closed the connection")
            if opcode == 9:
                self.send(data, 10)
            elif opcode in (0, 1, 2):
                message += data
                if first & 0x80:
                    return message.decode()

    def close(self):
        self.sock.close()


def call(ws, request_id, method, params):
    """A JSON-RPC request and its response's result; the server's notifications in between are passed over."""
    ws.send(json.dumps({"jsonrpc": "2.0", "id": request_id, "method": method, "params": params}))
    while True:
        message = json.loads(ws.recv())
        if message.get("id") != request_id:
            continue
        if "error" in message:
            raise RuntimeError(f"{method}: {message['error']}")
        return message.get("result")


def steer(sock, thread, turn, text):
    """Sends text as the user's message into the running turn of thread on the app-server at sock."""
    ws = WebSocket(sock)
    try:
        call(ws, 1, "initialize", {"clientInfo": {"name": "hyprmasq-bench", "version": "1"}})
        ws.send(json.dumps({"jsonrpc": "2.0", "method": "initialized"}))
        return call(ws, 2, "turn/steer", {"threadId": thread, "expectedTurnId": turn,
                                          "input": [{"type": "text", "text": text}]})
    finally:
        ws.close()


class Replier(threading.Thread):
    """Answers the first question an agent asks with QUESTION_TOOL, once, with reply, while the run's agent runs.
    calls_before counts the tool calls the agent had made when it asked. reply is then what run.json records as the
    user's reply: the question, the reply, when, the calls before, and how it went in; error says why it did not."""

    def __init__(self, sock, codex_home, reply, calls_before, poll=0.25):
        super().__init__(daemon=True)
        self.sock, self.codex_home, self.text, self.calls_before, self.poll = sock, codex_home, reply, calls_before, poll
        self.done = threading.Event()
        self.reply = None
        self.error = None

    def run(self):
        rollouts = Rollouts(self.codex_home)
        while not self.done.is_set():
            asked = rollouts.question()
            if asked:
                at = time.time()
                try:
                    steer(self.sock, asked["thread"], asked["turn"], self.text)
                except (OSError, EOFError, RuntimeError, ValueError) as e:
                    self.error = f"{type(e).__name__}: {e}"[:500]
                    return
                self.reply = {"after": asked["text"], "reply": self.text, "at": at,
                              "tool_calls_before": self.calls_before(), "via": "turn/steer"}
                return
            self.done.wait(self.poll)

    def stop(self):
        self.done.set()
        self.join(timeout=60)
