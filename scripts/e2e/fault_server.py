"""Misbehaving install.dibbla.com stand-in for install-network-faults.sh.

Serves the files in ROOT under http://127.0.0.1:PORT/<scenario>/<path>, and
<scenario> decides how badly:

  ok         serve normally
  stall      latest.json: send headers, then nothing, forever
  trickle    the archive: 10 bytes a second
  flaky      every file: 503 on the first request, then serve normally
  drop       the archive: send half, then close the connection; then normally
  missing    the archive: 404

Standard library only, so the test needs nothing but python3 and curl.
"""
import http.server
import sys
import threading
import time
from pathlib import Path

ROOT = Path(sys.argv[1])
PORT = int(sys.argv[2])
seen = set()
lock = threading.Lock()


def first_time(key):
    with lock:
        if key in seen:
            return False
        seen.add(key)
        return True


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_GET(self):
        parts = self.path.lstrip("/").split("/", 1)
        if len(parts) != 2:
            return self.send_error(404)
        scenario, rel = parts
        name = rel.rsplit("/", 1)[-1]
        f = ROOT / rel
        if not f.is_file():
            return self.send_error(404)
        body = f.read_bytes()
        archive = name.endswith(".tar.gz")

        if scenario == "missing" and archive:
            return self.send_error(404)
        if scenario == "flaky" and first_time(("flaky", rel)):
            return self.send_error(503)

        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()

        if scenario == "stall" and name == "latest.json":
            time.sleep(3600)
            return
        if scenario == "trickle" and archive:
            for i in range(0, len(body), 10):
                self.wfile.write(body[i:i + 10])
                self.wfile.flush()
                time.sleep(1)
            return
        if scenario == "drop" and archive and first_time(("drop", rel)):
            self.wfile.write(body[: len(body) // 2])
            self.wfile.flush()
            self.close_connection = True
            self.connection.shutdown(2)
            return
        self.wfile.write(body)


class Server(http.server.ThreadingHTTPServer):
    daemon_threads = True

    def handle_error(self, request, client_address):
        pass  # the client hanging up mid-trickle is the point of the test


server = Server(("127.0.0.1", PORT), Handler)
server.serve_forever()
