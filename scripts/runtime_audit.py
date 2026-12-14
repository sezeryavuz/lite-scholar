"""SPDX-License-Identifier: Apache-2.0
Audit a local, single-platform image save without running or extracting layers.
Only the exact pinned base and the specified runtime projection are accepted.
"""
import gzip
import io
import json
import os
from pathlib import PurePosixPath
import re
import sys
import tarfile

from audit import PRIVATE, check_content, require
from inventory import (NOTICE_GROUPS, base_evidence, digest as sha, file_set_digest, image_report,
                       save_report, test_notices, test_packages)

MIB = 1 << 20
# Uncompressed layer IDs from the pinned trixie-slim index.
BASE = {
    "linux-amd64": "54ae9782e24f4abba5eebc5cc388f983b590abb011b69f20e0e592240bb7a698",
    "linux-arm64": "1f75ccad0a0d377a87a5f8c58b8a254a5dcfb680fe54cc9cce526208b85968ea",
}
# Shared libraries within the verified publisher archives.
NATIVE = {
    "darwin-arm64": "ab4c61ce931c799d9c53e88ab950c5f324f731a89abb6f65aa38493c56e54447",
    "linux-amd64": "155894819b97509b65f52d3577e6bd765dd3126b40540243e8ae2c3c5555f08d",
    "linux-arm64": "6399757af9b335e39d5b8ca366535b99313916af12ef86dc0a376ad5536916d8",
}
NOTICES = set(NOTICE_GROUPS)
EXPECTED = {"opt/lite/ca-certificates.crt", "opt/lite/CA-COPYRIGHT", "opt/lite/MPL-2.0"} | {"opt/lite/licenses/" + name for name in NOTICES} | {
    "opt/lite/" + name for name in ("lite-scholar", "lite-pdf", "libpdfium.so",
                                    "LICENSE", "NOTICE", "Go-BSD-3-Clause.txt", "PDFIUM-LICENSE")
}
LOCAL = re.compile(rb"/(?:ho[m]e|private/t[m]p)/[a-zA-Z0-9_.-]+/|/tmp/lite-scholar-[a-z0-9_.-]+/")


def scan(name, data, target):
    if name == "libpdfium.so" or name == "libpdfium.dylib":
        require(sha(data) == NATIVE.get(target), "unrecognized PDFium build")
        # The macOS publisher binary contains its own automation directory.
        # The exception applies only after verifying the complete binary.
        if target == "darwin-arm64":
            data = data.replace(b"/Use" + b"rs/runner/", b"/publisher/")
    local_paths = data.replace(b"https://www.ncbi.nlm.nih.gov/home/about/policies/", b"")
    require(not LOCAL.search(local_paths), "machine-specific path")
    require(not PRIVATE.search(data), "unreviewed match in runtime content")


def safe_name(raw):
    p = PurePosixPath(raw)
    require(raw and not p.is_absolute() and ".." not in p.parts and "\\" not in raw,
            "unsafe archive path")
    check_content(raw.encode())
    return str(p)


def layer(data, directories=None, evidence=None):
    if data.startswith(b"\x1f\x8b"):
        with gzip.GzipFile(fileobj=io.BytesIO(data)) as src:
            data = src.read(192*MIB+1)
    require(len(data) <= 192*MIB, "oversized layer")
    digest = sha(data)
    files = {}
    if digest in BASE.values():
        if evidence is not None:
            require(not evidence, "duplicate base layer")
            target = next(k for k in BASE if BASE[k] == digest)
            evidence.append(base_evidence(data, target))
        return digest, files
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:") as tf:
        for index, f in enumerate(tf):
            require(index < 64 and not f.issparse() and f.size < 64*MIB, "unexpected layer extent")
            name = safe_name(f.name)
            check_content(json.dumps(f.pax_headers).encode())
            if f.isdir():
                require(name in (".", "opt", "opt/lite", "opt/lite/licenses", "data"),
                        "unexpected runtime directory")
                if directories is not None:
                    require(name not in directories, "duplicate runtime directory")
                    directories.add(name)
                if name == "data":
                    require(f.uid == f.gid == 10001 and f.mode & 0o7777 == 0o700, "data directory permissions")
                else:
                    require(f.uid == f.gid == 0 and not f.mode & 0o7022 and f.mode & 5 == 5,
                            "unsafe runtime directory")
                continue
            require(f.isfile() and name in EXPECTED and name not in files and f.size > 0,
                    "unapproved runtime file")
            access = 5 if name in {"opt/lite/lite-scholar", "opt/lite/lite-pdf"} else 4
            require(f.uid == f.gid == 0 and not f.mode & 0o7022 and f.mode & access == access,
                    "unsafe or inaccessible runtime file")
            files[name] = tf.extractfile(f).read()
    return digest, files


