"""SPDX-License-Identifier: Apache-2.0
Independent stdio protocol client. No assistant, account or provider required.
"""
from contextlib import contextmanager
import base64
import hashlib
import json
from pathlib import Path
import secrets
import subprocess as sp
import sys
import tempfile
import os

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "examples"))
from research import add_text, delegate, disposable

binary = "bin/lite-scholar"


def launch(app, *args):
    # Reserve FD 3 in the child without touching an inherited parent FD.
    read, write = os.pipe()
    with os.fdopen(write, "wb") as sender:
        sender.write(app.headers["Authorization"].split()[1].encode())
    try:
        return sp.Popen(["/bin/sh", "-c", 'exec 3<&' + str(read) + '; exec "$@"',
                         "bridge", binary, args[0], "--origin", app.origin, *args[1:]],
                        stdin=sp.PIPE, stdout=sp.PIPE, pass_fds=[read])
    finally:
        os.close(read)


def key():
    return secrets.token_hex(12)


@contextmanager
def session(app, profile):
    with launch(app, "mcp", "--profile", profile) as proc:
        def rpc(method, params, notification=False, error=None):
            msg = dict(jsonrpc="2.0", method=method, params=params)
            if not notification:
                msg["id"] = key()
            proc.stdin.write(json.dumps(msg).encode() + b"\n")
            proc.stdin.flush()
            if notification:
                return
            line = proc.stdout.readline()
            assert len(line) < 65536 and app.headers["Authorization"].split()[1].encode() not in line
            res = json.loads(line)
            assert res["id"] == msg["id"] and res["jsonrpc"] == "2.0"
            if error:
                assert res["error"]["code"] == error
            else:
                return res["result"]

        def call(tool, fail=False, **args):
            res = rpc("tools/call", dict(name=tool, arguments=args))
            assert res["isError"] == fail, (tool, res["structuredContent"].get("error"))
            return res["structuredContent"] if fail else res["structuredContent"]["data"]

        rpc("tools/list", {}, error=-32002)
        hello = rpc("initialize", dict(protocolVersion="2099-01-01", capabilities={},
                                       clientInfo=dict(name="protocol-harness", version="1")))
        assert hello["protocolVersion"] == "2025-11-25"
        rpc("notifications/initialized", {}, True)
        yield rpc, call
        proc.stdin.close()
        assert proc.wait(timeout=5) == 0


def inventories(owner):
    app, actor = delegate(owner, ["records:read", "search:local"])
    previous = set()
    for profile, count in [("read", 16), ("research", 22), ("discovery", 25)]:
        with session(app, profile) as (rpc, call):
            catalog = rpc("tools/list", {})
            cli = sp.check_output([binary, "client", "--profile", profile, "tools"])
            assert json.loads(cli) == catalog
            names = {tool["name"] for tool in catalog["tools"]}
            assert previous < names and len(names) == len(catalog["tools"]) == count
            previous = names
            external = {t["name"] for t in catalog["tools"] if t["annotations"]["openWorldHint"]}
            assert external == ({"research","discovery", "run_watch"} if profile == "discovery" else set())
            assert call("profile")["library"] == app.call("/v1/session")["library"]
            assert call("usage", True)["status"] == 403
            print(profile, count, "listed via MCP and CLI, capacity denied")
    owner.call("/v1/owner/revoke-client", {"actor": actor})
    app.call("/v1/session", want=401)


def test(owner):
    app, actor = delegate(owner, ["records:read", "search:local", "discovery:run", "passages:read",
                                  "export:create", "review:read", "import:write", "capacity:read", "notes:write"])
    first = add_text(app, "plot A", "Shade reduced noon canopy temperature by 2 C in plot A.")
    add_text(app, "plot B", "Shade did not reduce noon canopy temperature.")
    with session(app, "discovery") as (rpc, call):
        tools = {t["name"] for t in rpc("tools/list", {})["tools"]}
        assert "discovery" in tools and "admin" not in tools
        assert call("fetch", True, url="https://example.invalid")["status"] == 0
        assert call("sources")["network"] is False
        assert len(call("sources")["sources"]) == 43
        assert call("usage")["used"]["Attempts"] == 0
        added = call("import_record", key=key(), basis="authored", content="Title: Albedo observations\nSynthetic text")
        record = added["edition"]
        assert call("library", text="albedo")["items"][0]["edition"] == record
        assert call("related", edition=record)["items"] == []
        found = call("research", query="Albedo", key=key())
        assert found["coverage_complete"] and found["total"] == 1
        assert app.research("Albedo")["hits"][0]["edition"] == record
        collection = call("collect", name="Observations", editions=[record], key=key())
        assert call("results", run=collection["run"])["hits"][0]["edition"] == record
        assert call("note", run=found["run"], edition=record, claim="Needs checking",
                    reason="Limited sample", key=key())["revision"] > 0
        question = call("question", original="Does shade cool a canopy?", query="shade",
                        turkish="Gölge serinletir mi?", key=key())["question"]
        preview = call("search", question=question, key=key())
        req = dict(question=question, key=key(), plan=preview["plan"])
        local = call("search", **req)
        assert local == call("search", **req)
        run = call("job", job=local["job"])["run"]
        first_page = call("results", run=run, limit=1)
        second = call("results", run=run, cursor=first_page["next_cursor"], limit=1)
        assert first_page["hits"] + second["hits"] == list(app.publications(run))
        assert call("results", True, run=run, limit=11)["status"] == 0
        assert call("edition", edition=first)["edition"]["sha256"] == call(
            "passage", edition=first, section="Results")["sha256"]
        revision = call("profile")["revision"]
        digest = call("export", run=run, revision=revision)["digest"]
        exported = call("export", run=run, revision=revision, digest=digest)
        body = base64.b64decode(exported["base64"])
        assert app.bundle(run) == (hashlib.sha256(body).hexdigest(), body)
        denied = call("discovery", True, mode="connected", provider="crossref", operation="search",
                      terms="example", question=question, key=key())
        assert denied["status"] == 403
        plan = dict(mode="practice", question=question)
        view = call("discovery", key=key(), **plan)
        assert not view["destinations"]
        job = call("discovery", confirm=view["digest"], key=key(), **plan)
        complete = app.wait(job["job"])
        assert any(c["status"] == "partial" for c in call("coverage", run=complete["run"]))
        assert call("cancel", True, job=job["job"], key=key())["status"] == 404
        with launch(app, "client", "results") as cli:
            data = cli.communicate(json.dumps({"run": run, "limit": 1}).encode())[0]
            assert cli.returncode == 0 and json.loads(data)["data"]["hits"] == first_page["hits"]
        owner.call("/v1/owner/revoke-client", {"actor": actor})
        assert call("profile", True)["status"] == 401
    print("Verified stdio negotiation, scopes, CLI/REST equality, paging, replay, partial coverage and revocation")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="lite-bridge-") as tmp:
        keys = sp.run([binary, "owner-new"], capture_output=True, check=True)
        with disposable(binary, Path(tmp) / "data", keys.stdout, keys.stderr.decode().split()[-1]) as owner:
            inventories(owner)
            test(owner)
