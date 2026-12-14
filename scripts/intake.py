"""SPDX-License-Identifier: Apache-2.0
Exercise an empty disposable library with generated citation batches over loopback.
"""
import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import threading

from observe import CLOCK, MIB, MeasurementError, read_lines, require, resident, stop, stop_usage

META = {"format": "csl", "rights": {"basis": "CC0-1.0", "display": True, "retain": True, "index": True}}
MEDIA = "multipart/form-data; boundary=synthetic-batch"


def encode(value):
    return json.dumps(value, separators=(",", ":"), ensure_ascii=False).encode()


def batch():
    abstract = "Field observations under shade. " * 64
    require(len(abstract) == 2048, "unexpected abstract size")
    records = []
    for index in range(10000):
        title = {0: "firstmarker", 9999: "lastmarker"}.get(index, "shade")
        records.append(encode({"id": index + 1, "type": "article-journal", "title": f"{title} {index}",
                               "abstract": abstract, "language": "en"}))
    return b"[" + b",".join(records) + b"]"


def parts(content, reverse=False):
    meta = b'--synthetic-batch\r\nContent-Disposition: form-data; name="metadata"\r\n\r\n' + encode(META) + b"\r\n"
    file = [b'--synthetic-batch\r\nContent-Disposition: form-data; name="file"; filename="sample.json"\r\n\r\n',
            content, b"\r\n"]
    return ([*file, meta] if reverse else [meta, *file]) + [b"--synthetic-batch--\r\n"]


def upload(app, data):
    hello = read_lines(app.stdout, 2, CLOCK() + 30)
    info = re.fullmatch(rb"Open http://127\.0\.0\.1:(\d+)\nOne-time local code: (\S+)\n", hello)
    require(info, "unexpected endpoint")
    port = int(info[1])
    headers = {"Origin": f"http://127.0.0.1:{port}"}

    def request(path, body, want, key="", chunked=False):
        h = dict(headers)
        if key:
            h["Idempotency-Key"] = key
        if isinstance(body, list):
            h["Content-Type"] = MEDIA
            if not chunked:
                h["Content-Length"] = str(sum(map(len, body)))
        elif isinstance(body, dict):
            body = encode(body)
            h["Content-Type"] = "application/json"
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=95)
        try:
            conn.request("GET" if body is None else "POST", "/v1/" + path, body, h, encode_chunked=chunked)
            reply = conn.getresponse()
            require(not reply.getheader("Location") and reply.status == want,
                    f"response status {reply.status}, expected {want}")
            raw = reply.read(MIB)
            require(len(raw) < MIB, "response size")
            return json.loads(raw), reply
        finally:
            conn.close()

    login, response = request("session", info[2], 200)
    headers["Cookie"] = response.getheader("Set-Cookie").split(";")[0]
    headers["X-CSRF"] = login["csrf"]
    extra = [dict(title="overlimit", id=i) for i in range(10001)]
    request("imports", parts(encode(extra)), 422, "excess-records")
    request("imports", parts(b'[{"title":"uncommitted"},{"title":"bad","custom":{"x":[' + b'0,'*65536 + b'0]}}]'),
            422, "excess-elements")
    start = CLOCK()
    first, _ = request("imports", parts(data), 201, "same-receipt")
    elapsed = CLOCK() - start
    require(first.get("count") == 10000, "batch count")
    start = CLOCK()
    repeated, _ = request("imports", parts(data, True), 201, "same-receipt", chunked=True)
    replay = CLOCK() - start
    require(repeated == first, "replayed upload")
    request("imports", parts(b'[{"id":1,"title":"changed"}]'), 409, "same-receipt")
    for key, expected in (("firstmarker", 1), ("lastmarker", 1), ("changed", 0),
                          ("overlimit", 0), ("uncommitted", 0)):
        q, _ = request("searches", {"original": key, "query": key, "mode": "ranked"}, 201, "query-" + key)
        run, _ = request("searches/" + q["question"] + "/runs", {"mode": "local"}, 202, "read-" + key)
        hits, _ = request("runs/" + run["run"] + "/hits", None, 200)
        require(len(hits.get("hits") or []) == expected, "ranked result count")
    return elapsed, replay


def measure(data, root):
    app = subprocess.Popen([Path("bin/lite-scholar").resolve(), "serve", "--data", root / "data", "--port", "0"],
                           stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, cwd=root,
                           env={"HOME": str(root), "TMPDIR": str(root), "GOMEMLIMIT": "384MiB", "GOMAXPROCS": "4"})
    finished, samples = threading.Event(), []

    def sample():
        start = CLOCK()
        while not finished.wait(max(0, start + len(samples) + 1 - CLOCK())):
            try:
                samples.append(resident(app.pid, True))
            except (OSError, ValueError, MeasurementError):
                samples.append(0)
                return

    monitor = threading.Thread(target=sample)
    try:
        monitor.start()
        try:
            elapsed, replay = upload(app, data)
        finally:
            finished.set()
            monitor.join()
        usage = stop_usage(app)
    finally:
        stop(app)
    high = usage.ru_maxrss * (1 if sys.platform == "darwin" else 1024)
    saved = sum(p.stat().st_blocks * 512 for p in (root / "data").rglob("*") if p.is_file())
    print(json.dumps({"import_s": round(elapsed, 3), "retry_s": round(replay, 3), "allocated": saved,
                      "cpu_s": round(usage.ru_utime + usage.ru_stime, 4), "high_water": high,
                      "samples": len(samples), "sampled_peak": max(samples, default=0)}), flush=True)
    require(all(samples) and 0 < high <= 512 * MIB and elapsed <= 120, "measurement target")


def main():
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("--trials", default=1, type=int, choices=(1, 2, 3))
    config = args.parse_args()
    require(sys.platform in ("darwin", "linux"), "unsupported OS")
    data = batch()
    print("Generated CSL-JSON", len(data), "bytes, SHA-256", hashlib.sha256(data).hexdigest(), flush=True)
    for _ in range(config.trials):
        with tempfile.TemporaryDirectory(prefix="lite-scholar-batch-") as tmp:
            measure(data, Path(tmp).resolve())
    print("Verified both ends of 10,000 records, a chunked retry, a changed payload and two atomic rejections.")


if __name__ == "__main__":
    try:
        main()
    except MeasurementError as error:
        sys.exit("Intake check failed. " + str(error))
    except (OSError, ValueError, TypeError, KeyError, http.client.HTTPException) as error:
        sys.exit("Intake check failed. " + type(error).__name__)
