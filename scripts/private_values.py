"""SPDX-License-Identifier: Apache-2.0
Disposable localhost privacy exercise. All values are ephemeral test data.
"""
import base64
from contextlib import contextmanager
import hashlib
import http.client
import json
from pathlib import Path
import re
import secrets
import subprocess
import tempfile
from urllib.parse import quote

BINARY = Path("bin/lite-scholar").resolve()
GOLD = "aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14"


def require(ok, label):
    if not ok:
        raise ValueError(label)


class Exercise:
    def __init__(self, root):
        self.root = root
        self.env = {"HOME": str(root), "TMPDIR": str(root), "PATH": "/usr/bin:/bin"}
        self.markers = set()
        self.scanned = 0
        self.server_calls = 0

    def mark(self, s):
        b = s.encode()
        self.markers.update([b, quote(s, safe="").encode(), base64.b64encode(b), b.hex().encode()])
        return s

    def synthetic(self):
        return self.mark("fixture-" + secrets.token_hex(20))

    def check(self, b):
        require(all(tag not in b for tag in self.markers), "unexpected sensitive output")
        self.scanned += len(b)

    def scan(self):
        for p in self.root.rglob("*"):
            require(not p.is_symlink(), "unexpected link")
            if p.is_file():
                self.check(p.name.encode())
                with p.open("rb") as src:
                    prior = b""
                    while chunk := src.read(1024*1024):
                        self.check(prior + chunk)
                        prior = chunk[-512:]

    def invoke(self, *args, ok=True):
        result = subprocess.run([BINARY, *args], env=self.env, cwd=self.root,
                                capture_output=True, timeout=20, check=False)
        self.check(result.stdout)
        self.check(result.stderr)
        require((result.returncode == 0) == ok, "unexpected command result")
        return result.stdout

    @contextmanager
    def active(self, data):
        proc = subprocess.Popen([BINARY, "serve", "--data", data, "--port", "0"],
                                stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                cwd=self.root, env=self.env)
        try:
            line = proc.stdout.readline(128).strip()
            address = re.fullmatch(rb"Open http://127\.0\.0\.1:(\d+)", line)
            require(address is not None, "unexpected listener")
            self.port = int(address[1])
            self.origin = "http://127.0.0.1:" + str(self.port)
            code = self.mark(proc.stdout.readline(128).split()[-1].decode())
            yield code
        finally:
            proc.terminate()
            try:
                out, err = proc.communicate(timeout=15)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
                raise ValueError("server did not stop") from None
            self.check(out)
            self.check(err)
            require(proc.returncode == 0, "abnormal shutdown")

    def call(self, path, headers=None, body=None, status=200, method=None):
        require(re.fullmatch(r"/v1/[a-z0-9/_-]+(?:[?]revision=15&audience=local)?", path), "unreviewed route")
        conn = http.client.HTTPConnection("127.0.0.1", self.port, timeout=6)
        try:
            self.check(path.encode())
            if isinstance(body, dict):
                body = json.dumps(body).encode()
            conn.request(method or ("GET" if body is None else "POST"), path, body, headers or {})
            r = conn.getresponse()
            self.server_calls += 1
            raw = r.read(2*1024*1024)
            require(len(raw) < 2*1024*1024 and r.status == status, "unexpected local response " + str(r.status))
            require(r.getheader("Location") is None and r.getheader("Cache-Control") == "no-store", "response policy")
            self.check(raw)
            self.check(str(r.getheaders()).encode())
            return json.loads(raw), r
        finally:
            conn.close()

    def login(self, code):
        body, answer = self.call("/v1/session", {"Origin": self.origin}, code.encode())
        cookie = answer.getheader("Set-Cookie").split(";")[0]
        self.mark(cookie.split("=", 1)[1])
        self.mark(body["csrf"])
        return {"Origin": self.origin, "Cookie": cookie, "X-CSRF": body["csrf"]}

    def exercise(self):
        study = self.root / "study"
        sample = self.invoke("example", "--data", study)
        require(hashlib.sha256(sample).hexdigest() == GOLD, "original example")
        token = self.synthetic()
        contact = self.mark(self.synthetic() + "@example.invalid")
        oauth = self.synthetic()
        def binding(provider, value, **extra):
            return dict(provider=provider, value=value, operation=secrets.token_hex(12), **extra)
        def probe(provider, handle, **extra):
            return dict(provider=provider, handle=handle, operation=secrets.token_hex(12), **extra)
        with self.active(study) as code:
            owner = self.login(code)
            add = "/v1/owner/provider-bindings"
            test = "/v1/owner/provider-test"
            show = "/v1/owner/providers"
            require(not self.call(show, owner)[0]["binding"]["configured"], "unexpected initial value")
            self.call(add, {**owner, "Origin": "https://example.invalid"}, binding("openalex", token), 403)
            self.call(add, {**owner, "X-CSRF": "bad"}, binding("openalex", token), 403)
            self.call(add, owner, binding("openalex", token, persist=True), 422)
            self.call(add, owner, binding("github", oauth, refresh_token=oauth), 422)
            self.call(add, owner, binding("hn_official", token), 422)
            self.call(add, owner, binding("openalex", token + "\n"), 422)
            first = self.call(add, owner, binding("openalex", token))[0]
            preview = self.call(test, owner, probe("openalex", first["handle"]))[0]
            rotated = self.call(add, owner, binding("crossref_polite", contact, handle=first["handle"]))[0]
            self.call(test, owner, probe("openalex", first["handle"], confirm=preview["confirm"]), 403)
            second = self.call(test, owner, probe("crossref_polite", rotated["handle"]))[0]
            require(self.call(show, owner)[0]["ledger"]["used"]["Attempts"] == 0, "automatic request")
            start = probe("crossref_polite", rotated["handle"], confirm=second["confirm"])
            reply = self.call(test, owner, start)[0]
            require(reply["attempts"] == 1 and reply == self.call(test, owner, start)[0], "probe replay")
            require(self.call(show, owner)[0]["ledger"]["used"]["Attempts"] == 1, "probe overrun")
            self.call(add, owner, probe("crossref_polite", rotated["handle"]), method="DELETE")
            self.call(test, owner, probe("crossref_polite", rotated["handle"]), 403)
            # Leave a session value active at shutdown.
            old = self.call(add, owner, binding("openalex", token))[0]
            args = "?revision=15&audience=local"
            forecast, _ = self.call("/v1/runs/s1/stream-preview" + args, owner)
            copy, _ = self.call("/v1/runs/s1/stream" + args, {**owner, "If-Match": '"' + forecast["digest"] + '"'})
            require(copy == json.loads(sample), "client projection changed")
            self.invoke("example", "--data", study, ok=False)
            self.scan()
        self.scan()
        backup = self.root / "copy"
        inventory = self.invoke("backup", "--data", study, "--destination", backup).decode().strip()
        fresh = self.root / "replacement"
        restore = ("restore", "--source", backup, "--digest", inventory)
        with self.active(study) as code2:
            self.invoke(*restore, "--data", study, ok=False)
            self.call(show, {"Origin": self.origin, "Cookie": owner["Cookie"]}, status=401)
            current = self.login(code2)
            require(not self.call(show, current)[0]["binding"]["configured"], "binding survived restart")
            self.call(test, current, probe("openalex", old["handle"]), 403)
            self.call(add, current, binding("openalex", token))
            self.call("/v1/session", current, {}, method="DELETE")
            self.call(show, current, status=401)
        self.invoke(*restore, "--data", fresh)
        self.scan()
        with self.active(fresh) as code3:
            for h in (owner, current):
                self.call(show, {"Origin": self.origin, "Cookie": h["Cookie"]}, status=401)
            replacement = self.login(code3)
            final = self.call(show, replacement)[0]
            require(not final["binding"]["configured"] and final["persistence"] == "disabled", "restored secret")
            require(final["ledger"]["used"]["Attempts"] == 1 and final["ledger"]["hold"] > 0, "history lost")
            self.call(test, replacement, probe("openalex", old["handle"]), 403)
        require(self.invoke("example", "--data", fresh) == sample, "restored export changed")
        self.scan()
        print(f"Private-value exercise passed. {self.server_calls} loopback calls, three sessions, one debit, "
              f"{self.scanned} bytes inspected including repeat scans and block overlap.")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="lite-scholar-private-") as directory:
        Exercise(Path(directory)).exercise()
