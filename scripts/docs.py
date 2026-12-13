"""SPDX-License-Identifier: Apache-2.0
Offline walkthrough checks. Use only the packaged example in an empty directory.
"""
import hashlib
import json
from pathlib import Path
import re
import struct
import subprocess
import tempfile
from urllib.parse import urlsplit, unquote
import xml.etree.ElementTree as ET
import zlib


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def references():
    names = subprocess.check_output(["git", "ls-files", "-z"]).decode().rstrip("\0").split("\0")
    index = {Path(n).resolve() for n in names}
    count = 0
    for name in names:
        if not name.endswith(".md"):
            continue
        source = Path(name)
        body = re.sub(r"```.*?```", "", source.read_text(), flags=re.S)
        for alt, reference in re.findall(r"(!?\[[^\]]*\])\(([^ )]+)\)", body):
            link = urlsplit(reference)
            image = alt.startswith("!")
            if image:
                require(len(alt) > 25 and not link.scheme, f"{name} needs a descriptive local image")
            if link.scheme:
                require(link.scheme == "https" or reference == "http://127.0.0.1:8762", f"Unsafe link in {name}")
                continue
            target = (source.parent / unquote(link.path) if link.path else source).resolve()
            require(not link.netloc and (target in index or any(x.parent == target for x in index)),
                    f"{name} broken relative link {reference}")
            if link.fragment:
                titles = re.findall(r"^#+\s+(.+)$", target.read_text(), re.M)
                slugs = [re.sub(r"[^\w\s-]", "", h.lower()).replace(" ", "-") for h in titles]
                require(unquote(link.fragment) in slugs, f"{name} missing heading {reference}")
            count += 1
    print(f"Checked {count} local file and heading links")


def figures(body):
    root = Path("docs/assets")
    require(re.match(r"^<picture>.*?</picture>\s+# LiteScholar\n", body, re.S), "hero and title missing")
    refs = re.findall(r'(?:src|srcset)="(docs/assets/[^"]+)"', body)
    require(len(refs) == 5 and all(Path(name).is_file() for name in refs), "missing hero variants")
    require('alt="LiteScholar follows a shade query' in body, "hero needs an accessible description")
    total = 0
    for file in root.iterdir():
        if file.name == "README.md":
            continue
        require(file.name in (root / "README.md").read_text() and file.name in body, "unlisted artwork")
        raw = file.read_bytes()
        total += len(raw)
        if file.suffix == ".svg":
            require(len(raw) < 16 * 1024 and b"<!DOCTYPE" not in raw, "unexpected SVG input")
            svg = ET.fromstring(raw)
            for node in svg.iter():
                require(node.tag.split("}")[-1] in {"svg", "path", "rect", "circle", "g", "text", "title", "desc"},
                        "unexpected SVG element")
                for key, value in node.attrib.items():
                    require(key in {"x", "y", "fill", "width", "height", "viewBox", "role", "aria-labelledby",
                                    "id", "rx", "r", "cx", "cy", "d", "stroke", "stroke-width", "transform",
                                    "stroke-linecap", "stroke-linejoin", "font-size", "font-weight", "font-family",
                                    "letter-spacing"} and "url(" not in value.lower(), "unexpected SVG reference")
            if file.name.startswith("litescholar"):
                text = " ".join(node.text or "" for node in svg.iter() if node.tag.endswith("}text"))
                for fragment in ("LiteScholar", "shade canopy temperature", "Superseded", "Results", "ED. 2",
                                 "[ Shade reduced noon canopy temperature by 2 C in plot A. ]",
                                 "A. Example · 2026 · ed. 2 · Results ¶1"):
                    require(fragment in text, "hero text drift")
            continue
        require(file.suffix == ".png" and len(raw) < 512*1024 and raw[:8] == b"\x89PNG\r\n\x1a\n", "unexpected capture")
        expected = (320, 760) if file.name == "narrow.png" else (1390, 1050)
        require(struct.unpack(">II", raw[16:24]) == expected, "changed viewport")
        pos = 8
        chunks = []
        while pos < len(raw):
            n, kind = struct.unpack(">I4s", raw[pos:pos+8])
            end = pos+8+n
            require(kind in {b"IHDR", b"IDAT", b"IEND", b"sRGB", b"gAMA", b"cHRM", b"pHYs"},
                    "review capture metadata")
            require(zlib.crc32(raw[pos+4:end]) == int.from_bytes(raw[end:end+4], "big"), "PNG checksum drift")
            chunks.append(kind)
            pos = end+4
        require(pos == len(raw) and chunks[0] == b"IHDR" and chunks[-1] == b"IEND", "PNG structure")
    require(total < 1500*1024, "asset budget")
    print(f"Figure manifest and capture metadata passed, {total} bytes")


def example(body):
    raw = re.search(r"```text\n(.*?)\n```", body, re.S)[1].encode()
    fields = json.loads(re.search(r"```json\n(.*?)\n```", body, re.S)[1])
    with tempfile.TemporaryDirectory(prefix="lite-scholar-readme-") as temp:
        content = subprocess.check_output(["bin/lite-scholar", "example", "--data", temp])
    require(hashlib.sha256(content).hexdigest() in body, "walkthrough digest drift")
    saved = json.loads(content)["payloads"]
    ev = next(item for item in saved["reviews"] if item["id"] == "ev1")
    require(fields == {key: ev[key] for key in ("id", "edition", "locator", "sha256", "quote_sha256")},
            "README evidence projection differs from exported schema")
    lo, hi = ev["locator"]["utf8_bytes"]
    require(hashlib.sha256(raw).hexdigest() == ev["sha256"] and [lo, hi] == [8, 63], "source or locator drift")
    require(raw[lo:hi].decode() == ev["quote"] and hashlib.sha256(raw[lo:hi]).hexdigest() == ev["quote_sha256"],
            "quotation drift")
    old = next(h for h in saved["run"]["hits"] if h["edition"] == "e1")
    require(old["sha256"] in body and old["status"] == "superseded", "supersession missing")
    require(saved["run"]["coverage_complete"] is False, "missing gap")
    require(saved["control"]["request"]["revision"] == 15 and len(saved) == 8, "release example drift")
    print("Example, supersession, canonical file, JSON projection and exact UTF-8 span passed")


if __name__ == "__main__":
    page = Path("README.md").read_text()
    figures(page)
    example(page)
    references()
