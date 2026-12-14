#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Run one private, synthetic study through four local conversions."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile

APP = "bin/lite-scholar"
EXAMPLE = "aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14"
SCHEMA = "257f86d4c3f19e15c7208657512ad4c9559a3b0d83b03360ed006c5f02d2977c"


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def invoke(body, *args, success=True):
    call = subprocess.run([APP, *args], input=body, capture_output=True, timeout=30)
    require((call.returncode == 0) == success, "unexpected conversion status")
    if not success:
        require(not call.stdout, "unexpected response to rejected input")
    return call.stdout


def convert(root, name, data, source, target, extras):
    cmd = ["convert", "--from", source, "--to", target, *extras]
    preview = json.loads(invoke(data, *cmd))
    dst = root / name
    require(not dst.exists() and preview["source_sha256"] == digest(data), "preview drift")
    approved = cmd + ["--confirm", preview["digest"], "--out", dst]
    invoke(data + b"\n", *approved, success=False)
    invoke(data, *approved)
    invoke(data, *approved, success=False)
    out = dst.read_bytes()
    links = Path(str(dst) + ".json").read_bytes()
    require(digest(out) == preview["file_sha256"], "incorrect output hash")
    require(digest(links) == preview["sidecar_sha256"], "incorrect companion hash")
    require(json.loads(links).get("losses", []) == (preview["losses"] or []), "changed losses")
    return out, links


def exercise(root):
    data = invoke(b"", "example", "--data", root / "library")
    require(digest(data) == EXAMPLE, "example changed")
    original = json.loads(data)["payloads"]["csl-json"]
    extras = ["--source-sha256", EXAMPLE]
    previous = "evidence"
    first = None
    for target, name in zip(["bibtex", "ris", "csl", "bibtex"],
                            ["first.bib", "next.ris", "references.json", "final.bib"]):
        data, links = convert(root, name, data, previous, target, extras)
        side = json.loads(links)
        trace = side["evidence"]
        require(trace["export_sha256"] == EXAMPLE and not trace["coverage_complete"],
                "wrong source or coverage claim")
        require(len(trace["links"]) == 15 and trace["revision"] == 15, "missing references")
        rows = side["records"]
        for row, edition in zip(rows, trace["editions"]):
            if "omitted_link" in edition:
                row["URL"] = edition["omitted_link"]
        require(rows == original, "lost citation data")
        if first is None:
            first = data, links
        extras = ["--sidecar", root / (name + ".json"), "--sidecar-sha256", digest(links)]
        previous = target
    require(first == (data, links), "lossy round trip")
    print("Ten editions, fifteen links, four conversions and identical returning files.")


def external_readers(root):
    # Optional independent readers. No resource retrieval or plugin discovery.
    import bibtexparser
    import pyparsing
    import rispy
    require((bibtexparser.__version__, pyparsing.__version__, rispy.__version__) ==
            ("1.4.4", "3.3.3", "0.10.0"), "check the independent reader versions")
    bib = bibtexparser.loads((root / "first.bib").read_text(encoding="utf-8")).entries
    ris = rispy.loads((root / "next.ris").read_text(encoding="utf-8"))
    csl = json.loads((root / "references.json").read_bytes())
    require(len(bib) == len(ris) == len(csl) == 10, "independent reader dropped an edition")
    for b, r, item in zip(bib, ris, csl):
        require(b["ID"] == r["id"] == item["id"] and b["title"] == r["title"] == item["title"]
                and b.get("doi") == r.get("doi") == item.get("DOI")
                and b.get("url", "") == next(iter(r.get("urls", [])), "") == item.get("URL", ""),
                "standalone reader changed a citation field")
    print("Two independent readers agree with CSL on ten IDs, titles, DOI and URL fields.")


def validate(root, path):
    # Optional local validator. This script never retrieves a schema or data.
    from jsonschema import Draft7Validator
    raw = path.read_bytes()
    require(digest(raw) == SCHEMA, "unrecognized schema")
    schema = json.loads(raw)
    checker = Draft7Validator(schema)
    checker.validate(json.loads((root / "references.json").read_bytes()))
    kinds = schema["items"]["properties"]["type"]["enum"] + [
        "story", "preprint", "other", "comment", "news"]
    rows = [{"type": kind, "id": n, "citation-key": "shade" + str(n),
             "title": "Gölge", "author": [{"family": "Örnek", "given": "A.", "unknown": "extra"},
                                            {"literal": "A and B"}],
             "aliases": ["first"], "note": "original source",
             "issued": {"date-parts": [[2024, 2, 29]], "unknown": "extra"},
             "custom": {"field": "retain"}, "version": 1,
             "editor": [{"given": "Author", "family": "Row", "suffix": "Jr."}],
             "container-title": "Field", "edition": 2, "category": "demo"}
            for n, kind in enumerate(kinds)]
    for kind in ["csl", "bibtex", "ris"]:
        data, side = convert(root, "many." + kind, json.dumps(rows).encode(), "csl", kind, [])
        require(json.loads(side)["records"] == rows, "lost extension metadata")
        if kind == "csl":
            output = json.loads(data)
            checker.validate(output)
            require(len(output) == len(rows) and all(
                v["id"] == i and v["citation-key"] == "shade" + str(i)
                for i, v in enumerate(output)), "identity mismatch")
        else:
            keys = data.splitlines()
            expected = [("ID  - shade" if kind == "ris" else "{shade") + str(i) +
                        ("" if kind == "ris" else ",") for i in range(len(rows))]
            require(all(any(line.endswith(key.encode()) for line in keys)
                        for key in expected), "lost key")
    print(f"Standalone CSL validated for ten editions and {len(rows)} additional cases.")


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("--schema", type=Path, help="verified local CSL input schema")
    parser.add_argument("--readers", action="store_true", help="check against the two optional pinned parsers")
    options = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="lite-scholar-interchange-") as temp:
        exercise(Path(temp))
        if options.readers:
            external_readers(Path(temp))
        if options.schema:
            validate(Path(temp), options.schema)
