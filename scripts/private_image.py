"""SPDX-License-Identifier: Apache-2.0
Create a minimal private Linux context from a clean, reviewed checkout.
The output is for manual inspection. This script does not publish or deploy.
"""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from audit import check_content, file_digest, git, require, verify

recipe = """FROM scratch
COPY lite-scholar /lite-scholar
COPY notices /notices
COPY inventory.json /inventory.json
ENV HOME=/data TMPDIR=/data/study/staging GOMEMLIMIT=160MiB GOMAXPROCS=1
ENTRYPOINT ["/lite-scholar","private"]
"""


def build(destination, zig):
    verify()
    require(not git("status", "--porcelain") and not destination.exists(), "use a clean checkout and fresh destination")
    require(subprocess.check_output([zig, "version"]).strip() == b"0.17.1", "reviewed Zig version required")
    require(subprocess.check_output(["go","env","GOVERSION"]).strip()==b"go1.27.5","reviewed Go version required")
    require(" " not in str(zig), "choose a compiler path without spaces")
    revision = git("rev-parse", "HEAD").decode().strip()
    env = {**os.environ, "CGO_ENABLED":"1", "GOARCH":"amd64","GOOS":"linux",
           "CC":str(zig)+" cc -target x86_64-linux-musl", "GOPROXY":"off", "GOTOOLCHAIN":"local",
           "GOFLAGS":"", "GOTELEMETRY":"off"}
    subprocess.run(["go","mod","verify"],env=env,check=True)
    with tempfile.TemporaryDirectory(prefix="lite-private-",dir=destination.parent) as tmp:
        output = Path(tmp)
        binary = output / "lite-scholar"
        subprocess.run(["go","build","-tags","sqlite_fts5,sqlite_omit_load_extension,netgo,osusergo",
                        "-trimpath","-buildvcs=false","-ldflags",
                        '-linkmode external -extldflags "-static -s" -s -w -buildid=',
                        "-o",binary,"./cmd/lite-scholar"],env=env,check=True)
        binary.chmod(0o555)
        build_info = subprocess.check_output(["go","version","-m",binary]).decode().splitlines()[1:]
        require([line.split()[1:3] for line in build_info if line.strip().startswith("dep\t")]==
                [["github.com/mattn/go-sqlite3","v1.14.54"]],"unexpected dependency")
        raw=binary.read_bytes()
        require(raw[:6]==b"\x7fELF\x02\x01" and raw[18:20]==b"\x3e\x00" and b"/lib/ld-" not in raw,
                "expected static Linux amd64")
        require(str(Path.cwd()).encode() not in raw and str(zig.parent).encode() not in raw,"embedded build path")
        notices=output/"notices"
        notices.mkdir()
        for src in ("LICENSE","NOTICE","LICENSES/Go-BSD-3-Clause.txt"):
            shutil.copyfile(src,notices/Path(src).name)
        shutil.copyfile(zig.parent/"LICENSE",notices/"Zig-MIT.txt")
        shutil.copyfile(zig.parent/"lib/libc/musl/COPYRIGHT",notices/"musl-COPYRIGHT.txt")
        (output/"Dockerfile").write_text(recipe)
        manifest={"revision":revision,"target":"linux-amd64","mode":"private-metadata",
                  "go":"1.27.5","zig":"0.17.1","build":build_info,
                  "inputs":{name:file_digest(name) for name in ("go.mod","go.sum","scripts/private_image.py")},
                  "files":{p.relative_to(output).as_posix():file_digest(p) for p in sorted(output.rglob("*")) if p.is_file()}}
        encoded=json.dumps(manifest,sort_keys=True,indent=2)
        check_content(encoded.encode())
        (output/"inventory.json").write_text(encoded+"\n")
        for file in output.rglob("*"):
            if file.is_file():
                os.utime(file,(0,0))
        os.rename(output,destination)
        print(revision,manifest["files"]["lite-scholar"],len(raw))


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("destination",type=Path)
    parser.add_argument("--zig",type=Path,required=True)
    args=parser.parse_args()
    build(args.destination.resolve(),args.zig.resolve())
