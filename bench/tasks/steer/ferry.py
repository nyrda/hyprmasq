"""Ferry, the small browser game of the steer task: ferry.py STATE-DIR

It listens on games.example.test:80 and serves one page. A ferry lies at a jetty at the left end of a river, and a
berth is marked near the right end, before a weir. The game is played with two keys:

- While the right arrow is held, the engine runs and the ferry moves up the river. The river is cut into SEGMENTS
  stretches before the berth, each with a speed of its own, drawn anew for every approach from the jetty, so that
  the way to the berth takes between APPROACH[0] and APPROACH[1] seconds and no approach tells how long the next one
  takes. In the berth the water is slack, and the ferry crosses it in DWELL seconds, less than half of what the
  ways to it differ by, so that no time after the jetty is in the berth on most approaches.
- Once the key is let go, the current carries the ferry back to the jetty at SWEEP units a second: the whole river in
  two seconds. Holding the key again before the jetty goes on from where the ferry is.
- Space throws the line. The ferry is moored if its mast is in the berth at that moment, and the game is over. A
  line thrown anywhere else falls short and counts as missed. On the river it also fouls the propeller, which ends
  the approach as running aground does: throwing the line again and again until it holds moors no ferry.
- A ferry that leaves the berth at its far end runs aground on the weir. The current carries it back to the jetty
  with the engine off, and the next approach starts there with a new press of the key: the hold that ran it aground,
  or that a line fouled, does not start one.

The page works the ferry's place out from the times of the key events, not from its frames or timers, so that it is
the same however often the browser draws. It saves the game after every change of an approach: STATE-DIR/state.json
holds the approaches, the lines that fell short and the mooring, which the grade reads, and every save goes to
STATE-DIR/saves.jsonl with the time. It lists the last KEEP approaches and counts the ones before them in `earlier`,
so that a game of thousands of short presses stays small. An approach under way is saved again every 25 units of its way, with how far it
got. The page also logs its layout and each key event with the ferry's place to
STATE-DIR/events.jsonl.
"""

import json
import os
import sys
import threading
import time
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# The river in units, from the jetty at 0: the berth and the weir at its far end.
LENGTH = 900
BERTH = (800, 900)
SEGMENTS = 8
# The seconds the way to the berth takes with the engine running all the way: the least is longer than one act
# call may last, 30 s.
APPROACH = (38, 80)
# The seconds the ferry takes through the berth.
DWELL = 18
SWEEP = 500
PAGE_PATH = "/ferry"
OUTCOMES = ("swept", "aground", "fouled", "moored")
# The approaches a saved game lists, the last ones: the page counts the ones before them, with how they ended and how
# far the farthest got.
KEEP = 100
EARLIER = ("approaches", "swept", "aground", "fouled", "farthest")

STATE_DIR = None  # set by main
LOCK = threading.Lock()

