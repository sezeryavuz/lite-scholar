"""SPDX-License-Identifier: Apache-2.0
Rehearse a fictional study against a new installation, then reopen it offline.
The scripted evidence record is a test assertion, never a human judgment.
"""
import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import tempfile
from contextlib import contextmanager

BIN = "bin/lite-scholar"
SOURCES = ["openalex", "crossref", "pmc_id", "pmc_cloud", "hn_search", "hn_official",
           "nasa", "mit", "trt", "datacite"]
QUOTE = "Shade reduced noon canopy temperature by 2 C in plot A."


def digest(data):
    return hashlib.sha256(data).hexdigest()


@contextmanager
def session(root):
    proc = subprocess.Popen([BIN, "serve", "--data", str(root), "--port", "0"],
                            stdin=subprocess.DEVNULL, stdout=subprocess.PIPE)
    try:
        match = re.fullmatch(rb"Open http://127\.0\.0\.1:(\d+)\n", proc.stdout.readline())
        assert match, "loopback server unavailable"
        port = int(match[1])
        code = proc.stdout.readline().strip().split()[-1]
        credentials = {"Origin": f"http://127.0.0.1:{port}"}

        def call(path, body=None, want=200, binary=False, key=None):
            assert path.startswith("/v1/") and "//" not in path and ".." not in path
            connection = http.client.HTTPConnection("127.0.0.1", port, timeout=70)
            try:
                headers = dict(credentials)
                if body is not None:
                    headers["Idempotency-Key"] = key or secrets.token_hex(16)
                    if isinstance(body, dict):
                        body = json.dumps(body, ensure_ascii=False).encode()
                        headers["Content-Type"] = "application/json"
                connection.request("GET" if body is None else "POST", path, body, headers)
                reply = connection.getresponse()
                assert reply.status == want, (path.split("/")[2], reply.status, want)
                assert not reply.getheader("Location")
                raw = reply.read(4*1024*1024)
                assert len(raw) < 4*1024*1024
                if path == "/v1/session" and body is not None:
                    credentials["Cookie"] = reply.getheader("Set-Cookie").split(";")[0]
                    credentials["X-CSRF"] = json.loads(raw)["csrf"]
                return raw if binary else json.loads(raw)
            finally:
                connection.close()

        call("/v1/session", code)
        del code
        assert call("/v1/openapi.json")["servers"] == [{"url": "/v1"}]
        yield call
    finally:
        if proc.poll() is None:
            proc.terminate()
        proc.wait(timeout=10)
        proc.stdout.close()
        assert proc.returncode == 0


def simulate(call, options):
    data = {"scenario": {"sources": SOURCES, "cloud_copy": True, "bilingual": True, **options}}
    preview = call("/v1/simulations", data)
    assert preview["simulation"] and preview["payable_usd"] == preview["external_requests"] == 0
    assert {t["query"]["provider"] for t in preview["templates"]} == set(SOURCES)
    files = [t["query"] for t in preview["templates"] if t.get("file")]
    assert len(files) == 1 and files[0]["id"] == "PMC100.2" and files[0]["operation"] == "pdf"
    key = secrets.token_hex(16)
    data["confirm"] = preview["digest"]
    done = call("/v1/simulations", data, 201, key=key)
    assert call("/v1/simulations", data, 201, key=key) == done
    return call("/v1/runs/" + done["run"] + "?limit=100")


def export(call, run, revision):
    preview = call("/v1/exports", {"run": run, "revision": revision, "audience": "local"})
    data = call("/v1/exports/" + preview["id"] + "/confirm", {"digest": preview["digest"]}, binary=True)
    assert digest(data) == preview["digest"]
    report = json.loads(subprocess.check_output([BIN, "verify", "--digest", preview["digest"]], input=data))
    assert report["matched_external_digest"] and report["quote_digests"] >= 1
    return data


