"""SPDX-License-Identifier: Apache-2.0
Prepare a local, unsigned native candidate. No upload, tag or signing support.
"""
import argparse
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import sys
import tarfile
import tempfile

from audit import file_digest, git, require, verify, verify_input
from inventory import encoded, file_set_digest
from package_inventory import (BASE_ENV, DRIVER, GO, SQLITE_C, VERSION, ZONES,
                               archive_uri, compiler_version, sbom)
from runtime_audit import NOTICES, scan, self_test

REPO = "https://github.com/sezeryavuz/lite-scholar"
PDF = {
    "linux-amd64": ("so", "d9a0530e58ba813240eb699ad47c1c699e4dd6f967941b4a76ca1e9e61f38d89"),
    "linux-arm64": ("so", "f45c3e58b3d1a478533ac19fd8a508e19c6bb847a98de6b320c0e51b14628971"),
    "darwin-arm64": ("dylib", "ff8b91a67548f723170700a4b6ca68d4facf40c12996b503f33b7a8b440fbc45"),
}


def dependencies(sha, target):
    commit = REPO + "/blob/" + sha + "/"
    return [
        {"uri": "git+" + REPO + ".git", "digest": {"gitCommit": sha}},
        {"uri": commit + "go.mod", "digest": {"sha256": file_digest("go.mod")}},
        {"uri": commit + "go.sum", "digest": {"sha256": file_digest("go.sum")}},
        {"uri": f"https://{DRIVER}/blob/{VERSION}/sqlite3-binding.c", "digest": {"sha256": SQLITE_C}},
        {"uri": f"https://github.com/golang/go/blob/go{GO}/lib/time/zoneinfo.zip",
         "digest": {"sha256": ZONES}},
        {"uri": archive_uri(target), "digest": {"sha256": PDF[target][1]}},
    ]


def archive(folder, dest, epoch):
    with dest.open("xb") as output, gzip.GzipFile(filename="", mode="wb", fileobj=output, mtime=0) as gz:
        with tarfile.open(fileobj=gz, mode="w", format=tarfile.GNU_FORMAT) as tf:
            for f in sorted(folder.rglob("*")):
                if f.is_dir():
                    continue
                require(f.is_file() and not f.is_symlink(), "unapproved package member")
                name = f.relative_to(folder.parent)
                info = tarfile.TarInfo(name.as_posix())
                info.size = f.stat().st_size
                info.mode = 0o755 if f.name in {"lite-scholar", "lite-pdf"} else 0o644
                info.mtime = epoch
                with f.open("rb") as stream:
                    tf.addfile(info, stream)
    with tarfile.open(dest, "r:gz") as tf:
        for member in tf:
            require(member.isfile() and not member.name.startswith("/") and ".." not in Path(member.name).parts,
                    "unexpected archive member")
            digest = hashlib.sha256(tf.extractfile(member).read()).hexdigest()
            verify_input(folder.parent / member.name, digest)


