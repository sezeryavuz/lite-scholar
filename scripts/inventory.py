"""SPDX-License-Identifier: Apache-2.0
Evidence from the selected, pinned native archives and Debian image layer.
Never extract files, trust package descriptions or run programs from an image.
"""
import hashlib
import io
import json
from pathlib import Path
import re
import tarfile
from urllib.parse import quote

from audit import LOCKED, check_content, require

# SHA-256 over the publisher license and all 18 nested notices. On macOS
# the first part of pdfium.txt uses source comment prefixes.
NOTICE_SET = {
    "darwin": "656ae505841246596eacd9e98e1267ca4ff614423692865ebab777a103a93d01",
    "linux": "861eecf94720f69a76b5e9ed5b3fdf9881e6412da7b14b82f051e1b7165d7859",
}
# Attribution names from the release archives. Versions and codec
# reachability need separate review.
NOTICE_GROUPS = {
    "abseil.txt": "Abseil",
    "agg23.txt": "Anti-Grain Geometry",
    "dragonbox-Apache2-LLVM.txt": "Dragonbox",
    "dragonbox-Boost.txt": "Dragonbox",
    "fast_float.txt": "fast_float",
    "freetype.txt": "FreeType",
    "harfbuzz.txt": "HarfBuzz",
    "highway.txt": "Highway",
    "icu.txt": "ICU",
    "lcms.txt": "Little CMS",
    "libjpeg_turbo.ijg": "libjpeg-turbo",
    "libjpeg_turbo.md": "libjpeg-turbo",
    "libopenjpeg.txt": "OpenJPEG",
    "libpng.txt": "libpng",
    "llvm-libc.txt": "LLVM libc",
    "pdfium.txt": "PDFium",
    "simdutf.txt": "simdutf",
    "zlib.txt": "zlib",
}
NAME = r"[a-z0-9][a-z0-9.+-]{1,127}"
VERSION = r"[0-9][A-Za-z0-9.+:~-]{0,127}"
DOC = "usr/share/doc/"


def digest(data):
    return hashlib.sha256(data).hexdigest()


def sha256(data):
    return [{"alg": "SHA-256", "content": digest(data)}]


def prop(name, value):
    return {"name": "litescholar:" + name, "value": value}


def verify_notices(target, wrapper, notices):
    require(target in {"linux-amd64", "linux-arm64", "darwin-arm64"}, "unknown native target")
    require(set(notices) == set(NOTICE_GROUPS), "native notice membership")
    hashes = {"LICENSE": digest(wrapper)}
    hashes.update({"licenses/" + key: digest(value) for key, value in notices.items()})
    manifest = "".join(k + " " + hashes[k] + "\n" for k in sorted(hashes))
    result = digest(manifest.encode("ascii"))
    require(result == NOTICE_SET.get(target.split("-")[0]), "native notice bytes")
    return result


def package_fields(raw):
    keys = {"Package", "Status", "Version", "Architecture", "Source"}
    for record in raw.decode("utf-8").strip().split("\n\n"):
        fields = {}
        for line in record.splitlines():
            if line.startswith((" ", "\t")):
                continue
            key, sep, value = line.partition(":")
            require(sep and key, "invalid control field")
            if key.lower() in {k.lower() for k in keys}:
                require(key in keys, "ambiguous control field")
                require(key not in fields, "duplicate control field")
                fields[key] = value.strip()
        require(keys - {"Source"} <= fields.keys(), "missing control field")
        yield fields


def packages(status, docs, links, arch):
    rows, sources = {}, {}
    require(arch in ("amd64", "arm64") and not (docs.keys() & links.keys()),
            "ambiguous base package data")
    for fields in package_fields(status):
        name, version = fields["Package"], fields["Version"]
        cpu = fields["Architecture"]
        require(fields["Status"] == "install ok installed" and cpu in ("all", arch)
                and name not in rows and re.fullmatch(NAME, name)
                and re.fullmatch(VERSION, version), "invalid installed package")
        source = re.fullmatch(rf"({NAME})(?: \(({VERSION})\))?", fields.get("Source", name))
        require(source, "invalid source field")
        # Only a sibling package directory is a valid link in these pins.
        # No chained link, absolute path or parent traversal is resolved.
        parent = links.get(name, name)
        require(re.fullmatch(NAME, parent) and parent not in links and parent in docs
                and docs[parent], "unresolved package copyright")
        sources[name] = source[1], source[2] or version
        rows[name] = {
            "type": "library", "name": name, "version": version,
            "bom-ref": "deb/" + name,
            "purl": "pkg:deb/debian/" + quote(name, safe="") + "@" + quote(version, safe="")
                    + "?arch=" + cpu + "&distro=debian-13",
            "properties": [
                prop("source-package", source[1]), prop("source-version", source[2] or version),
                prop("copyright-file", DOC + parent + "/copyright"),
                prop("copyright-sha256", digest(docs[parent])),
            ],
        }
    require(rows and set(links) <= rows.keys() and set(links.values()) <= rows.keys(),
            "unbound package links")
    require(all(sources[k] == sources[v] for k, v in links.items()), "unrelated package link")
    return [rows[k] for k in sorted(rows)]


