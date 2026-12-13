"""SPDX-License-Identifier: Apache-2.0
Generate the RouteReplay-v1 supplement in a new directory. Generated facts and judgments are CC0.
"""
import hashlib
import json
from pathlib import Path
import sys

# Purpose of each independently authored discussion, in source order.
# M = measurement, C = comparison, L = limitation, X = navigation, A = ad, H = unrelated history.
ROLES = [
    "MXCLHAMXLCHMXLACCXHA",
    "XLAMCXMCLHAHCMXALXCX",
    "ACHXCMHLLXMXAMCAXCHL",
    "XMCALHXCMCLHAMXHLAXC",
    "LHXMCXAALCHAMLXXCLHM",
    "HAXMLCMXAHCLXLCXAMCH",
]
DETAIL = {
    "M": ("measurement protocol", "ölçüm yöntemi"),
    "C": ("conflicting control", "farklı kontrol grubu"),
    "L": ("instrument limit", "araç sınırı"),
    "A": ("sponsor promotion", "satış duyurusu"),
    "X": ("navigation index", "gezinme dizini"),
    "H": ("historical aside", "tarihçe"),
}
# A source publishes these orders independently of local BM25. Index positions
# refer to the forty observation slots per topic in the frozen Watch corpus.
ROUTES = {
    "broad": [4, 0, 1, 10, 7, 3, 5, 2, 6, 15, 20, 19],
    "regional": [8, 6, 16, 0, 4, 2, 24, 18],
    "specialist": [1, 9, 3, 11, 5, 7, 27, 21],
}
NEIGHBORS = [
    {"outgoing": [0, 6, 8], "incoming": [9, 11], "related": [1, 12]},
    {"outgoing": [9, 1, 8], "incoming": [10, 2], "related": [3, 6]},
    {"outgoing": [0, 9, 7], "incoming": [3, 4], "related": [8, 16]},
]


def create(out):
    out.mkdir(mode=0o700, exist_ok=False)
    corpus = json.loads(Path("testdata/bench/corpus.json").read_bytes())
    survey, keys = [], {}
    for index, roles in enumerate(ROLES):
        assert len(roles) == 20 and sum(r in "MCL" for r in roles) == 10
        topic = index+1
        translations = corpus["questions"][3*index]["variants"]
        form = {"id": str(topic), "roots": [], "providers": [], "graph": {}, "page_size": 6}
        include, reasons = [], {}
        for j, role in enumerate(roles):
            lang = (j+index) % 2
            site = ("forum", "community")[j//2 % 2]
            root = f"D{topic}-{j:02}"
            terms = [v[j % len(v)] for v in translations[lang]]
            # Ads sometimes quote both terms verbatim, creating potential false positives.
            if role == "X":
                terms = terms[:1]
            if role == "H":
                terms = terms[1:]
            title = " · ".join(terms+[DETAIL[role][lang]])
            form["roots"].append({"id": root, "title": title, "lang": ("en", "tr")[lang],
                                  "source": site, "host": site+".example.org", "day": 1+j % 12})
            reasons[root] = DETAIL[role][0]
            if role in "MCL":
                include.append(root)
        for q in ("en", "tr"):
            keys[f"{topic}-{q}"] = {"include": sorted(include), "reasons": reasons}
        for route in ("broad", "mirror", "regional", "specialist"):
            origin = "broad" if route == "mirror" else route
            def family(slot):
                return f"T{topic}-{slot:02}"
            order = ROUTES[origin]
            shift = index % 3
            rank = order[shift:] + order[:shift]
            pages = [[family(n) for n in rank[i:i+6]] for i in range(0, len(rank), 6)]
            form["providers"].append({"source": route, "origin": origin, "host": origin+".example.org",
                                      "pages": pages})
            if route == "broad":
                for seed, neighbors in zip(rank[:3], NEIGHBORS):
                    form["graph"][family(seed)] = {k: [family(i) for i in v] for k, v in neighbors.items()}
        survey.append(form)
    for file, value in (("replay.json", survey), ("replay-labels.json", keys)):
        data = (json.dumps(value, ensure_ascii=False, sort_keys=True, indent=1)+"\n").encode()
        (out/file).write_bytes(data)
        print(hashlib.sha256(data).hexdigest(), file)


if __name__ == "__main__":
    create(Path(sys.argv[1]))
