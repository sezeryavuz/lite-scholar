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
    "judgments.json": "faf1cf2c5d5a8ed1d90763fcd6b38fdf7141a1138219979e6462e59cd18d09d2",
    "replay-labels.json": "fcf4668af059c591e209db25604280fff4df8db9fc5542c124623fc0cf3da0d6",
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


def case_id(role, key):
    return sha256(("review-1/"+role+"/"+key).encode()).hexdigest()[:24]


def samples():
    data = read("corpus.json")
    roots = [r for topic in read("replay.json") for r in topic["roots"]]
    watch = [f for i, f in enumerate(data["watch"]) if i % 60 < 40]
    for q in data["questions"]:
        if q["split"] == "evaluation":
            yield q, "field", data["field"][:120]
            yield q, "watch", watch
            yield q, "discussion", roots


def packet(role):
    """IDs shuffle the display order. The resulting IDs are deterministic and public."""
    records = []

    def item(key, **fields):
        case = case_id(role, key)
        records.append(dict(case=case, **fields, decision="", reason=""))

    if role == "retrieval":
        for q, lane, rows in samples():
            rule = q["rule"]
            if lane == "discussion":
                rule = ("Identify substantive accounts of measurement, comparison or limitations. "
                        "Exclude ads, navigation and unrelated history.")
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


def unique(pairs):
    result = dict(pairs)
    check(len(pairs) == len(result), "Duplicate field")
    return result


def canonical(value):
    return json.dumps(value, allow_nan=False, sort_keys=True, ensure_ascii=False, separators=(",", ":")).encode()


def checked(path, original):
    # Bound the read as well as the declared length. Do not echo private notes.
    cap = 12 * 1024 * 1024
    check(path.is_file() and not path.is_symlink() and path.stat().st_size <= cap, "Invalid review file")
    with path.open("rb") as reader:
        raw = reader.read(cap+1)
    check(len(raw) <= cap, "Review too large")
    sheet = json.loads(raw.decode("utf-8"), object_pairs_hook=unique)
    check(isinstance(sheet, dict) and isinstance(sheet.get("items"), list)
          and len(sheet["items"]) == len(original["items"]), "Incomplete worksheet")
    votes = {}
    for row in sheet["items"]:
        answer, reason = row["decision"], row["reason"]
        check(row["case"] not in votes and answer in CODES[original["role"]] and
              isinstance(reason, str) and reason.strip() and len(reason) <= 500 and
              all(c.isprintable() or c == "\n" for c in reason), "Missing, long or invalid judgment")
        votes[row["case"]] = answer
        row.update(decision="", reason="")
    check(canonical(sheet) == canonical(original), "Assignment or source changed")
    return votes, sha256(raw).hexdigest()


def label_conflicts(a, b):
    """Consult the separate scripted labels only after both forms are complete."""
    research = read("judgments.json")
    discussion = read("replay-labels.json")
    groups = []
    seen = set()
    for q, lane, rows in samples():
        query = q["id"]
        roots = lane == "discussion"
        included = set(discussion[query]["include"] if roots else research[query]["research"])
        group = dict(question=query, language=query.split("-")[1], task=lane, total=len(rows),
                     scripted_includes=0, conflicts=[], both_disagree=[], uncertain=[])
        for row in rows:
            key = case_id("retrieval", query+"/"+lane+"/"+row["id"])
            check(key not in seen, "Ambiguous assignment")
            seen.add(key)
            target = row["id"] if roots else row["family"]
            expected = "include" if target in included else "exclude"
            if expected == "include":
                group["scripted_includes"] += 1
            pair = a[key], b[key]
            if "uncertain" in pair:
                group["uncertain"].append(key)
            if any(v not in ("uncertain", expected) for v in pair):
                group["conflicts"].append(key)
                if pair[0] == pair[1]:
                    group["both_disagree"].append(key)
        check(group["scripted_includes"] == len(included) == 10, "Missing scripted cases")
        groups.append(group)
    check(set(a) == set(b) == seen and len(groups) == 36, "Incomplete comparison")
    return groups


def compare(first, second, reference):
    check(not first.samefile(second), "Separate reviews required")
    a, digest_a = checked(first, reference)
    b, digest_b = checked(second, reference)
    report = {"schema": "disagreements/1", "role": reference["role"], "total": len(a),
              "sheets_sha256": [digest_a, digest_b], "identical_files": digest_a == digest_b,
              "assignment_sha256": sha256(canonical(reference)).hexdigest(),
              "disagreements": [k for k in a if a[k] != b[k]],
              "uncertain": [k for k in a if "uncertain" in (a[k], b[k])],
              "approval": "pending human adjudication"}
    if reference["role"] == "retrieval":
        report["scripted_labels"] = label_conflicts(a, b)
    return report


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
            check(report["sheets_sha256"] == [sha256(p.read_bytes()).hexdigest() for p in (a, b)],
                  "Worksheet provenance lost")
            if role == "retrieval":
                # Two identical mock decisions can disagree with a scripted label.
                # Include no new judgments in the frozen data or real worksheets.
                forced = {r["case"]: "exclude" for r in reference["items"]}
                groups = label_conflicts(forced, forced)
                check(sum(row["total"] for row in groups) == expected and all(
                    len(row["both_disagree"]) == 10 and row["conflicts"] == row["both_disagree"] and
                    not row["uncertain"] for row in groups), "Shared conflict lost")
                check({row["language"] for row in groups} == {"en", "tr"}, "Missing language")
                check(all(sum(len(row["both_disagree"]) for row in groups if row["task"] == task) == 120
                          for task in ("field", "watch", "discussion")), "Missing source set")
            original = b.read_text(encoding="utf-8")
            for j, bad in enumerate((
                    original[:1] + '"role":"other",' + original[1:],
                    original.replace("synthetic validation only", "", 1),
                    original.replace("synthetic validation only", r"invalid\u0000", 1),
                    original.replace(sheet["items"][1]["case"], sheet["items"][0]["case"], 1))):
                altered = root / (role+"bad"+str(j))
                altered.write_text(bad, encoding="utf-8")
                try:
                    compare(a, altered, reference)
                except ValueError:
                    pass
                else:
                    raise AssertionError("Invalid worksheet accepted")
            sheet["items"][0]["case"] = "substituted"
            write(c, sheet)
            try:
                compare(a, c, reference)
            except ValueError:
                pass
            else:
                raise AssertionError("Replaced record accepted")
            print(f"{expected} blank {role} cases, simulated disagreement retained, five altered files rejected")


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
        try:
            data = packet(args.role)
            write(args.out, compare(*args.compare, data) if args.compare else data)
        except (ValueError, TypeError, KeyError, RecursionError, OSError):
            raise SystemExit("Worksheet stopped. Check the version, source hashes, complete votes and output file.")
    else:
        parser.error("Choose --role and a new --out file, or --self-test")
