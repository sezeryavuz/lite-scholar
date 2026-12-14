"""SPDX-License-Identifier: Apache-2.0
Build an unsigned inventory from a trusted fresh native build in a clean tree.
"""
import copy
import json
import os
from pathlib import Path
import re
import subprocess

from audit import require, verify_input
from inventory import NOTICE_GROUPS, prop, sha256, test_notices, verify_notices

DRIVER = "github.com/mattn/go-sqlite3"
VERSION = "v1.14.54"
GO = "1.27.5"
SQLITE_C = "b73303adf89b7ecd923ce969838b37ab40a1fbc27c4144430c9578d9d8a4ec07"
SQLITE_SOURCE = "2026-12-07 14:18:39 c63252be05c68d554991a6c822b67595ea358916c16f2c27d1c611000e56a985"
ZONES = "b2d18a7c8fa8142097a48c99609fb3c92db5ee98bc740294e57eab8ae9f94779"
NAMES = {"linux-amd64": "linux-x64", "linux-arm64": "linux-arm64", "darwin-arm64": "mac-arm64"}
ARCHIVES = "https://github.com/bblanchon/pdfium-binaries/releases/download/chromium%2F8206/"
BASE_ENV = {"GOPROXY": "off", "GOTOOLCHAIN": "local", "GOWORK": "off", "GOTELEMETRY": "off"}


def go(*args):
    return subprocess.check_output(["go", *args], env={**os.environ, **BASE_ENV}, text=True)


def archive_uri(target):
    return ARCHIVES + "pdfium-" + NAMES[target] + ".tgz"


def validate_build(binary, target, module, data, zones):
    os_name, arch = target.split("-")
    require(binary["GoVersion"] == "go" + GO and
            binary["Path"] == "github.com/sezeryavuz/lite-scholar/cmd/lite-scholar",
            "unexpected compiler or application")
    require(binary["Deps"] == [{"Path": DRIVER, "Version": VERSION, "Sum": module}]
            and "Replace" not in binary["Main"], "unreviewed Go dependency")
    settings = {entry["Key"]: entry["Value"] for entry in binary["Settings"]}
    required = {"-compiler": "gc", "-tags": "sqlite_fts5,sqlite_omit_load_extension",
                "-trimpath": "true", "CGO_ENABLED": "1", "GOOS": os_name, "GOARCH": arch}
    require(len(settings) == len(binary["Settings"]) and required.items() <= settings.items(),
            "build flag mismatch")
    require(SQLITE_SOURCE.encode("ascii") in data and zones in data, "missing embedded inputs")


def test_build(binary, target, total, data, zones):
    for case in ("compiler", "new dependency", "replacement", "module hash", "flag",
                 "duplicate", "source ID", "timezone data"):
        modified = copy.deepcopy(binary)
        body = data
        if case == "compiler":
            modified["GoVersion"] = "development"
        elif case == "new dependency":
            modified["Deps"].append({"Path": "unknown"})
        elif case == "replacement":
            modified["Deps"][0]["Replace"] = {}
        elif case == "module hash":
            modified["Deps"][0]["Sum"] = "unverified"
        elif case == "flag":
            modified["Settings"] = [v for v in modified["Settings"] if v["Key"] != "-tags"]
        elif case == "duplicate":
            modified["Settings"] *= 2
        elif case == "source ID":
            body = zones
        else:
            body = SQLITE_SOURCE.encode("ascii")
        try:
            validate_build(modified, target, total, body, zones)
        except ValueError:
            continue
        raise ValueError("altered build accepted")
    print("Rejected eight unexpected compiler, dependency or embedded inputs.")


def go_inputs(root, target):
    name, version, total = Path("go.sum").read_text().splitlines()[0].split()
    require((name, version) == (DRIVER, VERSION), "driver lock mismatch")
    go("mod", "verify")
    driver = json.loads(go("list", "-m", "-json", DRIVER))
    require(driver["Sum"] == total and driver["Version"] == version and "Replace" not in driver,
            "SQLite module mismatch")
    verify_input(Path(driver["Dir"]) / "sqlite3-binding.c", SQLITE_C)
    zones = Path(go("env", "GOROOT").strip()) / "lib/time/zoneinfo.zip"
    verify_input(zones, ZONES)
    app = root / "lite-scholar"
    binary = json.loads(go("version", "-m", "-json", str(app)))
    files = app.read_bytes(), zones.read_bytes()
    validate_build(binary, target, total, *files)
    test_build(binary, target, total, *files)
    return total


def host_libraries(target):
    if target == "darwin-arm64":
        frameworks = {"CoreFoundation": "A", "Security": "A", "AppKit": "C",
                      "CoreGraphics": "A", "Foundation": "C"}
        return {"/usr/lib/libSystem.B.dylib", "/usr/lib/libresolv.9.dylib"} | {
            f"/System/Library/Frameworks/{name}.framework/Versions/{rev}/{name}"
            for name, rev in frameworks.items()
        }
    loader = {"linux-amd64": "ld-linux-x86-64.so.2", "linux-arm64": "ld-linux-aarch64.so.1"}
    return {loader[target], "libc.so.6", "libm.so.6", "libpthread.so.0", "libresolv.so.2",
            "libgcc_s.so.1", "libdl.so.2", "librt.so.1"}


def direct_links(target, links):
    mac = target == "darwin-arm64"
    lib = "libpdfium.dylib" if mac else "libpdfium.so"
    pdf = "@rpath/" + lib if mac else lib
    require(set(links) == {"lite-pdf", "lite-scholar", lib}, "native components")
    hosts = host_libraries(target)
    result = {}
    for name, values in links.items():
        paths = values["paths"] or []
        deps = values["libraries"]
        helper = name == "lite-pdf"
        require(paths == (["@loader_path" if mac else "$ORIGIN"] if helper else []),
                "unreviewed library search path")
        require(deps and len(deps) == len(set(deps)) and (pdf in deps) == helper and
                set(deps) - {pdf} <= hosts, "unreviewed shared library")
        result[name] = sorted(set(deps) - {pdf})
    return result