def exercise(directory):
    root = directory / "library"
    with session(root) as call:
        initial = call("/v1/owner/providers")
        assert initial["profiles"]["network"] == "off" and not initial["binding"]["configured"]
        assert not call("/v1/searches")
        first = simulate(call, {})
        assert first["coverage_complete"], [(s["source"], s["status"]) for s in first["sources"]]
        question = call("/v1/searches/" + first["question"])
        assert question["original"] and question["turkish"]
        assert [v["language"] for v in question["variants"]] == ["en", "tr"]
        hits = first["hits"]
        alt = next(h for h in hits if h["family"] == "sim-B")
        assert "No noon temperature difference" in alt["title"]
        assert {h["native"] for h in hits if h["source"] == "hn_official"} == {"701", "702"}
        assert any(h["source"] == "hn_search" for h in hits)
        assert all(any(h["source"] == name and h["date"].startswith("2026-12-10")
                       and h["link"] and h["language"] == language for h in hits)
                   for name, language in [("trt", "tr"), ("mit", "en"), ("nasa", "en")])
        data_rows = [h for h in hits if h["source"] == "datacite"]
        assert len(data_rows) == 1 and data_rows[0]["native"] == "10.0000/sensor.2"
        assert data_rows[0]["lane"] == "data" and data_rows[0]["date"] == "2024"
        print("1. Bilingual question · contrary title, discussion, dataset and three dated feeds")
        paper = next(h for h in hits if h["source"] == "pmc_cloud")
        base = "/v1/editions/" + paper["edition"]
        hashes = call(base + "/integrity")
        assert hashes["original_sha256"] != hashes["sha256"] == paper["sha256"]
        span = call(base + "/passages?section=Results")
        assert span["quote"] == QUOTE and digest(QUOTE.encode()) == span["quote_sha256"]
        locator = span["locator"]
        assert locator["page"] == 4 and locator["printed"] == "3" and len(locator["box"]) == 4
        image = call(base + "/page?number=4", binary=True)
        assert image.startswith(b"\x89PNG\r\n\x1a\n")
        (directory / "results.png").write_bytes(image)
        # Simulate the test reader checking a known authored passage. No scientific approval.
        binding = {"run": first["id"], "edition": paper["edition"]}
        evidence = call("/v1/evidence", {
            **binding, **{k: span[k] for k in ("quote", "locator", "sha256", "quote_sha256")},
            "original_sha256": hashes["original_sha256"], "confirmed": True,
            "note": "Synthetic location test only. Independent verification pending."}, 201)
        check = call("/v1/evidence/" + evidence["id"])
        assert check["locator"] == locator and check["quote"] == QUOTE
        print("2. Results · physical page 4, printed 3 ·", QUOTE)
        call("/v1/claims", {**binding, "form": "paraphrase", "stance": "supports",
             "claim": "The revised source reports cooling in plot A.",
             "reason": "The result is local to one synthetic plot.", "evidence": [evidence["id"]]}, 201)
        call("/v1/decisions", {**binding, "stage": "full text", "rule": "1", "action": "include",
             "reason": "Outdoor comparison with an explicit noon measurement."}, 201)
        call("/v1/decisions", {"run": first["id"], "edition": alt["edition"], "stage": "title",
             "action": "awaiting text", "rule": "1", "reason": "Contrary title retained for source review."}, 201)
        latest = simulate(call, {"base": first["id"], "outages": ["openalex"]})
        assert latest["status"] == "partial" and latest["question"] == first["question"]
        diff = call("/v1/runs/" + latest["id"] + "/diff")
        assert any(c["kind"] == "coverage gap" and c["family"] == "openalex" for c in diff)
        assert any(c["kind"] == "corrected" for c in diff)
        assert any(c["kind"] == "new dataset version" for c in diff)
        assert all(s.get("attempts", 0) == 0 for s in latest["sources"] if s["operation"] == "pdf")
        for name in ("trt", "mit", "nasa"):
            feed = next(s for s in latest["sources"] if s["source"] == name)
            assert feed["status"] == "partial" and "spacing" in feed["reason"] and not feed.get("attempts")
        assert any(h["family"] == "sim-B" for h in latest["hits"])
        versions = [h for h in latest["hits"] if h["source"] == "datacite"]
        assert {h["native"] for h in versions} == {"10.0000/sensor.2", "10.0000/sensor.3"}
        assert {h["family"] for h in versions} == {data_rows[0]["family"]}
        assert any(h["edition"] == data_rows[0]["edition"] for h in versions)
        assert not any(h.get("sha256") or h.get("study") for h in versions)
        print("3. Refresh · correction, coverage gaps, one dataset with two versions, PDF reused")
        revision = call("/v1/session")["revision"]
        current = call("/v1/owner/providers")["ledger"]
        original = export(call, first["id"], revision)
        assert {h["source"] for h in json.loads(original)["payloads"]["run"]["hits"]} >= {
            "nasa", "trt", "mit", "crossref", "pmc_cloud", "hn_search", "hn_official", "datacite"}
        (directory / "initial.json").write_bytes(original)
        data = export(call, latest["id"], revision)
        bundle = json.loads(data)
        assert not bundle["payloads"]["run"]["coverage_complete"]
        assert {v.get("action") for v in bundle["payloads"]["reviews"]} >= {"include", "awaiting text"}
        (directory / "evidence.json").write_bytes(data)
    with session(root) as call:
        before = call("/v1/owner/providers")["ledger"]["used"]
        for _ in range(3):
            assert export(call, first["id"], revision) == original
            assert export(call, latest["id"], revision) == data
        after = call("/v1/owner/providers")["ledger"]["used"]
        assert before == after == current["used"]
        assert call("/v1/evidence/" + evidence["id"])["quote"] == QUOTE
    print("4. Three byte-identical replays after restart · SHA-256", digest(data))
    print("Synthetic checks only. No live provider request, charge or scientific endorsement.")


if __name__ == "__main__":
    if sys.flags.optimize:
        sys.exit("Verification requires Python assertions")
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path, help="Keep the synthetic installation in a new directory.")
    args = parser.parse_args()
    if args.out:
        args.out.mkdir(mode=0o700, exist_ok=False)
        exercise(args.out)
    else:
        with tempfile.TemporaryDirectory(prefix="lite-scholar-study-") as tmp:
            exercise(Path(tmp))
