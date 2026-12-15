"""SPDX-License-Identifier: Apache-2.0
Standalone Python 3 client, runnable offline or importable from a notebook.
Only the disposable provisioning harness needs an owner key. No provider access.
"""
import argparse
from contextlib import contextmanager
import hashlib
import http.client
import json
from pathlib import Path
import re
import secrets
import subprocess
import tempfile
import time
from urllib.parse import quote, urlsplit


class Client:
    """One trusted LiteScholar origin. No proxies, redirects or credential files."""

    def __init__(self, origin, token=None):
        url = urlsplit(origin)
        if not url.hostname or origin != url.scheme + "://" + url.netloc or url.username is not None:
            raise ValueError("Expected an exact service origin")
        if url.scheme != "https" and (url.scheme != "http" or url.hostname != "127.0.0.1"):
            raise ValueError("Require HTTPS or local loopback")
        self.origin, self.url = origin, url
        self.headers = {"Authorization": "Bearer " + token} if token else {}

    def call(self, path, body=None, *, want=200, key=None, media=None, match=None, raw=False):
        if not path.startswith("/v1/") or "//" in path or ".." in path:
            raise ValueError("Refusing an unexpected path")
        headers = {**self.headers, "Accept": "application/json, application/problem+json"}
        if body is not None:
            headers["Idempotency-Key"] = key or secrets.token_hex(16)
            headers["Content-Type"] = media or "application/json"
            if isinstance(body, dict):
                body = json.dumps(body, ensure_ascii=False).encode()
        if match:
            headers["If-Match"] = '"' + match + '"'
        http_type = http.client.HTTPSConnection if self.url.scheme == "https" else http.client.HTTPConnection
        conn = http_type(self.url.hostname, self.url.port, timeout=15)
        try:
            conn.request("GET" if body is None else "POST", path, body, headers)
            reply = conn.getresponse()
            if reply.status not in (want if isinstance(want, tuple) else (want,)) or reply.getheader("Location"):
                raise RuntimeError("Unexpected service response", reply.status)
            data = reply.read(8 * 1024 * 1024 + 1)
            if len(data) > 8 * 1024 * 1024:
                raise RuntimeError("Example response bound reached")
            if path == "/v1/session" and body is not None and want == 200:
                self.headers.update({"Cookie": reply.getheader("Set-Cookie").split(";")[0],
                                     "X-CSRF": json.loads(data)["csrf"]})
            return data if raw else json.loads(data)
        finally:
            conn.close()

    def research(self, query, *, key=None, **options):
        """Use a fresh request key per intent. Never confirm a disclosure by default."""
        result = self.call("/v1/research", {"query": query, **options}, key=key, want=(200, 202))
        if result["state"] == "running":
            result.update(self.wait(result["job"]))
        if result.get("run"):
            page = self.call("/v1/runs/" + result["run"] + "?limit=5&compact=true")
            result.update(page)
        return result

    def import_file(self, path, rights, *, key=None, **metadata):
        """Send a deliberately selected file. Do not forward a local path."""
        if not path.is_file() or path.stat().st_size > 25 * 1024 * 1024:
            raise ValueError("File exceeds the example client limit")
        boundary = secrets.token_hex(24)
        meta = json.dumps({"format": "auto", **metadata, "rights": rights})
        head = (f'--{boundary}\r\nContent-Disposition: form-data; name="metadata"\r\n\r\n'
                f'{meta}\r\n--{boundary}\r\n'
                'Content-Disposition: form-data; name="file"; filename="input"\r\n\r\n')
        body = head.encode() + path.read_bytes() + f'\r\n--{boundary}--\r\n'.encode()
        return self.call("/v1/imports", body, want=201, key=key,
                         media="multipart/form-data; boundary=" + boundary)

    def publications(self, run):
        path = "/v1/runs/" + run + "/hits?limit=1&compact=true"
        cursor = ""
        while True:
            page = self.call(path + cursor)
            yield from page["hits"]
            if not page.get("next_cursor"):
                break
            cursor = "&cursor=" + quote(page["next_cursor"], safe="")

    def bundle(self, run):
        root = "/v1/runs/" + run + "/stream"
        params = "?audience=local&revision=" + str(self.call("/v1/session")["revision"])
        digest = self.call(root + "-preview" + params)["digest"]
        body = self.call(root + params, match=digest, raw=True)
        if hashlib.sha256(body).hexdigest() != digest:
            raise RuntimeError("Export digest mismatch")
        return digest, body

    def wait(self, job):
        for _ in range(75):
            status = self.call("/v1/jobs/" + job)
            if status["state"] != "running":
                return status
            time.sleep(1)
        raise TimeoutError("Read the job again before considering another request")


@contextmanager
def disposable(binary, data, seed, public):
    proc = subprocess.Popen([binary, "serve", "--data", str(data), "--port", "0", "--owner-key", public],
                            stdin=subprocess.DEVNULL, stdout=subprocess.PIPE)
    try:
        line = proc.stdout.readline().decode()
        if not re.fullmatch(r"Open http://127\.0\.0\.1:\d+\n", line):
            raise RuntimeError("Expected a new loopback service")
        origin = line.split()[1]
        owner = Client(origin)
        info = owner.call("/v1/info")
        if (info["service"] != "LiteScholar" or not info["version"].startswith("1.")
                or info.get("origin") != origin or info.get("authentication") != "ed25519"):
            raise RuntimeError("Incompatible service")
        contract = owner.call(info["contract"])
        assert contract["openapi"] == "3.1.0" and "/discoveries" in contract["paths"]
        guide = json.loads((Path(__file__).resolve().parents[1] / "api/client.json").read_text())
        for name in ("service", "contract", "health", "ready"):
            key = {"health": "liveness", "ready": "readiness"}.get(name, name)
            assert info[name] == guide[key]
        methods = {op["operationId"] for block in contract["paths"].values()
                   for op in block.values() if isinstance(op, dict) and "operationId" in op}
        assert all(set(group) <= methods for group in guide["operations"].values())
        signature = subprocess.check_output([binary, "owner-code", "--origin", origin,
                                             "--challenge", info["challenge"]], input=seed).strip()
        owner.headers["Origin"] = origin
        owner.call("/v1/session", signature, media="text/plain")
        assert not owner.call("/v1/capabilities")["network"]
        yield owner
    finally:
        if proc.poll() is None:
            proc.terminate()
        proc.wait(timeout=15)
        proc.stdout.close()
        if proc.returncode:
            raise RuntimeError("Unclean shutdown")