def native_inputs(root, target):
    links = json.loads(go("run", "-trimpath", "-buildvcs=false", "./tools/inventory", str(root)))
    result = direct_links(target, links)
    for case in ("missing", "wrong directory", "extra import", "missing PDFium", "duplicate"):
        changed = copy.deepcopy(links)
        helper = changed["lite-pdf"]
        if case == "missing":
            del changed["lite-pdf"]
        elif case == "wrong directory":
            helper["paths"] = ["."]
        elif case == "extra import":
            changed["lite-scholar"]["libraries"].append("unknown.so")
        elif case == "missing PDFium":
            helper["libraries"] = [v for v in helper["libraries"] if "pdfium" not in v]
        else:
            helper["libraries"] *= 2
        try:
            direct_links(target, changed)
        except ValueError:
            continue
        raise ValueError("unreviewed library control passed")
    print("Rejected five unexpected import graphs.")
    return result


def compiler_version():
    # Keep paths, user flags and full version output out of the manifests.
    raw = subprocess.check_output(["cc", "-dM", "-E", "-x", "c", os.devnull], text=True)
    macros = dict(re.findall(r"(?m)^#define (__[A-Za-z_]+__) ([0-9]{1,7})$", raw))
    if "__clang_major__" in macros:
        compiler = "Apple Clang" if "__APPLE_CC__" in macros else "Clang"
        keys = ["__clang_major__", "__clang_minor__", "__clang_patchlevel__"]
    else:
        compiler = "GCC"
        keys = ["__GNUC__", "__GNUC_MINOR__", "__GNUC_PATCHLEVEL__"]
    return compiler + " " + ".".join(macros[key] for key in keys)


def sbom(root, revision, target, archive, cc):
    module = go_inputs(root, target)
    native = native_inputs(root, target)
    wrapper = (root / "PDFIUM-LICENSE").read_bytes()
    notices = {p.name: p.read_bytes() for p in (root / "native-notices").iterdir()}
    manifest = verify_notices(target, wrapper, notices)
    test_notices(target, wrapper, notices)
    lib = "libpdfium." + ("dylib" if target == "darwin-arm64" else "so")
    require(archive in Path("helpers/pdf/build.sh").read_text(), "unreviewed PDFium archive")

    def component(ref, name, version="", license_id="", kind="library", **extra):
        item = {"type": kind, "name": name, "bom-ref": ref, **extra}
        if version:
            item["version"] = version
        if license_id:
            item["licenses"] = [{"license": {"id": license_id}}]
        return item

    app = component("app", "LiteScholar", revision, "Apache-2.0", "application",
                    hashes=sha256((root / "lite-scholar").read_bytes()),
                    properties=[prop("target", target), prop("notice-set-sha256", manifest)])
    items = [
        component("go", "Go runtime", GO, "BSD-3-Clause"),
        component("zones", "Embedded timezone archive", kind="file",
                  hashes=[{"alg": "SHA-256", "content": ZONES}]),
        component("driver", DRIVER, VERSION, "MIT", purl=f"pkg:golang/{DRIVER}@{VERSION}",
                  properties=[prop("module-sum", module)]),
        component("sqlite", "SQLite", "3.55.0",
                  description="Public domain amalgamation included in the driver.",
                  properties=[prop("binding-c-sha256", SQLITE_C), prop("source-id", SQLITE_SOURCE)]),
        component("reader", "lite-pdf", revision, "Apache-2.0", "application",
                  hashes=sha256((root / "lite-pdf").read_bytes()),
                  properties=[prop("compiler", cc)]),
        component("pdf", "PDFium", "8206", "BSD-3-Clause",
                  hashes=sha256((root / lib).read_bytes()),
                  externalReferences=[{"type": "distribution", "url": archive_uri(target),
                                       "hashes": [{"alg": "SHA-256", "content": archive}]}]),
        component("wrapper", "PDFIUM-LICENSE", license_id="MIT", kind="file",
                  hashes=sha256(wrapper), description="Publisher tooling license."),
    ]
    for name in sorted(notices):
        items.append(component("notice/" + name, "native-notices/" + name, kind="file",
                               hashes=sha256(notices[name]),
                               properties=[prop("attribution", NOTICE_GROUPS[name])]))
    hosts = sorted({name for values in native.values() for name in values})
    refs = {name: f"host-{i}" for i, name in enumerate(hosts)}
    for name in hosts:
        items.append(component(refs[name], name, scope="required",
                               description="Direct system import. Version depends on the host."))
    dependencies = {
        "app": ["go", "driver", "reader"], "go": ["zones"], "driver": ["sqlite"],
        "reader": ["pdf"], "pdf": [],
    }
    for ref, name in (("app", "lite-scholar"), ("reader", "lite-pdf"), ("pdf", lib)):
        dependencies[ref].extend(refs[value] for value in native[name])
    identifiers = [app["bom-ref"]] + [v["bom-ref"] for v in items]
    referenced = set(dependencies) | {d for group in dependencies.values() for d in group}
    require(len(set(identifiers)) == len(identifiers) and referenced <= set(identifiers),
            "unresolved native component")
    print(f"Verified {len(items)} inventory components including {len(hosts)} host imports.")
    return {
        "bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1,
        "metadata": {"component": app},
        "components": items,
        "dependencies": [{"ref": k, "dependsOn": sorted(v)} for k, v in dependencies.items()],
        "compositions": [{"aggregate": "incomplete", "assemblies": ["app"]}],
    }
