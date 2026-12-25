"""Serves text.html on 127.0.0.1:8099, and writes what its fields report to /tmp/hyprmasq-NAME.log, as text-probe logs."""

import http.server
import json
import os
import time

PAGE = open(os.path.join(os.path.dirname(__file__), "text.html"), "rb").read()


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *arguments):
        pass

    def reply(self, body, kind="application/json"):
        self.send_response(200)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path.startswith("/suggest"):
            time.sleep(0.03)
            self.reply(json.dumps([self.path.rpartition("=")[2] + end for end in ("-one", "-two", "-three")]).encode())
        else:
            self.reply(PAGE, "text/html; charset=utf-8")

    def do_POST(self):
        report = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        # The page's clock is that of the day.
        monotonic = time.monotonic() * 1000 - time.time() * 1000
        with open(f"/tmp/hyprmasq-{report['name']}.log", "a") as log:
            for at, event in report["events"]:
                print(int(at + monotonic), event, file=log)
        self.reply(b"{}")


http.server.ThreadingHTTPServer(("127.0.0.1", 8099), Handler).serve_forever()
