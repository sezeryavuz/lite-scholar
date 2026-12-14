"""SPDX-License-Identifier: Apache-2.0
Offline compatibility exercise using only new, generated data.
"""
import argparse
import json
from hashlib import sha256
from pathlib import Path
import subprocess
import tempfile
import time

GOLD = "aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14"


def run(binary, *args):
    return subprocess.check_output([binary, *args])


def check(binary, data):
    run(binary, "check", "--data", data)
    raw = run(binary, "example", "--data", data)
    if sha256(raw).hexdigest() != GOLD:
        raise ValueError("example digest mismatch")


def delta(first, second):
    """Estimate exclusive old blocks by path and 4 KiB offset in two application snapshots."""
    blocks = 0
    changed = 0
    for source in sorted(first.rglob("*")):
        if source.is_file():
            target = second / source.relative_to(first)
            with source.open("rb") as old, target.open("rb") as new:
                while body := old.read(4096):
                    blocks += 1
                    if body != new.read(4096):
                        changed += 1
    return blocks, changed


def exercise(root, previous, candidate):
    base, first, second, stage, recovered = [root / x for x in ("base", "before", "after", "stage", "recovered")]
    run(previous, "example", "--data", base)
    check(previous, base)
    digest = run(previous, "backup", "--data", base, "--destination", first).decode().strip()
    check(previous, base)
    run(previous, "backup", "--data", base, "--destination", second)
    count, changed = delta(first, second)
    print(f"Copied {count} blocks. Estimated exclusive prior storage {changed * 4096} bytes.")
    run(candidate, "restore", "--source", first, "--data", stage, "--digest", digest)
    check(candidate, stage)
    reference = None
    for zone in ("UTC", "Europe/Istanbul", "America/Chicago"):
        replay = subprocess.check_output([candidate, "example", "--data", stage],
                                         env={"HOME": str(root), "TZ": zone, "PATH": "/usr/bin:/bin"})
        if sha256(replay).hexdigest() != GOLD:
            raise ValueError("restored example hash mismatch")
        bundle = json.loads(replay)
        projection = (bundle["manifest"], bundle["hashes"], bundle["payloads"])
        if reference is None:
            reference = projection
        if reference != projection:
            raise ValueError("snapshot order, reasons or warnings changed")
        subprocess.run([candidate, "verify", "--digest", GOLD], input=replay,
                       check=True, stdout=subprocess.DEVNULL)
    print("Three restored replays verified across UTC, Istanbul and Chicago.")
    victim = next(f for f in (stage / "objects").rglob("*") if f.is_file())
    victim.write_bytes(b"deliberate damage to disposable staging copy")
    rejected = subprocess.run([candidate, "check", "--data", stage], capture_output=True, check=False)
    if rejected.returncode == 0 or b"integrity_failure" not in rejected.stderr:
        raise ValueError("expected integrity failure")
    start = time.monotonic()
    run(previous, "restore", "--source", first, "--data", recovered, "--digest", digest)
    check(previous, recovered)
    print(f"Rollback through verified export in {time.monotonic() - start:.3f} s. SHA-256 {GOLD}.")
    check(previous, base)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--candidate", type=Path, default=Path("bin/lite-scholar"))
    parser.add_argument("--previous", type=Path, help="separately verified earlier executable")
    args = parser.parse_args()
    if args.previous is None:
        print("Using one build for both roles. Cross-revision compatibility remains untested by this run.")
    with tempfile.TemporaryDirectory(prefix="lite-scholar-recovery-") as work:
        exercise(Path(work), args.previous or args.candidate, args.candidate)
