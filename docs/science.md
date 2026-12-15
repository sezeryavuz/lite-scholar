# Check a search and its evidence

Use a clean checkout and only the authored data in [testdata/bench](../testdata/bench/README.md) and the synthetic application example. Prepare [the build](../README.md#build-from-source) first. Keep results, independent judgments and any disagreements in a new private temporary directory. The examples below are offline. These procedures grant no access to a provider, personal library or publication channel.

## Verify a citation

Start with the original bytes and a separately retained digest. In the two-line example, compare bytes without a final newline or any typographic substitution.

```sh
python3 -B - <<'PY'
import hashlib
source = b"Results\nShade reduced noon canopy temperature by 2 C in plot A."
quote = source[8:63]
assert len(source) == 63 and quote == source.split(b"\n")[1]
assert hashlib.sha256(source).hexdigest() == "fad81859902770b919832147c5ade33440768818b5d4a3840e03b6af3fbcad01"
assert hashlib.sha256(quote).hexdigest() == "669443d0ae786f8a6a748745ecc39256fb14f0d4d2528d11dea27d0871c8e34b"
print(quote.decode())
PY
python3 -B scripts/client.py
scripts/smoke.sh
```

1. Verify the snapshot, permission, current notices, edition and complete source hash before comparing any excerpt. Check the section, paragraph and half-open UTF-8 offsets against the original, including line endings and repeated sentences. The [client](../scripts/client.py) verifies both editions, a restricted token, the exact locator, the quotation digest, an incompatible endpoint and an unavailable service. Do not send a private question to resolve a citation.
2. For a PDF, compare the physical page with the printed label, neighboring paragraphs and any figure or table note. Record the caption, row and column labels, unit, sign and bounding region. Retain the artifact digest, page number, extraction version and related regions. A successful parser cannot replace the reader. [OCR](ocr.md) always needs visual review.
3. Check the result separately from its interpretation. Follow finding `c1` to review `ev1` and edition `e2`. The linked journal report has no inspected wording. The plot B abstract provides a counterexample to generalization and leaves the uncertainty unknown. An unobserved yield outcome remains unsupported. Report the limits of these comparisons.
4. Compare `s0` with `s1`. A later warning leaves the earlier quotation unchanged. Recheck permission on every read. If bytes or rights changed, quarantine the affected finding, preserve lawful history, communicate lost coverage and require a new review for the replacement.

Stop on a wrong edition, missing context, altered hash, stale status used affirmatively, uncertain permission or an automatic OCR confirmation. Give the reviewer a synthetic case ID, release candidate, expected and observed range, hash comparison, rights decision and missing checks. Do not include licensed text in a public report.

## When a checked citation goes missing

The reading view rechecks visible evidence when you reopen a snapshot.
**Review citations** lists the affected editions and failed checks. An
unmapped page, changed text, damaged object or missing PDF reader can
remove a verification badge. The view hides that edition’s quotations
and dependent claims so that a failed correction cannot bring an earlier
statement back. It keeps unaffected evidence, decisions and current warnings
available. Check the withheld count before reading the remaining findings.

Check the reader installation and compare the original digest with a
separately verified backup. Use the [recovery procedure](hosting.md)
if necessary, then choose **Check citations again**. A successful read
clears the issue without rewriting the review log. Keep a different copy
as a distinct edition. Do not repair a mismatch by editing the stored
record, moving a quotation or assigning new coordinates to an earlier claim.
Exports require the full check to pass.

The [browser exercise](../scripts/citation-checks.cjs) temporarily moves
one synthetic blob in a disposable test library. It checks the citation
queue, an unrelated contrary finding, narrow-screen keyboard access and
recovery at the original revision. Run after installing the browser tests.

```sh
node scripts/browser.cjs --review-state
```

## Compare two passages

In **Changes**, choose the baseline snapshot and **Compare passages**.
Only editions with recorded text are selectable. Load additional baseline
pages explicitly. A shared work key can suggest a pair. Check the titles,
versions, status and study scope before relying on that suggestion.

1. Select the section heading on each side or set separate half-open UTF-8
   ranges of at most 2,048 bytes. Check the edition, byte count and SHA-256
   of each returned quotation. Open both hash panels for the exact values.
2. The browser compares words and signed measurements literally. It marks
   changes and reports the byte offsets in each edition. It preserves Unicode
   and whitespace. Above 262,144 alignment cells, only the equal prefix and
   suffix are aligned and the intervening block is marked for review.
3. Open each reader and compare the surrounding paragraphs. For a PDF,
   visually verify the physical page and region. A highlighted change
   cannot determine whether an effect is comparable. Save a fresh,
   separately inspected quotation for any new edition.

Run `node scripts/browser.cjs --compare` after the browser test setup.
It checks the sample digit and hashes, exact jumps, altered response,
missing heading, Unicode, decimal sign and 320 px inspection.

## Compare findings and corrections

In the synthetic study, download the untouched revision first so you can
check its [published digest](../README.md#replay-the-saved-finding). Work
in a disposable copy for the following exercise.

1. Open the revised plot A report. In **Locate another passage**, enter
   `Results` and the unique literal `2 C`. Compare its surroundings. The
   three UTF-8 bytes in `[49, 52)` sit inside the sentence in `[8, 63)`.
   Confirm the shorter passage only after the comparison.
2. Choose **Add interpretation** and select the three-byte passage under
   **Verified evidence**. Under **Cite additional passages** select the full
   sentence. Record exactly what was measured and the plot, time and
   treatment in **Conditions**. Explain why this comparison does or does
   not support the narrow statement. Add a method note on missing controls
   or sample size. Keep personal reminders in **Private reviewer note**.
3. In **Findings**, inspect both links with the keyboard. They must select
   different ranges on the same edition. Check **Partial coverage** for the
   throttled route. Use the contrary plot B abstract, the practitioner
   concern and the unsupported yield claim to test the limits of the
   statement. A dataset can document an input. It adds no trial.
4. Choose **Revise interpretation** on your own card. Save a correction and
   inspect **Earlier wording**. A replaced passage must be chosen again even
   when its text is identical. On a stale view, reopen the original snapshot.
   Rights and integrity are checked at read time. A link may become unavailable.

Use **Add unlinked finding** to retain an unresolved question or unsupported
claim. It cannot acquire a verification mark from another result. A citation
count, if present, belongs to the provider observation at its capture time.
Zero means the provider reported zero. Missing counts remain unknown.
Study numbers are local to the displayed report. Compare the named units,
related editions and reviewed replication pairs before counting observations.
Several pair judgments can involve the same unit.

Run `node scripts/browser.cjs --finding-links` after the browser setup to
exercise this path with authored inputs. No browser test can determine whether
a source supports an interpretation.

## Inspect an attention count

Choose **Findings → Attention** in the example, then **Inspect origins
for measurement**. The story and its reply count as one discussion root.
Open the dated example to inspect Story 701 and choose **Back to attention**
to repeat the access check. The prior snapshot lacks matching coverage.
The report withholds a trend. The institutional article has only a day
on record. The window ends at noon on that day, so the article goes in
the boundary count.

The `topics/2` method uses the [versioned title map](../internal/library/attention.go)
and suggests adjacent word pairs that occur in two or more roots or news
publishers. It cannot tell whether two titles describe the same practical
problem. Check the source, language, date, methods and sampling history.
A phrase appearing in several threads supplies no independent experimental
replications.

- Two manual or weekly snapshots must be exactly seven days apart. A
  daily calendar needs fourteen consecutive steps at the same UTC time,
  belonging to the same subscription. This conservative check suppresses
  differences around a clock shift, missed day, outage, changed variant
  or withdrawn edition. No background job advances the simulation.
- Each seven-day interval includes its start and excludes its end. Date-only
  records must fall entirely within that interval. Years, months and missing
  dates stay out. Within a window, use the most recent observed title per
  source and native ID. Count at most one occurrence per discussion family
  or news source per phrase. A new observation of the same title alone
  cannot increase that count.
- Two current origins indicate recurrence. At least three and twice the
  previous count indicate an increase. Three or more with a zero baseline
  are first observed. Inspect the number of eligible origins as well as
  both counts. A missing comparison is different from a zero baseline.
- Reports show up to 24 current phrases, prioritizing mapped terms and
  then recurring pairs by origin count and name. Each lists at most six
  example editions per window. Above 4,096 distinct items or 256 KiB of
  titles per window, the comparison stops and the view explains the limit.

Recheck with `go test -tags sqlite_fts5,sqlite_omit_load_extension -count=1 -run 'Test(DailyTopics|Topic|Attention|DailyCoverageComparison)' ./internal/library ./internal/provider`.
The calendar fixture exercises one complete run and a separate interruption
on day four. In the authored title test, ten replies share a thread and
seven articles share a publisher. Three distinct threads and one news
source together contributed four current mentions of shade against one
earlier thread.

## Review a cited summary

Start `bin/lite-scholar serve --practice-ui --briefs --example --data "$(mktemp -d)"` on loopback. Only the signed-in owner can open **Findings → Review cited summary**. In a new study, enter the scope when comparing words in context, then attach that evidence to your paraphrase or interpretation. The view lists the original statements with their exact quotations. It makes no new inference, accepts no prompt and uses no model. Nothing runs in the background.

* Check the coverage label and pending records first. In the sample, only the plot A finding has a confirmed quotation. The opposing abstract, discussion and unsupported claim stay separate. An unchecked notice status means the source still needs verification.
* Follow **Inspect ev1 in e2**. Verify the edition, scope, passage and any original file. For each sentence, check whether the passage actually supports the words, considering population, method, limitations and direction. Retain challenges and conflicting observations. Do not count related versions as replications.
* Use **Recheck summary** before relying on a view that has been open. A new review revision invalidates the old view. If the fingerprint changes or access expires, reopen Findings. Re-examine changed editions instead of copying a quotation. Rejected, stale or incomplete citations withhold the whole set.
* Independent reviewers must evaluate support and dissent before any publication. The tests below check the links, abstentions and stale-state behavior. The bilingual cases use synthetic labels and no language model.

```sh
go test -tags sqlite_fts5,sqlite_omit_load_extension -count=1 -v -run 'Test(SixtyBriefs|BriefRejectsInvalidBindings|LocalBriefScope)$' ./internal/library ./internal/server
node scripts/browser.cjs --briefs
```

## Reproduce a ranking regression

```sh
scratch=$(mktemp -d)
python3 -B scripts/corpus.py "$scratch/base"
python3 -B scripts/replay_cases.py "$scratch/replay"
for f in corpus.json judgments.json; do cmp "testdata/bench/$f" "$scratch/base/$f" || exit 1; done
for f in replay.json replay-labels.json; do cmp "testdata/bench/$f" "$scratch/replay/$f" || exit 1; done
export GOPROXY=off GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension
go test -count=1 -v ./internal/validation -run 'Test(Retrieval|FrozenProviderRanks|IndependentDiscussion|NearNames|DiscussionAndArtifact|Graph|Watch|Windows)'
go test -count=1 -v ./internal/library -run 'Test(Case|TextAnchors|IdentifierWrappers|LiteralDoes|EditionAndPublication)'
REQUIRE_PDF=1 go test -count=1 -v ./internal/document
scripts/cells.sh
go test -count=1 ./internal/exchange
```

Compare two isolated revisions on the same manifest and toolchain. Record the question ID, route order, profile, translated groups, field restrictions, date basis, cursor, missing page, cutoff, raw rank, family and edition. Reproduce the earliest changed result before changing the algorithm. Keep names and correction links tentative. Preserve both original editions and all votes when reversing a grouping.

**Scoring.** Count a family only at first appearance. Each evaluated question has ten positives. Precision at ten divides relevant entries by ten, including empty slots. Recall at twenty divides distinct relevant families by ten. The macro means average six questions per language. Each language must independently meet 0.70 precision and 0.90 recall in research, 0.60 and 0.80 for discussion, and a per-question recall floor of 0.70. Missing responses stay in the outage denominator.

FTS5 uses Unicode tokenization with diacritics retained, separate Turkish casing and title, abstract and body weights of 5, 2 and 1. The rank fusion score sums `1 / (60 + rank)` over independent routes with one best rank per family per lane. Ties break by family and edition. Preserve the unfused lists. A mirror of the same originating host has one vote with the original.

### Find the first changed rank

Use [the offline recount](../scripts/ranking.py) in a reviewed checkout
after downloading the Go dependency. Keep the output separate from
blinded worksheets. The report identifies eligible synthetic records
and missed cases. Give it to assessors only after they finish labeling.

```sh
trial=$(mktemp -d)
python3 -B scripts/ranking.py --self-test --out "$trial/base.json"
python3 -B scripts/ranking.py --case roots/discussions/1-en --compare "$trial/base.json"
```

Repeat the second command from the other reviewed checkout, with the
same `trial` path. Use `--out` with a new filename to retain that run.
Each recorded list comes from the existing Go tests. The separate
counter checks all twelve evaluation questions for each of thirty
comparisons. It checks editions against the frozen families,
recomputes reciprocal rank order and ties, compares provider votes
with raw page positions, and calculates hits, missing slots, repeat
rows and the EN minus TR difference in hits. A single reordered
edition fails comparison even when the totals match. A missing route
or question stops the report. A comparison file must be an unchanged
local output. A matching digest does not authenticate its origin.

At `d2aeda8` on macOS arm64, UTC, Chicago and Istanbul returned
identical files with 360 lists and 5,450 result rows. The order digest
was `4f757debb790fde35a5fb22065592e4ab2e7e8c9f0f88b9d322090c9041ec92d`.
All twelve required combinations passed in both languages. Fourteen of
the eighteen comparison methods fell below a healthy floor in each
language, including single-source and outage tests. The remaining four
met the floors. These are comparisons of the same topics with related
inputs. The measurements cannot establish generalization.

For example, `roots/discussions/1-en` placed two sponsor promotions
(`D1-05`, `D1-14`) at ranks 1 and 5. The two missed measurement protocols
(`D1-00`, `D1-06`) appeared at ranks 12 and 13. That is 8/10 precision
and 10/10 recall at the stated cutoffs. The outage case
`watch/outage/1-tr` left two slots empty. `T1-08` and `T1-09` never
arrived in the surviving list. See the [authored discussion
reasons](../testdata/bench/replay-labels.json) and
[provider orders](../testdata/bench/replay.json) before attributing a
change to ranking or discovery.

## Measured synthetic regressions

The observations here are from the local test run at `d5cbb03`. [FieldCheck-v1 and Watch-EN-TR-v2](../testdata/bench/README.md) were frozen at `2692f9e`. [RouteReplay-v1](../testdata/bench/replay.json) was frozen at `a505f44` before its scorer ran. The original discussion labels share positions with scholarly relevance. The supplement gives 120 discussion roots distinct identities and purpose-based labels. Ads repeat terms. Neither exercise has been independently judged.

| Method | EN precision@10 | TR precision@10 | EN recall@20 | TR recall@20 | Lowest recall |
|---|---:|---:|---:|---:|---:|
| FieldCheck bilingual lexical or fused | 60/60 | 60/60 | 60/60 | 60/60 | 1.00 |
| Watch monolingual lexical | 30/60 | 30/60 | 30/60 | 30/60 | 0.50 |
| Watch bilingual lexical | 60/60 | 60/60 | 60/60 | 60/60 | 1.00 |
| Fixed broad pages alone, including loss of both supplements | 42/60 | 42/60 | 48/60 | 48/60 | 0.80 |
| Pure mirror alone | 42/60 | 42/60 | 48/60 | 48/60 | 0.80 |
| Regional alone | 30/60 | 30/60 | 30/60 | 30/60 | 0.50 |
| Specialist alone | 30/60 | 30/60 | 30/60 | 30/60 | 0.50 |
| Ordered union | 42/60 | 42/60 | 60/60 | 60/60 | 1.00 |
| Broad plus one-hop candidates | 42/60 | 42/60 | 60/60 | 60/60 | 1.00 |
| Provider fusion without local scoring | 54/60 | 54/60 | 60/60 | 60/60 | 1.00 |
| Fixed pages plus local scoring | 60/60 | 60/60 | 60/60 | 60/60 | 1.00 |
| Original discussion regression | 60/60 | 60/60 | 60/60 | 60/60 | 1.00 |
| Separate roots, forum alone | 35/60 | 35/60 | 35/60 | 35/60 | 0.40 |
| Separate roots, community alone | 25/60 | 25/60 | 25/60 | 25/60 | 0.20 |
| Separate roots, local BM25 | 44/60 | 44/60 | 60/60 | 60/60 | 1.00 |
| Separate roots, fusion | 46/60 | 46/60 | 60/60 | 60/60 | 1.00 |

For both translations of each topic, precision counts on the separate discussion set were 8, 7, 8, 8, 7 and 8 out of ten in topic order. The 14 misses per language concern top-ten placement. All ten eligible roots appeared by rank twenty in every topic. Each paired language gap is zero on these fixtures. The two translations use the same bilingual concept groups and eligible records. They are highly dependent. Equal results say little about linguistic parity on unseen queries. Only synthetic examples of six topics were measured. There is no population confidence interval or live-effectiveness estimate.

For each topic the following fixed order consumes two simulated pages per source. Removing the broad index while leaving its mirror retains those families. Removing the mirror leaves the same coverage and must leave ranking votes unchanged. The graph exercise appends the separate candidate pool from three seeds, with nine direction lookups. It cannot establish relevance by citation alone.

| Route | Relevant families | First contributed | Lost if removed | First contributed per ten attempts |
|---|---:|---:|---:|---:|
| Broad | 8 | 8 | 0 | 40 |
| Mirror | 8 | 0 | 0 | 0 |
| Regional | 5 | 1 | 1 | 5 |
| Specialist | 5 | 1 | 1 | 5 |

The top twenty contained relevant records in both languages, three contributing scholarly origins and ten planted study units, plus two originating hosts in the separate discussion test. The core input has 20 repeated observations out of 152 (13.16%), 132 editions and 120 families. All 20 repeats grouped, with no false automatic merge in 20 additional near pairs. The 20 reviewed joins were reversed without byte drift. The test with 240 replies left 120 without study links, preserved 24 versioned datasets and counted zero extra confirmations for ten syndicated stories.

**Fourteen simulated days.** Both runs produced 120/120 intended transitions with zero false alerts across twelve topic-weeks. All 240 overlap controls were quiet, including changed rankings. All 30 notices, including six retractions, surfaced. The healthy availability-to-inbox p95 was 21 hours against a 26-hour limit. The run with two interruptions took 38 hours p95, with two explicit recoveries and no right-censored events. Event-to-deposit lag was 65 hours p95. Observation and inbox share a synthetic timestamp. The measured local freeze-to-inbox p95 was under 6 ms in both runs against the two-minute manual limit. No live service was timed.

See [measurement notes](measurements.md) and [the gate history](acceptance.md) for machine, documents, workloads, failures and review dependencies. No model runs are part of these results. A new optional retrieval method needs fresh held-out topics, vetted weights, resource headroom and at least five percentage points recall gain in **each** language with at most two points of precision loss. The current synthetic lexical ceiling leaves no such headroom.

## Independent review

```sh
review=$(mktemp -d)
python3 -B scripts/review.py --role retrieval --out "$review/retrieval.json"
python3 -B scripts/review.py --role evidence --out "$review/evidence.json"
python3 -B scripts/review.py --self-test
```

Use separate copies for authorized reviewers. Only the `decision` and `reason` fields may change. Reviewers check the translations, inclusion and exclusion reasons, relevant misses, original editions, literal spans and contrary cases without viewing the automated rankings. The [worksheet generator](../scripts/review.py) omits expected answers. Source IDs are pseudonymous and the public fixtures are inspectable. This cannot guarantee blinding.

Keep the two original files private. Run `python3 -B scripts/review.py --role evidence --compare "$review/a.json" "$review/b.json" --out "$review/disputes.json"` on completed, independent copies. Repeat for retrieval. Stop on substituted inputs or missing judgments. Hand the disagreements and uncertainty list to an accountable maintainer. Require independent checks of images, rights and interpretations outside these worksheets. Report every unresolved dispute, subgroup miss, adverse outcome and resource regression. Never edit the frozen input after observing an error. A fresh holdout and a separately cleared field sample are needed for any real quality comparison.

A text worksheet accepts at most 12 MiB of UTF-8 JSON. Each reason needs
1–500 printable characters. Newlines are allowed. Do not change the question,
language, case order, or source. The report includes the digests of the two
actual files, an indicator for byte-identical submissions and a digest of
the unfilled assignment in compact key order. Keep the originals. Confirm
reviewer identity and independence separately.

Only after two complete retrieval forms does the comparator read the
[scripted research](../testdata/bench/judgments.json) and [discussion
labels](../testdata/bench/replay-labels.json). Inspect `scripted_labels` for
each question, question language and source set. A `conflicts` entry means
at least one definite answer differs from the script. `both_disagree` means
both definite answers differ from it. `uncertain` can overlap a conflict.
Check the original rationale in each worksheet before resolving any of them.
The script itself can be wrong. No scored answers are provided for the 47
text evidence cases.

### Check a proposed PDF location

Use a qualified reader on a supported native build. The exercise accepts
only the [fixed synthetic documents](../scripts/pdf_fixture.py). It takes
no papers, reviewer files or network addresses as generation inputs.
Run the following with a matched [helper](../helpers/pdf/build.sh),
the verified Go toolchain and the dependencies already available.

```sh
umask 077
review=$(mktemp -d)
GOPROXY=off python3 -B scripts/page_review.py --out "$review/pages"
```

Retain the Git commit, generation environment and the two printed digests
separately. The output directory holds the original PDFs, extracted UTF-8,
a packet manifest and a self-contained browser exercise. Use a fresh private
directory outside the checkout. Compare each file with `SHA256SUMS` from the
trusted generation. Rendering and encoding can vary across builds. Give
each assigned reviewer the same verified exercise. Never run a worksheet
viewer returned by a reviewer.

1. Open the locally generated `review.html` in a fresh offline browser.
   The 30 core documents have two proposed targets each. Twenty more
   documents add one table cell each. All reuse the same synthetic layout
   with changes to position, row or number.
2. Find the quoted words or signed value on one of ten physical pages.
   Record that page first, or select **Unable to locate**. Compare the
   proposal with the rendered page. Toggle the outline and check the
   printed number and context in the original PDF. A screen reader alone
   cannot assess a visual match. The packet is inspectable and does not
   enforce blinding.
3. Check the UTF-8 interval against the corresponding file in `sources`
   without newline conversion. The start is inclusive and the end is
   exclusive. A form feed separates consecutive pages. Check the source,
   extracted text and quote hashes. Use the complete value including its
   sign. For a table check the row, column, unit, caption and footnote
   separately from the outline.
4. Record any difference or uncertainty and a short reason. **Save
   worksheet** downloads the recorded cases under an assigned alias.
   Unrecorded changes stay in memory. Resume the exact download on an
   empty worksheet. Store the originals privately under distinct names.

After both reviews, use the original packet digest recorded during
generation. Set `packet_sha256` to that trusted value. This comparison
does not open the browser or launch the PDF reader.

```sh
python3 -B scripts/page_review.py --packet "$review/pages/packet.json" \
  --digest "$packet_sha256" --compare "$review/first.json" "$review/second.json" \
  --out "$review/page-disputes.json"
```

Inspect case IDs in `disagreements`, `uncertain`, `page_miss` and
`differences`. A page miss includes a first observation of “unable to locate”.
The lists overlap. Check both private reasons even when the votes agree.
A result grants no publication authority, makes no application changes
and cannot confirm any citation. Transfer unresolved cases to the
responsible maintainer for manual adjudication.

### Exercise the review tools

`node scripts/page_review.cjs` uses fresh synthetic material and temporary
mock reviewers on an offline browser. At `2f75a5f` on macOS arm64 it checked
500 images at 1224 × 1584, 80 byte ranges, keyboard access, a 320-pixel layout,
resume and rejection of altered submissions. The exercise took 28.14 seconds.
The largest process reported 450,691,072 resident bytes. This is a separate
developer tool. That figure excludes concurrent process totals. The HTML
alone occupied 43,326,233 bytes and stays outside the service and its image.
The local packet digest was
`8374d6329eaeaec504699882715e987c355aacbc32e819ed8d7ed5799739bfe4`.

At `4bb27da`, `python3 -B scripts/review.py --self-test` checked two blank
assignments with 5,760 retrieval and 47 evidence cases. The retrieval
control used two simulated exclusions for every item. It recovered all 360
scripted inclusions as shared conflicts across 36 groups, including the
independent discussion set. Each role rejected five altered copies. This
tests the comparison logic only. No human judgments have been entered.

## Candidate-only scoring

At `365a2eb` the [frozen-page tests](../internal/validation/routes_test.go)
also exercise the same transient candidate index and best-rank accumulator
as the simulator. The older supplementary discussion regression derived
each source order from local relevance. The new comparisons use dated
orders independent of lexical score. Run the same commands above. EN and
TR each have six queries with ten positives. The table gives the count
over 60 judged slots or eligible roots, separately for each language.

| Candidate source | EN P@10 | TR P@10 | EN R@20 | TR R@20 |
|---|---|---|---|---|
| Frozen research pages, origin mirrors collapsed | 60 | 60 | 60 | 60 |
| 20 discussion roots, newest first | 45 | 45 | 60 | 60 |
| 20 discussion roots, oldest first | 47 | 47 | 60 | 60 |
| All 120 roots, newest first | 46 | 46 | 60 | 60 |

Within each source, date ties use edition ID. Every query met its recall
floor. In the topic-only discussion tests the cutoff includes the entire
pool. In the 120-root test the top ten contained 8, 8, 8, 8, 7 and 7
eligible entries respectively for both translations. This test supplies
all roots to the scorer. It cannot measure losses at discovery time or
prove that a recent sample replaces a topic search. These are additional
regressions on known synthetic data. Reordering the same cases supplies
no new independent scientific judgments.

## Check rotated page citations

The second [document set](../testdata/document/README.md) fixes 30 source
hashes and 60 targets at `7432c4e`. The original reader returned the sign
after the value in all five half-turn cells. Its measured result was 55/60
located and mapped targets. The corrected glyph map recovered 60/60 on
macOS arm64, with ten matches for each layout. The original set remained
60/60. The new check also requires ink at both ends of the returned region.
Neither test establishes that a human accepts the transcription.

```sh
shasum -a 256 -c testdata/document/SHA256SUMS
REQUIRE_PDF=1 GOPROXY=off go test -count=1 -v -run '^Test(DigitalLayouts|PDFium|HelperBoundary)$' ./internal/document
```

Inspect the negative sign in document 20 on physical page 5, labeled M-4.
Check the upright reading of the number, control row, units and note.
See [migration advice](migrations.md#rotated-pdf-pages) before checking
an existing citation.

## Check visibility against the page

A searchable text layer may be hidden behind an image or contain invisible
words. Version 3 of the PDF reader preserves the extracted offsets. It
flags known mapping failures, invisible or clipping-only text, and paint
without opacity. On a fresh render it checks every non-space character for
a contiguous byte map, a nonempty rectangle and visible variation within
one pixel of that rectangle. Each region gets at most 16,777,216 pixel
visits. A missing mark or an exhausted check prevents verification.

Run `REQUIRE_PDF=1 go test -count=1 ./internal/document` with the matched
helper. The authored visibility cases include a visible control on every
page, fill and stroke text, invisible text over ink, transparent and
clipping-only text, white on white, and partial and complete cover.
Uniform or very small visible symbols may be rejected too. Nearby marks
can supply contrast even when the character is wrong. A human must check
the actual glyphs, sign, reading order, omitted columns and evidence
context. A visible region never establishes the meaning of a statement.

## Compare table labels

Use `scripts/cells.sh` with the isolated reader. Compare the signed value
with the printed row and column. The reader checks the complete caption on
its own line, a whole header with a delimited unit, a left-hand label on
the same row and the center of the value under that header. Geometry is
checked in page coordinates after accounting for rotation. A printed
footnote must match below the value. The reviewer note is commentary.
The fixture covers a control above the selected row, conflicting snippets,
a changed footnote, rotated pages and restricted exports.

This check supports unambiguous single-line, left-to-right labels. It can
reject merged, wrapped or repeated headers and some complex reading orders.
Use a separate cited region on each supported page and record the limitation
when a label cannot be matched. Inspect all units, signs and note markers.
Geometric agreement cannot tell whether the table answers the question.

### Follow a table on more than one page

Confirm the first cell with its printed labels. Locate another signed
value on the next page and open **Table cell**. Use **Link another page
region** to select the earlier row. Check the physical page and column
again before confirming. The new selection opens immediately. Follow
**Linked cell** back to the earlier page or use **Saved passages** to
switch between inspected values. A descriptive link is a reviewer
judgment about context. It adds no independent replication.

Each stored link goes to a previously checked cell on another physical
page of the same edition, source digest and table number. Each entry
may reference up to eight distinct earlier regions. Replay checks the
ordering and structure even when label text is withheld. Restoring text
and comparing it to the actual PDF always requires the original file.

```sh
scripts/cells.sh
node scripts/browser.cjs --regions
```

The [continued table](../scripts/pdf_fixture.py) is a separate case with
three rows on pages four through six. The [browser test](../scripts/linked-cells.cjs)
checks keyboard navigation and the three quote digests after download.
[Adverse cases](../internal/library/regions_test.go) include an unavailable
earlier value and altered links in both export audiences.

## Inspect a joined word

Open **Find a passage** (**Locate another passage** in practice). Use the exact, case-sensitive spelling
first. When necessary, check **Join line-end hyphens and expand ligatures
for lookup**. A unique hit still selects the source bytes. Open **Reading
map** and compare the extracted spelling and the physical lines. In the
synthetic `ﬁeld sıcak-` followed by `lığı` on the next line, a lookup for
`field sıcaklığı` expands one glyph and removes the printed wrap. The
quotation retains both.

The mapping covers Latin ligatures U+FB00 through U+FB06 and a soft or
line-end hyphen between letters. Literal hyphens inside a word, mathematical
minus signs, numeric ranges, indentation, blank lines and explicit physical
page breaks remain. A joined word can be wrong in a compound or across
columns. Check surrounding text and both ends of a wrapped phrase before
confirming it. No normalization can resolve an ambiguous reading.
Run `go test -count=1 -run 'Test(Reading|Discretionary|MappedQuotation|LayoutLookup)' ./internal/...`
and `node scripts/browser.cjs --compare` for a controlled demonstration.

## Check a scan before quoting

Use the [offline comparison tool](ocr.md#review-a-scan-offline) with the exact
machine reading and authorized page. A changed language, model or page
assignment requires a new comparison even when the pixel bytes are identical.
A human correction records a transcription. Verify the primary evidence and
its rights separately. Leave doubtful characters, numbers and signs unresolved.

At `41aae01` on macOS arm64, one local Tesseract build processed 20 clear
authored English pages with 0 edits across 1,175 reference characters and
20 Turkish pages with 3 edits across 1,065 (0.28%). All 20 degraded cases
raised a warning. The run measured 0.169 s median, 0.534 s p95, 0.952 s
maximum and 41,992,192 bytes maximum child RSS. The sample uses one font
and repeated short sentences. At `6d11ebe` the offline browser and CLI
exercise corrected a degree symbol on physical page 3. The score for the
misread word was 87. A scripted correction tests the file path and adds
no independent assessment of the reading.

## Check a vocabulary change

Run `go test -tags=sqlite_fts5,sqlite_omit_load_extension ./internal/validation -run TestFieldVocabulary -v`.
The [authored check](../internal/validation/vocabulary_test.go) uses four
outdoor, tunnel and classroom observations in each language. Review the
groups for railway, screen and sound level. One outdoor report finds a
street-level difference and the other finds none on upper floors.
The English and Turkish queries each retrieved both field reports and
excluded both distractors. Precision and recall are each 2/2 per language
on this diagnostic. Its labels were written with the test. Keep them out
of the frozen study and any independent effectiveness estimate.