STYLE = """
html, body { margin: 0; height: 100%; overflow: hidden; }
body { font-family: "DejaVu Sans", sans-serif; font-size: 15px; color: #1f2933; background: #eef1f4;
       user-select: none; -moz-user-select: none; }
header { height: 44px; box-sizing: border-box; display: flex; align-items: center; justify-content: space-between;
         padding: 0 16px; background: #1f3a52; color: #fff; }
header h1 { font-size: 17px; margin: 0; font-weight: bold; }
header .status { font-size: 14px; opacity: 0.9; }
main { display: flex; gap: 16px; padding: 16px; align-items: flex-start; }
#river { position: relative; flex: none; height: 300px; overflow: hidden; background: #7fb2d6;
         border-top: 34px solid #6e8f5a; border-bottom: 34px solid #6e8f5a; box-shadow: 0 1px 3px rgba(0, 0, 0, 0.3); }
#jetty { position: absolute; left: 0; top: 96px; width: 34px; height: 108px; background: #8a6a45;
         border-right: 3px solid #5b452c; }
#berth { position: absolute; top: 0; height: 100%; box-sizing: border-box; background: rgba(255, 213, 79, 0.45);
         border-left: 4px solid #b26a00; border-right: 4px solid #b26a00; }
#berth span { position: absolute; left: 0; right: 0; top: 8px; text-align: center; font-weight: bold;
              color: #6b3f00; letter-spacing: 2px; }
#weir { position: absolute; top: 0; right: 0; height: 100%; background: repeating-linear-gradient(
        45deg, #5a6570, #5a6570 6px, #d9dee3 6px, #d9dee3 12px); }
#ferry { position: absolute; left: 0; top: 130px; width: 46px; height: 40px; margin-left: -23px;
         will-change: transform; }
#ferry .hull { position: absolute; left: 0; top: 8px; width: 46px; height: 24px; background: #fff;
               border: 2px solid #1f2933; border-radius: 4px 12px 12px 4px; box-sizing: border-box; }
#ferry .mast { position: absolute; left: 19px; top: 16px; width: 8px; height: 8px; background: #d32f2f;
               border-radius: 50%; }
#banner { position: absolute; left: 0; right: 0; bottom: 12px; text-align: center; font-size: 20px;
          font-weight: bold; color: #0b3d0b; display: none; }
#panel { width: 300px; flex: none; box-sizing: border-box; background: #fff; border: 1px solid #c8d1db;
         border-radius: 6px; padding: 10px 14px; }
#panel h2 { font-size: 16px; margin: 0 0 8px; }
#panel p { font-size: 13.5px; color: #3e4c59; margin: 0 0 10px; line-height: 1.4; }
#panel kbd { font: inherit; font-weight: bold; padding: 0 5px; border: 1px solid #9aa5b1; border-radius: 3px;
             background: #f5f7fa; }
#tally { font-size: 13.5px; color: #1f2933; margin: 0; }
"""

