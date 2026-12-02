"""The stock task's list as an HTML page in a browser or a browser engine: stock_html.py --browser COMMAND STATE-DIR
COUNT [STATE-FD].

This process serves stock.html and the first COUNT entries of items.py on localhost and starts COMMAND URL, the
browser that shows the page, as its child. The page sends it every tick, every change of a field, every press of
Submit and where it is scrolled to, and record.py keeps and writes them here as in the other ports, and on SIGUSR1
the state that check.py grades. The browser does not inherit STATE-FD. This process quits when the browser does.

The server listens on 127.0.0.1 only, under a random path that it gives only to the browser, so that another process
that does not read the browser's command line cannot send it ticks.
"""

import argparse
import http.server
import json
import os
import secrets
import signal
import subprocess
import sys
import threading

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import items  # noqa: E402
from record import Record  # noqa: E402

PAGE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "stock.html")


def content(record):
    """What the page shows, and the state it starts from."""
    with record.lock:
        values = record.snapshot()
    return {"count": record.count, "entries": items.entries(record.count),
            "headings": {str(row): items.heading(row) for row in range(1, items.AISLES + 1)},
            "mistake": items.mistake_text(record.count), "tag": items.TAG, "values": values}


def handler(record, prefix):
    class Handler(http.server.BaseHTTPRequestHandler):
        def reply(self, status, body, content_type="application/json"):
            data = body if isinstance(body, bytes) else json.dumps(body).encode()
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(data)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(data)

        def do_GET(self):
            if self.path == prefix:
                with open(PAGE, "rb") as f:
                    self.reply(200, f.read(), "text/html; charset=utf-8")
            elif self.path == prefix + "entries":
                self.reply(200, content(record))
            else:
                self.reply(404, {"error": "not found"})

        def do_POST(self):
            try:
                body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
                if self.path == prefix + "tick":
                    ticked = record.tick(int(body["number"]), body["value"] is True)
                    self.reply(200, {"ticked": items.ticked_text(ticked)})
                elif self.path == prefix + "text":
                    record.text(body["field"], body["value"])
                    self.reply(200, {})
                elif self.path == prefix + "view":
                    record.view(float(body["top"]), float(body["height"]), float(body["extent"]))
                    self.reply(200, {})
                elif self.path == prefix + "submit":
                    self.reply(200, {"status": record.submit()})
                else:
                    self.reply(404, {"error": "not found"})
            except (KeyError, TypeError, ValueError) as error:
                self.reply(400, {"error": str(error)})

        def log_message(self, format, *args):
            if self.path.startswith(prefix):
                return
            super().log_message(format, *args)

    return Handler


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--browser", required=True, help="the browser's command, which gets the page's URL")
    parser.add_argument("state_dir")
    parser.add_argument("count", type=int)
    parser.add_argument("state_fd", type=int, nargs="?")
    args = parser.parse_args()
    os.makedirs(args.state_dir, exist_ok=True)
    record = Record(args.state_dir, args.count, args.state_fd)

    prefix = f"/{secrets.token_urlsafe(16)}/"
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler(record, prefix))
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{server.server_port}{prefix}"

    # The handler runs in this thread, which only waits for the browser below. record.py's lock is one that the same
    # thread can take again, and the server's threads hold it only for a moment.
    signal.signal(signal.SIGUSR1, lambda *_: record.dump())
    browser = subprocess.Popen([args.browser, url])
    signal.signal(signal.SIGTERM, lambda *_: browser.terminate())
    sys.exit(browser.wait())


if __name__ == "__main__":
    main()