def policy(config):
    target = config["os"] + "-" + config["architecture"]
    runtime = config["config"]
    require(target in BASE and runtime["User"] == "10001:10001", "platform or user")
    require(runtime["Entrypoint"] == ["/opt/lite/lite-scholar"] and
            runtime["Cmd"] == ["serve", "--data", "/data"], "entrypoint")
    settings = runtime["Env"]
    require(len(settings) == 5 and set(settings) == {
        "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
        "HOME=/data", "GOMEMLIMIT=384MiB", "GOMAXPROCS=4", "SSL_CERT_FILE=/opt/lite/ca-certificates.crt",
    }, "unapproved runtime environment")
    require(not any(runtime.get(key) for key in ("OnBuild", "Healthcheck", "Volumes", "ExposedPorts")),
            "unexpected runtime configuration")
    return target


def inspect(stream, output=None):
    evidence = []
    layers, metadata, directories = {}, {}, set()
    total = 0
    with tarfile.open(fileobj=stream, mode="r|") as tf:
        for index, f in enumerate(tf):
            name = safe_name(f.name)
            total += f.size
            require(index < 256 and total <= 256*MIB, "image extent")
            if f.isdir():
                continue
            require(f.isfile() and not f.issparse() and name not in layers and name not in metadata,
                    "unexpected image entry")
            data = tf.extractfile(f).read()
            if name.startswith("blobs/sha256/"):
                require(name == "blobs/sha256/" + sha(data), "blob digest")
            if len(data) <= 2*MIB and (data.lstrip().startswith((b"{", b"[")) or name.endswith("/VERSION")):
                check_content(data)
                metadata[name] = data
            else:
                layers[name] = layer(data, directories, evidence)
    manifest, = json.loads(metadata["manifest.json"])
    config = json.loads(metadata[manifest["Config"]])
    target = policy(config)
    order = manifest["Layers"]
    require("data" in directories, "missing private mount directory")
    require(set(order) == set(layers) and len(order) == len(layers) == 2 and
            layers[order[0]][0] == BASE[target], "unexpected base or unreferenced layer")
    require(config["rootfs"]["diff_ids"] == ["sha256:" + layers[name][0] for name in order],
            "layer digest mismatch")
    found = set()
    for item in order[1:]:
        for name, data in layers[item][1].items():
            require(name not in found, "overwritten runtime file")
            scan(PurePosixPath(name).name, data, target)
            found.add(name)
    require(found == EXPECTED, "incomplete runtime")
    report = image_report(target, sha(metadata[manifest["Config"]]), config["rootfs"]["diff_ids"],
                          evidence[0], layers[order[1]][1])
    runtime = layers[order[1]][1]
    roots = runtime["opt/lite/ca-certificates.crt"]
    require(roots.count(b"-----BEGIN CERTIFICATE-----") >= 100 and
            re.fullmatch(rb"(?:-----BEGIN CERTIFICATE-----\n[A-Za-z0-9+/=\n]+-----END CERTIFICATE-----\n)+", roots),
            "expected only public TLS roots")
    require(b"Mozilla" in runtime["opt/lite/CA-COPYRIGHT"] and b"Mozilla Public License" in runtime["opt/lite/MPL-2.0"],
            "missing trust store attribution")
    test_notices(target, runtime["opt/lite/PDFIUM-LICENSE"],
                 {name: runtime["opt/lite/licenses/" + name] for name in NOTICES})
    report_hash = save_report(report, output)
    print(f"Debian packages with copyright references: {len(evidence[0][1])}. CycloneDX SHA-256 {report_hash}")
    print("Runtime files SHA-256", file_set_digest(runtime))
    for name in ("lite-scholar", "lite-pdf", "libpdfium.so"):
        print(name, "SHA-256", sha(runtime["opt/lite/"+name]))
    print("Runtime layer SHA-256", layers[order[1]][0])
    print("Image config SHA-256", sha(metadata[manifest["Config"]]))
    print(f"Verified {target} configuration, {len(order)} layers, {len(found)} runtime files and notice inventory.")


def failure_code(error):
    """Return only local check locations and a fixed category.

    Tar member names, JSON input and OS messages may contain confidential
    bytes. Even an exception raised while opening a bad archive is untrusted.
    """
    code = "reader"
    trace = error.__traceback__
    while trace:
        frame = trace.tb_frame
        name = frame.f_code.co_name
        if frame.f_globals is globals() and name in {
                "safe_name", "scan", "layer", "inspect", "policy", "self_test"}:
            code = f"{name}-{trace.tb_lineno}"
        trace = trace.tb_next
    if isinstance(error, (tarfile.TarError, EOFError, gzip.BadGzipFile)):
        kind = "archive"
    elif isinstance(error, (json.JSONDecodeError, UnicodeError)):
        kind = "encoding"
    elif isinstance(error, (KeyError, IndexError, TypeError)):
        kind = "structure"
    elif isinstance(error, ValueError):
        kind = "check"
    elif isinstance(error, OSError):
        kind = "io"
    else:
        kind = "unexpected"
    return f"{code}/{kind}"


