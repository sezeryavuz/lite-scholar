"""SPDX-License-Identifier: Apache-2.0
Offline source, rights and lock checks. Never print matches or file contents.
"""
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

LOCKED = {
    "tools/checks/go.mod": "8824aa642e1c210ad7d63478d991cd3d579aa964f8dc26c7ad94c0d0924c7321",
    "tools/checks/go.sum": "0fd736c20778e6e7103b491f1f917fd5b929e50939760b366e21a90d40be9c6c",
    "go.mod": "babaddd2de2e82f88d6df769d0c55febc34b0c645bb7485f1c696518d76c0e49",
    "go.sum": "f9104d3c09f3280538cb6160fd1d7b3d0037eaddb1d5bb4a21195fa57c7e1666",
    "package-lock.json": "fe24dfc1eb19ceda9d569231aed9b621e98bc7506bb7f0110c6e3ce7c6fdc1ca",
    "NOTICE": "172f3dc600f797c66c7ee6700e4ba298adc1ba721e172be0ed6cec22d6c033db",
    "LICENSE": "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30",
    "LICENSES/CC-BY-4.0.txt": "9e5f1b3c610b9c2da5c313bf81d577a7d1acec686bdb0384edefa6df0f90cd94",
    "LICENSES/CC0-1.0.txt": "a2010f343487d3f7618affe54f789f5487602331c0a8d03f49e9a7c547cf0499",
    "LICENSES/Go-BSD-3-Clause.txt": "911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad",
}
PRIVATE = re.compile(
    rb"(?i)-----BEGIN [A-Z ]*PRIVATE KEY|gh[pousr]_[a-z0-9]{25,}|github_pat_[a-z0-9_]{35,}|"
    rb"AKIA[A-Z0-9]{16}|sk-[a-z0-9_-]{35,}|Bearer [A-Za-z0-9_.-]{22,}|"
    rb"https?://[^/\s:]+:[^/\s]+@|[?&](?:api[_-]?key|access_token|mail[_-]?to)=[^\s&]{5,}|"
    rb"(?:/Use[r]s/|/var/folde[r]s/|[A-Z]:\\Use[r]s\\)[a-z0-9._-]+"
)


def require(test, reason):
    if not test:
        raise ValueError(reason)


def git(*args):
    return subprocess.check_output(["git", *args])


