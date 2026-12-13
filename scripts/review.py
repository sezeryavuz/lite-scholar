"""SPDX-License-Identifier: Apache-2.0
Produce offline synthetic review worksheets. No scores, keys or expected labels
are shown in the input packets. This supports independent work, never signs it.
"""
import argparse
from hashlib import sha256
import json
from pathlib import Path
import tempfile
import os

BASE = Path("testdata/bench")
# Lock the material a reviewer sees. The automated judgments are separate.
FILES = {
    "corpus.json": "cb526da878c221e07fc1f494d8e70fe3968a42b96291b3fb9f104277e3df1515",
    "replay.json": "50b702833387669a41780fc88753abb34a1f15f758f089a04a3733c4a6018d00",
}
CODES = {
    "retrieval": {"include", "exclude", "uncertain"},
    "evidence": {"supports", "challenges", "insufficient", "uncertain"},
}


def check(ok, reason):
    if not ok:
        raise ValueError(reason)


def read(name):
    raw = (BASE / name).read_bytes()
    check(sha256(raw).hexdigest() == FILES[name], "Review inputs changed")
    return json.loads(raw)


def packet(role):
    """IDs shuffle the display order. The resulting IDs are deterministic and public."""
    records = []

    def item(key, **fields):
        case = sha256(("review-1/"+role+"/"+key).encode()).hexdigest()[:24]
        records.append(dict(case=case, **fields, decision="", reason=""))

    if role == "retrieval":
        data = read("corpus.json")
        roots = [r for topic in read("replay.json") for r in topic["roots"]]
        watch = [f for i, f in enumerate(data["watch"]) if i % 60 < 40]
        for q in data["questions"]:
            if q["split"] != "evaluation":
                continue
            for lane, rows in (("field", data["field"][:120]), ("watch", watch), ("discussion", roots)):
                rule = q["rule"]
                if lane == "discussion":
                    rule = "Identify substantive accounts of measurement, comparison or limitations. Exclude ads, navigation and unrelated history."
                for r in rows:
                    item(q["id"]+"/"+lane+"/"+r["id"], task=lane, question=q["original"], rule=rule,
                         language=r["lang"], title=r["title"], abstract=r.get("abstract", ""))
    elif role == "evidence":
        for n in (2, 3):
            source = f"Results\nShade reduced noon canopy temperature by {n} C in plot A."
            for key, claim in [
                ("two", "The quoted edition reports a reduction of 2 C at noon in plot A."),
                ("yield", "Shade always increases crop yield."),
                ("scope", "Every outdoor study found this difference."),
            ]:
                item(f"{n}/{key}", task="passage", claim=claim, text=source,
                     locator={"section": "Results", "utf8_bytes": [8, 63]},
                     source_digest=sha256(source.encode()).hexdigest())
        item("abstract", task="abstract", claim="The size of the effect in plot B is known with high precision.",
             text="No noon difference was observed in plot B. Sample size and variability were not reported.")
        for i in range(40):
            phrase = f"Öğle ısısı · işaret −{i}."
            prefix = "Özet\r\n"+phrase+"\nResults\n"
            source = prefix+phrase+"\n"+phrase
            lo = len(prefix.encode())
            item(f"locator-{i}", task="passage", claim="The range selects the first occurrence in Results.",
                 text=source, locator={"section": "Results", "utf8_bytes": [lo, lo+len(phrase.encode())]},
                 source_digest=sha256(source.encode()).hexdigest())
    else:
        raise ValueError("Unknown worksheet role")
    records.sort(key=lambda r: r["case"])
    check(len(set(r["case"] for r in records)) == len(records), "Ambiguous case")
    return {"schema": "review/1", "role": role, "choices": sorted(CODES[role]), "items": records}


def write(path, data):
    # Never replace a reviewer's work or follow a destination symlink.
    with path.open("x", encoding="utf-8") as output:
        json.dump(data, output, indent=2, ensure_ascii=False)
        output.write("\n")


def checked(path, original):
    check(path.is_file() and not path.is_symlink() and path.stat().st_size < 12*1024*1024, "Invalid review file")
    sheet = json.loads(path.read_bytes())
    votes = {}
    for row in sheet["items"]:
        answer, reason = row["decision"], row["reason"]
        check(answer in CODES[original["role"]] and isinstance(reason, str) and reason.strip() and len(reason) <= 500,
              "Missing, long or invalid judgment")
        votes[row["case"]] = answer
        row.update(decision="", reason="")
    check(sheet == original, "Assignment or source changed")
    return votes


def compare(first, second, reference):
    check(not first.samefile(second), "Separate reviews required")
    a, b = checked(first, reference), checked(second, reference)
    return {"schema": "disagreements/1", "role": reference["role"], "total": len(a),
            "disagreements": [k for k in a if a[k] != b[k]],
            "uncertain": [k for k in a if "uncertain" in (a[k], b[k])],
            "approval": "pending human adjudication"}


def self_test():
    with tempfile.TemporaryDirectory(prefix="lite-scholar-review-") as tmp:
        root = Path(tmp)
        for role, expected in (("retrieval", 5760), ("evidence", 47)):
            reference = packet(role)
            check(len(reference["items"]) == expected, "Unexpected review sample")
            a, b, c = [root / (role+n) for n in ("a", "b", "corrupt")]
            sheet = packet(role)
            for row in sheet["items"]:
                check(not row["decision"] and not row["reason"], "Review must start empty")
                row.update(decision="uncertain", reason="synthetic validation only")
            write(a, sheet)
            sheet["items"][0]["decision"] = sheet["choices"][0]
            write(b, sheet)
            report = compare(a, b, reference)
            check(len(report["disagreements"]) == 1 and len(report["uncertain"]) == expected, "Dispute lost")
            sheet["items"][0]["case"] = "substituted"
            write(c, sheet)
            try:
                compare(a, c, reference)
            except ValueError:
                pass
            else:
                raise AssertionError("Replaced record accepted")
            print(f"{expected} blank {role} cases, simulated disagreement retained, altered ID rejected")


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("--role", choices=sorted(CODES))
    parser.add_argument("--out", type=Path)
    parser.add_argument("--compare", type=Path, nargs=2)
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    if args.self_test:
        self_test()
    elif args.out and args.role:
        data = packet(args.role)
        write(args.out, compare(*args.compare, data) if args.compare else data)
    else:
        parser.error("Choose --role and a new --out file, or --self-test")
