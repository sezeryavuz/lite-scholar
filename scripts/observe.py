"""SPDX-License-Identifier: Apache-2.0
Time an already reviewed, locally built archive. Never run an untrusted binary.
"""
import argparse
import hashlib
import io
import json
import math
import os
from pathlib import Path
import re
import select
import subprocess
import sys
import tarfile
import tempfile
import time

MIB = 1 << 20
CLOCK = time.monotonic


class MeasurementError(Exception):
    pass


def require(condition, message):
    if not condition:
        raise MeasurementError(message)


def unpack(data, root):
    total, seen, core = 0, set(), None
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tf:
        for member in tf:
            name = Path(member.name)
            total += member.size
            require(member.isfile() and member.type in (tarfile.REGTYPE, tarfile.AREGTYPE)
                    and name not in seen and not name.is_absolute() and ".." not in name.parts
                    and member.name == name.as_posix() and len(name.parts) in (2, 3)
                    and name.parts[0] in ("lite-scholar-linux-amd64", "lite-scholar-linux-arm64",
                                          "lite-scholar-darwin-arm64")
                    and len(seen) < 100 and 0 <= member.size <= total <= 250 * MIB,
                    "unexpected archive member")
            seen.add(name)
            path = root / name
            path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
            with path.open("xb") as stream:
                stream.write(tf.extractfile(member).read())
            if name.name == "lite-scholar":
                require(core is None and len(name.parts) == 2 and member.size <= 60 * MIB, "core size or path")
                core = path
                core.chmod(0o700)
            if name.name == "lite-pdf":
                path.chmod(0o700)
    require(core is not None and all(p.parts[0] == core.parent.name for p in seen), "missing core")
    return core, total


def archive_controls():
    base = "lite-scholar-linux-amd64/lite-scholar"
    for names in ((base, base), ("../outside",), ("/outside",), (base + "/extra",),
                  (base, "lite-scholar-linux-arm64/extra"), (base + "/../other",), ("link",)):
        buf = io.BytesIO()
        with tarfile.open(fileobj=buf, mode="w:gz") as tf:
            for name in names:
                entry = tarfile.TarInfo(base if name == "link" else name)
                if name == "link":
                    entry.type, entry.linkname = tarfile.SYMTYPE, "inert"
                tf.addfile(entry)
        with tempfile.TemporaryDirectory(prefix="lite-scholar-member-") as tmp:
            try:
                unpack(buf.getvalue(), Path(tmp))
            except MeasurementError:
                continue
        raise MeasurementError("accepted invalid archive")


def resident(root, count_root):
    # Query numeric attributes of this child and its descendants only.
    current, seen = {root}, set()
    while current:
        seen.update(current)
        children = subprocess.run(["pgrep", "-P", ",".join(map(str, sorted(current)))],
                                  capture_output=True, check=False, text=True)
        require(children.returncode in (0, 1), "child sampling failed")
        current = set(map(int, children.stdout.split())) - seen
        require(len(current | seen) < 128, "sample tree too broad")
    if not count_root:
        seen.remove(root)
    if not seen:
        return 0
    sizes = subprocess.run(["ps", "-p", ",".join(map(str, sorted(seen))), "-o", "rss="],
                           capture_output=True, check=False, text=True)
    require(sizes.returncode in (0, 1), "RSS sampling failed")
    return sum(map(int, sizes.stdout.split())) * 1024


def read_lines(stream, lines, deadline, tick=None):
    data = b""
    while data.count(b"\n") < lines:
        require(CLOCK() < deadline, "launch deadline")
        seconds = min(0.1, max(0, deadline - CLOCK()))
        if select.select([stream], [], [], seconds)[0]:
            part = os.read(stream.fileno(), 4096)
            require(part and len(data) + len(part) <= 4096, "launch or browser check failed")
            data += part
        elif tick:
            tick()
    return data


def stop(child):
    if child.poll() is None:
        child.terminate()
        try:
            child.wait(timeout=10)
        except subprocess.TimeoutExpired:
            child.kill()
            child.wait()


def stop_usage(app):
    app.terminate()
    deadline = CLOCK() + 10
    while True:
        pid, status, usage = os.wait4(app.pid, os.WNOHANG)
        if pid:
            app.returncode = os.waitstatus_to_exitcode(status)
            break
        require(CLOCK() < deadline, "shutdown timeout")
        time.sleep(0.01)
    require(app.returncode == 0, "coordinator exit")
    return usage