def build(folder, observe=False):
    # Package only fresh outputs from tracked files in the reviewed tree.
    verify()
    self_test()
    with tempfile.TemporaryDirectory(prefix="lite-scholar-source-") as sandbox:
        source = Path(sandbox).resolve()
        require(not git("status", "--porcelain", "--untracked-files=no"), "tracked changes must be reviewed first")
        sha = git("rev-parse", "HEAD").decode().strip()
        epoch = int(git("show", "-s", "--format=%ct", "HEAD"))
        for name in git("ls-files", "-z").decode().rstrip("\0").split("\0"):
            dest = source / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(name, dest)
        require(re.fullmatch("[a-f0-9]{40}", sha), "unexpected revision")
        env = {**os.environ, **BASE_ENV}
        if sys.platform == "darwin":
            # Do not silently raise the runtime minimum to the builder's OS.
            env["MACOSX_DEPLOYMENT_TARGET"] = "15.0"
            # cgo can reuse objects built for another deployment target or SDK.
            # Never share those objects with a workstation or earlier CI steps.
            env["GOCACHE"] = str(source / ".native-cache")
            env.pop("GOCACHEPROG", None)
            env.pop("SDKROOT", None)
            # Prefer the same compiler and SDK on a multi-Xcode build host.
            # Limit the selection to this process and its subprocesses.
            toolchain = Path("/Applications/Xcode_26.0.1.app/Contents/Developer")
            if "DEVELOPER_DIR" not in env and toolchain.is_dir():
                env["DEVELOPER_DIR"] = str(toolchain)
            print("Native toolchain", subprocess.check_output(
                ["xcodebuild", "-version"], text=True, env=env).replace("\n", " ").strip())
        if env.get("PDFIUM_ARCHIVE"):
            env["PDFIUM_ARCHIVE"] = str(Path(env["PDFIUM_ARCHIVE"]).resolve())
        before = Path.cwd()
        previous = os.environ.get("DEVELOPER_DIR")
        try:
            os.chdir(source)
            subprocess.run(["make", "build"], check=True, env=env)
            subprocess.run(["helpers/pdf/build.sh"], check=True, env=env)
            if "DEVELOPER_DIR" in env:
                os.environ["DEVELOPER_DIR"] = env["DEVELOPER_DIR"]
            artifact, digest = package(folder, sha, epoch)
        finally:
            os.chdir(before)
            if previous is None:
                os.environ.pop("DEVELOPER_DIR", None)
            else:
                os.environ["DEVELOPER_DIR"] = previous
    if observe:
        subprocess.run([sys.executable, "-B", "scripts/observe.py", artifact, digest], check=True)


def mac_linkage(name, data):
    # Bound the diagnostic to numeric Mach-O metadata and section hashes.
    magic, _, _, _, count, length, _, _ = struct.unpack_from("<8I", data)
    require(magic == 0xfeedfacf and count < 512 and length <= len(data)-32, "unexpected Mach-O")
    at = 32
    versions = 0
    for _ in range(count):
        kind, size = struct.unpack_from("<II", data, at)
        require(size >= 8 and at + size <= 32 + length, "load command boundary")
        if kind == 0x32:  # LC_BUILD_VERSION
            platform, minimum, sdk = struct.unpack_from("<III", data, at+8)
            require(platform == 1 and minimum == 15 << 16 and sdk >= minimum, "unexpected macOS target")
            versions += 1
            def version(n):
                return f"{n >> 16}.{(n >> 8) & 255}.{n & 255}"
            print(name, "minOS", version(minimum), "SDK", version(sdk))
        if kind == 0x19:  # LC_SEGMENT_64
            sections, = struct.unpack_from("<I", data, at+64)
            require(size == 72 + 80*sections, "malformed segments")
            for index in range(sections):
                pos = at + 72 + 80*index
                if data[pos:pos+16].rstrip(bytes(1)) == b"__text":
                    n, offset = struct.unpack_from("<QI", data, pos+40)
                    require(0 < n <= len(data)-offset, "invalid code section")
                    print(name, "text SHA-256", hashlib.sha256(data[offset:offset+n]).hexdigest())
        at += size
    require(versions == 1, "missing or duplicate macOS deployment target")


