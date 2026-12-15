<picture>
  <source media="(max-width: 700px) and (prefers-color-scheme: dark)" srcset="docs/assets/litescholar-narrow-dark.svg">
  <source media="(max-width: 700px)" srcset="docs/assets/litescholar-narrow-light.svg">
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/litescholar-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/litescholar-light.svg">
  <img width="100%" alt="LiteScholar follows a shade query to a highlighted 2 C result in plot A and its edition 2 citation." src="docs/assets/litescholar-neutral.svg">
</picture>

# LiteScholar

Discover relevant reports in a local research library, track what changed between searches and check a claim against the exact passage in a particular edition.

For AI-assisted research, a scoped stdio client can inspect a study and run a permitted search using the same API.

[Try a study](#try-a-study) · [Connect an AI assistant](docs/assistants.md) · [Developer API](docs/integration.md)

**Development build.** Search, screening, document inspection and replay work offline. Manual HTTPS connections are optional and off by default. Tests use authored responses. [Live samples](docs/connections.md#scholarly-topic-checks) include a real arXiv topic search and a separate journal DOI check. Signed distribution remains unverified.

## Try a study

The example asks whether shade reduces noon canopy temperature in outdoor plots. All people, reports, comments and measurements in it are fictional.

1. **Prepare the program.** With [a source checkout](#build-from-source), run `go mod download && go mod verify && GOPROXY=off make build`. For a locally built archive, [check and unpack it](#check-a-local-archive) first and use `./lite-scholar` in place of `bin/lite-scholar`.
2. **Start in a fresh directory.** Run `sample=$(mktemp -d) && bin/lite-scholar serve --example --data "$sample"`.
3. **Open [127.0.0.1:8762](http://127.0.0.1:8762)** and enter the one-time code printed in the terminal. The saved question opens to snapshot `s1`. Select **Shade trial in plot A, revision** and expand **Source and quotation hashes**.

After the build, this path needs no provider account or internet access. The local listener binds to loopback. Use `--port 0` for an available port. Stop with Ctrl-C. Reopen with `bin/lite-scholar serve --data "$sample"`. After stopping, remove only that disposable directory if you no longer need it. Without `--data`, files live in `~/.lite-scholar`. Keep real research separate and [back it up](docs/migrations.md).

### Start your own library

Use a separate, private data directory. After building, run
`bin/lite-scholar serve --data "$HOME/.lite-scholar" --port 0` and open
the loopback address printed in the terminal. Keep the directory for
later sessions. Choose **Import**, select a permitted UTF-8 text file or
CSL-JSON collection, and confirm its rights. Enter a phrase from the
source and choose **Search locally**. **Library** lists saved questions.
Importing a file alone does not create a question.

[Try a three-record bilingual search](docs/search.md) or
[back up a stopped library](docs/hosting.md#backup-recovery-and-shutdown).
Open **Settings → Providers** to reduce shared limits or pause a source.
**Search sources** separates the offline exercise from manually configured
connections. Save a question locally first. Public terms start blank.

### Integrate a notebook or application

After building, run `python3 -B examples/research.py`. The [standalone client](examples/research.py)
starts an empty disposable library, imports two opposing reports, verifies a
duplicate and a Results quotation, inspects a partial practice search, revokes
access and reproduces the export after restart. See the [integration guide](docs/integration.md)
for scopes, Python, curl and [machine-readable guidance](api/client.json).

The [provider matrix](docs/connections.md) covers 43 profiles. Twenty-one have
a manual HTTPS path, including Crossref, OpenAlex, arXiv, PubMed, restricted
PMC copies and Hacker News. Their 45 operations have been exercised against
mock transports. Enable only reviewed sources. Check every public plan
before confirming. Recurring disclosure requires a separate watch grant.

### Find academic publications

[Start a topic search](docs/connections.md#find-publications-from-an-empty-library)
with the full local application. The English example returned **10 arXiv
preprints** on one page. Four titles contained both topic stems. OpenAlex
confirmed one reported journal DOI. Crossref returned 10 articles, with
no title containing both stems. Both searches have gaps. A lookup adds
no independent study. [Dataset and discussion samples](docs/connections.md#one-request-samples)
are separate. Inspect the original ranking, metadata and version before
screening. Use a [reviewed citation selection](docs/private-service.md#move-a-reviewed-citation)
for a reduced library. There is no automatic sync.

## Check the number

![A synthetic query selects the revised plot A report. The source lanes, one trial, one thread and a partial OpenAlex interval remain visible.](docs/assets/library.png)

*1 · Search and read.* The query **shade canopy temperature** returns six research records, a dataset, two discussion items and one news report. Three plot A editions belong to one linked trial. Review **Why here?** to see how the selected record entered the snapshot.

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

These are selected fields from the evidence record. Hash the complete two-line source first, then the 55 bytes starting at offset 8. [Verify a citation](docs/science.md#verify-a-citation) shows the commands. The conclusion applies to the reported plot and outcome. In **Findings**, plot B reports no difference in its abstract and omits uncertainty estimates. The yield claim has no support because neither temperature result measures crop yield.

<details>
<summary>Compare with the superseded edition</summary>

![Snapshot s0 still reads 3 C in plot A. A separate warning marks edition 1 as superseded.](docs/assets/superseded.png)

*Select s0 in Snapshot.* Its original text reports 3 C, with SHA-256 `83671e63d85b09f18aa0d53e7ef276858be9e28df9197687d0e7dfa32b7d3f64`. The present warning and the status at capture are separate. The review of edition 2 stays with edition 2. Return to `s1`.

</details>

## Replay the saved finding

Before making edits, choose **Export → Local bundle → Confirm and download**. This private file contains the question and review history. To reproduce it independently in the source checkout, keep the sample running and use another temporary directory.

```sh
copy=$(mktemp -d)
bin/lite-scholar example --data "$copy/library" > "$copy/s1.json"
bin/lite-scholar verify --digest aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14 < "$copy/s1.json"
```

Expect review revision **15**, **8** payloads, one quotation digest and `coverage_complete: false`. Compare the two files with `cmp`. A changed decision creates a different revision. Integrity checks detect changed bytes. They cannot establish authorship or scientific validity.

In **Findings**, follow the plot A quotation back to the highlighted bytes. Check the opposing abstract from plot B, the discussion and the unsupported yield claim. After saving the original export, [compare two passages and revise a finding](docs/science.md#compare-findings-and-corrections) without losing earlier wording.

For an optional local reading aid, start a fresh example with `serve --example --briefs --data "$(mktemp -d)"`. Open **Findings → Review cited summary**. Inspect the passage behind `ev1` and review the contrary abstract separately. [Check the scope and current rights](docs/science.md#review-a-cited-summary) before using a claim.

For a citation manager, choose **Export → Include a bibliography**.
[Review the BibTeX, RIS or CSL-JSON fields](docs/interchange.md) and keep
the JSON sidecar with the exact evidence file. The browser verifies the ZIP
before saving. You can check it again offline with `bin/lite-scholar verify`.

## Screen the opposite result

![The screening queue places the contrary abstract beside the highlighted minus two cell on physical page four of the fictional PDF.](docs/assets/table.png)

*2 · Read the table in context.* [Generate the sample PDF](scripts/pdf_fixture.py) with `python3 -B scripts/pdf_fixture.py "$copy/table.pdf"` after [building the PDF helper](#build-from-source). In **Import**, choose the PDF, set **Format** to `pdf`, title `Canopy temperature · field table`, edition `2` and permission basis `CC0-1.0`. Confirm permission for this fictional file and import it.

Choose **Refresh locally**, close the comparison and select the field table. In **Locate another passage**, enter `Results` and the literal `−2` (Unicode minus). Select **Inspect bytes**, then **Screening**. Physical page 4 carries printed number 3.

Choose **Enlarge region** to see the sign. **Hide highlight** uncovers the printed value. Tab to the page and use the arrow keys to pan. Return to **Fit page width** to check the row, column, unit and footnote together. Confirm the cell only after comparing those details. Record a decision with a reason. Earlier decisions stay attached to their snapshots. [See the enlarged cell in the narrow reader](docs/assets/narrow.png).

To check a permitted file against a result, choose **Local files → Attach a local file** on that record. Enter the file’s own title, edition and permissions. **Save separate edition → Open comparison** works even when indexing is off. Check a [fresh passage](docs/api.md#compare-a-local-file-with-a-source) before linking the study. **Back to earlier snapshot** restores the original result.

## Track a gap

![The change inbox shows a simulated OpenAlex 429 from December 3 to 10, the supersession, a journal publication and a previously missed paper.](docs/assets/changes.png)

*3 · Compare coverage.* Open `s1` and choose **Changes** against `s0`. The December 9 journal article is a new publication in the same study. The 2025 plot B article was first seen later. The OpenAlex interval is missing, so absence from these results cannot rule out other work. The [discussion view](docs/assets/discussion.png) keeps a measurement concern with its parent story. A thread adds no independent trial.

![Two versions of the Results passage with the original 3 C and revised 2 C highlighted. The first is superseded. Both show the source locator and changed byte interval.](docs/assets/comparison.png)

*4 · Check what changed.* In **Changes**, select **Compare passages → Compare selected passages**. The digit in `[49, 50)` changed from 3 to 2. **Inspect baseline** opens the earlier words in `s0`. **Inspect current** opens the revision in `s1`. Each quotation stays with its original edition. [Check a different range](docs/science.md#compare-two-passages) before interpreting an update.

### Try a connected search with local fixtures

1. Choose **Simulate discovery**. Review the public example terms and select sources. Adjust priority under **Source order and purpose**. For a document, confirm **one** synthetic Cloud PDF or JATS copy. Private questions stay local.
2. Choose **Preview selected routes**. Check the [local matches, route estimates](docs/api.md#review-simulated-disclosure) and exact public values. **Run simulation** consumes the same installation allowance as other requests. No request leaves the application. Page arrivals are provisional until the snapshot closes. Inspect the permitted edition, the opposing report and a dated news item.
3. Reopen the simulator. Change an outage under **Simulation options** and run again. A new snapshot keeps the old result available. Clear the outage and use **Preview gap recovery** to retry only missing work. Review **Changes** and the saved coverage report.

For a single paper, start a new question and select only Crossref. Set **Academic lookup** to **Journal DOI**, preview and run. Open **Inspect a permitted copy → Preview JATS copy**. Check the edition and expected file hash before confirming. The reader opens the Results passage for a new check. [Try the Cloud PDF or a failed location](docs/sources.md#check-an-archive-copy).

For an authorized grayscale scan, [compare English or Turkish OCR with the original pixels](docs/ocr.md#review-a-scan-offline). The optional engine runs on macOS arm64. A checked transcription stays separate from an exact quotation.

For a conference post, [save a private link](docs/sources.md#record-a-manual-announcement) and search by event date. This opt-in feature keeps the announced paper separate.

The [scripted study](scripts/study.py) starts empty, checks a PDF region, follows a discussion, refreshes and reopens the export. It uses synthetic consent and review assertions solely for testing.

## Build from source

Native targets exercised in development are **Linux amd64** and **macOS arm64**. Use Go 1.27.5, a C compiler with system headers, Make and Git. The PDF build also needs curl, tar and a SHA-256 tool. Python 3.11+ runs the example scripts. The Go dependency and optional PDFium archive are fetched at build time and checked against pinned inputs.

```sh
git clone --single-branch --no-tags --branch codex/lite-scholar-v2-1 https://github.com/sezeryavuz/lite-scholar.git
cd lite-scholar
go mod download
go mod verify
GOPROXY=off make build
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
  ./lite-scholar serve --example --data "$out/study"
)
```

Keep the executable, helper, adjacent library and notices together. Do not bypass a platform signing or quarantine warning.

## How it works

![Local files, practice data or explicitly approved provider records enter a private SQLite library. The browser and scoped API inspect saved editions, decisions and gaps, then verify the offline export.](docs/assets/flow.svg)

One Go coordinator embeds the browser UI and serves [versioned REST](docs/api.md) with an [OpenAPI contract](api/openapi.json). SQLite FTS5 supports literal and ranked retrieval. A restricted PDFium child maps physical pages. The [Docker rehearsal](docs/hosting.md) uses a non-root service, a single `/data` mount and denied egress. The optional [private service](docs/private-service.md) uses a mutually authenticated entry and disables document processing and provider traffic.

| Question | Where to look |
|---|---|
| How do I save a bilingual strategy? | [Search a three-record library](docs/search.md), check the Turkish variant and inspect an undated result. |
| What can be searched? | [Source profiles and operation limits](docs/sources.md) cover scholarly search, permitted copies, datasets, HN, feeds and specialist fixtures. An available file still needs permission. |
| How good is the ranking? | [Scientific checks](docs/science.md) describe FieldCheck and Watch-EN-TR. The frozen bilingual exercise retrieved 60/60 planted families per language in each lane. It does not estimate real-world recall. |
| How much does it need? | [Measured workloads](docs/measurements.md) and [storage limits](docs/storage.md) distinguish local benchmarks, simulated hosting and cost projections. |
| Can I reproduce or audit it? | See [test evidence and open gates](docs/acceptance.md), [security review](docs/security-review.md), [asset sources](docs/assets/README.md) and [rollback](docs/migrations.md). |

## Operating limits

Keep the default service on loopback. The [small hosted rehearsal](docs/hosting.md)
uses a 1 GiB memory ceiling including helpers, a 1 GiB saved-data quota,
at least 3 GiB of usable disk at initialization and a 512 MiB reserve.
[Docker measurements](docs/measurements.md#usage-continuity-after-recovery)
cover disposable local data. Railway needs separate access, volume, rights,
recovery and budget checks. See the [private Docker setup](docs/hosting.md#private-docker-service) and [sign-in without a terminal](docs/hosting.md#unattended-restarts) before configuring a service.

See [reviewed recurring searches](docs/watches.md), [development scope](docs/acceptance.md#standalone-integration)
for the tested boundaries and [future work](docs/future-work.md) for
interface, evaluation and platform follow-up.

Use [confidential reporting guidance](SECURITY.md) before disclosing a security problem. [Contribute](CONTRIBUTING.md), [cite the software](CITATION.cff) or review the [changelog](CHANGELOG.md). [Licenses](docs/licensing.md) cover original software under Apache-2.0, documentation and artwork under CC BY 4.0 and dedicated synthetic fixtures under CC0-1.0.
