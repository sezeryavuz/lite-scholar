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
import subprocess
import tarfile
import tempfile

from audit import file_digest, git, require, verify, verify_input

REPO = "https://github.com/sezeryavuz/lite-scholar"
PDF = {
    "linux-amd64": ("so", "d9a0530e58ba813240eb699ad47c1c699e4dd6f967941b4a76ca1e9e61f38d89"),
    "linux-arm64": ("so", "f45c3e58b3d1a478533ac19fd8a508e19c6bb847a98de6b320c0e51b14628971"),
    "darwin-arm64": ("dylib", "ff8b91a67548f723170700a4b6ca68d4facf40c12996b503f33b7a8b440fbc45"),
}


def write_json(path, data):
    path.write_text(json.dumps(data, sort_keys=True, indent=2) + "\n", encoding="utf-8")


def sbom(root, sha, target):
    binary = subprocess.check_output(["go", "version", "-m", str(root / "lite-scholar")], text=True)
    require("go1.27.5" in binary and "go-sqlite3\tv1.14.54" in binary, "toolchain or module changed")
    for key in ["-trimpath=true", "CGO_ENABLED=1", "sqlite_fts5,sqlite_omit_load_extension"]:
        require(key in binary, "build flag mismatch")
    extension, archive = PDF[target]
    require(archive in Path("helpers/pdf/build.sh").read_text(), "unreviewed PDFium archive")
    deps = []
    def component(name, version, license_id=None, kind="library", **extra):
        item = {"name": name, "bom-ref": name, "type": kind, **extra}
        if version:
            item["version"] = version
        if license_id:
            item["licenses"] = [{"license": {"id": license_id}}]
        deps.append(item)

    component("Go runtime", "1.27.5", "BSD-3-Clause")
    component("github.com/mattn/go-sqlite3", "v1.14.54", "MIT",
              purl="pkg:golang/github.com/mattn/go-sqlite3@v1.14.54")
    component("SQLite", "3.55.0", None, description="Public domain amalgamation included in the driver.")
    component("lite-pdf", sha, "Apache-2.0", "application")
    component("PDFium", "8206", "BSD-3-Clause",
              hashes=[{"alg": "SHA-256", "content": file_digest(root / ("libpdfium." + extension))}],
              properties=[{"name": "distribution:archiveSHA256", "value": archive}])
    for notice in sorted((root / "native-notices").iterdir()):
        require(notice.is_file() and not notice.is_symlink(), "unexpected notice entry")
        component("Notice for " + notice.name, "", None, "file",
                  hashes=[{"alg": "SHA-256", "content": file_digest(notice)}])
    return {
        "bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1,
        "metadata": {"component": {"type": "application", "name": "LiteScholar",
                                   "version": sha, "bom-ref": "app",
                                   "licenses": [{"license": {"id": "Apache-2.0"}}]}},
        "components": deps,
        "dependencies": [{"ref": "app", "dependsOn": ["Go runtime", "github.com/mattn/go-sqlite3", "lite-pdf"]},
                         {"ref": "github.com/mattn/go-sqlite3", "dependsOn": ["SQLite"]},
                         {"ref": "lite-pdf", "dependsOn": ["PDFium"]}],
        "compositions": [{"aggregate": "incomplete", "assemblies": ["app"]}],
    }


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


def build(folder):
    # Package only fresh outputs from tracked files in the reviewed tree.
    verify()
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
        env = {**os.environ, "GOPROXY": "off", "GOTOOLCHAIN": "local"}
        if env.get("PDFIUM_ARCHIVE"):
            env["PDFIUM_ARCHIVE"] = str(Path(env["PDFIUM_ARCHIVE"]).resolve())
        before = Path.cwd()
        try:
            os.chdir(source)
            subprocess.run(["make", "build"], check=True, env=env)
            subprocess.run(["helpers/pdf/build.sh"], check=True, env=env)
            package(folder, sha, epoch)
        finally:
            os.chdir(before)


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
    expected = {
        "abseil.txt", "agg23.txt", "dragonbox-Apache2-LLVM.txt", "dragonbox-Boost.txt",
        "fast_float.txt", "freetype.txt", "harfbuzz.txt", "highway.txt", "icu.txt",
        "lcms.txt", "libjpeg_turbo.ijg", "libjpeg_turbo.md", "libopenjpeg.txt",
        "libpng.txt", "llvm-libc.txt", "pdfium.txt", "simdutf.txt", "zlib.txt",
    }
    notices = Path("bin/licenses")
    require(notices.is_dir() and not notices.is_symlink(), "native notices missing")
    require({p.name for p in notices.iterdir() if p.is_file()} == expected
            and len(list(notices.iterdir())) == len(expected), "unexpected native notice inventory")
    require(not any(p.is_symlink() for p in Path("bin/licenses").rglob("*")), "linked native content")
    shutil.copytree("bin/licenses", root / "native-notices")
    report = folder / "sbom.cdx.json"
    write_json(report, sbom(root, sha, target))
    # The helper may only write to pipes. A redirected log file must stay out of its sandbox.
    check = subprocess.run([str(root / "lite-pdf"), "check"], stdin=subprocess.DEVNULL,
                           stdout=subprocess.PIPE, stderr=subprocess.STDOUT, check=True)
    require(check.stdout.strip() == b"PDFium containment active", "helper self-test failed")
    subprocess.run(["scripts/smoke.sh"], check=True, env={**os.environ, "LITE_BIN": str(root / "lite-scholar")})
    output = folder / (name + ".tar.gz")
    archive(root, output, epoch)
    shutil.rmtree(root)
    provenance = folder / "provenance.unsigned.json"
    write_json(provenance, {
        "_type": "https://in-toto.io/Statement/v1",
        "subject": [{"name": p.name, "digest": {"sha256": file_digest(p)}} for p in (output, report)],
        "predicateType": "https://slsa.dev/provenance/v1",
        "predicate": {
            "buildDefinition": {
                "buildType": REPO + "/blob/" + sha + "/scripts/candidate.py",
                "externalParameters": {"target": target, "commit": sha, "signing": "none"},
                "resolvedDependencies": [{"uri": "git+" + REPO + ".git", "digest": {"gitCommit": sha}},
                                         {"uri": "https://github.com/bblanchon/pdfium-binaries",
                                          "digest": {"sha256": PDF[target][1]}}]},
            "runDetails": {"builder": {"id": REPO + "/blob/" + sha + "/scripts/candidate.py"}},
        },
    })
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


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    if args.out:
        args.out.mkdir(mode=0o700, parents=True, exist_ok=False)
        build(args.out.resolve())
    else:
        with tempfile.TemporaryDirectory(prefix="lite-scholar-candidate-") as tmp:
            build(Path(tmp))