def package(folder, sha, epoch):
    target = "-".join(subprocess.check_output(["go", "env", "GOOS", "GOARCH"], text=True).split())
    require(target in PDF, "unsupported platform")
    name = "lite-scholar-" + target
    root = folder / name
    root.mkdir(mode=0o700)
    for item in ("LICENSE", "NOTICE", "LICENSES/Go-BSD-3-Clause.txt", "LICENSES/CC-BY-4.0.txt",
                 "LICENSES/CC0-1.0.txt", "docs/migrations.md", "docs/licensing.md", "bin/PDFIUM-LICENSE",
                 "bin/lite-pdf", "bin/lite-scholar", "bin/libpdfium." + PDF[target][0]):
        f = Path(item)
        require(f.is_file() and not f.is_symlink(), "missing component")
        dst = root / (f.name if item.startswith("bin/") else item)
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy(f, dst)
    expected = NOTICES
    notices = Path("bin/licenses")
    require(notices.is_dir() and not notices.is_symlink(), "native notices missing")
    require({p.name for p in notices.iterdir() if p.is_file()} == expected
            and len(list(notices.iterdir())) == len(expected), "unexpected native notice inventory")
    require(not any(p.is_symlink() for p in Path("bin/licenses").rglob("*")), "linked native content")
    shutil.copytree("bin/licenses", root / "native-notices")
    report = folder / "sbom.cdx.json"
    cc = compiler_version()
    report.write_bytes(encoded(sbom(root, sha, target, PDF[target][1], cc)))
    # The helper may only write to pipes. A redirected log file must stay out of its sandbox.
    check = subprocess.run([str(root / "lite-pdf"), "check"], stdin=subprocess.DEVNULL,
                           stdout=subprocess.PIPE, stderr=subprocess.STDOUT, check=True)
    require(check.stdout.strip() == b"PDFium containment active", "helper self-test failed")
    subprocess.run(["scripts/smoke.sh"], check=True, env={**os.environ, "LITE_BIN": str(root / "lite-scholar")})
    files = {}
    for component in root.rglob("*"):
        if component.is_file():
            payload = component.read_bytes()
            scan(component.name, payload, target)
            files[component.relative_to(root).as_posix()] = payload
    print("Native files SHA-256", file_set_digest(files))
    print("Native compiler", cc)
    bins = {"lite-scholar", "lite-pdf", "libpdfium." + PDF[target][0]}
    for member in sorted(bins):
        print(member, "SHA-256", hashlib.sha256(files[member]).hexdigest())
        if target == "darwin-arm64" and member.startswith("lite-"):
            mac_linkage(member, files[member])
    print("Other files SHA-256", file_set_digest({k: v for k, v in files.items() if k not in bins}))
    print("Verified native runtime, upstream binary and notice contents.")
    output = folder / (name + ".tar.gz")
    archive(root, output, epoch)
    shutil.rmtree(root)
    provenance = folder / "provenance.unsigned.json"
    provenance.write_bytes(encoded({
        "_type": "https://in-toto.io/Statement/v1",
        "subject": [{"name": p.name, "digest": {"sha256": file_digest(p)}} for p in (output, report)],
        "predicateType": "https://slsa.dev/provenance/v1",
        "predicate": {
            "buildDefinition": {
                "buildType": REPO + "/blob/" + sha + "/scripts/candidate.py",
                "externalParameters": {"target": target, "commit": sha, "signing": "none"},
                "resolvedDependencies": dependencies(sha, target)},
            "runDetails": {"builder": {"id": REPO + "/blob/" + sha + "/scripts/candidate.py",
                                       "version": {"go": GO, "helper-cc": cc}}},
        },
    }))
    for doc in (report, provenance):
        report_obj = json.loads(doc.read_bytes())
        require(report_obj, "unreadable manifest")
    checksum = folder / "SHA256SUMS"
    checksum.write_text("".join(file_digest(p) + "  " + p.name + "\n" for p in (output, report, provenance)))
    for line in checksum.read_text().splitlines():
        digest, rel = line.split()
        verify_input(folder / rel, digest)
    print("Unsigned native candidate", target, sha)
    print(checksum.read_text(), end="")
    return output, file_digest(output)


def failure_code(error):
    # The output path and subprocess error message may contain private values.
    line = "builder"
    trace = error.__traceback__
    while trace:
        frame = trace.tb_frame
        filename = Path(frame.f_code.co_filename).name
        if frame.f_code is not require.__code__ and filename in (
                "audit.py", "inventory.py", "candidate.py", "package_inventory.py", "runtime_audit.py"):
            line = f"{filename}-{trace.tb_lineno}"
        trace = trace.tb_next
    return line


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path)
    parser.add_argument("--observe", action="store_true", help="check the unpacked example in a clean browser")
    args = parser.parse_args()
    if args.out:
        path = args.out.resolve()
        require(not path.is_relative_to(Path(__file__).resolve().parents[1]), "repository output")
        path.mkdir(mode=0o700, parents=True, exist_ok=False)
        build(path, args.observe)
    else:
        with tempfile.TemporaryDirectory(prefix="lite-scholar-candidate-") as tmp:
            build(Path(tmp).resolve(), args.observe)


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        sys.exit(f"Native build stopped at {failure_code(error)}. Check this revision and the private build inputs.")