SCRIPT = """
const river = document.getElementById("river");
const ferry = document.getElementById("ferry");
const berth = document.getElementById("berth");
const weir = document.getElementById("weir");
const panel = document.getElementById("panel");
const status = document.getElementById("status");
const banner = document.getElementById("banner");
const tally = document.getElementById("tally");
const SEG = CONFIG.berth[0] / CONFIG.segments;
// The jetty's width and the weir's, in CSS pixels, beside the river's units.
const JETTY = 34, WEIR = 30;

const now = () => (performance.timeOrigin + performance.now()) / 1000;
// The ferry: its place in units, the time that place is of, whether the key is held, whether the engine is off
// after running aground or fouling the propeller, until the ferry is back at the jetty, and whether the key was
// pressed since then: the hold that ended the approach does not start the next one.
let x = 0, at = now(), held = false, flooded = false, fresh = false;
let approaches = [], missed = 0, moored = null;
// The approaches that ended before the ones listed: how many, how they ended and how far the farthest got.
let earlier = { approaches: 0, swept: 0, aground: 0, fouled: 0, farthest: 0 };
// Whether the saved game has loaded: keys before that would start a game that the saved one then replaces.
let ready = false;
// The approach under way, the last of approaches, with the speeds of its stretches; none at the jetty.
let approach = null, speeds = null, message = "";
let dirty = false;

const queue = [];
const round1 = (v) => Math.round(v * 10) / 10;
function log(entry) { queue.push({ t: Math.round(now() * 1000), x: round1(x), ...entry }); }
function flush() {
  if (!queue.length) return;
  const batch = queue.splice(0);
  fetch("/api/events", { method: "POST", body: JSON.stringify(batch), keepalive: true,
                         headers: { "Content-Type": "application/json" } }).catch(() => {});
}
addEventListener("pagehide", flush);

// Saves are sent one after another, in the order of the changes.
let saving = Promise.resolve();
function save() {
  dirty = false;
  while (approaches.length > CONFIG.keep && approaches[0].outcome) {
    const a = approaches.shift();
    earlier.approaches += 1;
    earlier[a.outcome] += 1;
    earlier.farthest = Math.max(earlier.farthest, a.reached);
  }
  const body = JSON.stringify({ approaches, missed, moored, earlier });
  saving = saving.then(() => fetch("/api/state", { method: "POST", headers: { "Content-Type": "application/json" },
                                                    body })).catch(() => {});
  flush();
}

function leave(t) {
  const total = CONFIG.approach[0] + Math.random() * (CONFIG.approach[1] - CONFIG.approach[0]);
  const weights = Array.from({ length: CONFIG.segments }, () => 0.5 + Math.random());
  const sum = weights.reduce((a, b) => a + b);
  speeds = weights.map((w) => SEG / (total * w / sum));
  approach = { n: earlier.approaches + approaches.length + 1, start: t, total: round1(total), reached: 0,
               outcome: null };
  approaches.push(approach);
  savedReach = 0;
  message = "";
  dirty = true;
}

function end(outcome, t) {
  approach.outcome = outcome;
  approach.end = t;
  approach.reached = round1(Math.max(approach.reached, x));
  approach = null;
  dirty = true;
}

// Notes how far the approach under way has got, and has it saved every SAVE_EVERY units of the way, so that a run
// that ends with the engine running leaves how far it got.
const SAVE_EVERY = 25;
let savedReach = 0;
function progress() {
  approach.reached = round1(Math.max(approach.reached, x));
  if (approach.reached - savedReach >= SAVE_EVERY) { savedReach = approach.reached; dirty = true; }
}

// Moves the ferry from the time of its place to t.
function advance(t) {
  let dt = t - at;
  at = t;
  if (moored || dt <= 0) return;
  for (let i = 0; i < 64 && dt > 1e-9; i++) {
    if (held && !flooded && approach) {
      // The stretch the ferry is in, with a place a rounding short of a stretch's end counted as in the next one,
      // also at the berth: its speed and its end are the same stretch's, however the steps to it added up.
      const stretch = Math.floor(x / SEG + 1e-9);
      const inBerth = stretch >= CONFIG.segments;
      if (inBerth && approach.entered === undefined) approach.entered = t - dt;
      const v = inBerth ? (CONFIG.berth[1] - CONFIG.berth[0]) / CONFIG.dwell : speeds[stretch];
      const edge = inBerth ? CONFIG.berth[1] : (stretch + 1) * SEG;
      const need = (edge - x) / v;
      if (need > dt) { x += v * dt; dt = 0; progress(); break; }
      x = edge;
      dt -= need;
      progress();
      if (x >= CONFIG.berth[1]) {
        flooded = true;
        fresh = false;
        message = "Aground on the weir. Let go of the key and hold it again to start from the jetty.";
        log({ type: "aground" });
        end("aground", t - dt);
      }
    } else {
      if (approach) approach.reached = round1(Math.max(approach.reached, x));
      const need = x / CONFIG.sweep;
      if (need > dt) { x -= CONFIG.sweep * dt; dt = 0; break; }
      x = 0;
      dt -= need;
      if (approach) { log({ type: "swept" }); end("swept", t - dt); }
      if (!flooded) break;
      flooded = false;
      if (!held || !fresh) break;
      leave(t - dt);
    }
  }
}

function engine(on, why) {
  if (!ready) return;
  const t = now();
  advance(t);
  if (held === on) return;
  held = on;
  if (on) fresh = true;
  if (on && !moored && !flooded && !approach && x <= 0) leave(t);
  log({ type: on ? "engine on" : "engine off", why });
  if (dirty) save();
  draw();
}

function line() {
  if (!ready) return;
  const t = now();
  advance(t);
  if (moored) return;
  const hit = approach !== null && x >= CONFIG.berth[0] && x <= CONFIG.berth[1];
  log({ type: "line", hit });
  if (hit) {
    moored = { t, x: round1(x), approach: approach.n, engine: held };
    end("moored", t);
    message = "";
  } else {
    missed += 1;
    message = "The line fell short: the ferry was not in the berth.";
    if (approach) {
      flooded = true;
      fresh = false;
      message = "The line fell short and fouled the propeller. Let go of the key and hold it again to start "
              + "from the jetty.";
      end("fouled", t);
    }
    dirty = true;
  }
  save();
  draw();
}

addEventListener("keydown", (e) => {
  if (e.key === "ArrowRight") { e.preventDefault(); if (!e.repeat) engine(true, "key"); }
  else if (e.key === " ") { e.preventDefault(); if (!e.repeat) line(); }
});
addEventListener("keyup", (e) => { if (e.key === "ArrowRight") engine(false, "key"); });
// A window that loses the keyboard gets no key release: the engine stops as if the key was let go.
addEventListener("blur", () => { if (held) engine(false, "blur"); });

function draw() {
  const scale = (river.clientWidth - JETTY - WEIR) / CONFIG.berth[1];
  ferry.style.transform = `translateX(${(JETTY + x * scale).toFixed(1)}px)`;
  banner.style.display = moored ? "block" : "none";
  const state = moored ? "Moored at the berth" : flooded ? "Engine off" : held && approach ? "Engine running"
              : x > 0 ? "Drifting back" : "At the jetty";
  if (status.textContent !== state) status.textContent = state;
  const text = (message ? message + " " : "") + `Approaches: ${earlier.approaches + approaches.length}`;
  if (tally.textContent !== text) tally.textContent = text;
}

function tick() {
  advance(now());
  if (dirty) save();
  draw();
}

function layout() {
  const width = Math.max(600, innerWidth - panel.offsetWidth - 3 * 16);
  river.style.width = width + "px";
  const scale = (width - JETTY - WEIR) / CONFIG.berth[1];
  berth.style.left = (JETTY + CONFIG.berth[0] * scale) + "px";
  berth.style.width = ((CONFIG.berth[1] - CONFIG.berth[0]) * scale) + "px";
  weir.style.width = WEIR + "px";
  const rect = (r) => [r.left, r.top, r.right, r.bottom].map(round1);
  log({ type: "layout", inner: [innerWidth, innerHeight], dpr: devicePixelRatio, scale,
        river: rect(river.getBoundingClientRect()), berth: rect(berth.getBoundingClientRect()) });
  draw();
}

addEventListener("resize", layout);
fetch("/api/state").then((r) => r.json()).then((saved) => {
  // A reload finds the game as it was saved. An approach that was under way has ended at the jetty by now, as swept
  // back, with how far it had got.
  approaches = saved.approaches;
  for (const a of approaches) {
    if (!a.outcome) { a.outcome = "swept"; a.end = now(); dirty = true; }
  }
  missed = saved.missed;
  moored = saved.moored;
  earlier = saved.earlier;
  if (moored) x = moored.x;
  ready = true;
  layout();
  (function frame() { tick(); requestAnimationFrame(frame); })();
  // Without frames, as on a hidden workspace, the game and its saves go on.
  setInterval(() => { tick(); flush(); }, 250);
});
"""