def measure(data, root):
    home, scratch = root / "home", root / "tmp"
    for private in (home, scratch):
        private.mkdir(mode=0o700)
    env = {"HOME": str(home), "TMPDIR": str(scratch), "PATH": os.environ["PATH"]}
    start = CLOCK()
    core, size = unpack(data, root)
    unpacked = CLOCK()
    # This benchmark replays the fixed, independently hashed example.
    # The production landing page always starts with Search.
    app = subprocess.Popen([core, "serve", "--port", "0", "--practice-ui", "--example", "--data", root / "study"],
                           stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, cwd=root, env=env)
    samples = []
    try:
        hello = read_lines(app.stdout, 2, start + 90)
        info = re.fullmatch(rb"Open (http://127\.0\.0\.1:\d+)\nOne-time local code: (\S+)\n", hello)
        require(info, "missing local access")
        ready = CLOCK()
        browser = subprocess.Popen(["node", Path(__file__).resolve().with_suffix(".cjs")],
                                   env={**env, "CHROME_CHANNEL": os.environ.get("CHROME_CHANNEL", "chrome")},
                                   stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        try:
            browser.stdin.write(json.dumps([x.decode() for x in info.groups()]).encode() + b"\n")
            browser.stdin.flush()
            next_tick = ready + 1

            def sample():
                nonlocal next_tick
                if CLOCK() >= next_tick:
                    next_tick += 1
                    samples.append((resident(app.pid, True), resident(browser.pid, False)))

            version = read_lines(browser.stdout, 1, start + 90, sample).decode().strip()
            highlight = CLOCK()
            require(re.fullmatch(r"\d+(\.\d+){2,4}", version), "browser version")
            idle = len(samples)
            for _ in range(3):
                time.sleep(max(0, next_tick - CLOCK()))
                sample()
            browser.stdin.close()
            require(browser.wait(timeout=15) == 0, "browser or external access check")
        finally:
            stop(browser)
        usage = stop_usage(app)
    finally:
        stop(app)
    rss = usage.ru_maxrss * (1 if sys.platform == "darwin" else 1024)
    saved = sum(f.stat().st_blocks * 512 for f in (root / "study").rglob("*") if f.is_file())
    require(len(samples) >= idle + 3 and all(a and b for a, b in samples[idle:]), "incomplete samples")
    return dict(browser=version, member_bytes=size, core_bytes=core.stat().st_size, saved_bytes=saved,
                unpack_ms=round((unpacked - start) * 1000, 2), ready_ms=round((ready - start) * 1000, 2),
                highlighted_ms=round((highlight - start) * 1000, 2), coordinator_high_water=rss,
                cpu_ms=round((usage.ru_utime + usage.ru_stime) * 1000, 2), samples=len(samples),
                idle_bytes=max(a for a, _ in samples[idle:]),
                browser_bytes=max(b for _, b in samples))


def main():
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("archive", type=Path)
    args.add_argument("sha256")
    args.add_argument("--trials", default=1, type=int, choices=range(1, 21))
    config = args.parse_args()
    require(sys.platform in ("darwin", "linux"), "unsupported OS")
    require(config.archive.is_file() and config.archive.stat().st_size <= 250 * MIB, "package size")
    data = config.archive.read_bytes()
    require(hashlib.sha256(data).hexdigest() == config.sha256, "wrong archive digest")
    archive_controls()
    print("Archive", config.sha256, "bytes", len(data), flush=True)
    results = []
    for _ in range(config.trials):
        with tempfile.TemporaryDirectory(prefix="lite-scholar-launch-") as folder:
            result = measure(data, Path(folder).resolve())
            results.append(result)
            print(json.dumps(result), flush=True)
    for field in ("unpack_ms", "ready_ms", "highlighted_ms", "coordinator_high_water",
                  "cpu_ms", "idle_bytes", "browser_bytes", "saved_bytes"):
        ordered = sorted(row[field] for row in results)
        values = [ordered[math.ceil(p * len(ordered)) - 1] for p in (0.5, 0.95, 1)]
        print(field, "p50 p95 max", *values)
    require(all(r["idle_bytes"] <= 100 * MIB and r["coordinator_high_water"] <= 512 * MIB
                and r["highlighted_ms"] <= 90000 for r in results), "launch budget")


if __name__ == "__main__":
    try:
        main()
    except MeasurementError as exc:
        sys.exit("Launch check failed. " + str(exc))
    except (OSError, ValueError, subprocess.SubprocessError, tarfile.TarError) as exc:
        sys.exit("Launch check failed. " + type(exc).__name__)