def file_digest(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def check_content(data):
    require(not PRIVATE.search(data), "sensitive content")


# The forum rejection test in exactly two historical snapshots used a
# literal five-letter dummy. Every working tree still uses check_content.
# The original scanner must flag exactly the reviewed bytes, even there.
def historical_fixture(revision, name, data):
    if revision not in (b"3c49fcea14a5624afb08d8876ca3b1927bfa46a5",
                        b"370e90416458221e72521500c46638585efe0065"):
        return False
    if name != b"internal/provider/forum_test.go":
        return False
    if hashlib.sha256(data).hexdigest() != "8fdd428cb5836f69aa8b1f55da03e07b4a2af1b2c76c4592b77295adfd1a06da":
        return False
    marker = b"?api_key=" + b'CANARY"'
    require(PRIVATE.findall(data) == [marker], "unexpected fixture finding")
    check_content(data.replace(marker, b'"', 1))
    return True


def verify_input(path, digest):
    require(file_digest(path) == digest, "unreviewed lock or license drift")


def negative_control():
    with tempfile.TemporaryDirectory(prefix="lite-scholar-audit-") as tmp:
        case = Path(tmp, "input")
        clean = b"synthetic-only"
        case.write_bytes(clean)
        digest = file_digest(case)
        try:
            case.write_bytes(b"altered")
            try:
                verify_input(case, digest)
            except ValueError:
                pass
            else:
                raise AssertionError("deliberate failure was accepted")
        finally:
            case.write_bytes(clean)
        verify_input(case, digest)
    try:
        check_content(b"Bearer " + b"z" * 36)
    except ValueError:
        return
    raise AssertionError("canary accepted")


def build_inputs(rules, paths):
    # Keep a closed list of exceptions. In particular, allowing the entire
    # browser directory would also send stray files to the image builder.
    require(rules and rules[0] == "**" and all(r == r.strip() for r in rules),
            "context must exclude by default and use explicit patterns")
    tracked = set(paths)
    assets = {p for p in tracked if p.startswith("internal/server/web/")}
    require(all(re.fullmatch(r"internal/server/web/[a-z-]+\.(?:css|html|js)", p) for p in assets),
            "unapproved browser asset")
    exact = {"LICENSE", "NOTICE", "LICENSES/Go-BSD-3-Clause.txt", "Makefile", "go.mod", "go.sum",
             "helpers/pdf/main.c", "helpers/pdf/isolation.h", "helpers/pdf/build.sh",
             "internal/provider/profiles.tsv", "api/openapi.json", "scripts/smoke.sh"}
    exact.update("testdata/bench/"+name+".json" for name in ("corpus", "judgments", "replay", "replay-labels"))
    packages = ["cmd/lite-scholar"]+["internal/"+name for name in
                ("document", "exchange", "library", "policy", "provider", "server", "validation")]
    expected = assets | exact | {directory+"/*.go" for directory in packages}
    allowed = [line[1:] for line in rules if line.startswith("!")]
    require(set(allowed) == expected and len(allowed) == len(expected) and exact <= tracked,
            "missing or unexpected build input")
    for directory in packages:
        root = Path(directory)
        require(root.is_dir() and not root.is_symlink() and
                all(p.as_posix() in tracked and p.is_file() and not p.is_symlink()
                    for p in root.glob("*.go")), "unreviewed Go input in build context")


def verify():
    require(not sys.flags.optimize, "disable optimization during checks")
    negative_control()
    for name, digest in LOCKED.items():
        verify_input(name, digest)
    ownership = Path("REUSE.toml").read_text()
    for code in ("Apache-2.0", "CC-BY-4.0", "CC0-1.0"):
        require(code in ownership and code in Path("NOTICE").read_text(), "license boundary missing")
    require("MIT License" in Path("NOTICE").read_text(), "driver attribution missing")
    for line in Path("testdata/bench/SHA256SUMS").read_text().splitlines():
        digest, name = line.split()
        require(name in {"corpus.json", "judgments.json", "replay.json", "replay-labels.json"}, "unknown fixture")
        verify_input(Path("testdata/bench", name), digest)
    layouts = {"scripts/layout_fixture.py", "testdata/document/layout-labels.json"}
    for line in Path("testdata/document/SHA256SUMS").read_text().splitlines():
        digest, name = line.split()
        require(name in layouts, "unknown document input")
        layouts.remove(name)
        verify_input(Path(name), digest)
    require(not layouts, "missing document input")
    packages = json.loads(Path("package-lock.json").read_bytes())["packages"]
    for name, info in packages.items():
        if not name:
            continue
        require(info["license"] == "Apache-2.0" and info["integrity"].startswith("sha512-")
                and info["resolved"].startswith("https://registry.npmjs.org/"), "browser dependency review required")
    docker = Path("Dockerfile").read_text()
    require("USER 10001:10001" in docker and "RUN --network=none" in docker, "runtime or build isolation missing")
    images = [s.split()[1] for s in docker.splitlines() if s.startswith("FROM ")]
    require(len(images) >= 2, "missing build stages")
    for image in images:
        require(image == "build" or re.fullmatch(r"[^ ]+@sha256:[a-f0-9]{64}", image), "unpinned image")
    runtime = docker.rsplit(" AS runtime\n", 1)[-1]
    require([line for line in runtime.splitlines() if line and not line.startswith("#")] == [
        "COPY --from=offline-check /runtime/ /", "USER 10001:10001",
        "ENV HOME=/data GOMEMLIMIT=384MiB GOMAXPROCS=4 SSL_CERT_FILE=/opt/lite/ca-certificates.crt",
        'ENTRYPOINT ["/opt/lite/lite-scholar"]', 'CMD ["serve","--data","/data"]',
    ], "unexpected final stage")
    allow = Path(".dockerignore").read_text().splitlines()
    paths = git("ls-files", "-z").decode().rstrip("\0").split("\0")
    build_inputs(allow, paths)
    for unsafe in (allow + ["!internal/server/web/*"], allow + [" !local"],
                   [line for line in allow if line != "!internal/server/web/page.js"]):
        try:
            build_inputs(unsafe, paths)
        except ValueError:
            continue
        raise AssertionError("unreviewed or incomplete context accepted")
    require("COPY . " not in docker, "unbounded context copy")
    for yaml in Path(".github/workflows").glob("*.yml"):
        text = yaml.read_text()
        for action in re.findall(r"uses:\s*(\S+)", text):
            require(re.fullmatch(r"actions/(checkout|setup-go)@[0-9a-f]{40}", action), "unpinned action")
        require(text.count("persist-credentials: false") == text.count("actions/checkout@"),
                "checkout credentials could persist")
        require("pull_request_target" not in text and "secrets." not in text and "self-hosted" not in text,
                "privileged workflow")
    for name in paths:
        path = Path(name)
        require(not path.is_symlink() and path.is_file(), "unsupported tracked input")
        require(not set(path.parts).intersection({".env", "data", "node_modules", "dist", "bin", "secrets"}),
                "local file included")
        require(path.suffix.lower() not in {".db", ".sqlite", ".pdf", ".dylib", ".so", ".pem", ".log"},
                "unexpected tracked artifact")
        data = path.read_bytes()
        require(len(data) < 2_000_000, "file size ceiling")
        check_content(data)
        if b"\0" in data:
            require(path.suffix == ".png" and data.startswith(b"\x89PNG\r\n\x1a\n"), "unexpected binary")
            require(len(data) <= 512*1024 and all(tag not in data for tag in (b"tEXt", b"eXIf", b"iTXt", b"zTXt")),
                    "review image size or metadata")
    print(f"Reviewed {len(paths)} tracked inputs and {len(LOCKED)} pinned files. Rejected two source and three build-context controls.")
    if "--history" in sys.argv:
        require(git("rev-parse", "--is-shallow-repository").strip() == b"false", "full clone required")
        seen = set()
        reviewed = 0
        revisions = git("rev-list", "HEAD").splitlines()
        for revision in revisions:
            check_content(git("cat-file", "commit", revision))
            for row in git("ls-tree", "-r", "-z", revision).split(b"\0"):
                if not row:
                    continue
                descriptor, name = row.split(b"\t", 1)
                check_content(name)
                _, kind, oid = descriptor.split()
                require(kind == b"blob", "unexpected object")
                if oid not in seen:
                    data = git("cat-file", "blob", oid)
                    if historical_fixture(revision, name, data):
                        # Recheck any other use of this blob, even under the same path.
                        require(not historical_fixture(revision, name, data + b" "), "changed fixture")
                        require(not historical_fixture(revision, b"copy", data), "copied fixture")
                        require(not historical_fixture(b"new", name, data), "reintroduced fixture")
                        reviewed += 1
                        continue
                    check_content(data)
                    seen.add(oid)
        print(f"History includes {len(revisions)} commits and {len(seen)} unflagged blobs.")
        print(f"Exact synthetic historical findings reviewed: {reviewed}")
    if "--require-clean" in sys.argv:
        require(not git("status", "--porcelain", "--untracked-files=no"), "uncommitted tracked input")


if __name__ == "__main__":
    try:
        verify()
    except (ValueError, AssertionError) as error:
        sys.exit("Verification stopped. " + str(error))
