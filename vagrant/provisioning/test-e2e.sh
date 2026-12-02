#!/usr/bin/env bash
# End-to-end Vagrant verification suite for LabOps Core, Sysbox, content sync,
# Gitea proxy, open-port detection, and in-container HTTP port proxy.
set -euo pipefail

export PATH="$HOME/.local/bin:/usr/local/bin:$PATH"
BASE="http://127.0.0.1:3000"
SECRET="${ORCHESTRATOR_SECRET:-local-dev-super-secret}"

echo "==> [1/5] Checking labops CLI, Docker & Sysbox..."
command -v labops
labops status
docker info --format '{{json .Runtimes}}' | grep -q sysbox-runc

echo "==> [2/5] Checking daemon health, content version & Gitea proxy..."
curl -fsS "${BASE}/health" | python3 -c '
import json, sys
d = json.load(sys.stdin)
assert d.get("status") == "ok" and d.get("docker") == "connected", d
print("health:", d)
'
curl -fsS "${BASE}/api/local-content/version" | python3 -c '
import json, sys
d = json.load(sys.stdin)
assert d.get("version"), f"empty content version: {d}"
print("content version:", d)
'
curl -fsS "${BASE}/api/local-content/courses" | python3 -c '
import json, sys
d = json.load(sys.stdin)
courses = d.get("courses") if isinstance(d, dict) else d
assert courses and len(courses) > 0, f"no courses loaded: {d}"
print("courses loaded:", len(courses))
'
curl -fsS -o /dev/null -w "git proxy http_code=%{http_code}\n" "${BASE}/git/"

echo "==> [3/5] Starting Sysbox lab container and verifying open-ports + chunked/redirect proxy..."
python3 - <<'PY'
import base64
import json
import subprocess
import time
import urllib.error
import urllib.request

BASE = "http://127.0.0.1:3000"
AUTH = {"Authorization": f"Bearer {__import__('os').environ.get('ORCHESTRATOR_SECRET', 'local-dev-super-secret')}"}


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


OPENER = urllib.request.build_opener(NoRedirect)


def req(method, path, body=None, auth=True):
    headers = dict(AUTH) if auth else {}
    data = None
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"
    r = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    try:
        with OPENER.open(r, timeout=30) as resp:
            return resp.status, dict(resp.headers), resp.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), e.read().decode("utf-8", errors="replace")


SRV = r"""
import http.server
class H(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def do_GET(self):
        if self.path.split("?", 1)[0] == "/redir":
            self.send_response(302)
            self.send_header("Location", "/login")
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        payload = b"vagrant-e2e-chunked"
        self.send_response(200)
        self.send_header("Content-Type", "text/plain")
        self.send_header("Transfer-Encoding", "chunked")
        self.end_headers()
        self.wfile.write(f"{len(payload):x}\r\n".encode() + payload + b"\r\n0\r\n\r\n")
    def log_message(self, *args):
        pass
http.server.ThreadingHTTPServer(("127.0.0.1", 8080), H).serve_forever()
""".strip()

sid = None
try:
    st, _, txt = req("POST", "/labs", {
        "lab_id": "lab-1",
        "image": "labops-ubuntu:latest",
        "user_id": "vagrant-e2e",
        "course_id": "e2e",
        "module_id": "e2e",
    })
    assert st in (200, 201), f"POST /labs failed: {st} {txt}"
    data = json.loads(txt)
    sid = data["session_id"]
    cname = data["container_name"]

    runtime = subprocess.check_output(
        ["docker", "inspect", "--format", "{{.HostConfig.Runtime}}", cname], text=True
    ).strip()
    assert runtime == "sysbox-runc", f"Expected sysbox-runc, got {runtime!r}"

    b64 = base64.b64encode(SRV.encode()).decode()
    st, _, txt = req("POST", f"/labs/{sid}/exec", {
        "command": (
            f"echo {b64} | base64 -d > /tmp/srv.py && "
            "nohup python3 /tmp/srv.py >/tmp/srv.log 2>&1 </dev/null & "
            "for i in $(seq 1 30); do grep -qi ':1F90 ' /proc/net/tcp && break; sleep 0.1; done"
        ),
        "user": "root",
    })
    assert st == 200, f"exec failed: {st} {txt}"

    t0 = time.monotonic()
    st, _, txt = req("GET", f"/labs/{sid}/open-ports")
    dt = time.monotonic() - t0
    assert st == 200, f"open-ports failed: {st} {txt}"
    ports = json.loads(txt).get("open_ports")
    assert isinstance(ports, list) and 8080 in ports, f"8080 missing: {txt}"
    print(f"lab open-ports={ports} elapsed={dt:.3f}s")

    st, _, body = req("GET", f"/labs/{sid}/proxy/8080/", auth=False)
    assert st == 200 and body == "vagrant-e2e-chunked", f"proxy / failed: {st} {body!r}"

    st, headers, _ = req("GET", f"/labs/{sid}/proxy/8080/redir", auth=False)
    loc = {k.lower(): v for k, v in headers.items()}.get("location")
    assert st == 302 and loc == f"/labs/{sid}/proxy/8080/login", f"proxy /redir failed: {st} {loc!r}"
    print("proxy checks passed")
finally:
    if sid:
        req("DELETE", f"/labs/{sid}")
PY

echo "==> [4/5] Running labops doctor..."
labops doctor

echo "==> [5/5] ALL VAGRANT E2E TESTS PASSED!"
