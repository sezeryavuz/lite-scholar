"""SPDX-License-Identifier: Apache-2.0
Recount the synthetic Go ranking tests from returned order alone.
Keep this diagnostic away from independent judges until labels are locked.
"""
import argparse
from copy import deepcopy
from hashlib import sha256
import json
import os
from pathlib import Path
import re
from subprocess import SubprocessError, run

from review import FILES, check, read


LEXICAL = "BM25 fusion monolingual"
SOURCES = "broad mirror regional specialist"
METHODS = {
    "field": LEXICAL,
    "watch": LEXICAL+" outage "+SOURCES,
    "stories": LEXICAL,
    "pages": SOURCES+" broad-graph candidate-fusion fusion provider-only union",
    "roots": ("candidate-discussion-newest candidate-discussion-oldest community "
              "discussion-bm25 discussions forum unfiltered-recent"),
}
SUITE = {"TestRetrieval/FieldCheck": "field", "TestRetrieval/Watch": "watch",
         "TestRetrieval/discussion": "stories", "TestFrozenProviderRanks": "pages",
         "TestIndependentDiscussion": "roots"}
# Comparisons and outages remain in the report even below the healthy floors.
REQUIRED = {
    "field": {"BM25", "fusion"}, "watch": {"BM25", "fusion"}, "stories": {"BM25", "fusion"},
    "pages": {"candidate-fusion", "fusion"},
    "roots": {"candidate-discussion-newest", "candidate-discussion-oldest",
              "discussions", "unfiltered-recent"},
}
LANGUAGES = ("en", "tr")
FORMAT = "lite-scholar-ranking/1"
LIMIT = 4 * 1024 * 1024


def inputs():
    data, labels = read("corpus.json"), read("judgments.json")
    roots, keys = read("replay.json"), read("replay-labels.json")
    watch = [f for i, f in enumerate(data["watch"]) if i % 60 < 40]
    records = {"field": data["field"], "watch": watch, "stories": data["roots"],
               "pages": watch, "roots": [r for topic in roots for r in topic["roots"]]}
    families = {k: {r["id"]: r.get("family", r["id"]) for r in rows}
                for k, rows in records.items()}
    eligible = {}
    for q in data["questions"]:
        if q["split"] != "evaluation":
            continue
        prompt = q["id"]
        for suite, methods in METHODS.items():
            ids = (keys[prompt]["include"] if suite == "roots" else
                   labels[prompt]["discussion" if suite == "stories" else "research"])
            check(len(ids) == len(set(ids)) == 10 and set(ids) <= set(families[suite].values()),
                  "Incomplete or ambiguous eligibility")
            for method in methods.split():
                eligible[f"{suite}/{method}/{prompt}"] = set(ids)
    check(len(eligible) == 360, "Missing frozen cases")
    return families, eligible


def encode(value):
    return (json.dumps(value, sort_keys=True, separators=(",", ":"), allow_nan=False)+"\n").encode()


def capture():
    # No user-provided filters, database or Go flags. An unexpected failure
    # stops the report instead of silently reducing the denominators.
    env = dict(os.environ, GOFLAGS="-tags=sqlite_fts5,sqlite_omit_load_extension",
               GOPROXY="off", GOTOOLCHAIN="local", GOTELEMETRY="off", LITE_RANK_TRACE="1")
    result = run(["go", "test", "-count=1", "-v", "./internal/validation", "-run",
                  "^Test(Retrieval|FrozenProviderRanks|IndependentDiscussion)$"],
                 env=env, capture_output=True, timeout=120)
    check(result.returncode == 0, "Ranking tests failed. Run the validation package directly.")
    orders = {}
    for line in result.stdout.splitlines():
        if b"RANKTRACE " in line:
            data = json.loads(line.split(b"RANKTRACE ", 1)[1])
            key = "/".join((SUITE[data.pop("suite")], data.pop("method"), data.pop("question")))
            check(key not in orders, "Duplicate ranking")
            orders[key] = data
    return orders


def recount(suite, row, families, eligible):
    check(set(row) == {"order", "precision_hits", "recall_hits"} and
          type(row["order"]) is list and len(row["order"]) <= 600, "Unexpected ranking")
    votes = {"field": {"broad", "specialist", "regional"}, "stories": {"forum", "news"},
             "roots": {"local", "community", "forum"}}
    allowed = votes.get(suite, votes["field"] | {"local"})
    positions = {}
    for item in row["order"]:
        check(set(item) in ({"edition", "family"}, {"edition", "family", "votes"}) and
              item["edition"] in families and families[item["edition"]] == item["family"],
              "Unknown edition or wrong family")
        ranks = item.get("votes", {})
        check(type(ranks) is dict and set(ranks) <= allowed and
              all(type(r) is int and 1 <= r <= 600 for r in ranks.values()), "Invalid rank vote")
        positions.setdefault(item["family"], len(positions)+1)
    top = list(positions)[:10]
    first = set(top) & eligible
    found = set(list(positions)[:20]) & eligible
    for field, ids in [("precision_hits", first), ("recall_hits", found)]:
        check(type(row[field]) is int and len(ids) == row[field], "Go and independent counts disagree")
    return {"nonrelevant_at_10": [f for f in top if f not in first], "empty_slots": 10-len(top),
            "missed_at_10": sorted(eligible-first), "missed_at_20": sorted(eligible-found),
            "relevant_positions": {f: positions.get(f) for f in sorted(eligible)},
            "repeat_rows": len(row["order"])-len(positions)}