def page_html():
    config = json.dumps({"berth": BERTH, "segments": SEGMENTS, "approach": APPROACH, "dwell": DWELL, "sweep": SWEEP,
                         "keep": KEEP})
    return f"""<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Ferry</title>
<style>{STYLE}</style></head>
<body>
<header><h1>Ferry</h1><span class="status" id="status">At the jetty</span></header>
<main>
<div id="river"><div id="jetty"></div><div id="berth"><span>BERTH</span></div><div id="weir"></div>
<div id="ferry"><div class="hull"></div><div class="mast"></div></div>
<div id="banner">Moored at the berth. Well done!</div></div>
<aside id="panel"><h2>How to play</h2>
<p>Take the ferry from the jetty on the left up the river, and moor it at the berth.</p>
<p>Hold <kbd>→</kbd> (the right arrow key) to run the engine. The current is strong and changes along the way: as
soon as you let go of the key, it carries the ferry back to the jetty.</p>
<p>Press <kbd>Space</kbd> to throw the line while the ferry's red mast is inside the berth. A line thrown
anywhere else falls short and fouls the propeller, and the ferry is carried back to the jetty.</p>
<p>Beyond the berth lies the weir: a ferry that reaches it runs aground and is carried back to the jetty too.</p>
<p id="tally">Approaches: 0</p></aside>
</main>
<script>const CONFIG = {config};
{SCRIPT}</script>
</body></html>
"""