def delegate(owner, scopes):
    grant = owner.call("/v1/owner/operational-clients", {
        "operation": secrets.token_hex(16), "library": owner.call("/v1/session")["library"],
        "minutes": 5, "scopes": scopes}, want=201)
    return Client(owner.origin, grant["token"]), grant["actor"]


def add_text(client, label, sentence):
    boundary = secrets.token_hex(16)
    meta = {"format": "text", "title": "Canopy temperature in " + label, "language": "en",
            "identifier": label, "version": "1", "rights": {
                "basis": "CC0-1.0", "display": True, "retain": True, "index": True,
                "quote": True, "discover": True, "retrieve": True, "host": True}}
    body = (f'--{boundary}\r\nContent-Disposition: form-data; name="metadata"\r\n\r\n'
            f'{json.dumps(meta)}\r\n--{boundary}\r\n'
            'Content-Disposition: form-data; name="file"; filename="observation.txt"\r\n\r\n'
            f'Results\n{sentence}\r\n--{boundary}--\r\n')
    return client.call("/v1/imports", body.encode(), media="multipart/form-data; boundary=" + boundary,
                       want=201)["edition"]


def exercise(client):
    assert not client.call("/v1/searches")
    assert len(client.call("/v1/capabilities")["sources"]) == 43
    client.call("/v1/owner/providers", want=403)
    sentence = "Shade reduced noon canopy temperature by 2 C in plot A."
    first = add_text(client, "plot A", sentence)
    assert first == add_text(client, "plot A", sentence), "Duplicate minted a new edition"
    add_text(client, "plot B", "Shade did not reduce noon canopy temperature in plot B.")
    question = client.call("/v1/searches", {
        "original": "Does shade reduce canopy temperature?", "turkish": "Gölge taç sıcaklığını düşürür mü?",
        "query": "shade canopy temperature", "language": "en"}, want=201)["question"]
    search = "/v1/searches/" + question
    preview = client.call(search + "/preview", {})
    assert not preview["external_attempts"]
    job = client.call(search + "/runs", {"mode": "local", "plan": preview["plan"]}, want=202)
    run = client.wait(job["job"])["run"]
    hits = list(client.publications(run))
    assert len(hits) == 2 and all(h["source"] == "local" for h in hits)
    assert all(c["status"] == "ok" for c in client.call("/v1/runs/" + run + "/coverage"))
    edition = "/v1/editions/" + first
    source = client.call(edition)["edition"]
    passage = client.call(edition + "/passages?section=Results")
    assert source["sha256"] == passage["sha256"] and passage["quote"] == sentence
    assert hashlib.sha256(sentence.encode()).hexdigest() == passage["quote_sha256"]
    print("2 distinct records, 1 repeated import, checked passage", passage["locator"]["utf8_bytes"])
    request = {"plan": {"mode": "practice", "question": question, "pages": 1}}
    preview = client.call("/v1/discoveries", request)
    assert preview["destinations"] == []
    request["confirm"] = preview["digest"]
    key = secrets.token_hex(16)
    started = client.call("/v1/discoveries", request, key=key, want=202)
    assert started == client.call("/v1/discoveries", request, key=key, want=202)
    conflict = client.call("/v1/discoveries", {}, key=key, want=409)
    assert conflict["status"] == 409
    sample = client.wait(started["job"])["run"]
    summary = client.call("/v1/runs/" + sample)
    assert summary["mode"] == "practice" and not summary["coverage_complete"]
    assert summary["hits"] and any(c["status"] == "partial" for c in summary["sources"])
    assert client.call("/v1/usage")["used"]["Attempts"] == 1
    print("Practice only, partial source coverage, one metered fixture attempt, zero external calls")
    return run, client.bundle(run)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", default="bin/lite-scholar")
    binary = parser.parse_args().binary
    keys = subprocess.run([binary, "owner-new"], capture_output=True, check=True)
    seed, public = keys.stdout, keys.stderr.decode().split()[-1]
    with tempfile.TemporaryDirectory(prefix="lite-scholar-dev-consumer-") as folder:
        data = Path(folder) / "study"
        scopes = ["records:read", "search:local", "passages:read", "review:read", "export:create"]
        with disposable(binary, data, seed, public) as owner:
            client, actor = delegate(owner, scopes + ["import:write", "discovery:run", "capacity:read"])
            run, (digest, bundle) = exercise(client)
            owner.call("/v1/owner/revoke-client", {"actor": actor})
            client.call("/v1/session", want=401)
        verified = subprocess.check_output([binary, "verify", "--digest", digest], input=bundle)
        assert json.loads(verified)["matched_external_digest"]
        with disposable(binary, data, seed, public) as owner:
            reader, _ = delegate(owner, scopes)
            assert reader.bundle(run) == (digest, bundle)
            reader.call("/v1/discoveries", {}, want=403)
        print("Revoked, verified offline and reopened identical bytes after unattended restart")


if __name__ == "__main__":
    main()
