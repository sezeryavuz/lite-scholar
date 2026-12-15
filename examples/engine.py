"""SPDX-License-Identifier: Apache-2.0
Run the ordinary search path twice with a private disposable home. No network
outside loopback, no installed library, no provider or model credentials.
"""
import os
from pathlib import Path
import re
import resource
import subprocess
import sys
import tempfile
from contextlib import contextmanager

from research import Client, delegate


@contextmanager
def local_service(folder):
    process = subprocess.Popen(["scripts/start.sh"], env=dict(os.environ, HOME=str(folder)),
                               stdin=subprocess.DEVNULL, stdout=subprocess.PIPE)
    try:
        address = process.stdout.readline().decode("ascii")
        assert re.fullmatch(r"Open http://127\.0\.0\.1:\d+\n", address)
        origin = address.split()[1]
        owner = Client(origin)
        code = process.stdout.readline().split()[-1]
        owner.headers["Origin"] = origin
        owner.call("/v1/session", code, media="text/plain")
        assert not owner.call("/v1/capabilities")["network"]
        yield owner
    finally:
        if process.poll() is None:
            process.terminate()
        process.wait(timeout=10)
        process.stdout.close()
        assert process.returncode == 0


def research(client, path):
    assert not client.call("/v1/library")["items"]
    rights = dict(basis="authored", retain=True, index=True, display=True, quote=True)
    for number, word in enumerate(["higher", "lower", "unchanged"]):
        path.write_text(f"Title: Canopy temperatures {number}\nAuthors: B. Example\n"
                        f"Date: 2024-01\nResults\nNoon temperature {word}.", encoding="utf-8")
        edition = client.import_file(path, rights)
        assert client.import_file(path, rights) == edition
    result = client.research("Canopy temperatures", local=True, key="example-query-01")
    assert result["coverage_complete"] and result["total"] == 3
    assert client.research("Canopy temperatures", local=True, key="example-query-01")["run"] == result["run"]
    assert len(list(client.publications(result["run"]))) == 3
    item = "/v1/editions/" + result["hits"][0]["edition"]
    assert client.call(item)["authors"] == ["B. Example"]
    assert not client.call(item + "/related")["items"]
    assert "Noon temperature" in client.call(item + "/passages?section=Results")["quote"]
    return result["run"], client.bundle(result["run"])


def exercise(folder):
    scopes = ["search:local", "records:read", "passages:read", "bibliography:read",
              "review:read", "export:create"]
    for reopening in (False, True):
        with local_service(folder) as owner:
            app, actor = delegate(owner, scopes if reopening else scopes + ["import:write"])
            if reopening:
                assert len(app.call("/v1/library")["items"]) == 3
                assert app.bundle(run) == saved
            else:
                run, saved = research(app, folder / "example.txt")
            assert owner.call("/v1/usage")["used"]["Attempts"] == 0
            owner.call("/v1/owner/revoke-client", {"actor": actor})
            app.call("/v1/session", want=401)
            data = folder / ".lite-scholar-engine"
            size = sum(p.stat().st_size for p in data.rglob("*") if p.is_file())
        used = resource.getrusage(resource.RUSAGE_CHILDREN)
        rss = used.ru_maxrss * (1 if sys.platform == "darwin" else 1024)
        print("Reopened" if reopening else "Initial", "· library bytes including transient files", size,
              "· peak child RSS bytes", rss, "· cumulative child CPU seconds", round(used.ru_utime + used.ru_stime, 3))
    print("Three editions, permitted passage, identical replay and revocation passed offline")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="lite-scholar-engine-") as directory:
        exercise(Path(directory))
