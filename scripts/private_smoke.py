"""SPDX-License-Identifier: Apache-2.0
Prove the private entry point without an account, public HTTP or provider.
"""
import argparse
import datetime as dt
import hashlib
import json
import tempfile
import os
from pathlib import Path
import secrets
import socket
import ssl
import subprocess as sp
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "examples"))
from research import Client, add_text, delegate, disposable

client = 'bin/lite-scholar'


def pair():
    keys = sp.run([client, 'owner-new'], capture_output=True, check=True)
    return keys.stdout, keys.stderr.decode().split()[-1]


def import_row(app, row, rights, want=201):
    boundary = secrets.token_hex(16)
    meta = json.dumps(dict(format="csl", rights=rights))
    data = json.dumps([row], ensure_ascii=False)
    body = (f'--{boundary}\r\nContent-Disposition: form-data; name="metadata"\r\n\r\n'
            f'{meta}\r\n--{boundary}\r\n'
            'Content-Disposition: form-data; name="file"; filename="citation.json"\r\n\r\n'
            f'{data}\r\n--{boundary}--\r\n')
    response = app.call("/v1/imports", body.encode(), media="multipart/form-data; boundary=" + boundary,
                        want=want)
    if want == 201:
        assert response["count"] == 1
        return response["edition"]


def lookup(app, original):
    question = app.call("/v1/searches", dict(original=original, query="exoplanet", language="en"),
                        want=201)["question"]
    path = "/v1/searches/" + question
    preview = app.call(path + "/preview", {})
    assert not preview["external_attempts"]
    job = app.call(path + "/runs", dict(mode="local", plan=preview["plan"]), want=202)
    run = app.wait(job["job"])["run"]
    hits = list(app.publications(run))
    assert len(hits) == 1
    digest, body = app.bundle(run)
    assert (digest, body) == app.bundle(run)
    return hits[0]["edition"], json.loads(body)["payloads"]


def transfer(source, destination):
    # Authored synthetic metadata only. Neither instance accepts a provider route.
    scopes = ["records:read", "search:local", "import:write", "passages:read", "review:read", "export:create"]
    full, writer = delegate(source, scopes)
    small, reader = delegate(destination, scopes)
    try:
        assert not source.call("/v1/info").get("metadata_only")
        assert destination.call("/v1/info")["metadata_only"]
        assert not full.call("/v1/capabilities")["network"] and not small.call("/v1/capabilities")["network"]
        target = small.call("/v1/session")["library"]
        assert full.call("/v1/session")["library"] != target and not small.call("/v1/searches")
        entry = {"id": "synthetic-sky", "title": "Exoplanet atmospheres · Ötegezegen atmosferleri",
                 "type": "article-journal", "version": "v2", "DOI": "10.0000/sky",
                 "author": [{"literal": "Example Group"}], "language": "tr",
                 "issued": {"date-parts": [[2024, 3]]}, "container-title": "Synthetic Sky"}
        rights = dict(basis="CC0-1.0", retain=True, display=True, index=True, discover=True,
                      host=True, redistribute=True, attribution="Authored test fixture")
        first = import_row(full, dict(entry, abstract="Local-only synthetic detail"), rights)
        edition, bundle = lookup(full, "Workstation-only strategy")
        assert first == edition and len(bundle["csl-json"]) == 1
        origin = bundle["provenance"][first]
        assert origin["source"] == "csl" and origin["native"] == entry["id"]
        permission = origin["permission"]
        # This fixture has no expiry. Never infer transfer permission from a DOI.
        assert all(permission[k] for k in ("host", "retain", "redistribute")) and not permission.get("until")
        row = {k: bundle["csl-json"][0][k] for k in entry}
        assert row == entry
        reviewed = dict(rights, redistribute=False)

        def approve(digest=None):
            selection = dict(source_edition=first, library=target, record=row, rights=reviewed)
            code = hashlib.sha256(json.dumps(selection, sort_keys=True).encode()).hexdigest()
            if digest is None:
                return code
            if digest != code or small.call("/v1/session")["library"] != target:
                raise ValueError("Selection changed")
            return import_row(small, row, reviewed)

        confirmation = approve()
        try:
            approve("0"*64)
        except ValueError:
            pass
        else:
            raise AssertionError("Unconfirmed transfer")
        import_row(small, row, dict(reviewed, host=False), want=403)
        # Simulate the explicit choice only for the exact synthetic selection.
        # Retrieval timestamps have one-second precision.
        time.sleep(1.05)
        second = approve(confirmation)
        assert second != first and second == approve(confirmation)
        edition, output = lookup(small, "New local search")
        assert second == edition and output["csl-json"] == [entry]
        meta = output["provenance"][second]
        for k in ("version", "source", "native"):
            assert meta[k] == origin[k]
        assert meta["observed"] and origin["observed"] and meta["observed"] != origin["observed"]
        assert meta["permission"]["reviewer"] != permission["reviewer"]
        assert meta["permission"]["host"] and not meta["permission"].get("redistribute")
        assert meta["permission"]["attribution"] == permission["attribution"]
        reopened = small.call("/v1/editions/" + second)["edition"]
        assert reopened["date"] == "2024-03" and reopened["doi"] == entry["DOI"]
        assert reopened["version"] == "v2" and reopened["status"] == "unchecked"
        for value in [first, "Workstation-only strategy", "Local-only synthetic detail"]:
            assert value not in json.dumps(output)
        print("Synthetic CSL selection reopened in a separate reduced library with new rights and provenance")
    finally:
        for owner, app, actor in [(source, full, writer), (destination, small, reader)]:
            owner.call("/v1/owner/revoke-client", dict(actor=actor))
            app.call("/v1/session", want=401)


