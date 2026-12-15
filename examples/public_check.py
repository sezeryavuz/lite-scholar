"""SPDX-License-Identifier: Apache-2.0
One optional, operator-approved connection. Never included in a test run.
"""
import argparse
import getpass
import re
import sys
from urllib.parse import parse_qs, urlsplit

from research import Client


TOPIC = "exoplanet atmospheres"


def approved(preview, plan):
    if (preview["plan"] != plan or len(preview["destinations"]) != 1 or preview["session_inputs"]
            or preview["payable_usd"] != 0 or len(preview["forecast"]) != 1
            or preview["forecast"][0]["starts"] < 1):
        return False
    url = urlsplit(preview["destinations"][0])
    return (url.scheme == "https" and url.netloc == "api.crossref.org" and url.path == "/works"
            and not url.fragment and parse_qs(url.query, keep_blank_values=True, strict_parsing=True) == {
                "cursor": ["*"], "query.bibliographic": [TOPIC], "rows": ["10"],
                "filter": ["type:journal-article"], "sort": ["score"], "order": ["desc"],
                "select": ["DOI,title,type,issued,author,container-title,update-to,updated-by"]})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=8762)
    parser.add_argument("--question", required=True)
    parser.add_argument("--allow-one-crossref-page", action="store_true")
    args = parser.parse_args()
    if not args.allow_one_crossref_page or not sys.stdin.isatty() or not sys.stderr.isatty():
        parser.error("Explicit permission and an interactive terminal are required")
    if not re.fullmatch(r"q_[a-f0-9-]{36}", args.question) or not 1024 <= args.port <= 65535:
        parser.error("Use the ID from a newly reviewed question and a local port")
    origin = f"http://127.0.0.1:{args.port}"
    info = Client(origin).call("/v1/info")
    if info.get("origin") != origin or info.get("service") != "LiteScholar" or not info.get("version", "").startswith("1."):
        raise SystemExit("Check service identity and origin")
    client = Client(origin, getpass.getpass("One-use LiteScholar application token: "))
    caps = client.call("/v1/capabilities")
    source = next(s for s in caps["sources"] if s["id"] == "crossref")
    if not caps["network"] or not source["configured"] or "search" not in source["operations"]:
        raise SystemExit("No authorized search")
    route = {"provider": "crossref", "operation": "search", "tag": "topic", "terms": TOPIC}
    plan = {"mode": "connected", "pages": 1, "question": args.question, "routes": [route]}
    preview = client.call("/v1/discoveries", {"plan": plan})
    if not approved(preview, plan):
        raise SystemExit("Unexpected plan or limit. No dispatch.")
    print("Crossref journal search for", TOPIC, "(up to 10 records).")
    print("Public terms and service IP disclosed. Personal metadata retention only.")
    if input("Type SEND to authorize this request: ") != "SEND":
        return
    job = client.call("/v1/discoveries", {"plan": plan, "confirm": preview["digest"]}, want=202)
    state = client.wait(job["job"])
    if not state.get("run"):
        raise SystemExit("No snapshot. Inspect the job before considering another request.")
    result = client.call("/v1/runs/" + state["run"])
    if result["mode"] != "connected":
        raise SystemExit("Unexpected result mode")
    print("Connected records on first page:", len(result["hits"] or []))
    for row in result["sources"]:
        print(row["source"], row["status"], row.get("attempts", 0), row.get("reason", ""))
    if not result["coverage_complete"]:
        print("Partial coverage. Inspect gaps before drawing conclusions.")


if __name__ == "__main__":
    main()