def base_evidence(data, target):
    """Call only after matching the entire uncompressed base layer digest."""
    docs, links = {}, {}
    status = None
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:") as layer:
        for i, item in enumerate(layer):
            require(i < 10000, "oversized package index")
            path = item.name.removeprefix("./")
            if path == "var/lib/dpkg/status":
                require(status is None and item.isfile() and not item.issparse()
                        and 0 < item.size <= 2**20, "unexpected package index")
                status = layer.extractfile(item).read()
            match = re.fullmatch(DOC + "(" + NAME + ")(/copyright)?", path)
            if not match:
                continue
            key = match[1]
            if match[2]:
                require(item.isfile() and not item.issparse() and key not in docs
                        and 0 < item.size <= 4 * 2**20, "unexpected package notice")
                docs[key] = layer.extractfile(item).read()
            elif item.issym():
                require(key not in links and re.fullmatch(NAME, item.linkname), "package link")
                links[key] = item.linkname
    require(status and not (links.keys() & docs.keys()), "ambiguous base package data")
    return digest(status), packages(status, docs, links, target.split("-")[1])


def file_set_digest(files):
    """Compare file bytes separately from image history or archive timestamps."""
    hashes = {name: digest(data) for name, data in files.items()}
    return digest(json.dumps(hashes, sort_keys=True, separators=(",", ":")).encode("ascii"))


def image_report(target, config_hash, diff_ids, evidence, files):
    status_hash, rows = evidence
    for key in ("NOTICE", "LICENSE", "LICENSES/Go-BSD-3-Clause.txt"):
        require(digest(files["opt/lite/" + Path(key).name]) == LOCKED[key], "runtime attribution drift")
    notices = {k.removeprefix("opt/lite/licenses/"): v for k, v in files.items()
               if k.startswith("opt/lite/licenses/")}
    notice_hash = verify_notices(target, files["opt/lite/PDFIUM-LICENSE"], notices)
    base = {
        "type": "operating-system", "name": "Debian", "version": "13",
        "bom-ref": "base",
        "properties": [
            prop("layer-diff-id", diff_ids[0]), prop("dpkg-status-sha256", status_hash),
        ],
        "components": rows,
    }
    runtime = [
        {"type": "file", "bom-ref": "runtime/" + name, "name": name, "hashes": sha256(files[name])}
        for name in sorted(files)
    ]
    return {
        "bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1,
        "metadata": {"component": {
            "type": "container", "name": "LiteScholar", "bom-ref": "image",
            "description": "Installed packages and runtime file hashes. Static dependencies and license review remain incomplete.",
            "properties": [
                prop("target", target), prop("config-sha256", config_hash),
                prop("runtime-diff-id", diff_ids[1]), prop("notice-set-sha256", notice_hash),
                prop("runtime-files-sha256", file_set_digest(files)),
            ],
        }},
        "components": [base, *runtime],
        "compositions": [{"aggregate": "incomplete", "assemblies": ["image"]}],
    }


def encoded(report):
    raw = (json.dumps(report, sort_keys=True, indent=2) + "\n").encode("utf-8")
    check_content(raw)
    return raw


def save_report(report, output):
    raw = encoded(report)
    if output is not None:
        # Never replace an existing file or write into the repository.
        path = Path(output)
        require(not path.resolve().is_relative_to(Path(__file__).resolve().parents[1]), "repository output")
        with path.open("xb") as stream:
            stream.write(raw)
    return digest(raw)


def test_notices(target, wrapper, notices):
    """Keep the published bytes fixed even if names and counts still match."""
    verify_notices(target, wrapper, notices)
    for name in ["LICENSE", *sorted(notices)]:
        changed, tree = wrapper, notices.copy()
        if name == "LICENSE":
            changed += b"!"
        else:
            tree[name] += b"!"
        try:
            verify_notices(target, changed, tree)
        except ValueError:
            continue
        raise ValueError("modified native notice accepted")
    print(f"Rejected {len(notices)+1} modified attribution files.")


def test_packages():
    index = b"""Package: libone
Version: 1:2.3-4
Architecture: arm64
Status: install ok installed
Source: library (1:2.3-4)
Description: example
 Package: hidden continuation

Package: example
Status: install ok installed
Version: 1:2.3-4
Architecture: all
Source: library
"""
    docs = {"libone": b"example terms"}
    links = {"example": "libone"}
    rows = packages(index, docs, links, "arm64")
    require(len(rows) == 2 and rows[0]["name"] == "example" and
            "1%3A2.3-4?arch=arm64" in rows[1]["purl"] and
            rows[0]["properties"] == rows[1]["properties"], "base inventory control")
    count = 0
    for status, files, aliases in [
        (index + b"\n" + index, docs, links),
        (index + b"Version: 0\n", docs, links),
        (index + b"version: 0\n", docs, links),
        (index.replace(b"arm64", b"amd64"), docs, links),
        (index.replace(b"installed", b"removed"), docs, links),
        (index.replace(b"1:2.3-4", b"../wrong"), docs, links),
        (index.replace(b"Architecture: all\n", b""), docs, links),
        (index.replace(b"Source: library\n", b"Source: other\n"), docs, links),
        (index, {}, links),
        (index, {"libone": b""}, links),
        (index, docs, {"example": "../libone"}),
        (index, docs, {"example": "/libone"}),
        (index, docs, {"example": "example"}),
        (index, docs, {"example": "another", "another": "libone"}),
        (index, docs | {"example": b"other terms"}, links),
    ]:
        try:
            packages(status, files, aliases, "arm64")
        except ValueError:
            count += 1
            continue
        raise ValueError("unsafe package reference accepted")
    print(f"Rejected {count} invalid package or attribution records.")