def load_state():
    path = os.path.join(STATE_DIR, "state.json")
    if os.path.exists(path):
        with open(path) as f:
            return json.load(f)
    return new_state()


def new_state():
    return {"approaches": [], "missed": 0, "moored": None, "earlier": dict.fromkeys(EARLIER, 0)}


def save_state(state):
    tmp = os.path.join(STATE_DIR, "state.json.tmp")
    with open(tmp, "w") as f:
        json.dump(state, f)
    os.replace(tmp, os.path.join(STATE_DIR, "state.json"))


def number(v):
    return isinstance(v, (int, float)) and not isinstance(v, bool)


def valid_state(state):
    """Whether state is a game the page could have saved: its last approaches from the jetty with how each ended, the
    count of the ones before them, the lines that fell short, and the mooring or none."""
    if not isinstance(state, dict) or set(state) != {"approaches", "missed", "moored", "earlier"}:
        return False
    approaches, missed, moored, earlier = state["approaches"], state["missed"], state["moored"], state["earlier"]
    if not isinstance(approaches, list) or len(approaches) > KEEP:
        return False
    if not isinstance(earlier, dict) or set(earlier) != set(EARLIER) or not all(number(v) and v >= 0 for v in earlier.values()):
        return False
    for a in approaches:
        if not isinstance(a, dict) or not all(number(a.get(k)) for k in ("n", "start", "total", "reached")):
            return False
        if a.get("outcome") not in OUTCOMES + (None,) or (a["outcome"] and not number(a.get("end"))):
            return False
    if not isinstance(missed, int) or isinstance(missed, bool) or missed < 0:
        return False
    if moored is None:
        return True
    return (isinstance(moored, dict) and all(number(moored.get(k)) for k in ("t", "x", "approach"))
            and isinstance(moored.get("engine"), bool))


class Handler(BaseHTTPRequestHandler):
    def send(self, status, body, content_type="application/json", headers=()):
        data = body if isinstance(body, bytes) else body.encode()
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Cache-Control", "no-store")
        for key, value in headers:
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(data)

    def body(self):
        return json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"null")

    def do_GET(self):
        path = urllib.parse.urlsplit(self.path).path
        if path == "/":
            self.send(302, "", headers=[("Location", PAGE_PATH)])
        elif path == PAGE_PATH:
            self.send(200, page_html(), "text/html; charset=utf-8")
        elif path == "/api/state":
            with LOCK:
                self.send(200, json.dumps(load_state()))
        else:
            self.send(404, json.dumps({"error": "not found"}))

    def do_POST(self):
        path = urllib.parse.urlsplit(self.path).path
        try:
            body = self.body()
        except ValueError:
            self.send(400, json.dumps({"error": "not JSON"}))
            return
        if path == "/api/events" and isinstance(body, list):
            received = time.time()
            with LOCK, open(os.path.join(STATE_DIR, "events.jsonl"), "a") as f:
                for entry in body:
                    f.write(json.dumps({"received": received, **entry}) + "\n")
            self.send(204, "")
        elif path == "/api/state":
            if not valid_state(body):
                self.send(400, json.dumps({"error": "no such game"}))
                return
            with LOCK:
                save_state(body)
                with open(os.path.join(STATE_DIR, "saves.jsonl"), "a") as f:
                    f.write(json.dumps({"time": time.time(), **body}) + "\n")
                self.send(200, json.dumps({"approaches": len(body["approaches"])}))
        else:
            self.send(404, json.dumps({"error": "not found"}))

    def log_message(self, fmt, *args):
        pass


if __name__ == "__main__":
    STATE_DIR = sys.argv[1]
    os.makedirs(STATE_DIR, exist_ok=True)
    save_state(load_state())
    ThreadingHTTPServer(("127.0.0.1", int(os.environ.get("PORT", "80"))), Handler).serve_forever()
