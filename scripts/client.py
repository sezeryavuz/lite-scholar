"""SPDX-License-Identifier: Apache-2.0. Disposable, loopback-only API consumer."""
import hashlib
import http.client
import json
import re
import subprocess
import tempfile


def run(app):
    endpoint = app.stdout.readline().decode().strip()
    match = re.fullmatch(r"Open http://127\.0\.0\.1:(\d+)", endpoint)
    assert match, "refuse non-loopback endpoint"
    port = int(match[1])
    code = app.stdout.readline().split()[-1]
    origin = {"Origin": f"http://127.0.0.1:{port}"}

    def call(path, headers, body=None, status=200):
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=4)
        try:
            assert path.startswith("/") and not path.startswith("//")
            if isinstance(body, dict):
                body = json.dumps(body).encode()
            conn.request("POST" if body is not None else "GET", path, body, headers)
            response = conn.getresponse()
            assert response.status == status, (path, response.status)
            assert not response.getheader("Location")
            raw = response.read(1024*1024)
            assert len(raw) < 1024*1024
            return (json.loads(raw) if raw else {}), response
        finally:
            conn.close()

    contract, _ = call("/v1/openapi.json", {})
    assert contract["openapi"] == "3.1.0"
    assert contract["servers"] == [{"url": "/v1"}]
    for path in ["/runs/{id}/hits", "/evidence/{id}", "/editions/{id}/integrity"]:
        assert contract["paths"][path]["get"]["x-permission"] in {"records:read", "passages:read"}
    call("/v2/openapi.json", {}, status=404)
    who, response = call("/v1/session", origin, code)
    owner = {**origin, "X-CSRF": who["csrf"], "Cookie": response.getheader("Set-Cookie").split(";")[0]}

    def client(passages):
        result, _ = call("/v1/owner/clients", owner, {"run": "s1", "passages": passages}, 201)
        return {"Authorization": "Bearer "+result["token"]}, result["actor"]

    restricted, _ = client(False)
    call("/v1/editions/e2/passages", restricted, status=403)
    call("/v1/editions/e2/integrity", restricted, status=403)
    hdr, actor = client(True)
    for operation in ["expansions", "subscriptions", "retrievals", "context"]:
        expected = 404 if operation == "retrievals" else 403
        call("/v1/"+operation, hdr, {}, expected)
    call("/v1/runs/s1/hits/unexpected", hdr, status=404)
    call("/v1/editions/e2/artifacts/extra", hdr, {}, 404)
    call("/v2/runs/s1/hits", hdr, status=404)
    call("/v1/runs/s0", hdr, status=404)
    call("/v1/owner/providers", hdr, status=403)
    for operation in ("reviews", "review-state", "findings", "stream-preview"):
        call("/v1/runs/s1/" + operation, hdr, status=403)
    call("/v1/searches", hdr, {}, 403)
    call("/v1/exports", hdr, {}, 403)
    call("/v1/simulations", hdr, {}, 403)
    call("/v1/runs/s1/hits", {**hdr, "X-Library": "another"}, status=403)
    call("/v1/editions/e2/passages", {}, status=401)
    hits, resp = call("/v1/runs/s1/hits?limit=2", hdr)
    assert not hits["coverage_complete"] and hits["status"] == "partial"
    assert hits["hits"][0]["edition"] == "e2" and "question" not in hits
    assert all("request" not in x and "frontier" not in x for x in hits["sources"])
    call("/v1/runs/s1/hits?limit=2", {**hdr, "If-None-Match": resp.getheader("ETag")}, status=304)
    old, _ = call("/v1/editions/e1/passages?section=Results", hdr)
    result, _ = call("/v1/editions/e2/passages?section=Results", hdr)
    integrity, _ = call("/v1/editions/e2/integrity", hdr)
    assert integrity == {"checked": True, "sha256": result["sha256"]}
    evidence, _ = call("/v1/evidence/ev1", hdr)
    assert old["warning"] == "superseded" and old["sha256"] == "83671e63d85b09f18aa0d53e7ef276858be9e28df9197687d0e7dfa32b7d3f64"
    assert result["sha256"] == evidence["sha256"] == "fad81859902770b919832147c5ade33440768818b5d4a3840e03b6af3fbcad01"
    assert result["locator"] == evidence["locator"] and result["locator"]["utf8_bytes"] == [8, 63]
    assert hashlib.sha256(result["quote"].encode()).hexdigest() == evidence["quote_sha256"] == "669443d0ae786f8a6a748745ecc39256fb14f0d4d2528d11dea27d0871c8e34b"
    call("/v1/owner/revoke-client", owner, {"actor": actor})
    call("/v1/editions/e2", hdr, status=401)
    app.terminate()
    app.wait(timeout=10)
    try:
        call("/v1/runs/s1", {})
    except ConnectionRefusedError:
        print("Disposable client passed · partial snapshot, two editions, denied reads, version and outage")
        return
    raise AssertionError("unexpected listener")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="lite-scholar-client-") as temp:
        with subprocess.Popen(["bin/lite-scholar", "serve", "--port", "0", "--data", temp, "--example"],
                              stdin=subprocess.DEVNULL, stdout=subprocess.PIPE) as service:
            try:
                run(service)
            finally:
                if service.poll() is None:
                    service.terminate()