def smoke(image, binary):
    name = 'lite-scholar-dev-private-' + secrets.token_hex(5)
    peer, peer_public = pair()
    owner, owner_public = pair()
    now = dt.datetime.now(dt.timezone.utc)
    settings = dict(LITE_CLIENT_PUBLIC=peer_public, LITE_OWNER_PUBLIC=owner_public, PORT="8762",
                    LITE_REVISION="1"*40, LITE_VOLUME_ID=secrets.token_hex(16),
                    LITE_BINARY_SHA256=hashlib.sha256(Path(binary).read_bytes()).hexdigest(),
                    LITE_INIT_UNTIL=(now + dt.timedelta(minutes=10)).isoformat(timespec="seconds"))
    flags = [arg for k, v in settings.items() for arg in ['-e', k + "=" + v]]
    sp.check_call(['docker','run','--pull=never','-d','--name',name,'--read-only','--user','0:0','--memory=256m','--memory-swap=256m',
                   '--security-opt=no-new-privileges','--tmpfs','/data:rw,mode=0755,size=4g',
                   '--mount','type=bind,src='+str(Path(binary).resolve())+',dst=/opt/private,readonly',
                   '-p','127.0.0.1::9876',*flags,'--entrypoint','/opt/private',image,'private'],stdout=sp.DEVNULL)
    try:
        pin = None
        for _ in range(50):
            logs = sp.check_output(['docker','logs',name],stderr=sp.STDOUT).decode()
            if 'Public tunnel certificate ' in logs:
                pin = logs.split('Public tunnel certificate ')[-1].split()[0]
                break
            if sp.check_output(['docker','inspect','--format','{{.State.Running}}',name]).strip() != b'true':
                break
            time.sleep(.2)
        if not pin:
            raise RuntimeError("No attestation",logs.splitlines()[:1])
        address = sp.check_output(['docker','port',name,'9876/tcp']).decode().strip()
        host, port = address.split(':')
        assert host == "127.0.0.1"
        import base64
        ctx = ssl.create_default_context(cadata=base64.urlsafe_b64decode(pin+"==="))
        try:
            with socket.create_connection((host,int(port)),timeout=3) as raw:
                with ctx.wrap_socket(raw,server_hostname="private.litescholar.invalid") as s:
                    s.sendall(b"GET / HTTP/1.0\r\n\r\n")
                    assert not s.recv(1), "uncredentialed client reached HTTP"
        except ssl.SSLError:
            pass
        with sp.Popen([client,'tunnel','--address',address,'--trust',pin],stdin=sp.PIPE,stdout=sp.PIPE) as proc:
            try:
                proc.stdin.write(peer)
                proc.stdin.close()
                origin = proc.stdout.readline().decode().split()[2]
                api = Client(origin)
                info = api.call("/v1/info")
                assert info['metadata_only'] and info['origin']==origin
                api.call('/v1/usage',want=401)
                signed = sp.check_output([client,"owner-code","--origin",origin,"--challenge",info['challenge']],input=owner)
                api.headers['Origin']=origin
                api.call('/v1/session',signed.strip(),media='text/plain')
                seed, public = pair()
                with tempfile.TemporaryDirectory(prefix="lite-scholar-dev-handoff-") as tmp:
                    with disposable(client, Path(tmp) / "study", seed, public) as workstation:
                        transfer(workstation, api)
                user, actor = delegate(api, ['records:read','search:local','import:write','passages:read'])
                edition = add_text(user, "plot A", "Shade reduced the temperature.")
                assert user.call('/v1/editions/'+edition+'/passages?section=Results')['quote']=="Shade reduced the temperature."
                reading = '/v1/editions/' + edition + '/reading?number=1'
                page = api.call(reading)
                assert not page['physical'] and page['text'] == 'Results\nShade reduced the temperature.'
                user.call(reading, want=403)
                assert not user.call('/v1/capabilities')['network']
                api.call('/v1/owner/revoke-client',dict(actor=actor))
                user.call('/v1/session',want=401)
                print("Private mount, TLS client authentication, synthetic research, denial and revocation passed")
            finally:
                proc.terminate()
    finally:
        sp.run(['docker','stop','-t','12',name],check=True,stdout=sp.DEVNULL)
        code = sp.check_output(['docker','inspect','--format','{{.State.ExitCode}}',name])
        sp.run(['docker','rm',name],check=True,stdout=sp.DEVNULL)
        assert code.strip()==b'0', "unclean shutdown"


if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("--binary",default=client)
    parser.add_argument("--image",default="lite-scholar-dev:candidate")
    options=parser.parse_args()
    smoke(options.image,options.binary)