def self_test():
    test_packages()
    files = {"one": b"first", "two": b"second"}
    stamp = file_set_digest(files)
    require(stamp == file_set_digest(dict(reversed(files.items()))), "inventory order")
    require(all(file_set_digest(changed) != stamp for changed in (
        {"one": b"first!", "two": b"second"}, {"new": b"first", "two": b"second"},
        {"one": b"first"}, {"one": b"second", "two": b"first"})), "inventory identity")

    def rejected(fn, *args, expected=ValueError):
        try:
            fn(*args)
        except expected:
            return
        raise ValueError("negative control passed unexpectedly")

    def one(name, kind=tarfile.REGTYPE, mode=0o644, gid=0, timestamp=0):
        content = io.BytesIO()
        with tarfile.open(fileobj=content, mode="w:") as tf:
            f = tarfile.TarInfo(name)
            f.type, f.mode, f.gid, f.mtime = kind, mode, gid, timestamp
            if kind == tarfile.REGTYPE:
                f.size = 4
                tf.addfile(f, io.BytesIO(b"test"))
            else:
                f.linkname = "opt/lite/lite-pdf"
                tf.addfile(f)
        return content.getvalue()

    file = "opt/lite/LICENSE"
    data = one(file)
    require(layer(data) == layer(gzip.compress(data)) == (sha(data), {file: b"test"}),
            "inconsistent decompression")
    for name in ("../bin", "/data", "opt/lite/.env", "data/library.sqlite", "opt/lite/.wh.lite-pdf"):
        rejected(layer, one(name))
    rejected(layer, one(file, tarfile.SYMTYPE))
    rejected(layer, one(file, mode=0o4755))
    rejected(scan, "libpdfium.so", b"unknown", "linux-amd64")
    rejected(scan, "lite-scholar", b"Bearer " + b"y"*36, "linux-amd64")
    # Reconstruct three sequences that occurred in earlier binaries.
    # No reviewed collision should receive a permanent exemption.
    for pieces in (
        (b"https://", b"0.0.0.0:", b"language", b"reviewer", b"compared",
         b"duration", b"GoString", b"01234567", b"beEfFgGv", b"@"),
        (b"Bearer fixture-", b"published-print", b"reference-count",
         b"content-version", b"container-title"),
        (b"Bearer ", b"methods", b"preview", b"nosniff", b"unready"),
    ):
        rejected(scan, "lite-scholar", b"".join(pieces), "darwin-arm64")
    rejected(scan, "lite-pdf", b"/ho" + b"me/example/build", "linux-amd64")
    rejected(scan, "lite-scholar", b"/Use" + b"rs/example/project", "darwin-arm64")
    rejected(inspect, io.BytesIO(b"truncated"), expected=tarfile.ReadError)
    rejected(layer, gzip.compress(data)[:-2], expected=EOFError)
    delayed = one(file, timestamp=2)
    require(layer(data)[0] != layer(delayed)[0] and
            file_set_digest(layer(data)[1]) == file_set_digest(layer(delayed)[1]), "timestamp comparison")
    for binary in ("lite-scholar", "lite-pdf"):
        layer(one("opt/lite/"+binary, mode=0o755))
        rejected(layer, one("opt/lite/"+binary))
    rejected(layer, one(file, mode=0o600))
    rejected(layer, one(file, gid=10001))
    rejected(layer, one(file, mode=0o1644))
    rejected(layer, one("opt/lite", tarfile.DIRTYPE, 0o700))
    rejected(layer, one(file, mode=0o666))
    rejected(layer, one("etc", tarfile.DIRTYPE, 0o755))
    rejected(layer, one("opt/lite", tarfile.DIRTYPE, 0o777))
    rejected(layer, one("data", tarfile.DIRTYPE, 0o700))
    rejected(layer, one("opt/lite", tarfile.DIRTYPE, 0o755), {"opt/lite"})
    try:
        raise ValueError("untrusted-name-or-value")
    except ValueError as error:
        require(re.fullmatch(r"self_test-[0-9]+/check", failure_code(error)),
                "unsafe diagnostic")
    print("Image checks rejected 27 unsafe variants and verified layer digests and diagnostic redaction.")


if __name__ == "__main__":
    try:
        os.umask(0o077)
        require(len(sys.argv) == 1 or len(sys.argv) == 3 and sys.argv[1] == "--sbom", "usage")
        self_test()
        inspect(sys.stdin.buffer, sys.argv[2] if len(sys.argv) == 3 else None)
    except Exception as error:
        sys.exit(f"Image inspection failed at {failure_code(error)}. Review the local check at this revision.")
