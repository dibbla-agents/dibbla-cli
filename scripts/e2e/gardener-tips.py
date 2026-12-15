#!/usr/bin/env python3
"""Run with the path to a built dibbla binary. Local HTTP fixture, real PTYs."""
import concurrent.futures
import datetime
import errno
import http.server
import json
import os
from pathlib import Path
import pty
import subprocess
import sys
import tempfile
import threading

binary = str(Path(sys.argv[1]).resolve())
completed = datetime.datetime.now(datetime.timezone.utc).isoformat()
scan = dict(deployment_id="rev", status="completed", completed_at=completed,
            vulnerabilities=dict(high=2, total=2))
price = "$30 per app per month, VAT included"
requests = []
price_requested = threading.Event()


class API(http.server.BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def send(self, body):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(json.dumps(body).encode())

    def do_POST(self):
        requests.append(self.path)
        assert self.path == "/api/auth/v1/tokens/validate"
        self.send(dict(user_id="person", organization_id=self.headers["X-Org-ID"]))

    def do_GET(self):
        requests.append(self.path)
        path, _, query = self.path.partition("?")
        alias = path.split("/")[4]
        if path.endswith("/maintenance-agent"):
            if alias == "overlap":
                price_requested.set()
            self.send(dict(alias=alias, deployment_id="app", settings=dict(enabled=False),
                           gardener=dict(offer="available", status="off", price_line=price)))
        elif path.endswith("/security-scan/findings"):
            second = "cursor=next" in query
            self.send(dict(**scan, alias=alias, scan_id="id", running=True,
                           running_deployment_id="rev", total=2, offset=int(second),
                           has_more=not second, next_cursor="" if second else "next",
                           findings=[dict(kind="vulnerability", id="B" if second else "A",
                                          package="lib", version="1", fix_state="fixed", fixed_in="2")]))
        elif path.endswith("/env"):
            if alias == "overlap" and not price_requested.wait(timeout=2):
                self.send_error(503)
                return
            self.send(dict(entries=[]))
        elif path.endswith("/profile"):
            self.send({})
        elif path.endswith("/" + alias):
            self.send(dict(alias=alias, status="running", security=dict(scan=scan), review_body="review"))
        else:
            self.send_error(404)


def run(*args, redirect=None, ci=False, org="one"):
    env = dict(PATH=os.environ["PATH"], HOME=home, XDG_CONFIG_HOME=home, DIBBLA_API_URL=url,
               DIBBLA_ORG_ID=org, DIBBLA_API_TOKEN="test", DIBBLA_NO_UPDATE_NOTIFIER="1")
    if ci:
        env["CI"] = "true"
    master, slave = pty.openpty()
    try:
        streams = dict(stdin=slave, stdout=slave, stderr=slave)
        if redirect:
            streams[redirect] = subprocess.PIPE
        result = subprocess.run([binary, "apps", *args], env=env, cwd=home, **streams,
                                check=True, timeout=5)
        os.close(slave)
        slave = None
        data = (result.stdout or b"") + (result.stderr or b"")
        while True:
            try:
                chunk = os.read(master, 8192)
            except OSError as err:
                if err.errno == errno.EIO:
                    break
                raise
            if not chunk:
                break
            data += chunk
        return data.decode().strip()
    finally:
        if slave is not None:
            os.close(slave)
        os.close(master)


with tempfile.TemporaryDirectory() as home, http.server.ThreadingHTTPServer(("127.0.0.1", 0), API) as server:
    url = "http://127.0.0.1:%d" % server.server_port
    threading.Thread(target=server.serve_forever, daemon=True).start()
    tip = "--no-gardener-tips"
    for cmd in ("get", "findings"):
        for stream in ("stdin", "stdout", "stderr"):
            assert tip not in run(cmd, "shop", redirect=stream)
        assert tip not in run(cmd, "shop", ci=True)
        assert tip not in run(cmd, "shop", "--quiet")
        json.loads(run(cmd, "shop", "--json"))
    assert run("get", "shop", "--review") == "review"
    assert not any("validate" in p or "maintenance-agent" in p for p in requests)
    result = run("findings", "shop", "--limit", "1")
    assert result.count(tip) == 1 and price in result.splitlines()[-1] and "More findings" in result
    assert tip not in run("findings", "shop", "--cursor", "next")
    assert tip not in run("get", "shop")
    # Age just the saved notice, keeping the scan current across CLI restarts.
    [stamp] = [p for p in Path(home).rglob("gardener-tips/*/*") if p.is_file()]
    now = datetime.datetime.now(datetime.timezone.utc)
    stamp.write_text((now - datetime.timedelta(days=7, minutes=-1)).isoformat())
    assert tip not in run("get", "shop")
    stamp.write_text((now - datetime.timedelta(days=7, minutes=1)).isoformat())
    assert tip in run("get", "shop")
    assert tip not in run("findings", "shop", "--all")
    result = run("get", "shop", org="two")
    assert price in result.splitlines()[-1] and "Variables and secrets" in result
    # The card must start the lookup before the environment read finishes,
    # but the notice must still follow the last line of the card.
    result = run("get", "overlap")
    assert "Variables and secrets: none" in result and price in result.splitlines()[-1]
    with concurrent.futures.ThreadPoolExecutor(6) as pool:
        results = pool.map(lambda cmd: run(cmd, "other"), ["findings", "get"] * 3)
        assert sum(output.count(tip) for output in results) == 1
    assert tip not in run("get", "shop", tip)
    stamp.write_text((now - datetime.timedelta(days=14)).isoformat())
    assert tip not in run("findings", "shop", "--all")
    assert tip not in run("findings", "third", "--all", org="two")
    assert "shop" == json.loads(run("maintenance", "status", "shop", "--json"))["alias"]
    server.shutdown()
    print("PASS: terminal, redirection, CI, JSON, quiet, review, paging, orgs, concurrency, opt-out, status")
