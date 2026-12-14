"""SPDX-License-Identifier: Apache-2.0
Build an offline page exercise or compare two private worksheets. No approval,
database writes, remote inputs or live material.
"""
import argparse
from base64 import b64encode, b64decode
from hashlib import sha256
import json
import os
from pathlib import Path
import re
import struct
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
GENERATOR = "4271bd9a30b74d16883a15b74aa6c341b3f231c99a1f9b34a20e6dc122875b09"
SET = "b1293aeae5d3526f37d181684d58c8b15e3bf4bd3651c4438ac62cca43428afc"
CHOICES = ("matches", "differs", "uncertain")


def require(ok, why):
    if not ok:
        raise ValueError(why)


def digest(data):
    return sha256(data).hexdigest()


def encoded(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()


def unique(pairs):
    row = dict(pairs)
    require(len(row) == len(pairs), "Duplicate key")
    return row


def parse(raw):
    return json.loads(raw.decode("utf-8"), object_pairs_hook=unique)


def fixtures():
    require(digest((ROOT / "scripts/pdf_fixture.py").read_bytes()) == GENERATOR, "Generator changed")
    from pdf_fixture import fixture
    docs = [fixture(i) for i in range(50)]
    require(digest(b"".join(sha256(d).digest() for d in docs)) == SET, "PDFs changed")
    return docs


def table(i):
    return dict(caption="Table 1. Noon measurements, shade minus control",
                row="Plot " + chr(65 + max(0, i - 30)), column="Noon difference (C)",
                unit="C", footnote="Negative values indicate cooling.")


def collect(docs, rendered):
    """Match every proposed byte range and displayed image to the reader output."""
    packet = dict(schema="pages/1", sources=[], items=[], set_sha256=SET)
    images, texts = [], []
    for i, pdf in enumerate(docs):
        row = parse(next(rendered))
        key = f"{i+1:02d}"
        pages, links = row["pages"], row["targets"]
        require(len(pages) == 10 and len(links) == (2 if i < 30 else 1), "Partial reading")
        raw = b"\f".join(p["text"].encode() for p in pages)
        require(digest(pdf) == row["source_sha256"] and digest(raw) == row["text_sha256"], "Digest mismatch")
        source = dict(id=key, edition=2, pdf_sha256=digest(pdf), text_sha256=digest(raw), images=[])
        for page in pages:
            png = b64decode(page["png"], validate=True)
            dims = page["width"], page["height"]
            require(png[:16] == b"\x89PNG\r\n\x1a\n\0\0\0\rIHDR" and
                    struct.unpack(">II", png[16:24]) == dims == (1224, 1584), "Wrong image")
            source["images"].append(digest(png))
            images.append(page["png"])
        packet["sources"].append(source)
        texts.append(raw)
        for link in links:
            n = link["page"]
            phrase = link["text"].encode()
            lo, hi = link["utf8_bytes"]
            x, y, right, bottom = link["box"]
            require(1 <= n <= 10 and 0 <= lo < hi <= len(raw) and raw[lo:hi] == phrase and
                    raw[:lo].count(b"\f") == n-1 and b"\f" not in phrase and
                    0 <= x < right <= 1 and 0 <= y < bottom <= 1, "Invalid locator")
            cell = link["text"].startswith("−")
            fields = table(i) if cell else None
            packet["items"].append(dict(case=digest(b"page/1"+sha256(pdf).digest()+phrase)[:24],
                                        source=key, section="Results", table=fields,
                                        quote_sha256=digest(phrase), **link))
    require(next(rendered, None) is None and len(set(c["case"] for c in packet["items"])) == 80,
            "Extra or repeated locator")
    packet["items"].sort(key=lambda item: item["case"])
    return packet, images, texts


def viewer(raw, images):
    template = (ROOT / "scripts/page_review.html").read_text(encoding="utf-8")
    payload = raw.decode().replace("<", "\\u003c")
    for kind in ("style", "script"):
        block, = re.findall(f"<{kind}>(.*?)</{kind}>", template, re.S)
        pin = b64encode(sha256(block.encode()).digest()).decode()
        template = template.replace("@"+kind+"@", pin)
    return (template.replace("@digest@", digest(raw)).replace("@packet@", payload)
            .replace("@images@", "\n".join(images))).encode()


def write(path, data):
    with path.open("xb") as output:
        output.write(data)


def generate(path):
    docs = fixtures()
    data = encoded([b64encode(doc).decode() for doc in docs])
    env = dict(os.environ, GOPROXY="off", GOTOOLCHAIN="local", GOTELEMETRY="off", GOWORK="off")
    with tempfile.TemporaryFile() as buf:
        subprocess.run(["go", "run", "-mod=readonly", "-trimpath", "-buildvcs=false", "./tools/pagereview"],
                       cwd=ROOT, env=env, input=data, stdout=buf, check=True, timeout=600)
        require(0 < buf.tell() < 128 << 20, "Unexpected packet size")
        buf.seek(0)
        packet, images, texts = collect(docs, buf)
    raw = encoded(packet)
    html = viewer(raw, images)
    path.mkdir(mode=0o700)
    (path / "sources").mkdir(mode=0o700)
    files = {"packet.json": raw, "review.html": html}
    files.update({f"sources/{i+1:02d}.pdf": doc for i, doc in enumerate(docs)})
    files.update({f"sources/{i+1:02d}.txt": text for i, text in enumerate(texts)})
    for name, body in files.items():
        write(path / name, body)
    write(path / "SHA256SUMS", "".join(f"{digest(body)}  {name}\n" for name, body in files.items()).encode())
    print("50 synthetic PDFs, 500 rendered pages, 60 locators and 20 additional table cells")
    print("Packet SHA-256", digest(raw))
    print("Review HTML SHA-256", digest(html))


def read(path):
    require(path.is_file() and not path.is_symlink() and path.stat().st_size <= 256*1024,
            "Invalid file or size")
    return path.read_bytes()


def sheet(path, packet, pin):
    raw = read(path)
    data = parse(raw)
    require(set(data) == {"schema", "reviewer", "packet_sha256", "rows"} and
            data["schema"] == "page-votes/1" and data["packet_sha256"] == pin and
            re.fullmatch("[a-z0-9-]{2,24}", data["reviewer"]) and
            isinstance(data["rows"], list) and len(data["rows"]) == len(packet["items"]) == 80,
            "Wrong, incomplete or unassigned worksheet")
    by_id = {}
    for row in data["rows"]:
        require(set(row) == {"case", "first_page", "region", "labels", "reason"} and
                row["case"] not in by_id and type(row["first_page"]) is int and 0 <= row["first_page"] <= 10 and
                row["region"] in CHOICES, "Invalid observation")
        reason = row["reason"]
        require(isinstance(reason, str) and reason.strip() and len(reason.encode('utf-16-le')) <= 1000 and
                all(c.isprintable() or c == "\n" for c in reason), "Invalid reason")
        by_id[row["case"]] = row
    for item in packet["items"]:
        require(item["case"] in by_id and by_id[item["case"]]["labels"] in
                (CHOICES if item["table"] else ("na",)), "Locator or label task changed")
    return data["reviewer"], by_id, digest(raw)


def compare(paths, packet_file, pin):
    raw = read(packet_file)
    require(digest(raw) == pin, "Wrong packet digest")
    packet = parse(raw)
    require(packet["schema"] == "pages/1" and packet["set_sha256"] == SET, "Wrong assignment")
    require(not paths[0].samefile(paths[1]), "Need two worksheets")
    name_a, a, hash_a = sheet(paths[0], packet, pin)
    name_b, b, hash_b = sheet(paths[1], packet, pin)
    require(name_a != name_b, "Need two assigned aliases")
    result = dict(schema="page-disputes/1", packet_sha256=pin, total=len(a),
                  sheets_sha256=[hash_a, hash_b], disagreements=[], uncertain=[],
                  page_miss=[], differences=[], approval="pending independent adjudication")
    for item in packet["items"]:
        k = item["case"]
        pair = a[k], b[k]
        if any(a[k][field] != b[k][field] for field in ("first_page", "region", "labels")):
            result["disagreements"].append(k)
        if any(r["first_page"] != item["page"] for r in pair):
            result["page_miss"].append(k)
        for choice, kind in (("uncertain", "uncertain"), ("differs", "differences")):
            if any(choice in (r["region"], r["labels"]) for r in pair):
                result[kind].append(k)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--compare", nargs=2, type=Path)
    parser.add_argument("--packet", type=Path)
    parser.add_argument("--digest")
    args = parser.parse_args()
    os.umask(0o077)
    path = args.out
    require(path.is_absolute() and path.resolve() != ROOT and ROOT not in path.resolve().parents and
            not path.exists() and not path.is_symlink(), "Choose a new absolute destination outside this checkout")
    if args.compare:
        require(args.packet and args.digest, "Supply the trusted packet and SHA-256")
        write(path, encoded(compare(args.compare, args.packet, args.digest)) + b"\n")
    else:
        require(not args.packet and not args.digest, "No inputs allowed during generation")
        generate(path)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, TypeError, KeyError, OSError, IndexError, StopIteration, RecursionError, subprocess.SubprocessError):
        raise SystemExit("Review stopped. Check the isolated reader, exact packet, complete votes and new destination.")