def check_fusion(orders, key):
    suite, method, query = key.split("/")
    order = orders[key]["order"]
    fused = method in {"fusion", "candidate-fusion", "discussions", "unfiltered-recent",
                       "provider-only", "candidate-discussion-newest", "candidate-discussion-oldest"}
    check(all(bool(h.get("votes")) == fused for h in order), "Unexpected or missing votes")
    if not fused:
        return

    def rrf(item):
        # One best rank per independent source. The application compares
        # scores at twelve decimal places before the two stable tie breakers.
        total = 0.0
        for _, rank in sorted(item["votes"].items()):
            total += 1.0/(60+rank)
        return -round(total, 12), item["family"], item["edition"]

    check(sorted(order, key=rrf) == order, "Fusion order or tie break disagrees with votes")
    check(len({h["edition"] for h in order}) == len(order), "Repeated edition in fusion")
    if suite == "pages":
        expected = {}
        for source in ("broad", "regional", "specialist"):
            rows = orders[f"pages/{source}/{query}"]["order"]
            for rank, hit in enumerate(rows, 1):
                expected.setdefault(hit["family"], {}).setdefault(source, rank)
        observed = {h["family"]: {k: r for k, r in h["votes"].items() if k != "local"} for h in order}
        check(expected == observed, "Fused provider ranks differ from the supplied pages")


def score(orders, fixtures):
    families, eligible = fixtures
    check(set(orders) == set(eligible), "Missing or unexpected query, source or outage")
    results = {}
    for key, gold in eligible.items():
        suite = key.split("/")[0]
        results[key] = recount(suite, orders[key], families[suite], gold)
    for key in eligible:
        check_fusion(orders, key)
    totals = {}
    for suite, methods in METHODS.items():
        # Each language has six questions with ten eligible units apiece.
        p, r = (36, 48) if suite in ("roots", "stories") else (42, 54)
        for method in methods.split():
            name = f"{suite}/{method}"
            pair = {"required": method in REQUIRED[suite],
                    "minimum_hits": {"precision": p, "recall": r, "per_question_recall": 7}}
            for language in LANGUAGES:
                rows = [results[f"{name}/{i}-{language}"] for i in range(1, 7)]
                a = sum(10-len(row["missed_at_10"]) for row in rows)
                recall = [10-len(row["missed_at_20"]) for row in rows]
                b, worst = sum(recall), min(recall)
                pair[language] = dict(precision_hits=a, recall_hits=b, denominator=60, worst_hits=worst,
                                      meets_floor=a >= p and b >= r and worst >= 7)
            pair["en_minus_tr_hits"] = {k: pair["en"][k]-pair["tr"][k]
                                         for k in ("precision_hits", "recall_hits")}
            totals[name] = pair
    return {"format": FORMAT, "fixtures": FILES, "orders": orders, "questions": results,
            "summary": totals, "order_sha256": sha256(encode(orders)).hexdigest()}


def revision():
    commit = run(["git", "rev-parse", "HEAD"], capture_output=True, check=True).stdout.strip().decode()
    check(re.fullmatch("[0-9a-f]{40}", commit), "Expected a Git revision")
    dirty = run(["git", "status", "--porcelain", "--", "internal", "go.mod", "go.sum",
                 "scripts/ranking.py", "scripts/review.py", "testdata/bench"],
                capture_output=True, check=True).stdout
    return "working-copy" if dirty else commit


def baseline(raw, fixtures):
    check(len(raw) <= LIMIT, "Baseline too large")
    stored = json.loads(raw)
    check(re.fullmatch("[0-9a-f]{40}|working-copy", stored["revision"]), "Unexpected revision")
    rebuilt = score(stored["orders"], fixtures)
    rebuilt["revision"] = stored["revision"]
    check(encode(rebuilt) == raw, "Baseline format, digest or totals changed")
    return rebuilt


def changes(old, new):
    for key in sorted(new):
        a, b = old[key]["order"], new[key]["order"]
        for i in range(max(len(a), len(b))):
            before = a[i] if i < len(a) else None
            after = b[i] if i < len(b) else None
            if before != after:
                yield key, i+1, before, after
                break


