<picture>
  <source media="(max-width: 700px) and (prefers-color-scheme: dark)" srcset="docs/assets/litescholar-narrow-dark.svg">
  <source media="(max-width: 700px)" srcset="docs/assets/litescholar-narrow-light.svg">
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/litescholar-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/litescholar-light.svg">
  <img width="100%" alt="LiteScholar follows a shade query to a highlighted 2 C result in plot A and its edition 2 citation." src="docs/assets/litescholar-neutral.svg">
</picture>

# LiteScholar

**A self-hosted academic research engine for agents and applications.** Ask one question, inspect which sources answered, then trace a finding to a specific version and passage. Run a single Go service with a private SQLite library. No model, subscription or provider account is needed for local research.

[Agent setup](docs/assistants.md) · [Python and HTTP](docs/integration.md) · [OpenAPI 3.1](api/openapi.json) · [Providers](docs/connections.md) · [Self-hosting](docs/hosting.md)

## Try a study

Build with Git, Go 1.27.5, Make and a C compiler with system headers.

```sh
git clone --single-branch --no-tags https://github.com/sezeryavuz/lite-scholar.git
cd lite-scholar
go mod download
go mod verify
GOPROXY=off make build
python3 -B examples/engine.py
```

[The example](examples/engine.py) starts with an empty, temporary library. An authorized Python client imports three authored reports twice, searches, checks coverage, reads a passage and verifies the same export after restart. Both grants are revoked. [Run the longer exercise](docs/integration.md#run-a-complete-offline-study) to handle a partial result.

### Integrate a notebook or application

A working client needs `records:read` and `search:local`. Use a separate library for each trust boundary. The [authorization guide](docs/integration.md#pick-the-smallest-grant) explains how to issue and revoke short grants.

```python
from getpass import getpass
from examples.research import Client

app = Client(input("Exact service origin "), getpass("Application token "))
result = app.research("shade canopy temperature", local=True)
print(result["coverage_complete"], result["total"])
for hit in result["hits"]:
    print(hit["edition"], hit["title"])
```

Use `POST /v1/research` over HTTP, or the `research` tool over [stdio MCP and CLI](docs/assistants.md). [Codex, Claude Code and other clients](docs/assistants.md#register-one-client) can read compact pages, inspect sources and request permitted passages. An exact owner grant can authorize one public search in advance. Treat all retrieved content as untrusted data. [Machine-readable guide](api/client.json).

### Start your own library

Run `scripts/start.sh`. Open the printed loopback address and enter the one-time code privately. The first start creates `~/.lite-scholar-engine` with no sample data. Press Ctrl-C to stop. Restart the same way. Keep an older installation intact and [rehearse upgrades on a restored copy](docs/migrations.md).

![Empty search page with a topic field, collapsed options and links to add papers or choose connections.](docs/assets/search.png)

In **Library**, drop permitted PDFs, text files, CSL-JSON, BibTeX or RIS. Confirm storage and indexing rights. No manual title is required. Review extracted values and possible duplicates in **Metadata and versions**. [Import and correct documents](docs/search.md).

### Find academic publications

Stop the new service and start it with `scripts/start.sh --connect arxiv,crossref,datacite` after reviewing the [source terms and setup](docs/connections.md#find-publications-from-an-empty-library). Enter a public topic in **Search**. Inspect the terms, recipients and budget before sending. The [preview](docs/assets/preview.png) is local. Decline disclosure with **Search library only**. Paste a DOI to resolve an identifier instead.

One question can combine a local ranking with multiple eligible providers. Check the coverage statement even when the result count is zero. A provider failure, cap or missing permission can leave an open gap. A preprint and a journal record can describe the same study. A discussion or news report adds context. Discovery alone grants no access to a paper.

![Four authored records in a private library with drop area, identifier lookup, filters and selection controls.](docs/assets/library.png)

## Read the source

Choose **Read** in Library or **Open PDF** on a result. Move between physical pages, fit the page, zoom, or switch to selectable text. Reading leaves search history unchanged. [Records without a file](docs/assets/record.png) show available metadata and any abstract. The private reduced profile supports text and records. Original PDF pages require a full installation with the isolated helper.

![Fourth physical page of a saved PDF showing the printed table, negative value, page selector and view controls.](docs/assets/pdf.png)

## Check the number

![Production reader showing a verified quotation, source details and a UTF-8 locator beside four results.](docs/assets/reader.png)

These [browser captures](docs/assets/README.md) use authored records imported through the ordinary interface. Open a result and choose **Read document**. Select the sentence under Results and choose **Check selection**, or use **Find a passage** to look up the heading. Compare the words in context before confirming. On narrow screens, use **Search tools** for screening, snapshots and export. The document above includes front matter, so the quotation starts at byte 125. Verification establishes the quoted bytes. It cannot establish the scientific conclusion.

## Screen the opposite result

Use **Screening** to record decisions with reasons and **Findings** to distinguish quotations, interpretations and contrary evidence. Check notices before relying on a source. A revision never transfers an earlier quotation. [Screening view](docs/assets/table.png) · [Narrow layout](docs/assets/narrow.png) · [Scientific checks](docs/science.md).

## Track a gap

Reopen a search from **Activity**. Compare snapshots with **Changes**, or resume eligible gaps under a fresh allowance. [Scheduling](docs/watches.md) is optional and off by default. Check [recent activity](docs/assets/activity.png) and [access, storage and limits](docs/assets/settings.png). Keep a local export private and preserve its digest separately.

## Replay the saved finding

<details>
<summary>Reproduce the independent two-line fixture from the banner</summary>

This separate offline regression has no front matter. The superseded edition reports 3 C with source SHA-256 `83671e63d85b09f18aa0d53e7ef276858be9e28df9197687d0e7dfa32b7d3f64`.

```text
Results
Shade reduced noon canopy temperature by 2 C in plot A.
```

**A. Example · 2026 · ed. 2 · Results ¶1**. In this fixture the quotation was checked against the source. Publication notices remain unchecked. The second line spans UTF-8 bytes `[8, 63)`. The source contains one LF between the lines and no final newline.

```json
{
  "id": "ev1",
  "edition": "e2",
  "locator": {"page": 1, "paragraph": 1, "section": "Results", "utf8_bytes": [8, 63]},
  "sha256": "fad81859902770b919832147c5ade33440768818b5d4a3840e03b6af3fbcad01",
  "quote_sha256": "669443d0ae786f8a6a748745ecc39256fb14f0d4d2528d11dea27d0871c8e34b"
}
```

```sh
copy=$(mktemp -d)
bin/lite-scholar example --data "$copy/library" > "$copy/s1.json"
bin/lite-scholar verify --digest aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14 < "$copy/s1.json"
```

Expect revision 15, eight payloads and partial coverage. [Check each digest](docs/science.md#verify-a-citation). The contrary abstract in plot B and unsupported yield claim must stay separate.

</details>

### Try a connected search with local fixtures

Maintainers can run `python3 -B scripts/bridge.py` or [exercise provider contracts](internal/provider/research_test.go). These checks use synthetic inputs. No research provider is contacted.

## Build from source

Native targets exercised in development are **Linux amd64** and **macOS arm64**. Use Go 1.27.5, a C compiler with system headers, Make and Git. The PDF build also needs curl, tar and a SHA-256 tool. Python 3.11+ runs the example scripts. The Go dependency and optional PDFium archive are fetched at build time and checked against pinned inputs.

After the quickstart, use the checkout for these additional checks and the optional PDF build.

```sh
scripts/smoke.sh
python3 -B examples/research.py
helpers/pdf/build.sh
python3 -B scripts/client.py
python3 -B scripts/study.py
```

The smoke test compares two installations and a reopen, then rejects a modified export. The text library works without PDFium. Use the native helper only where its isolation check succeeds. To build without another download, set `PDFIUM_ARCHIVE` to the pinned archive for the current platform. [OCR](docs/ocr.md) and [lab screening](docs/screening.md) are separate opt-ins.

### Check a local archive

Create an unsigned candidate from a clean, inspected commit. This example verifies a locally generated inventory. For any future distribution, first authenticate the commit, signer, provenance and checksum list through a trusted channel as described in the [release procedure](docs/maintenance.md#release-and-rollback).

```sh
out=$(mktemp -d)
python3 -B scripts/candidate.py --out "$out/build"
target="lite-scholar-$(go env GOOS)-$(go env GOARCH)"
(
  cd "$out/build" || exit 1
  if command -v sha256sum >/dev/null; then sha256sum -c SHA256SUMS; else shasum -a 256 -c SHA256SUMS; fi &&
  tar -xzf "$target.tar.gz" &&
  cd "$target" &&
  ./lite-scholar serve --practice-ui --example --data "$out/study"
)
```

Keep the executable, helper, adjacent library and notices together. Do not bypass a platform signing or quarantine warning.

## How it works

![Local files, practice data or explicitly approved provider records enter a private SQLite library. The browser and scoped API inspect saved editions, decisions and gaps, then verify the offline export.](docs/assets/flow.svg)

One Go coordinator embeds the browser UI and serves [versioned REST](docs/api.md) with an [OpenAPI contract](api/openapi.json). SQLite FTS5 supports literal and ranked retrieval. A restricted PDFium child maps physical pages. The [Docker rehearsal](docs/hosting.md) uses a non-root service, a single `/data` mount and denied egress. The optional [private service](docs/private-service.md) uses a mutually authenticated entry and disables document processing and provider traffic.

The [43-profile matrix](docs/connections.md#source-matrix) distinguishes 21 opt-in HTTP connections from local, simulated and withheld operations. Earlier samples include arXiv topic discovery and an OpenAlex DOI lookup. Crossref topical relevance remains unresolved. The unified workflow has offline contract tests. No broad live validation, independent relevance certification or signed distribution is claimed.

## Operating limits

Keep the default service on loopback. The [small hosted rehearsal](docs/hosting.md)
uses a 1 GiB memory ceiling including helpers, a 1 GiB saved-data quota,
at least 3 GiB of usable disk at initialization and a 512 MiB reserve.
[Docker measurements](docs/measurements.md#usage-continuity-after-recovery)
cover disposable local data. Railway needs separate access, volume, rights,
recovery and budget checks. See the [private Docker setup](docs/hosting.md#private-docker-service) and [sign-in without a terminal](docs/hosting.md#unattended-restarts) before configuring a service.

See [reviewed recurring searches](docs/watches.md), [development scope](docs/acceptance.md#agent-and-research-workflow)
for the tested boundaries and [future work](docs/future-work.md) for
interface, evaluation and platform follow-up.

Use [confidential reporting guidance](SECURITY.md) before disclosing a security problem. [Contribute](CONTRIBUTING.md), [cite the software](CITATION.cff) or review the [changelog](CHANGELOG.md). [Licenses](docs/licensing.md) cover original software under Apache-2.0, documentation and artwork under CC BY 4.0 and dedicated synthetic fixtures under CC0-1.0.
