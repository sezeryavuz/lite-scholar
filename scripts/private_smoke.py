"""SPDX-License-Identifier: Apache-2.0
Prove the private entry point without an account, public HTTP or provider.
"""
import argparse
import datetime as dt
import hashlib
import os
from pathlib import Path
import secrets
import socket
import ssl
import subprocess as sp
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "examples"))
from research import Client, add_text, delegate

client = 'bin/lite-scholar'


def pair():
    keys = sp.run([client, 'owner-new'], capture_output=True, check=True)
    return keys.stdout, keys.stderr.decode().split()[-1]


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
    sp.check_call(['docker','run','-d','--name',name,'--read-only','--user','0:0','--memory=256m','--memory-swap=256m',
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
                user, actor = delegate(api, ['records:read','search:local','import:write','passages:read'])
                edition = add_text(user, "plot A", "Shade reduced the temperature.")
                assert user.call('/v1/editions/'+edition+'/passages?section=Results')['quote']=="Shade reduced the temperature."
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