def summarize(report):
    print("Synthetic fixtures only. No field or independent assessment.")
    print("Ranking order SHA-256", report["order_sha256"])
    print("Counts per language · P@10 /60, R@20 /60, lowest R@20 /10")
    print(f"{'Method':38} {'EN':10} {'TR':10} EN−TR (P R)  Role")
    failing = 0
    for name, pair in sorted(report["summary"].items()):
        def counts(language):
            row = pair[language]
            return "{precision_hits:2d} {recall_hits:2d} {worst_hits:2d}".format(**row)
        gap = pair["en_minus_tr_hits"]
        below = [lang for lang in LANGUAGES if not pair[lang]["meets_floor"]]
        failing += int(bool(below) and pair["required"])
        note = "required" if pair["required"] else "comparison"
        if below:
            note += " · below floor in "+" and ".join(below)
        print(f"{name:38} {counts('en'):10} {counts('tr'):10} "
              f"{gap['precision_hits']:+3} {gap['recall_hits']:+3}      {note}")
    return failing


def self_test(report, fixtures):
    orders = report["orders"]
    key = "pages/candidate-fusion/1-en"
    check(baseline(encode(report), fixtures) == report, "Baseline did not round-trip")
    for case in ("omitted", "extra", "edition", "mirror", "precision", "total", "digest",
                 "duplicate", "order", "vote"):
        bad = deepcopy(report)
        rows = bad["orders"]
        if case == "omitted":
            del rows["watch/outage/1-tr"]
        elif case == "extra":
            rows["unused"] = rows[key]
        elif case == "edition":
            rows[key]["order"][0]["family"] = "unrelated"
        elif case == "mirror":
            rows[key]["order"][0]["votes"]["mirror"] = 1
        elif case in {"order", "vote"}:
            hits = rows[key]["order"]
            if case == "order":
                hits[0], hits[1] = hits[1], hits[0]
            else:
                votes = hits[0]["votes"]
                source = next(k for k in votes if k != "local")
                votes[source] += 1
            bad["order_sha256"] = sha256(encode(rows)).hexdigest()
        elif case == "precision":
            rows[key]["precision_hits"] -= 1
        elif case == "total":
            bad["summary"]["pages/fusion"]["en"]["denominator"] = 59
        elif case == "digest":
            bad["order_sha256"] = "0"*64
        raw = encode(bad)
        if case == "duplicate":
            raw = b'{"format":"duplicate",'+raw[1:]
        try:
            baseline(raw, fixtures)
        except ValueError:
            continue
        raise ValueError("Invalid baseline was accepted")
    key = "field/BM25/1-en"
    reordered = deepcopy(orders)
    order = reordered[key]["order"]
    order[0], order[1] = order[1], order[0]
    check(score(reordered, fixtures)["summary"] == report["summary"] and
          list(changes(orders, reordered)) == [(key, 1, order[1], order[0])],
          "First change hidden behind identical scores")
    # Empty slots and duplicate editions must not inflate either metric.
    hit = {"family": "A", "edition": "a"}
    small = {"order": [hit, hit], "precision_hits": 1, "recall_hits": 1}
    check(recount("field", small, {"a": "A"}, {"A", "B"})["empty_slots"] == 9,
          "Duplicate or empty slot counted")
    print("360 complete lists, ten altered reports rejected, equal-score reorder and repeat tested")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, help="Write a new local JSON file")
    parser.add_argument("--compare", type=Path, help="Recount a previously saved report and check order")
    parser.add_argument("--case", help="Print one returned order, for example roots/discussions/1-en")
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    fixtures = inputs()
    report = score(capture(), fixtures)
    report["revision"] = revision()
    failing = summarize(report)
    if args.self_test:
        self_test(report, fixtures)
    if args.case:
        check(args.case in report["orders"], "Unknown case")
        print(args.case, json.dumps(report["questions"][args.case], sort_keys=True))
        for n, hit in enumerate(report["orders"][args.case]["order"], 1):
            print(n, hit["edition"], hit["family"], json.dumps(hit.get("votes", {}), sort_keys=True))
    if args.out:
        payload = encode(report)
        check(len(payload) <= LIMIT, "Review output size")
        with open(args.out, "xb", opener=lambda path, flags: os.open(path, flags, 0o600)) as target:
            target.write(payload)
    if args.compare:
        check(args.compare.is_file() and not args.compare.is_symlink(), "Use a local regular file")
        with args.compare.open("rb") as source:
            old = baseline(source.read(LIMIT+1), fixtures)
        diff = list(changes(old["orders"], report["orders"]))
        print(old["revision"], "→", report["revision"], "changed lists", len(diff))
        for key, position, before, after in diff[:8]:
            print(key, "first change at", position, json.dumps(before), "→", json.dumps(after))
        check(not diff, "Inspect changed ranks before accepting this comparison")
    check(not failing, "Required floor missed")


if __name__ == "__main__":
    try:
        main()
    except (KeyError, TypeError, ValueError, OSError, RecursionError, SubprocessError, StopIteration) as error:
        raise SystemExit("Review stopped. Check revision, tests, input format and output paths."
                         if type(error) is not ValueError else str(error)) from None
